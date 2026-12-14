package billing

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"api-gateway/internal/config"
	"api-gateway/internal/database"
	"api-gateway/internal/gateway"
	"api-gateway/internal/model"
	"api-gateway/internal/store/memory"
)

func TestBillingAuthRateLimitQuotaAndRefund(t *testing.T) {
	respBody := `{"code":0,"ok":true}`
	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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

	vipGroup := model.UserGroup{Name: "vip", DiscountRate: 8000, DefaultRPM: 100}
	if err := db.Create(&vipGroup).Error; err != nil {
		t.Fatalf("create group: %v", err)
	}

	user := model.User{
		Username:     "alice",
		PasswordHash: "hashed",
		Role:         "user",
		GroupID:      vipGroup.ID,
		Balance:      7000,
		Status:       model.StatusEnabled,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	rawKey, prefix, hash, err := GenerateAPIKey("gw-")
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	up := model.Upstream{
		Name:    "mock-up",
		BaseURL: upstreamSrv.URL,
		Status:  model.StatusEnabled,
	}
	if err := db.Create(&up).Error; err != nil {
		t.Fatalf("create upstream: %v", err)
	}

	rt := model.Route{
		Name:        "paid-api",
		Path:        "/v1/data",
		Methods:     model.NewJSON([]string{"GET"}),
		RequireAuth: true,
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
		CostPrice:  1000,
		Status:     model.StatusEnabled,
	}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatalf("create binding: %v", err)
	}

	apiKey := model.APIKey{
		UserID:        user.ID,
		Name:          "alice-key",
		KeyPrefix:     prefix,
		KeyHash:       hash,
		QuotaLimit:    -1,
		AllowedRoutes: model.NewJSON([]uint{rt.ID}),
		IPWhitelist:   model.NewJSON([]string{"10.0.0.0/8", "127.0.0.1"}),
		RateLimitQPS:  5,
		Status:        model.StatusEnabled,
	}
	if err := db.Create(&apiKey).Error; err != nil {
		t.Fatalf("create api key: %v", err)
	}

	snapshots := gateway.NewSnapshotManager(db)
	if err := snapshots.Reload(context.Background()); err != nil {
		t.Fatalf("reload: %v", err)
	}

	memStore := memory.NewBundle()
	gwCfg := config.Default().Gateway
	billingSvc := NewService(db, memStore, gwCfg)

	engine := gateway.NewEngine(gwCfg, snapshots, nil)
	engine.SetGuard(billingSvc)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/data", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing key, got %d", rec.Code)
	}

	reqBadIP := httptest.NewRequest(http.MethodGet, "/v1/data", nil)
	reqBadIP.Header.Set("X-API-Key", rawKey)
	reqBadIP.RemoteAddr = "192.168.1.50:12345"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, reqBadIP)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed IP, got %d", rec.Code)
	}

	respBody = `{"code":1001,"msg":"not found"}`
	reqRefund := httptest.NewRequest(http.MethodGet, "/v1/data", nil)
	reqRefund.Header.Set("X-API-Key", rawKey)
	reqRefund.RemoteAddr = "10.1.2.3:5555"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, reqRefund)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on upstream business error, got %d", rec.Code)
	}

	respBody = `{"code":0,"ok":true}`
	reqOK := httptest.NewRequest(http.MethodGet, "/v1/data", nil)
	reqOK.Header.Set("X-API-Key", rawKey)
	reqOK.RemoteAddr = "10.1.2.3:5555"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, reqOK)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on success, got %d", rec.Code)
	}

	reqLow := httptest.NewRequest(http.MethodGet, "/v1/data", nil)
	reqLow.Header.Set("X-API-Key", rawKey)
	reqLow.RemoteAddr = "10.1.2.3:5555"
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, reqLow)
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("expected 402 for insufficient balance, got %d", rec.Code)
	}

	billingSvc.Close()

	var refreshedUser model.User
	if err := db.First(&refreshedUser, user.ID).Error; err != nil {
		t.Fatalf("query user: %v", err)
	}
	if refreshedUser.Balance != 3000 || refreshedUser.UsedQuota != 4000 {
		t.Fatalf("unexpected user balance/used: %d / %d", refreshedUser.Balance, refreshedUser.UsedQuota)
	}

	var refreshedKey model.APIKey
	if err := db.First(&refreshedKey, apiKey.ID).Error; err != nil {
		t.Fatalf("query key: %v", err)
	}
	if refreshedKey.QuotaUsed != 4000 {
		t.Fatalf("unexpected key quota_used: %d", refreshedKey.QuotaUsed)
	}

	var logs []model.UsageLog
	if err := db.Order("id asc").Find(&logs).Error; err != nil {
		t.Fatalf("query usage_logs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 usage logs, got %d", len(logs))
	}
	if logs[0].Charged || logs[0].ChargeAmount != 0 {
		t.Fatalf("expected first log uncharged, got %+v", logs[0])
	}
	if !logs[1].Charged || logs[1].ChargeAmount != 4000 {
		t.Fatalf("expected second log charged 4000, got %+v", logs[1])
	}
}
