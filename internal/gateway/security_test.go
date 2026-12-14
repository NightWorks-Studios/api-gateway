package gateway

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-gateway/internal/model"
)

func TestRewriteSecondOrderTemplateInjection(t *testing.T) {
	up := model.Upstream{
		Name:     "secret-up",
		BaseURL:  "https://api.example.com",
		AuthType: "bearer",
		AuthConfig: model.NewJSON(model.AuthConfig{
			Token: "SUPER_SECRET_TOKEN",
		}),
	}
	spec := model.TransformSpec{
		PathRewrite: model.PathRewriteSpec{
			Mode:   "template",
			Target: "/v1/items/${param.id}",
		},
		Headers: model.HeaderRuleSpec{
			Set: map[string]string{
				"X-Echo": "${param.id}",
			},
		},
	}
	inReq := httptest.NewRequest(http.MethodGet, "http://gw.local/items/x", nil)
	outReq := inReq.Clone(inReq.Context())

	err := RewriteRequest(outReq, inReq, spec, RewriteContext{
		Params:   map[string]string{"id": "${upstream.token}"},
		Upstream: up,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(outReq.Header.Get("X-Echo"), "SUPER_SECRET_TOKEN") {
		t.Fatalf("second-order template injection leaked upstream token into header: %s", outReq.Header.Get("X-Echo"))
	}
	if strings.Contains(outReq.URL.Path, "SUPER_SECRET_TOKEN") {
		t.Fatalf("second-order template injection leaked upstream token into path: %s", outReq.URL.Path)
	}
}

func TestRewritePathTraversalRejected(t *testing.T) {
	up := model.Upstream{Name: "up", BaseURL: "https://api.example.com/v1"}
	inReq := httptest.NewRequest(http.MethodGet, "http://gw.local/proxy/../../admin", nil)
	outReq := inReq.Clone(inReq.Context())

	spec := model.TransformSpec{
		PathRewrite: model.PathRewriteSpec{
			Mode:   "template",
			Target: "/sub/${wildcard}",
		},
	}
	err := RewriteRequest(outReq, inReq, spec, RewriteContext{
		Wildcard: "../../admin",
		Upstream: up,
	})
	if err == nil {
		t.Fatalf("expected path traversal error, got nil (url=%s)", outReq.URL.String())
	}
}

func TestEvaluateChargeGzipAndPerCallAndLargeBody(t *testing.T) {
	// 1. Gzipped JSON response with per_success + json_match
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte(`{"code":0,"msg":"ok"}`))
	_ = gw.Close()

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Encoding": []string{"gzip"}},
		Body:       io.NopCloser(bytes.NewReader(gzBuf.Bytes())),
	}
	spec := model.BillingSpec{
		Mode:       "per_success",
		PriceMicro: 1000,
		ChargeCondition: model.ChargeCondition{
			HTTPStatus: []int{200},
			JSONMatch:  &model.JSONMatchRule{Path: "code", Operator: "eq", Value: 0},
		},
	}
	charged, err := EvaluateCharge(spec, resp, 4096)
	if err != nil {
		t.Fatalf("EvaluateCharge gzip error: %v", err)
	}
	if !charged {
		t.Fatalf("expected gzipped json_match response to be charged")
	}
	// Body must remain readable
	rawAfter, _ := io.ReadAll(resp.Body)
	if len(rawAfter) != gzBuf.Len() {
		t.Fatalf("expected body restored intact, got %d want %d", len(rawAfter), gzBuf.Len())
	}

	// 2. per_call mode must charge even on 500
	resp500 := &http.Response{
		StatusCode: http.StatusInternalServerError,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader("err")),
	}
	charged, err = EvaluateCharge(model.BillingSpec{Mode: "per_call", PriceMicro: 500}, resp500, 4096)
	if err != nil {
		t.Fatalf("EvaluateCharge per_call error: %v", err)
	}
	if !charged {
		t.Fatalf("expected per_call to charge")
	}

	// 3. Large body exceeding maxBytes must NOT be truncated
	largeBody := strings.Repeat("a", 10000)
	respLarge := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(largeBody)),
	}
	_, _ = EvaluateCharge(spec, respLarge, 1024)
	fullRead, _ := io.ReadAll(respLarge.Body)
	if len(fullRead) != len(largeBody) {
		t.Fatalf("response body was truncated: got %d want %d", len(fullRead), len(largeBody))
	}
}

func TestRewriteStripsHopByHopAndMetadataDot(t *testing.T) {
	in := make(http.Header)
	in.Set("Connection", "keep-alive, X-Custom-Hop")
	in.Set("Keep-Alive", "timeout=5")
	in.Set("Upgrade", "websocket")
	in.Set("Proxy-Authorization", "Basic secret")
	in.Set("Transfer-Encoding", "chunked")
	in.Set("X-Custom-Hop", "drop-me")
	in.Set("X-Safe-Header", "keep-me")

	out := rewriteHeaders(in, model.HeaderRuleSpec{PassthroughAll: true}, RewriteContext{
		Upstream: model.Upstream{},
	})
	for _, forbidden := range []string{"Connection", "Keep-Alive", "Upgrade", "Proxy-Authorization", "Transfer-Encoding", "X-Custom-Hop"} {
		if v := out.Get(forbidden); v != "" {
			t.Fatalf("hop-by-hop header %s must be stripped, got %q", forbidden, v)
		}
	}
	if got := out.Get("X-Safe-Header"); got != "keep-me" {
		t.Fatalf("expected X-Safe-Header preserved, got %q", got)
	}
	if !IsBlockedUpstreamHost("metadata.google.internal.") {
		t.Fatalf("trailing-dot metadata hostname must be blocked")
	}
}
