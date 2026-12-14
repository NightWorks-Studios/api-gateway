package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"

	"api-gateway/internal/config"
	"api-gateway/internal/store"

	"gorm.io/gorm"
)

const maxJSONBodyBytes = 2 << 20 // 2 MiB

type Server struct {
	db             *gorm.DB
	store          *store.Bundle
	prefix         string
	jwtSecret      []byte
	mux            *http.ServeMux
	webFS          fs.FS
	trustedProxies []string
	allowedOrigins []string
}

func NewServer(db *gorm.DB, st *store.Bundle, consolePrefix string) (*Server, error) {
	secret := os.Getenv("GW_ADMIN_SECRET")
	if secret == "" {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		secret = hex.EncodeToString(buf)
	}

	s := &Server{
		db:        db,
		store:     st,
		prefix:    config.NormalizePrefix(consolePrefix),
		jwtSecret: []byte(secret),
		mux:       http.NewServeMux(),
	}
	if err := s.ensureDefaultAdmin(); err != nil {
		return nil, err
	}
	s.registerRoutes()
	return s, nil
}

func (s *Server) SetWebFS(dist fs.FS) {
	s.webFS = dist
}

func (s *Server) SetSecurityConfig(trustedProxies, allowedOrigins []string) {
	s.trustedProxies = append([]string(nil), trustedProxies...)
	s.allowedOrigins = append([]string(nil), allowedOrigins...)
}

func (s *Server) Prefix() string {
	return s.prefix
}

func (s *Server) isOriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	for _, allowed := range s.allowedOrigins {
		allowed = strings.TrimSpace(allowed)
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" && s.isOriginAllowed(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	apiPrefix := s.prefix + "/api/"
	if strings.HasPrefix(r.URL.Path, apiPrefix) {
		s.mux.ServeHTTP(w, r)
		return
	}
	s.serveWebSPA(w, r)
}

