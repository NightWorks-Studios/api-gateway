package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"api-gateway/internal/billing"
	"api-gateway/internal/config"
	"api-gateway/internal/database"
	"api-gateway/internal/gateway"
	"api-gateway/internal/model"
	"api-gateway/internal/store/memory"
)

func doJSONReq(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAdminDynamicConfigHotReloadAndBilling(t *testing.T) {
	var upstreamGotPath string
	mockUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamGotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":0,"ok":true}`)
	}))
	defer mockUp.Close()

	db, err := database.Open(config.DatabaseConfig{
		Driver:   "sqlite",
		DSN:      ":memory:",
		LogLevel: "silent",
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	st := memory.NewBundle()
	snapshots := gateway.NewSnapshotManager(db)
	_ = st.Bus.Subscribe(context.Background(), "route_reload", func(_ string) {
		_ = snapshots.Reload(context.Background())
	})

	gwCfg := config.Default().Gateway
	billingSvc := billing.NewService(db, st, gwCfg)
	engine := gateway.NewEngine(gwCfg, snapshots, nil)
	engine.SetGuard(billingSvc)

	adminSrv, err := NewServer(db, st, "/console")
	if err != nil {
		t.Fatalf("new admin server: %v", err)
	}

	rec := doJSONReq(t, adminSrv, http.MethodPost, "/console/api/auth/login", "", map[string]string{
		"username": "admin",
		"password": "admin123",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	var loginResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)
	tok := loginResp.Token

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/admin/upstreams", tok, model.Upstream{
		Name:    "demo-up",
		BaseURL: mockUp.URL,
		Status:  model.StatusEnabled,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create upstream failed: %d %s", rec.Code, rec.Body.String())
	}
	var createdUp model.Upstream
	_ = json.Unmarshal(rec.Body.Bytes(), &createdUp)

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/admin/routes", tok, model.Route{
		Name:        "demo-route",
		Path:        "/v1/demo/:id",
		Methods:     model.NewJSON([]string{"GET"}),
		RequireAuth: true,
		BillingSpec: model.NewJSON(model.BillingSpec{
			Mode:       "per_request",
			PriceMicro: 2500,
			ChargeCondition: model.ChargeCondition{
				HTTPStatus: []int{200},
				JSONMatch:  &model.JSONMatchRule{Path: "code", Operator: "eq", Value: 0},
			},
		}),
		Status: model.StatusEnabled,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create route failed: %d %s", rec.Code, rec.Body.String())
	}
	var createdRoute model.Route
	_ = json.Unmarshal(rec.Body.Bytes(), &createdRoute)

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/admin/bindings", tok, model.RouteBinding{
		RouteID:    createdRoute.ID,
		UpstreamID: createdUp.ID,
		Priority:   100,
		Weight:     100,
		TransformSpec: model.NewJSON(model.TransformSpec{
			PathRewrite: model.PathRewriteSpec{
				Mode:   "template",
				Target: "/backend/items/${param.id}",
			},
		}),
		Status: model.StatusEnabled,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create binding failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/admin/redemptions", tok, map[string]any{
		"amount": 10000,
		"count":  1,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create redemption failed: %d %s", rec.Code, rec.Body.String())
	}
	var rdmResp struct {
		Items []model.RedemptionCode `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rdmResp)

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/user/redeem", tok, map[string]string{
		"code": rdmResp.Items[0].Code,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("redeem failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/user/keys", tok, map[string]any{
		"name": "test-key",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key failed: %d %s", rec.Code, rec.Body.String())
	}
	var keyResp struct {
		RawKey string `json:"raw_key"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &keyResp)

	gwReq := httptest.NewRequest(http.MethodGet, "/v1/demo/42", nil)
	gwReq.Header.Set("X-API-Key", keyResp.RawKey)
	gwRec := httptest.NewRecorder()
	engine.ServeHTTP(gwRec, gwReq)
	if gwRec.Code != http.StatusOK {
		t.Fatalf("gateway call failed: %d %s", gwRec.Code, gwRec.Body.String())
	}
	if upstreamGotPath != "/backend/items/42" {
		t.Fatalf("unexpected upstream path: %s", upstreamGotPath)
	}

	billingSvc.Close()

	rec = doJSONReq(t, adminSrv, http.MethodGet, "/console/api/admin/logs", tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list logs failed: %d", rec.Code)
	}
	var logsResp struct {
		Total int64            `json:"total"`
		Items []model.UsageLog `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &logsResp)
	if logsResp.Total != 1 || logsResp.Items[0].ChargeAmount != 2500 {
		t.Fatalf("unexpected logs: %+v", logsResp)
	}
}

func TestUserSelfServiceAndPermissions(t *testing.T) {
	db, err := database.Open(config.DatabaseConfig{
		Driver:   "sqlite",
		DSN:      ":memory:",
		LogLevel: "silent",
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	st := memory.NewBundle()
	adminSrv, err := NewServer(db, st, "/console")
	if err != nil {
		t.Fatalf("new admin server: %v", err)
	}

	rec := doJSONReq(t, adminSrv, http.MethodPost, "/console/api/auth/login", "", map[string]string{
		"username": "admin",
		"password": "admin123",
	})
	var adminLogin struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &adminLogin)

	rec = doJSONReq(t, adminSrv, http.MethodPut, "/console/api/admin/options", adminLogin.Token, map[string]string{
		"register_bonus_micro": "5000",
		"site_name":            "MyGateway",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update options failed: %d", rec.Code)
	}

	rec = doJSONReq(t, adminSrv, http.MethodGet, "/console/api/public/status", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("public status failed: %d", rec.Code)
	}

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/admin/routes", adminLogin.Token, model.Route{
		Name:        "ocr-api",
		Path:        "/v1/ocr",
		Methods:     model.NewJSON([]string{"POST"}),
		RequireAuth: true,
		BillingSpec: model.NewJSON(model.BillingSpec{Mode: "per_request", PriceMicro: 2000}),
		Description: "OCR endpoint",
		Status:      model.StatusEnabled,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create route failed: %d", rec.Code)
	}

	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/auth/register", "", map[string]string{
		"username": "bob",
		"password": "secret123",
		"email":    "bob@example.com",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", rec.Code, rec.Body.String())
	}
	var regResp struct {
		Token string     `json:"token"`
		User  model.User `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &regResp)
	if regResp.User.Balance != 5000 || regResp.User.Role != "user" {
		t.Fatalf("unexpected registered user: %+v", regResp.User)
	}
	userTok := regResp.Token

	// Normal user cannot access /console/api/admin/*
	rec = doJSONReq(t, adminSrv, http.MethodGet, "/console/api/admin/upstreams", userTok, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for user accessing upstreams, got %d", rec.Code)
	}

	// Normal user accesses /console/api/user/*
	rec = doJSONReq(t, adminSrv, http.MethodGet, "/console/api/user/catalog", userTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog failed: %d", rec.Code)
	}
	rec = doJSONReq(t, adminSrv, http.MethodGet, "/console/api/user/transactions", userTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("transactions failed: %d", rec.Code)
	}
	rec = doJSONReq(t, adminSrv, http.MethodGet, "/console/api/user/stats", userTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("user stats failed: %d", rec.Code)
	}

	_ = doJSONReq(t, adminSrv, http.MethodPut, "/console/api/admin/options", adminLogin.Token, map[string]string{
		"allow_register": "false",
	})
	rec = doJSONReq(t, adminSrv, http.MethodPost, "/console/api/auth/register", "", map[string]string{
		"username": "charlie",
		"password": "secret123",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when registration disabled, got %d", rec.Code)
	}
}
