package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"api-gateway/internal/config"
	"api-gateway/internal/database"
	"api-gateway/internal/model"
	"api-gateway/internal/store/memory"
)

func newTestAdminServer(t *testing.T) *Server {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "sec_test.db")
	db, err := database.Open(config.DatabaseConfig{Driver: "sqlite", DSN: dbPath})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	srv, err := NewServer(db, memory.NewBundle(), "/console")
	if err != nil {
		t.Fatalf("new admin server: %v", err)
	}
	return srv
}

func secDoJSONReq(t *testing.T, srv *Server, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func loginToken(t *testing.T, srv *Server, username, password string) string {
	t.Helper()
	rec := secDoJSONReq(t, srv, http.MethodPost, "/console/api/auth/login", "", map[string]string{
		"username": username,
		"password": password,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d %s", username, rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return resp.Token
}

func TestTokenRevocationAndLastAdminProtection(t *testing.T) {
	srv := newTestAdminServer(t)
	adminTok := loginToken(t, srv, "admin", "admin123")

	// 1. Cannot demote or disable the last enabled admin
	rec := secDoJSONReq(t, srv, http.MethodPut, "/console/api/admin/users/1", adminTok, map[string]any{
		"status": model.StatusDisabled,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when disabling last admin, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create a normal user, log in, then disable -> old token must be rejected immediately
	rec = secDoJSONReq(t, srv, http.MethodPost, "/console/api/admin/users", adminTok, map[string]any{
		"username": "alice",
		"password": "password123",
		"role":     "user",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create alice: %d %s", rec.Code, rec.Body.String())
	}
	var alice model.User
	_ = json.Unmarshal(rec.Body.Bytes(), &alice)
	aliceTok := loginToken(t, srv, "alice", "password123")

	// Disable alice
	rec = secDoJSONReq(t, srv, http.MethodPut, "/console/api/admin/users/"+strconv.FormatUint(uint64(alice.ID), 10), adminTok, map[string]any{
		"status": model.StatusDisabled,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("disable alice: %d %s", rec.Code, rec.Body.String())
	}
	// Old token must now return 401
	rec = secDoJSONReq(t, srv, http.MethodGet, "/console/api/auth/me", aliceTok, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for disabled user token, got %d", rec.Code)
	}

	// 3. Changing admin password revokes old admin token
	rec = secDoJSONReq(t, srv, http.MethodPost, "/console/api/auth/password", adminTok, map[string]string{
		"old_password": "admin123",
		"new_password": "newpassword123",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("change password: %d %s", rec.Code, rec.Body.String())
	}
	rec = secDoJSONReq(t, srv, http.MethodGet, "/console/api/auth/me", adminTok, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for old token after password change, got %d", rec.Code)
	}
}

func TestStrictCORSAndSecurityHeaders(t *testing.T) {
	srv := newTestAdminServer(t)
	srv.SetSecurityConfig(nil, []string{"https://trusted.example.com"})

	// Unlisted origin must NOT receive Access-Control-Allow-Origin
	req := httptest.NewRequest(http.MethodGet, "/console/api/public/status", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unlisted origin should not get ACAO header, got %q", got)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options DENY header")
	}

	// Allowed origin SHOULD receive matching ACAO
	req2 := httptest.NewRequest(http.MethodGet, "/console/api/public/status", nil)
	req2.Header.Set("Origin", "https://trusted.example.com")
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "https://trusted.example.com" {
		t.Fatalf("allowed origin mismatch: got %q", got)
	}
}

func TestUpstreamSecretRedactionAndPreservation(t *testing.T) {
	srv := newTestAdminServer(t)
	adminTok := loginToken(t, srv, "admin", "admin123")

	// Create upstream with secret token
	rec := secDoJSONReq(t, srv, http.MethodPost, "/console/api/admin/upstreams", adminTok, map[string]any{
		"name":     "secret-api",
		"base_url": "https://api.example.com",
		"auth_config": map[string]any{
			"type":  "bearer",
			"token": "REAL_SECRET_KEY",
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create upstream: %d %s", rec.Code, rec.Body.String())
	}
	var created model.Upstream
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.AuthConfig.Data.Token != redactedSecret {
		t.Fatalf("expected redacted token in create response, got %q", created.AuthConfig.Data.Token)
	}

	// Update upstream sending redacted placeholder must preserve real secret in DB
	rec = secDoJSONReq(t, srv, http.MethodPut, "/console/api/admin/upstreams/"+strconv.FormatUint(uint64(created.ID), 10), adminTok, map[string]any{
		"name":     "secret-api-v2",
		"base_url": "https://api.example.com",
		"auth_config": map[string]any{
			"type":  "bearer",
			"token": redactedSecret,
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update upstream: %d %s", rec.Code, rec.Body.String())
	}
	var inDB model.Upstream
	if err := srv.db.First(&inDB, created.ID).Error; err != nil {
		t.Fatalf("query db: %v", err)
	}
	if inDB.AuthConfig.Data.Token != "REAL_SECRET_KEY" {
		t.Fatalf("expected real secret preserved in DB, got %q", inDB.AuthConfig.Data.Token)
	}
}

func TestSiteIconValidationAndCSVFormulaEscape(t *testing.T) {
	if isValidSiteIcon("javascript:alert(1)") {
		t.Fatalf("javascript: URI must be rejected")
	}
	if isValidSiteIcon("data:image/svg+xml;base64,PHN2Zz4=") {
		t.Fatalf("svg data URI must be rejected")
	}
	if !isValidSiteIcon("https://example.com/icon.png") {
		t.Fatalf("https icon URL should be accepted")
	}
	if !isValidSiteIcon("data:image/png;base64,iVBORw0KGgo=") {
		t.Fatalf("png data URI should be accepted")
	}

	for _, in := range []string{"=CMD|'/C calc'!A0", "+1+1", "-2+3", "@SUM(A1)"} {
		out := sanitizeCSVCell(in)
		if out != "'"+in {
			t.Fatalf("expected CSV formula cell %q to be prefixed with quote, got %q", in, out)
		}
	}
	if sanitizeCSVCell("/v1/time") != "/v1/time" {
		t.Fatalf("normal CSV cell should not be modified")
	}
}

func TestSecondPassHardening(t *testing.T) {
	srv := newTestAdminServer(t)
	adminTok := loginToken(t, srv, "admin", "admin123")

	rec := secDoJSONReq(t, srv, http.MethodPut, "/console/api/admin/options", adminTok, map[string]string{
		"arbitrary_unknown_key": "value",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsupported option key, got %d %s", rec.Code, rec.Body.String())
	}

	rec = secDoJSONReq(t, srv, http.MethodPost, "/console/api/admin/upstreams", adminTok, map[string]any{
		"name":        "bad-retry",
		"base_url":    "https://api.example.com",
		"max_retries": 50,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for max_retries=50, got %d %s", rec.Code, rec.Body.String())
	}

	rec = secDoJSONReq(t, srv, http.MethodPost, "/console/api/admin/routes", adminTok, map[string]any{
		"name": "neg-price",
		"path": "/v1/neg",
		"billing_spec": map[string]any{
			"mode":        "per_success",
			"price_micro": -100,
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative price_micro, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestOpenAPIEndpointAndValidation(t *testing.T) {
	srv := newTestAdminServer(t)
	adminTok := loginToken(t, srv, "admin", "admin123")

	rec := secDoJSONReq(t, srv, http.MethodPost, "/console/api/admin/routes", adminTok, map[string]any{
		"name":         "Echo API",
		"path":         "/v1/echo/:id",
		"methods":      []string{"POST"},
		"require_auth": true,
		"status":       1,
		"billing_spec": map[string]any{"mode": "per_success", "price_micro": 5000},
		"openapi_spec": map[string]any{
			"summary": "Echo endpoint",
			"parameters": []map[string]any{
				{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}},
			},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create route with openapi_spec: %d %s", rec.Code, rec.Body.String())
	}

	oaRec := secDoJSONReq(t, srv, http.MethodGet, "/console/api/public/openapi.json", "", nil)
	if oaRec.Code != http.StatusOK {
		t.Fatalf("GET /public/openapi.json: %d %s", oaRec.Code, oaRec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(oaRec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	if doc["openapi"] != "3.0.3" {
		t.Fatalf("expected openapi 3.0.3, got %v", doc["openapi"])
	}
	paths, _ := doc["paths"].(map[string]any)
	if _, ok := paths["/v1/echo/{id}"]; !ok {
		t.Fatalf("expected converted path /v1/echo/{id} in paths, got %v", paths)
	}
}

func TestAuditSecurityHardeningFixes(t *testing.T) {
	srv := newTestAdminServer(t)
	adminTok := loginToken(t, srv, "admin", "admin123")

	// 1. Trimmed site_icon key must NOT bypass validation
	rec := secDoJSONReq(t, srv, http.MethodPut, "/console/api/admin/options", adminTok, map[string]string{
		" site_icon ": "data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for whitespace-padded site_icon SVG bypass, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. redactTargetURL must redact default api_key when QueryName is empty
	u, _ := url.Parse("https://api.example.com/v1?api_key=supersecret&foo=bar")
	redacted := redactTargetURL(u, model.Upstream{AuthType: "api_key_query"})
	if strings.Contains(redacted, "supersecret") {
		t.Fatalf("expected default api_key query param redacted, got %s", redacted)
	}

	// 3. redactUpstream must redact AuthConfig.Vars
	up := redactUpstream(model.Upstream{
		AuthConfig: model.NewJSON(model.AuthConfig{
			Token: "tok",
			Vars:  map[string]string{"app_secret": "very-secret"},
		}),
	})
	if up.AuthConfig.Data.Vars["app_secret"] != redactedSecret {
		t.Fatalf("expected AuthConfig.Vars redacted, got %q", up.AuthConfig.Data.Vars["app_secret"])
	}

	// 4. Regular user endpoints must NOT leak internal cost, upstream_id, binding_id, or raw dial errors
	regRec := secDoJSONReq(t, srv, http.MethodPost, "/console/api/auth/register", "", map[string]any{
		"username": "normaluser",
		"password": "password123",
	})
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register normaluser failed: %d %s", regRec.Code, regRec.Body.String())
	}
	var regResp struct {
		Token string     `json:"token"`
		User  model.User `json:"user"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regResp)

	_ = srv.db.Create(&model.UsageLog{
		RequestID:     "req-leak-check",
		UserID:        regResp.User.ID,
		APIKeyID:      1,
		RouteID:       1,
		UpstreamID:    99,
		BindingID:     88,
		Method:        "GET",
		RequestPath:   "/v1/test",
		GatewayStatus: 502,
		Charged:       true,
		ChargeAmount:  1000,
		CostAmount:    250,
		ErrorMessage:  "dial tcp 127.0.0.1:9999: connect: connection refused",
	}).Error

	logsRec := secDoJSONReq(t, srv, http.MethodGet, "/console/api/user/logs", regResp.Token, nil)
	if logsRec.Code != http.StatusOK {
		t.Fatalf("GET /user/logs failed: %d %s", logsRec.Code, logsRec.Body.String())
	}
	bodyStr := logsRec.Body.String()
	for _, leaked := range []string{"cost_amount", "upstream_id", "binding_id", "127.0.0.1:9999"} {
		if strings.Contains(bodyStr, leaked) {
			t.Fatalf("/user/logs leaked internal field/error %q: %s", leaked, bodyStr)
		}
	}

	statsRec := secDoJSONReq(t, srv, http.MethodGet, "/console/api/user/stats", regResp.Token, nil)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("GET /user/stats failed: %d %s", statsRec.Code, statsRec.Body.String())
	}
	if strings.Contains(statsRec.Body.String(), "total_cost") {
		t.Fatalf("/user/stats leaked total_cost: %s", statsRec.Body.String())
	}

	trendRec := secDoJSONReq(t, srv, http.MethodGet, "/console/api/user/stats/trend?days=7", regResp.Token, nil)
	if trendRec.Code != http.StatusOK {
		t.Fatalf("GET /user/stats/trend failed: %d %s", trendRec.Code, trendRec.Body.String())
	}
	if strings.Contains(trendRec.Body.String(), `"cost"`) {
		t.Fatalf("/user/stats/trend leaked cost: %s", trendRec.Body.String())
	}
}
