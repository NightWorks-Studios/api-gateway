package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"api-gateway/internal/config"
	"api-gateway/internal/database"
	"api-gateway/internal/model"
)

func TestGatewayDynamicRoutingRewriteAndBilling(t *testing.T) {
	var gotPath, gotQuery, gotAuth, gotCustom, gotClientKey string
	respBody := `{"code":0,"data":{"temp":22}}`

	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		gotCustom = r.Header.Get("X-Vendor-Secret")
		gotClientKey = r.Header.Get("X-API-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, respBody)
	}))
	defer upstreamSrv.Close()

	db, err := database.Open(config.DatabaseConfig{
		Driver:   "sqlite",
		DSN:      ":memory:",
		LogLevel: "silent",
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	up := model.Upstream{
		Name:     "weather-vendor",
		BaseURL:  upstreamSrv.URL,
		AuthType: "bearer",
		AuthConfig: model.NewJSON(model.AuthConfig{
			Token: "vendor-secret-123",
			Vars:  map[string]string{"app_id": "app99"},
		}),
		Status: model.StatusEnabled,
	}
	if err := db.Create(&up).Error; err != nil {
		t.Fatalf("create upstream: %v", err)
	}

	rt := model.Route{
		Name:    "weather-by-city",
		Path:    "/v1/weather/:city",
		Methods: model.NewJSON([]string{"GET"}),
		BillingSpec: model.NewJSON(model.BillingSpec{
			Mode:       "per_request",
			PriceMicro: 5000,
			ChargeCondition: model.ChargeCondition{
				HTTPStatus: []int{200},
				JSONMatch:  &model.JSONMatchRule{Path: "code", Operator: "eq", Value: 0},
			},
		}),
		Status: model.StatusEnabled,
	}
	if err := db.Create(&rt).Error; err != nil {
		t.Fatalf("create route: %v", err)
	}

	binding := model.RouteBinding{
		RouteID:    rt.ID,
		UpstreamID: up.ID,
		Priority:   100,
		Weight:     100,
		TransformSpec: model.NewJSON(model.TransformSpec{
			PathRewrite: model.PathRewriteSpec{
				Mode:   "template",
				Target: "/api/v2/forecast/${param.city}",
			},
			Headers: model.HeaderRuleSpec{
				Passthrough: []string{"Accept"},
				Set:         map[string]string{"X-Vendor-Secret": "${upstream.secret}"},
			},
			Query: model.QueryRuleSpec{
				PassthroughAll: true,
				Set:            map[string]string{"app_id": "${upstream.app_id}"},
			},
		}),
		Status: model.StatusEnabled,
	}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatalf("create binding: %v", err)
	}

	sm := NewSnapshotManager(db)
	if err := sm.Reload(context.Background()); err != nil {
		t.Fatalf("reload snapshot: %v", err)
	}

	var lastResult BillingResult
	engine := NewEngine(config.Default().Gateway, sm, func(_ context.Context, _ *http.Request, res BillingResult) {
		lastResult = res
	})

	// 1. Successful business code (code=0) -> should charge
	req := httptest.NewRequest(http.MethodGet, "/v1/weather/beijing?unit=c&api_key=gw-key-secret", nil)
	req.Header.Set("X-API-Key", "gw-key-secret")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if gotPath != "/api/v2/forecast/beijing" {
		t.Fatalf("unexpected rewritten path: %s", gotPath)
	}
	if gotAuth != "Bearer vendor-secret-123" {
		t.Fatalf("unexpected upstream auth: %s", gotAuth)
	}
	if gotCustom != "vendor-secret-123" {
		t.Fatalf("unexpected interpolated header: %s", gotCustom)
	}
	if gotClientKey != "" {
		t.Fatalf("client gateway key leaked to upstream: %s", gotClientKey)
	}
	if gotQuery != "app_id=app99&unit=c" {
		t.Fatalf("unexpected rewritten query: %s", gotQuery)
	}
	if !lastResult.Charged || lastResult.ChargeAmount != 5000 {
		t.Fatalf("expected charged=true amount=5000, got %+v", lastResult)
	}

	// 2. Business error (code=1001, HTTP 200) -> should NOT charge
	respBody = `{"code":1001,"msg":"city not found"}`
	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/v1/weather/unknown", nil))
	if lastResult.Charged {
		t.Fatalf("expected charged=false on business error, got true")
	}
}
