package admin

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api-gateway/internal/model"

	"gorm.io/gorm"
)

func (s *Server) handleListRedemptions(w http.ResponseWriter, r *http.Request) {
	var list []model.RedemptionCode
	if err := s.db.WithContext(r.Context()).Order("id desc").Limit(200).Find(&list).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateRedemptions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount int64 `json:"amount"`
		Count  int   `json:"count"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Amount <= 0 {
		writeErr(w, http.StatusBadRequest, "positive amount is required")
		return
	}
	if req.Count <= 0 {
		req.Count = 1
	}
	if req.Count > 100 {
		req.Count = 100
	}

	codes := make([]model.RedemptionCode, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		buf := make([]byte, 12)
		_, _ = rand.Read(buf)
		codes = append(codes, model.RedemptionCode{
			Code:   "RDM-" + strings.ToUpper(hex.EncodeToString(buf)),
			Amount: req.Amount,
			Status: model.StatusEnabled,
		})
	}
	if err := s.db.WithContext(r.Context()).Create(&codes).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	s.recordAudit(r, "create_redemptions", "redemption", strconv.Itoa(len(codes)), "count="+strconv.Itoa(len(codes))+" amount="+strconv.FormatInt(req.Amount, 10))
	writeJSON(w, http.StatusCreated, map[string]any{"items": codes})
}

func (s *Server) handleRedeem(w http.ResponseWriter, r *http.Request) {
	if !s.allowIPRate(r, "redeem", 10, time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "too many redeem attempts, please try again later")
		return
	}
	c := currentClaims(r)
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Code) == "" {
		writeErr(w, http.StatusBadRequest, "code is required")
		return
	}
	codeStr := strings.TrimSpace(req.Code)

	var errRedeemInvalid = errors.New("invalid or already used redemption code")
	var errRedeemUsed = errors.New("redemption code already used")

	var credited int64
	var newBalance int64
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var rdm model.RedemptionCode
		if err := tx.Where("code = ? AND status = ?", codeStr, model.StatusEnabled).First(&rdm).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errRedeemInvalid
			}
			return err
		}
		now := time.Now()
		res := tx.Model(&model.RedemptionCode{}).
			Where("id = ? AND status = ?", rdm.ID, model.StatusEnabled).
			Updates(map[string]any{
				"status":  model.StatusDisabled,
				"used_by": c.UserID,
				"used_at": &now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errRedeemUsed
		}

		var u model.User
		if err := tx.First(&u, c.UserID).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", c.UserID).
			Update("balance", gorm.Expr("balance + ?", rdm.Amount)).Error; err != nil {
			return err
		}
		if err := tx.Select("balance").First(&u, c.UserID).Error; err != nil {
			return err
		}
		credited = rdm.Amount
		newBalance = u.Balance

		return tx.Create(&model.BillingTransaction{
			UserID:       c.UserID,
			Type:         "redeem",
			Amount:       rdm.Amount,
			BalanceAfter: newBalance,
			RefID:        rdm.Code,
			Remark:       "redemption code",
		}).Error
	})
	if err != nil {
		if errors.Is(err, errRedeemInvalid) || errors.Is(err, errRedeemUsed) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeServerErr(w, err)
		return
	}
	if s.store != nil && s.store.Quota != nil {
		_ = s.store.Quota.Credit(r.Context(), c.UserID, credited)
	}
	writeJSON(w, http.StatusOK, map[string]any{"credited": credited, "balance": newBalance})
}

type userUsageLogDTO struct {
	ID             uint      `json:"id"`
	RequestID      string    `json:"request_id"`
	UserID         uint      `json:"user_id"`
	APIKeyID       uint      `json:"api_key_id"`
	RouteID        uint      `json:"route_id"`
	Method         string    `json:"method"`
	RequestPath    string    `json:"request_path"`
	UpstreamStatus int       `json:"upstream_status"`
	GatewayStatus  int       `json:"gateway_status"`
	Charged        bool      `json:"charged"`
	ChargeAmount   int64     `json:"charge_amount"`
	LatencyMs      int64     `json:"latency_ms"`
	ClientIP       string    `json:"client_ip"`
	ErrorMessage   string    `json:"error_message"`
	CreatedAt      time.Time `json:"created_at"`
}

func sanitizeUserError(msg string) string {
	if strings.TrimSpace(msg) == "" {
		return ""
	}
	return "upstream request failed"
}

func toUserUsageLogs(items []model.UsageLog) []userUsageLogDTO {
	out := make([]userUsageLogDTO, 0, len(items))
	for _, it := range items {
		out = append(out, userUsageLogDTO{
			ID:             it.ID,
			RequestID:      it.RequestID,
			UserID:         it.UserID,
			APIKeyID:       it.APIKeyID,
			RouteID:        it.RouteID,
			Method:         it.Method,
			RequestPath:    it.RequestPath,
			UpstreamStatus: it.UpstreamStatus,
			GatewayStatus:  it.GatewayStatus,
			Charged:        it.Charged,
			ChargeAmount:   it.ChargeAmount,
			LatencyMs:      it.LatencyMs,
			ClientIP:       it.ClientIP,
			ErrorMessage:   sanitizeUserError(it.ErrorMessage),
			CreatedAt:      it.CreatedAt,
		})
	}
	return out
}

func (s *Server) handleListLogs(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		page, pageSize := parsePage(r)

		q := s.db.WithContext(r.Context()).Model(&model.UsageLog{})
		if !adminScope {
			q = q.Where("user_id = ?", c.UserID)
		} else if uidStr := r.URL.Query().Get("user_id"); uidStr != "" {
			if uid, err := strconv.ParseUint(uidStr, 10, 64); err == nil {
				q = q.Where("user_id = ?", uid)
			}
		}
		if ridStr := r.URL.Query().Get("route_id"); ridStr != "" {
			if rid, err := strconv.ParseUint(ridStr, 10, 64); err == nil {
				q = q.Where("route_id = ?", rid)
			}
		}
		if scStr := strings.TrimSpace(r.URL.Query().Get("status_code")); scStr != "" {
			if sc, err := strconv.Atoi(scStr); err == nil {
				q = q.Where("gateway_status = ?", sc)
			}
		}
		if pKw := strings.TrimSpace(r.URL.Query().Get("path")); pKw != "" {
			q = q.Where("request_path LIKE ?", "%"+pKw+"%")
		}
		if ch := r.URL.Query().Get("charged"); ch == "true" {
			q = q.Where("charged = ?", true)
		} else if ch == "false" {
			q = q.Where("charged = ?", false)
		}

		if strings.EqualFold(r.URL.Query().Get("format"), "csv") {
			var csvItems []model.UsageLog
			if err := q.Order("id desc").Limit(5000).Find(&csvItems).Error; err != nil {
				writeServerErr(w, err)
				return
			}
			if !adminScope {
				for i := range csvItems {
					csvItems[i].ErrorMessage = sanitizeUserError(csvItems[i].ErrorMessage)
				}
			}
			writeLogsCSV(w, csvItems)
			return
		}
		var total int64
		if err := q.Count(&total).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		var items []model.UsageLog
		if err := q.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
			writeServerErr(w, err)
			return
		}
		var respItems any = items
		if !adminScope {
			respItems = toUserUsageLogs(items)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total":     total,
			"page":      page,
			"page_size": pageSize,
			"items":     respItems,
		})
	}
}

func (s *Server) handleStats(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		q := s.db.WithContext(r.Context()).Model(&model.UsageLog{})
		if !adminScope {
			q = q.Where("user_id = ?", c.UserID)
		}

		var agg struct {
			TotalRequests int64
			ChargedCount  int64
			TotalRevenue  int64
			TotalCost     int64
		}
		_ = q.Select(
			"COUNT(*) as total_requests, " +
				"COALESCE(SUM(CASE WHEN charged = true THEN 1 ELSE 0 END), 0) as charged_count, " +
				"COALESCE(SUM(charge_amount), 0) as total_revenue, " +
				"COALESCE(SUM(cost_amount), 0) as total_cost",
		).Scan(&agg).Error

		resp := map[string]any{
			"total_requests": agg.TotalRequests,
			"charged_count":  agg.ChargedCount,
			"total_revenue":  agg.TotalRevenue,
		}
		if adminScope {
			resp["total_cost"] = agg.TotalCost
			var usersCount, routesCount, upstreamsCount int64
			_ = s.db.Model(&model.User{}).Count(&usersCount).Error
			_ = s.db.Model(&model.Route{}).Count(&routesCount).Error
			_ = s.db.Model(&model.Upstream{}).Count(&upstreamsCount).Error
			resp["users_count"] = usersCount
			resp["routes_count"] = routesCount
			resp["upstreams_count"] = upstreamsCount
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
