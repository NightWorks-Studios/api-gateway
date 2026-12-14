package admin

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"api-gateway/internal/billing"
	"api-gateway/internal/model"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Server) getOption(ctx context.Context, key, fallback string) string {
	var opt model.SystemOption
	res := s.db.WithContext(ctx).Limit(1).Find(&opt, "key = ?", key)
	if res.Error != nil || res.RowsAffected == 0 {
		return fallback
	}
	return opt.Value
}

func (s *Server) getOptionsMap(ctx context.Context) map[string]string {
	var opts []model.SystemOption
	out := make(map[string]string)
	if err := s.db.WithContext(ctx).Find(&opts).Error; err != nil {
		return out
	}
	for _, o := range opts {
		out[o.Key] = o.Value
	}
	return out
}

func optOr(m map[string]string, key, fallback string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return fallback
}

func (s *Server) handlePublicStatus(w http.ResponseWriter, r *http.Request) {
	opts := s.getOptionsMap(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"site_name":       optOr(opts, "site_name", "API Gateway"),
		"site_icon":       optOr(opts, "site_icon", ""),
		"allow_register":  strings.EqualFold(optOr(opts, "allow_register", "true"), "true"),
		"currency_symbol": optOr(opts, "currency_symbol", "¥"),
		"notice":          optOr(opts, "notice", ""),
		"home_title":      optOr(opts, "home_title", "统一 HTTP API 聚合与商业化网关"),
		"home_subtitle":   optOr(opts, "home_subtitle", "一站式管理多源上游接口、动态路由改写、Key 鉴权限流与按次精准计费。"),
		"home_content":    optOr(opts, "home_content", ""),
		"footer_text":     optOr(opts, "footer_text", "Powered by API Gateway"),
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.allowIPRate(r, "register", 5, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "too many registration attempts, please try again later")
		return
	}
	ctx := r.Context()
	if !strings.EqualFold(s.getOption(ctx, "allow_register", "true"), "true") {
		writeErr(w, http.StatusForbidden, "registration is disabled")
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	username := strings.TrimSpace(req.Username)
	if len(username) < 3 || len(username) > 64 {
		writeErr(w, http.StatusBadRequest, "username must be 3-64 characters")
		return
	}
	if len(req.Password) < 6 || len(req.Password) > 72 {
		writeErr(w, http.StatusBadRequest, "password must be 6-72 bytes")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeServerErr(w, err)
		return
	}

	bonusMicro, _ := strconv.ParseInt(s.getOption(ctx, "register_bonus_micro", "0"), 10, 64)
	if bonusMicro < 0 {
		bonusMicro = 0
	}

	var u model.User
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u = model.User{
			Username:     username,
			PasswordHash: string(hash),
			Email:        strings.TrimSpace(req.Email),
			Role:         "user",
			GroupID:      1,
			Balance:      bonusMicro,
			Status:       model.StatusEnabled,
			TokenVersion: 1,
		}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		if bonusMicro > 0 {
			return tx.Create(&model.BillingTransaction{
				UserID:       u.ID,
				Type:         "bonus",
				Amount:       bonusMicro,
				BalanceAfter: bonusMicro,
				Remark:       "registration bonus",
			}).Error
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "username already exists or invalid")
		return
	}

	tok, err := s.signToken(u)
	if err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "user": u})
}

