package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"api-gateway/internal/admin"
	"api-gateway/internal/billing"
	"api-gateway/internal/config"
	"api-gateway/internal/database"
	"api-gateway/internal/gateway"
	"api-gateway/internal/store/memory"
	"api-gateway/web"
)

func main() {
	cfgPath := flag.String("config", "", "path to yaml config file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	db, err := database.Open(cfg.Database)
	if err != nil {
		log.Fatalf("init database failed: %v", err)
	}

	storeBundle := memory.NewBundle()
	snapshots := gateway.NewSnapshotManager(db)
	if err := snapshots.Reload(context.Background()); err != nil {
		log.Fatalf("initial route reload failed: %v", err)
	}
	_ = storeBundle.Bus.Subscribe(context.Background(), "route_reload", func(_ string) {
		if err := snapshots.Reload(context.Background()); err != nil {
			log.Printf("hot reload failed: %v", err)
		}
	})

	billingSvc := billing.NewService(db, storeBundle, cfg.Gateway)
	engine := gateway.NewEngine(cfg.Gateway, snapshots, nil)
	engine.SetGuard(billingSvc)
	engine.SetRateLimiter(storeBundle.Limiter)

	consolePrefix := config.NormalizePrefix(cfg.Server.ConsolePrefix)
	adminSrv, err := admin.NewServer(db, storeBundle, consolePrefix)
	if err != nil {
		log.Fatalf("init console server failed: %v", err)
	}
	adminSrv.SetWebFS(web.DistFS())
	adminSrv.SetSecurityConfig(cfg.Server.TrustedProxies, cfg.Server.AllowedOrigins)

	rootHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		if r.URL.Path == consolePrefix || strings.HasPrefix(r.URL.Path, consolePrefix+"/") {
			adminSrv.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/" {
			if _, ok := snapshots.Current().Matcher.Match(r.Method, "/"); !ok {
				http.Redirect(w, r, consolePrefix+"/", http.StatusFound)
				return
			}
		}
		engine.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              cfg.Server.Listen,
		Handler:           rootHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Duration(cfg.Server.ReadTimeoutSec) * time.Second,
		WriteTimeout:      time.Duration(cfg.Server.WriteTimeoutSec) * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("api-gateway listening on %s (console=%s, db=%s, store=%s)", cfg.Server.Listen, consolePrefix, cfg.Database.Driver, cfg.Store.Driver)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server exited: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down api-gateway...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	billingSvc.Close()
	log.Println("shutdown complete")
}