func (s *Server) serveWebSPA(w http.ResponseWriter, r *http.Request) {
	if s.webFS == nil {
		writeErr(w, http.StatusNotFound, "web ui not embedded")
		return
	}
	if r.URL.Path == s.prefix {
		http.Redirect(w, r, s.prefix+"/", http.StatusFound)
		return
	}

	rel := strings.TrimPrefix(r.URL.Path, s.prefix+"/")
	rel = strings.TrimPrefix(rel, "/")
	clean := path.Clean(rel)

	if rel != "" && clean != "." && clean != "index.html" && !strings.HasPrefix(clean, "..") {
		if info, err := fs.Stat(s.webFS, clean); err == nil && !info.IsDir() {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/" + clean
			http.FileServer(http.FS(s.webFS)).ServeHTTP(w, r2)
			return
		}
	}

	data, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		writeErr(w, http.StatusNotFound, "index.html not found")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) registerRoutes() {
	api := s.prefix + "/api"

	// Public & Auth
	s.mux.HandleFunc("GET "+api+"/public/status", s.handlePublicStatus)
	s.mux.HandleFunc("GET "+api+"/public/catalog", s.handlePublicCatalog)
	s.mux.HandleFunc("GET "+api+"/public/openapi.json", s.handlePublicOpenAPI)
	s.mux.HandleFunc("POST "+api+"/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST "+api+"/auth/register", s.handleRegister)
	s.mux.HandleFunc("GET "+api+"/auth/me", s.requireAuth(s.handleMe))
	s.mux.HandleFunc("POST "+api+"/auth/password", s.requireAuth(s.handleChangePassword))

	// User self-service (/user/*)
	s.mux.HandleFunc("GET "+api+"/user/keys", s.requireAuth(s.handleListKeys(false)))
	s.mux.HandleFunc("POST "+api+"/user/keys", s.requireAuth(s.handleCreateKey(false)))
	s.mux.HandleFunc("PUT "+api+"/user/keys/{id}", s.requireAuth(s.handleUpdateKey(false)))
	s.mux.HandleFunc("DELETE "+api+"/user/keys/{id}", s.requireAuth(s.handleDeleteKey(false)))
	s.mux.HandleFunc("POST "+api+"/user/redeem", s.requireAuth(s.handleRedeem))
	s.mux.HandleFunc("GET "+api+"/user/catalog", s.requireAuth(s.handleCatalogRoutes))
	s.mux.HandleFunc("GET "+api+"/user/logs", s.requireAuth(s.handleListLogs(false)))
	s.mux.HandleFunc("GET "+api+"/user/transactions", s.requireAuth(s.handleListTransactions(false)))
	s.mux.HandleFunc("GET "+api+"/user/stats", s.requireAuth(s.handleStats(false)))
	s.mux.HandleFunc("GET "+api+"/user/stats/trend", s.requireAuth(s.handleStatsTrend(false)))

	// Admin only (/admin/*)
	s.mux.HandleFunc("GET "+api+"/admin/upstreams", s.requireAdmin(s.handleListUpstreams))
	s.mux.HandleFunc("POST "+api+"/admin/upstreams", s.requireAdmin(s.handleCreateUpstream))
	s.mux.HandleFunc("PUT "+api+"/admin/upstreams/{id}", s.requireAdmin(s.handleUpdateUpstream))
	s.mux.HandleFunc("DELETE "+api+"/admin/upstreams/{id}", s.requireAdmin(s.handleDeleteUpstream))
	s.mux.HandleFunc("POST "+api+"/admin/upstreams/{id}/test", s.requireAdmin(s.handleTestUpstream))

	s.mux.HandleFunc("GET "+api+"/admin/routes", s.requireAdmin(s.handleListRoutes))
	s.mux.HandleFunc("POST "+api+"/admin/routes", s.requireAdmin(s.handleCreateRoute))
	s.mux.HandleFunc("PUT "+api+"/admin/routes/{id}", s.requireAdmin(s.handleUpdateRoute))
	s.mux.HandleFunc("DELETE "+api+"/admin/routes/{id}", s.requireAdmin(s.handleDeleteRoute))
	s.mux.HandleFunc("POST "+api+"/admin/routes/{id}/test", s.requireAdmin(s.handleTestRoute))

	s.mux.HandleFunc("GET "+api+"/admin/routes/{id}/bindings", s.requireAdmin(s.handleListBindings))
	s.mux.HandleFunc("POST "+api+"/admin/routes/{id}/bindings", s.requireAdmin(s.handleCreateBinding))
	s.mux.HandleFunc("GET "+api+"/admin/bindings", s.requireAdmin(s.handleListBindings))
	s.mux.HandleFunc("POST "+api+"/admin/bindings", s.requireAdmin(s.handleCreateBinding))
	s.mux.HandleFunc("PUT "+api+"/admin/bindings/{id}", s.requireAdmin(s.handleUpdateBinding))
	s.mux.HandleFunc("DELETE "+api+"/admin/bindings/{id}", s.requireAdmin(s.handleDeleteBinding))

	s.mux.HandleFunc("GET "+api+"/admin/groups", s.requireAdmin(s.handleListGroups))
	s.mux.HandleFunc("POST "+api+"/admin/groups", s.requireAdmin(s.handleCreateGroup))
	s.mux.HandleFunc("PUT "+api+"/admin/groups/{id}", s.requireAdmin(s.handleUpdateGroup))

	s.mux.HandleFunc("GET "+api+"/admin/users", s.requireAdmin(s.handleListUsers))
	s.mux.HandleFunc("POST "+api+"/admin/users", s.requireAdmin(s.handleCreateUser))
	s.mux.HandleFunc("PUT "+api+"/admin/users/{id}", s.requireAdmin(s.handleUpdateUser))
	s.mux.HandleFunc("POST "+api+"/admin/users/{id}/topup", s.requireAdmin(s.handleTopupUser))

	s.mux.HandleFunc("GET "+api+"/admin/keys", s.requireAdmin(s.handleListKeys(true)))
	s.mux.HandleFunc("POST "+api+"/admin/keys", s.requireAdmin(s.handleCreateKey(true)))
	s.mux.HandleFunc("PUT "+api+"/admin/keys/{id}", s.requireAdmin(s.handleUpdateKey(true)))
	s.mux.HandleFunc("DELETE "+api+"/admin/keys/{id}", s.requireAdmin(s.handleDeleteKey(true)))

	s.mux.HandleFunc("GET "+api+"/admin/redemptions", s.requireAdmin(s.handleListRedemptions))
	s.mux.HandleFunc("POST "+api+"/admin/redemptions", s.requireAdmin(s.handleCreateRedemptions))
	s.mux.HandleFunc("GET "+api+"/admin/logs", s.requireAdmin(s.handleListLogs(true)))
	s.mux.HandleFunc("GET "+api+"/admin/transactions", s.requireAdmin(s.handleListTransactions(true)))
	s.mux.HandleFunc("GET "+api+"/admin/stats", s.requireAdmin(s.handleStats(true)))
	s.mux.HandleFunc("GET "+api+"/admin/stats/trend", s.requireAdmin(s.handleStatsTrend(true)))
	s.mux.HandleFunc("GET "+api+"/admin/audit-logs", s.requireAdmin(s.handleListAuditLogs))
	s.mux.HandleFunc("GET "+api+"/admin/options", s.requireAdmin(s.handleGetOptions))
	s.mux.HandleFunc("PUT "+api+"/admin/options", s.requireAdmin(s.handleUpdateOptions))
}

func (s *Server) triggerReload(ctx context.Context) {
	if s.store != nil && s.store.Bus != nil {
		if err := s.store.Bus.Publish(ctx, "route_reload", "updated"); err != nil {
			log.Printf("publish route_reload failed: %v", err)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func writeServerErr(w http.ResponseWriter, err error) {
	if err != nil {
		log.Printf("admin internal error: %v", err)
	}
	writeErr(w, http.StatusInternalServerError, "internal server error")
}

func decodeJSON(r *http.Request, dst any) error {
	return json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(dst)
}

func parseID(r *http.Request) (uint, bool) {
	raw := strings.TrimSpace(r.PathValue("id"))
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || v == 0 {
		return 0, false
	}
	return uint(v), true
}

func parsePage(r *http.Request) (page, pageSize int) {
	page = 1
	pageSize = 20
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		page = p
	}
	if ps, err := strconv.Atoi(r.URL.Query().Get("page_size")); err == nil && ps > 0 && ps <= 200 {
		pageSize = ps
	}
	return page, pageSize
}