func (s *Server) handleCatalogRoutes(w http.ResponseWriter, r *http.Request) {
	c := currentClaims(r)
	var u model.User
	discountRate := 10000
	if err := s.db.WithContext(r.Context()).First(&u, c.UserID).Error; err == nil {
		var g model.UserGroup
		if err := s.db.WithContext(r.Context()).First(&g, u.GroupID).Error; err == nil && g.DiscountRate > 0 {
			discountRate = g.DiscountRate
		}
	}

	var routes []model.Route
	if err := s.db.WithContext(r.Context()).Where("status = ?", model.StatusEnabled).Order("id asc").Find(&routes).Error; err != nil {
		writeServerErr(w, err)
		return
	}

	type catalogItem struct {
		ID                  uint                  `json:"id"`
		Name                string                `json:"name"`
		Path                string                `json:"path"`
		Methods             []string              `json:"methods"`
		RequireAuth         bool                  `json:"require_auth"`
		Description         string                `json:"description"`
		BillingMode         string                `json:"billing_mode"`
		BasePriceMicro      int64                 `json:"base_price_micro"`
		EffectivePriceMicro int64                 `json:"effective_price_micro"`
		ChargeCondition     model.ChargeCondition `json:"charge_condition,omitempty"`
		RateLimitRPM        int                   `json:"rate_limit_rpm"`
		RateLimitQPS        int                   `json:"rate_limit_qps"`
		RateLimitRPD        int                   `json:"rate_limit_rpd"`
		OpenAPISpec         map[string]any        `json:"openapi_spec,omitempty"`
	}

	items := make([]catalogItem, 0, len(routes))
	for _, rt := range routes {
		spec := rt.BillingSpec.Data
		mode := spec.Mode
		if mode == "" {
			mode = "free"
		}
		items = append(items, catalogItem{
			ID:                  rt.ID,
			Name:                rt.Name,
			Path:                rt.Path,
			Methods:             rt.Methods.Data,
			RequireAuth:         rt.RequireAuth,
			Description:         rt.Description,
			BillingMode:         mode,
			BasePriceMicro:      spec.PriceMicro,
			EffectivePriceMicro: billing.EffectivePrice(spec, discountRate),
			ChargeCondition:     spec.ChargeCondition,
			RateLimitRPM:        rt.RateLimitRPM,
			RateLimitQPS:        rt.RateLimitQPS,
			RateLimitRPD:        rt.RateLimitRPD,
			OpenAPISpec:         rt.OpenAPISpec.Data,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"discount_rate": discountRate,
		"items":         items,
	})
}

func (s *Server) handleListTransactions(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		page, pageSize := parsePage(r)

		q := s.db.WithContext(r.Context()).Model(&model.BillingTransaction{})
		if !adminScope {
			q = q.Where("user_id = ?", c.UserID)
		} else if uidStr := r.URL.Query().Get("user_id"); uidStr != "" {
			if uid, err := strconv.ParseUint(uidStr, 10, 64); err == nil {
				q = q.Where("user_id = ?", uid)
			}
		}

		var total int64
		if err := q.Count(&total).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		var items []model.BillingTransaction
		if err := q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total":     total,
			"page":      page,
			"page_size": pageSize,
			"items":     items,
		})
	}
}

func isValidSiteIcon(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return true
	}
	lower := strings.ToLower(v)
	for _, prefix := range []string{
		"data:image/png;base64,",
		"data:image/jpeg;base64,",
		"data:image/jpg;base64,",
		"data:image/gif;base64,",
		"data:image/webp;base64,",
		"data:image/x-icon;base64,",
		"data:image/vnd.microsoft.icon;base64,",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	u, err := url.Parse(v)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *Server) handleGetOptions(w http.ResponseWriter, r *http.Request) {
	var opts []model.SystemOption
	if err := s.db.WithContext(r.Context()).Find(&opts).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	res := make(map[string]string, len(opts))
	for _, o := range opts {
		res[o.Key] = o.Value
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": res})
}

var allowedSystemOptionKeys = map[string]bool{
	"site_name":            true,
	"site_icon":            true,
	"allow_register":       true,
	"register_bonus_micro": true,
	"currency_symbol":      true,
	"notice":               true,
	"home_title":           true,
	"home_subtitle":        true,
	"home_content":         true,
	"footer_text":          true,
}

func (s *Server) handleUpdateOptions(w http.ResponseWriter, r *http.Request) {
	var req map[string]string
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	normalized := make(map[string]string, len(req))
	for k, v := range req {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !allowedSystemOptionKeys[k] {
			writeErr(w, http.StatusBadRequest, "unsupported option key: "+k)
			return
		}
		if len(v) > 65536 {
			writeErr(w, http.StatusBadRequest, "option value too large: "+k)
			return
		}
		normalized[k] = v
	}
	if icon, ok := normalized["site_icon"]; ok && !isValidSiteIcon(icon) {
		writeErr(w, http.StatusBadRequest, "site_icon must be an http(s) URL or safe raster data:image URI")
		return
	}
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		for k, v := range normalized {
			opt := model.SystemOption{Key: k, Value: v}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
			}).Create(&opt).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		writeServerErr(w, err)
		return
	}
	s.recordAudit(r, "update_options", "system", "options", "updated "+strconv.Itoa(len(normalized))+" keys")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
