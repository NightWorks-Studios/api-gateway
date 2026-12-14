package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"api-gateway/internal/config"
	"api-gateway/internal/database"
	"api-gateway/internal/model"
	"api-gateway/internal/store/memory"
)

func TestUpstreamGlobalRateLimitAndFallback(t *testing.T) {
	primaryHits := 0
	primarySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"from":"primary"}`))
	}))
	defer primarySrv.Close()

	backupHits := 0
	backupSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupHits++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"from":"backup"}`))
	}))
	defer backupSrv.Close()

	db, err := database.Open(config.DatabaseConfig{
		Driver: "sqlite",
		DSN:    filepath.Join(t.TempDir(), "upstream_rl.db"),
	})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	up1 := model.Upstream{
		Name:         "primary-up",
		BaseURL:      primarySrv.URL,
		AuthType:     "none",
		TimeoutMs:    5000,
		RateLimitQPS: 1,
		RateLimitRPM: 1,
		Status:       model.StatusEnabled,
	}
	if err := db.Create(&up1).Error; err != nil {
		t.Fatalf("create up1: %v", err)
	}
	up2 := model.Upstream{
		Name:         "backup-up",
		BaseURL:      backupSrv.URL,
		AuthType:     "none",
		TimeoutMs:    5000,
		RateLimitRPM: 1,
		Status:       model.StatusEnabled,
	}
	if err := db.Create(&up2).Error; err != nil {
		t.Fatalf("create up2: %v", err)
	}

	rt := model.Route{
		Name:        "music-search",
		Path:        "/api/music/search",
		Methods:     model.JSONField[[]string]{Data: []string{"GET"}},
		RequireAuth: false,
		Status:      model.StatusEnabled,
	}
	if err := db.Create(&rt).Error; err != nil {
		t.Fatalf("create route: %v", err)
	}

	b1 := model.RouteBinding{
		RouteID:    rt.ID,
		UpstreamID: up1.ID,
		Priority:   20,
		Weight:     100,
		Status:     model.StatusEnabled,
	}
	b2 := model.RouteBinding{
		RouteID:    rt.ID,
		UpstreamID: up2.ID,
		Priority:   10,
		Weight:     100,
		Status:     model.StatusEnabled,
	}
	if err := db.Create(&b1).Error; err != nil {
		t.Fatalf("create b1: %v", err)
	}
	if err := db.Create(&b2).Error; err != nil {
		t.Fatalf("create b2: %v", err)
	}

	sm := NewSnapshotManager(db)
	if err := sm.Reload(context.Background()); err != nil {
		t.Fatalf("reload: %v", err)
	}

	bundle := memory.NewBundle()
	engine := NewEngine(config.Default().Gateway, sm, nil)
	engine.SetRateLimiter(bundle.Limiter)

	// 1st request -> hits primary
	rec1 := httptest.NewRecorder()
	engine.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/music/search", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("req1 expected 200, got %d", rec1.Code)
	}
	if primaryHits != 1 {
		t.Fatalf("expected primaryHits=1, got %d", primaryHits)
	}

	// 2nd request -> primary is globally rate-limited (RPM=1), should fall back to backup
	rec2 := httptest.NewRecorder()
	engine.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/music/search", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("req2 expected 200 fallback, got %d", rec2.Code)
	}
	if backupHits != 1 {
		t.Fatalf("expected backupHits=1, got %d", backupHits)
	}

	// 3rd request -> both upstreams hit global RPM=1 -> must return 429
	rec3 := httptest.NewRecorder()
	engine.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/api/music/search", nil))
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("req3 expected 429, got %d body=%s", rec3.Code, rec3.Body.String())
	}
}
