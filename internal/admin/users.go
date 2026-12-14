package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"api-gateway/internal/billing"
	"api-gateway/internal/model"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const maxUserAPIKeys = 50

func validateIPWhitelist(list []string) error {
	for _, raw := range list {
		s := strings.TrimSpace(raw)
		if s == "" {
			return fmt.Errorf("empty entry in ip_whitelist")
		}
		if strings.Contains(s, "/") {
			if _, err := netip.ParsePrefix(s); err != nil {
				return fmt.Errorf("invalid CIDR in ip_whitelist: %q", s)
			}
		} else {
			if _, err := netip.ParseAddr(s); err != nil {
				return fmt.Errorf("invalid IP in ip_whitelist: %q", s)
			}
		}
	}
	return nil
}

func (s *Server) invalidateUserKeyCache(ctx context.Context, userID uint) {
	if s.store == nil || s.store.Cache == nil {
		return
	}
	var hashes []string
	if err := s.db.WithContext(ctx).Model(&model.APIKey{}).
		Where("user_id = ?", userID).
		Pluck("key_hash", &hashes).Error; err != nil {
		return
	}
	for _, h := range hashes {
		if h != "" {
			_ = s.store.Cache.Delete(ctx, "auth:key:"+h)
		}
	}
}

// --- UserGroups ---

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	var list []model.UserGroup
	if err := s.db.WithContext(r.Context()).Order("id asc").Find(&list).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var g model.UserGroup
	if err := decodeJSON(r, &g); err != nil || strings.TrimSpace(g.Name) == "" {
		writeErr(w, http.StatusBadRequest, "invalid group payload")
		return
	}
	if g.DiscountRate < 0 || g.DiscountRate > 100000 {
		writeErr(w, http.StatusBadRequest, "discount_rate must be 0..100000")
		return
	}
	if g.DefaultRPM < 0 {
		writeErr(w, http.StatusBadRequest, "default_rpm must be >= 0")
		return
	}
	g.ID = 0
	g.Name = strings.TrimSpace(g.Name)
	if err := s.db.WithContext(r.Context()).Create(&g).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "create group failed")
		return
	}
	s.recordAudit(r, "create_group", "group", strconv.FormatUint(uint64(g.ID), 10), "name="+g.Name)
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var existing model.UserGroup
	if err := s.db.WithContext(r.Context()).First(&existing, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "group not found")
		return
	}
	var payload model.UserGroup
	if err := decodeJSON(r, &payload); err != nil || strings.TrimSpace(payload.Name) == "" {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if payload.DiscountRate < 0 || payload.DiscountRate > 100000 {
		writeErr(w, http.StatusBadRequest, "discount_rate must be 0..100000")
		return
	}
	if payload.DefaultRPM < 0 {
		writeErr(w, http.StatusBadRequest, "default_rpm must be >= 0")
		return
	}
	payload.ID = id
	payload.Name = strings.TrimSpace(payload.Name)
	payload.CreatedAt = existing.CreatedAt
	if err := s.db.WithContext(r.Context()).Save(&payload).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "update group failed")
		return
	}
	s.recordAudit(r, "update_group", "group", strconv.FormatUint(uint64(id), 10), "name="+payload.Name)
	writeJSON(w, http.StatusOK, payload)
}

