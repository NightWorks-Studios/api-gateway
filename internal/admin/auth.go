package admin

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"api-gateway/internal/billing"
	"api-gateway/internal/model"

	"golang.org/x/crypto/bcrypt"
)

type ctxKey string

const claimsCtxKey ctxKey = "admin_claims"

var dummyPasswordHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-timing-guard-password"), bcrypt.DefaultCost)

type tokenClaims struct {
	UserID       uint   `json:"uid"`
	Username     string `json:"usr"`
	Role         string `json:"role"`
	TokenVersion uint   `json:"tv"`
	Exp          int64  `json:"exp"`
}

func effectiveTokenVersion(v uint) uint {
	if v == 0 {
		return 1
	}
	return v
}

func (s *Server) clientIP(r *http.Request) string {
	return billing.ClientIPWithTrusted(r, s.trustedProxies)
}

func (s *Server) allowIPRate(r *http.Request, bucket string, limit int, window time.Duration) bool {
	if s.store == nil || s.store.Limiter == nil || limit <= 0 {
		return true
	}
	key := "admin:rl:" + bucket + ":" + s.clientIP(r)
	ok, err := s.store.Limiter.Allow(r.Context(), key, limit, window)
	if err != nil {
		return true
	}
	return ok
}

func (s *Server) ensureDefaultAdmin() error {
	var count int64
	if err := s.db.Model(&model.User{}).Where("role = ?", "admin").Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	initPwd := strings.TrimSpace(os.Getenv("GW_DEFAULT_ADMIN_PASSWORD"))
	fromEnv := initPwd != ""
	if !fromEnv {
		initPwd = "admin123"
	}
	if len(initPwd) > 72 {
		initPwd = initPwd[:72]
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(initPwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	adminUser := model.User{
		Username:     "admin",
		PasswordHash: string(hash),
		Email:        "admin@localhost",
		Role:         "admin",
		GroupID:      1,
		Balance:      0,
		Status:       model.StatusEnabled,
		TokenVersion: 1,
	}
	if err := s.db.Create(&adminUser).Error; err != nil {
		return err
	}
	if fromEnv {
		log.Println("initialized default admin user: admin (password from GW_DEFAULT_ADMIN_PASSWORD)")
	} else {
		log.Println("WARNING: initialized default admin user: admin / admin123 (set GW_DEFAULT_ADMIN_PASSWORD or change password immediately)")
	}
	return nil
}

func (s *Server) signToken(u model.User) (string, error) {
	claims := tokenClaims{
		UserID:       u.ID,
		Username:     u.Username,
		Role:         u.Role,
		TokenVersion: effectiveTokenVersion(u.TokenVersion),
		Exp:          time.Now().Add(72 * time.Hour).Unix(),
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.jwtSecret)
	mac.Write([]byte(enc))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return enc + "." + sig, nil
}

func (s *Server) verifyToken(tok string) (*tokenClaims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 2 {
		return nil, errors.New("malformed token")
	}
	mac := hmac.New(sha256.New, s.jwtSecret)
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return nil, errors.New("invalid signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	var c tokenClaims
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if time.Now().Unix() > c.Exp {
		return nil, errors.New("token expired")
	}
	return &c, nil
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(auth) <= 7 || !strings.EqualFold(auth[:7], "Bearer ") {
			writeErr(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		claims, err := s.verifyToken(strings.TrimSpace(auth[7:]))
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		var u model.User
		if err := s.db.WithContext(r.Context()).
			Select("id", "role", "status", "token_version").
			First(&u, claims.UserID).Error; err != nil {
			writeErr(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		if u.Status != model.StatusEnabled || effectiveTokenVersion(u.TokenVersion) != effectiveTokenVersion(claims.TokenVersion) {
			writeErr(w, http.StatusUnauthorized, "token revoked or account disabled")
			return
		}
		claims.Role = u.Role
		ctx := context.WithValue(r.Context(), claimsCtxKey, claims)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		if c == nil || c.Role != "admin" {
			writeErr(w, http.StatusForbidden, "admin role required")
			return
		}
		next(w, r)
	})
}

func currentClaims(r *http.Request) *tokenClaims {
	v, _ := r.Context().Value(claimsCtxKey).(*tokenClaims)
	return v
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.allowIPRate(r, "login", 15, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "too many login attempts, please try again later")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.Password) == 0 || len(req.Password) > 72 {
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	var u model.User
	if err := s.db.WithContext(r.Context()).Where("username = ?", strings.TrimSpace(req.Username)).First(&u).Error; err != nil {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(req.Password))
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if u.Status != model.StatusEnabled {
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	tok, err := s.signToken(u)
	if err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "user": u})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c := currentClaims(r)
	var u model.User
	if err := s.db.WithContext(r.Context()).First(&u, c.UserID).Error; err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	var g model.UserGroup
	if err := s.db.WithContext(r.Context()).First(&g, u.GroupID).Error; err != nil {
		g = model.UserGroup{ID: u.GroupID, Name: "default", DiscountRate: 10000, DefaultRPM: 60}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":  u,
		"group": g,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	c := currentClaims(r)
	var req struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(r, &req); err != nil || len(req.NewPassword) < 6 || len(req.NewPassword) > 72 {
		writeErr(w, http.StatusBadRequest, "new_password must be 6-72 bytes")
		return
	}
	var u model.User
	if err := s.db.WithContext(r.Context()).First(&u, c.UserID).Error; err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.OldPassword)); err != nil {
		writeErr(w, http.StatusBadRequest, "old password incorrect")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeServerErr(w, err)
		return
	}
	nextVer := effectiveTokenVersion(u.TokenVersion) + 1
	if err := s.db.WithContext(r.Context()).Model(&u).Updates(map[string]any{
		"password_hash": string(hash),
		"token_version": nextVer,
	}).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	u.TokenVersion = nextVer
	newTok, _ := s.signToken(u)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": newTok})
}