// --- Users ---

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	var list []model.User
	if err := s.db.WithContext(r.Context()).Order("id desc").Find(&list).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Email    string `json:"email"`
		Role     string `json:"role"`
		GroupID  uint   `json:"group_id"`
		Balance  int64  `json:"balance"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Username) == "" || len(req.Password) < 6 || len(req.Password) > 72 {
		writeErr(w, http.StatusBadRequest, "username and password (6-72 bytes) required")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeServerErr(w, err)
		return
	}
	role := req.Role
	if role != "admin" {
		role = "user"
	}
	gid := req.GroupID
	if gid == 0 {
		gid = 1
	}
	u := model.User{
		Username:     strings.TrimSpace(req.Username),
		PasswordHash: string(hash),
		Email:        strings.TrimSpace(req.Email),
		Role:         role,
		GroupID:      gid,
		Balance:      req.Balance,
		Status:       model.StatusEnabled,
		TokenVersion: 1,
	}
	if err := s.db.WithContext(r.Context()).Create(&u).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "username already exists or invalid")
		return
	}
	s.recordAudit(r, "create_user", "user", strconv.FormatUint(uint64(u.ID), 10), "username="+u.Username+" role="+u.Role)
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var u model.User
	if err := s.db.WithContext(r.Context()).First(&u, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return
	}
	var req struct {
		Email   *string `json:"email"`
		Role    *string `json:"role"`
		GroupID *uint   `json:"group_id"`
		Status  *int    `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	oldRole := u.Role
	oldStatus := u.Status
	oldGroupID := u.GroupID
	if req.Email != nil {
		u.Email = strings.TrimSpace(*req.Email)
	}
	if req.Role != nil && (*req.Role == "admin" || *req.Role == "user") {
		u.Role = *req.Role
	}
	if req.GroupID != nil && *req.GroupID > 0 {
		u.GroupID = *req.GroupID
	}
	if req.Status != nil {
		u.Status = *req.Status
	}
	if oldRole == "admin" && oldStatus == model.StatusEnabled {
		if u.Role != "admin" || u.Status != model.StatusEnabled {
			var otherAdmins int64
			err := s.db.WithContext(r.Context()).Model(&model.User{}).
				Where("role = ?", "admin").
				Where("status = ?", model.StatusEnabled).
				Where("id != ?", u.ID).
				Count(&otherAdmins).Error
			if err != nil {
				writeServerErr(w, err)
				return
			}
			if otherAdmins == 0 {
				writeErr(w, http.StatusBadRequest, "cannot demote or disable the last enabled admin")
				return
			}
		}
	}
	if u.Role != oldRole || u.Status != oldStatus {
		u.TokenVersion = effectiveTokenVersion(u.TokenVersion) + 1
	}
	if err := s.db.WithContext(r.Context()).Save(&u).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	if u.Status != oldStatus || u.GroupID != oldGroupID || u.Role != oldRole {
		s.invalidateUserKeyCache(r.Context(), u.ID)
	}
	s.recordAudit(r, "update_user", "user", strconv.FormatUint(uint64(u.ID), 10), fmt.Sprintf("role=%s status=%d group=%d", u.Role, u.Status, u.GroupID))
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleTopupUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Amount == 0 {
		writeErr(w, http.StatusBadRequest, "non-zero amount required")
		return
	}

	var newBalance int64
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var u model.User
		if err := tx.First(&u, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", id).
			Update("balance", gorm.Expr("balance + ?", req.Amount)).Error; err != nil {
			return err
		}
		if err := tx.Select("balance").First(&u, id).Error; err != nil {
			return err
		}
		newBalance = u.Balance
		txType := "topup"
		if req.Amount < 0 {
			txType = "adjust"
		}
		return tx.Create(&model.BillingTransaction{
			UserID:       id,
			Type:         txType,
			Amount:       req.Amount,
			BalanceAfter: newBalance,
			Remark:       req.Remark,
		}).Error
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "topup failed")
		return
	}
	if s.store != nil && s.store.Quota != nil {
		_ = s.store.Quota.Credit(r.Context(), id, req.Amount)
	}
	s.recordAudit(r, "topup_user", "user", strconv.FormatUint(uint64(id), 10), fmt.Sprintf("amount=%d", req.Amount))
	writeJSON(w, http.StatusOK, map[string]any{"user_id": id, "balance": newBalance})
}

// --- API Keys ---

func (s *Server) handleListKeys(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		q := s.db.WithContext(r.Context()).Model(&model.APIKey{})
		if !adminScope {
			q = q.Where("user_id = ?", c.UserID)
		} else if uidStr := r.URL.Query().Get("user_id"); uidStr != "" {
			if uid, err := strconv.ParseUint(uidStr, 10, 64); err == nil {
				q = q.Where("user_id = ?", uid)
			}
		}
		var list []model.APIKey
		if err := q.Order("id desc").Find(&list).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": list})
	}
}

func (s *Server) handleCreateKey(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		var req struct {
			UserID        uint       `json:"user_id"`
			Name          string     `json:"name"`
			QuotaLimit    *int64     `json:"quota_limit"`
			AllowedRoutes []uint     `json:"allowed_routes"`
			IPWhitelist   []string   `json:"ip_whitelist"`
			RateLimitQPS  int        `json:"rate_limit_qps"`
			RateLimitRPM  int        `json:"rate_limit_rpm"`
			RateLimitRPD  int        `json:"rate_limit_rpd"`
			ExpiresAt     *time.Time `json:"expires_at"`
		}
		if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeErr(w, http.StatusBadRequest, "name is required")
			return
		}
		if req.RateLimitQPS < 0 || req.RateLimitRPM < 0 || req.RateLimitRPD < 0 {
			writeErr(w, http.StatusBadRequest, "rate limits must be >= 0")
			return
		}
		if err := validateIPWhitelist(req.IPWhitelist); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}

		targetUID := c.UserID
		if adminScope && req.UserID > 0 {
			targetUID = req.UserID
		}
		if !adminScope {
			var cnt int64
			if err := s.db.WithContext(r.Context()).Model(&model.APIKey{}).
				Where("user_id = ?", targetUID).Count(&cnt).Error; err == nil && cnt >= maxUserAPIKeys {
				writeErr(w, http.StatusBadRequest, fmt.Sprintf("maximum %d API keys per user reached", maxUserAPIKeys))
				return
			}
		}
		quotaLimit := int64(-1)
		if req.QuotaLimit != nil {
			if *req.QuotaLimit < -1 {
				writeErr(w, http.StatusBadRequest, "quota_limit must be >= -1")
				return
			}
			quotaLimit = *req.QuotaLimit
		}

		rawKey, prefix, hash, err := billing.GenerateAPIKey("gw-")
		if err != nil {
			writeServerErr(w, err)
			return
		}

		k := model.APIKey{
			UserID:        targetUID,
			Name:          strings.TrimSpace(req.Name),
			KeyPrefix:     prefix,
			KeyHash:       hash,
			QuotaLimit:    quotaLimit,
			AllowedRoutes: model.NewJSON(req.AllowedRoutes),
			IPWhitelist:   model.NewJSON(req.IPWhitelist),
			RateLimitQPS:  req.RateLimitQPS,
			RateLimitRPM:  req.RateLimitRPM,
			RateLimitRPD:  req.RateLimitRPD,
			ExpiresAt:     req.ExpiresAt,
			Status:        model.StatusEnabled,
		}
		if err := s.db.WithContext(r.Context()).Create(&k).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		if adminScope {
			s.recordAudit(r, "create_key", "api_key", strconv.FormatUint(uint64(k.ID), 10), "user_id="+strconv.FormatUint(uint64(targetUID), 10))
		}
		writeJSON(w, http.StatusCreated, map[string]any{"key": k, "raw_key": rawKey})
	}
}

func (s *Server) handleUpdateKey(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		id, ok := parseID(r)
		if !ok {
			writeErr(w, http.StatusBadRequest, "invalid id")
			return
		}
		var k model.APIKey
		if err := s.db.WithContext(r.Context()).First(&k, id).Error; err != nil {
			writeErr(w, http.StatusNotFound, "api key not found")
			return
		}
		if !adminScope && k.UserID != c.UserID {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}

		var req struct {
			Name          *string    `json:"name"`
			QuotaLimit    *int64     `json:"quota_limit"`
			AllowedRoutes *[]uint    `json:"allowed_routes"`
			IPWhitelist   *[]string  `json:"ip_whitelist"`
			RateLimitQPS  *int       `json:"rate_limit_qps"`
			RateLimitRPM  *int       `json:"rate_limit_rpm"`
			RateLimitRPD  *int       `json:"rate_limit_rpd"`
			ExpiresAt     *time.Time `json:"expires_at"`
			Status        *int       `json:"status"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		if req.Name != nil {
			k.Name = strings.TrimSpace(*req.Name)
		}
		if req.QuotaLimit != nil {
			if *req.QuotaLimit < -1 {
				writeErr(w, http.StatusBadRequest, "quota_limit must be >= -1")
				return
			}
			k.QuotaLimit = *req.QuotaLimit
		}
		if req.AllowedRoutes != nil {
			k.AllowedRoutes = model.NewJSON(*req.AllowedRoutes)
		}
		if req.IPWhitelist != nil {
			if err := validateIPWhitelist(*req.IPWhitelist); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
			k.IPWhitelist = model.NewJSON(*req.IPWhitelist)
		}
		if req.RateLimitQPS != nil {
			if *req.RateLimitQPS < 0 {
				writeErr(w, http.StatusBadRequest, "rate_limit_qps must be >= 0")
				return
			}
			k.RateLimitQPS = *req.RateLimitQPS
		}
		if req.RateLimitRPM != nil {
			if *req.RateLimitRPM < 0 {
				writeErr(w, http.StatusBadRequest, "rate_limit_rpm must be >= 0")
				return
			}
			k.RateLimitRPM = *req.RateLimitRPM
		}
		if req.RateLimitRPD != nil {
			if *req.RateLimitRPD < 0 {
				writeErr(w, http.StatusBadRequest, "rate_limit_rpd must be >= 0")
				return
			}
			k.RateLimitRPD = *req.RateLimitRPD
		}
		if req.ExpiresAt != nil {
			k.ExpiresAt = req.ExpiresAt
		}
		if req.Status != nil {
			k.Status = *req.Status
		}

		if err := s.db.WithContext(r.Context()).Save(&k).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		if s.store != nil && s.store.Cache != nil {
			_ = s.store.Cache.Delete(r.Context(), "auth:key:"+k.KeyHash)
		}
		if adminScope {
			s.recordAudit(r, "update_key", "api_key", strconv.FormatUint(uint64(k.ID), 10), fmt.Sprintf("status=%d", k.Status))
		}
		writeJSON(w, http.StatusOK, k)
	}
}

func (s *Server) handleDeleteKey(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		id, ok := parseID(r)
		if !ok {
			writeErr(w, http.StatusBadRequest, "invalid id")
			return
		}
		var k model.APIKey
		if err := s.db.WithContext(r.Context()).First(&k, id).Error; err != nil {
			writeErr(w, http.StatusNotFound, "api key not found")
			return
		}
		if !adminScope && k.UserID != c.UserID {
			writeErr(w, http.StatusForbidden, "forbidden")
			return
		}
		if err := s.db.WithContext(r.Context()).Delete(&k).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		if s.store != nil && s.store.Cache != nil {
			_ = s.store.Cache.Delete(r.Context(), "auth:key:"+k.KeyHash)
		}
		if adminScope {
			s.recordAudit(r, "delete_key", "api_key", strconv.FormatUint(uint64(k.ID), 10), "user_id="+strconv.FormatUint(uint64(k.UserID), 10))
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
