package admin

import (
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"api-gateway/internal/gateway"
	"api-gateway/internal/model"

	"github.com/tidwall/gjson"
)

func newSafeProbeClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: timeout}
	tr := &http.Transport{
		DialContext:       gateway.SafeDialContext(dialer),
		DisableKeepAlives: true,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func redactTargetURL(u *url.URL, up model.Upstream) string {
	if u == nil {
		return ""
	}
	cp := *u
	cp.User = nil
	if strings.EqualFold(up.AuthType, "api_key_query") {
		qn := strings.TrimSpace(up.AuthConfig.Data.QueryName)
		if qn == "" {
			qn = "api_key"
		}
		q := cp.Query()
		if q.Has(qn) {
			q.Set(qn, redactedSecret)
			cp.RawQuery = q.Encode()
		}
	}
	return cp.String()
}

// recordAudit writes an admin audit log entry (best-effort, non-blocking error).
func (s *Server) recordAudit(r *http.Request, action, targetType, targetID, detail string) {
	c := currentClaims(r)
	var uid uint
	var uname string
	if c != nil {
		uid = c.UserID
		uname = c.Username
	}
	_ = s.db.WithContext(r.Context()).Create(&model.AuditLog{
		UserID:     uid,
		Username:   uname,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
		ClientIP:   s.clientIP(r),
	}).Error
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePage(r)
	q := s.db.WithContext(r.Context()).Model(&model.AuditLog{})
	if act := strings.TrimSpace(r.URL.Query().Get("action")); act != "" {
		q = q.Where("action LIKE ?", "%"+act+"%")
	}
	if uname := strings.TrimSpace(r.URL.Query().Get("username")); uname != "" {
		q = q.Where("username LIKE ?", "%"+uname+"%")
	}
	if tt := strings.TrimSpace(r.URL.Query().Get("target_type")); tt != "" {
		q = q.Where("target_type = ?", tt)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	var items []model.AuditLog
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

// handlePublicCatalog returns enabled routes for the public homepage without requiring login.
func (s *Server) handlePublicCatalog(w http.ResponseWriter, r *http.Request) {
	var routes []model.Route
	if err := s.db.WithContext(r.Context()).Where("status = ?", model.StatusEnabled).Order("id asc").Find(&routes).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	groupNames := s.loadGroupNameMap(r.Context())
	type pubItem struct {
		ID               uint                  `json:"id"`
		Name             string                `json:"name"`
		Path             string                `json:"path"`
		Methods          []string              `json:"methods"`
		RequireAuth      bool                  `json:"require_auth"`
		Description      string                `json:"description"`
		BillingMode      string                `json:"billing_mode"`
		PriceMicro       int64                 `json:"price_micro"`
		ChargeCondition  model.ChargeCondition `json:"charge_condition,omitempty"`
		RateLimitRPM     int                   `json:"rate_limit_rpm"`
		RateLimitQPS     int                   `json:"rate_limit_qps"`
		RateLimitRPD     int                   `json:"rate_limit_rpd"`
		DefaultRateLimit model.RateLimitRule   `json:"default_rate_limit"`
		GroupRateLimits  []catalogGroupLimit   `json:"group_rate_limits,omitempty"`
		OpenAPISpec      map[string]any        `json:"openapi_spec,omitempty"`
	}
	items := make([]pubItem, 0, len(routes))
	for _, rt := range routes {
		mode := rt.BillingSpec.Data.Mode
		if mode == "" {
			mode = "free"
		}
		items = append(items, pubItem{
			ID:              rt.ID,
			Name:            rt.Name,
			Path:            rt.Path,
			Methods:         rt.Methods.Data,
			RequireAuth:     rt.RequireAuth,
			Description:     rt.Description,
			BillingMode:     mode,
			PriceMicro:      rt.BillingSpec.Data.PriceMicro,
			ChargeCondition: rt.BillingSpec.Data.ChargeCondition,
			RateLimitRPM:    rt.RateLimitRPM,
			RateLimitQPS:    rt.RateLimitQPS,
			RateLimitRPD:    rt.RateLimitRPD,
			DefaultRateLimit: model.RateLimitRule{
				QPS: rt.RateLimitQPS,
				RPM: rt.RateLimitRPM,
				RPD: rt.RateLimitRPD,
			},
			GroupRateLimits: buildCatalogGroupLimits(rt, groupNames, 0),
			OpenAPISpec:     rt.OpenAPISpec.Data,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// handleTestUpstream probes an upstream's base URL (or optional custom path) to check connectivity and latency.
func (s *Server) handleTestUpstream(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var up model.Upstream
	if err := s.db.WithContext(r.Context()).First(&up, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "upstream not found")
		return
	}

	var reqBody struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	}
	_ = decodeJSON(r, &reqBody)
	method := strings.ToUpper(strings.TrimSpace(reqBody.Method))
	if method == "" {
		method = http.MethodGet
	}
	probePath := strings.TrimSpace(reqBody.Path)
	if probePath == "" {
		probePath = "/"
	}

	inReq, err := http.NewRequestWithContext(r.Context(), method, "http://placeholder"+probePath, nil)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	outReq := inReq.Clone(r.Context())
	if err := gateway.RewriteRequest(outReq, inReq, model.TransformSpec{}, gateway.RewriteContext{Upstream: up}); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	outReq.RequestURI = ""

	timeout := time.Duration(up.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > 10*time.Second {
		timeout = 8 * time.Second
	}
	client := newSafeProbeClient(timeout)
	start := time.Now()
	resp, err := client.Do(outReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         false,
			"target_url": redactTargetURL(outReq.URL, up),
			"latency_ms": latency,
			"error":      err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          resp.StatusCode < 500,
		"status_code": resp.StatusCode,
		"target_url":  redactTargetURL(outReq.URL, up),
		"latency_ms":  latency,
	})
}

// handleTestRoute executes a live playground test against a route's top upstream binding.
func (s *Server) handleTestRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var rt model.Route
	if err := s.db.WithContext(r.Context()).First(&rt, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "route not found")
		return
	}
	var bindings []model.RouteBinding
	if err := s.db.WithContext(r.Context()).
		Where("route_id = ? AND status = ?", rt.ID, model.StatusEnabled).
		Order("priority desc, weight desc, id asc").
		Find(&bindings).Error; err != nil || len(bindings) == 0 {
		writeErr(w, http.StatusBadRequest, "no enabled upstream bindings for this route")
		return
	}

	var req struct {
		Method    string            `json:"method"`
		Path      string            `json:"path"`
		Query     string            `json:"query"`
		Headers   map[string]string `json:"headers"`
		Body      string            `json:"body"`
		BindingID uint              `json:"binding_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	selected := bindings[0]
	if req.BindingID > 0 {
		for _, b := range bindings {
			if b.ID == req.BindingID {
				selected = b
				break
			}
		}
	}

	var up model.Upstream
	if err := s.db.WithContext(r.Context()).First(&up, selected.UpstreamID).Error; err != nil {
		writeErr(w, http.StatusNotFound, "bound upstream not found")
		return
	}

	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		if len(rt.Methods.Data) > 0 {
			method = rt.Methods.Data[0]
		} else {
			method = http.MethodGet
		}
	}
	reqPath := strings.TrimSpace(req.Path)
	if reqPath == "" {
		reqPath = rt.Path
	}
	if !strings.HasPrefix(reqPath, "/") {
		reqPath = "/" + reqPath
	}

	// Extract path params & wildcard using gateway matcher
	matcher := gateway.NewPathMatcher()
	matcher.Add(&gateway.CompiledRoute{Route: rt})
	params := map[string]string{}
	wildcard := ""
	if match, matched := matcher.Match(method, reqPath); matched {
		params = match.Params
		wildcard = match.Wildcard
	}

	rawURL := "http://placeholder" + reqPath
	if q := strings.TrimPrefix(strings.TrimSpace(req.Query), "?"); q != "" {
		rawURL += "?" + q
	}
	var bodyReader io.Reader
	if req.Body != "" {
		bodyReader = bytes.NewBufferString(req.Body)
	}
	inReq, err := http.NewRequestWithContext(r.Context(), method, rawURL, bodyReader)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	for k, v := range req.Headers {
		if strings.TrimSpace(k) != "" {
			inReq.Header.Set(k, v)
		}
	}

	outReq := inReq.Clone(r.Context())
	if req.Body != "" {
		outReq.Body = io.NopCloser(bytes.NewBufferString(req.Body))
		outReq.ContentLength = int64(len(req.Body))
	}
	if err := gateway.RewriteRequest(outReq, inReq, selected.TransformSpec.Data, gateway.RewriteContext{
		Params:   params,
		Wildcard: wildcard,
		Upstream: up,
	}); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	outReq.RequestURI = ""

	timeout := time.Duration(up.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > 15*time.Second {
		timeout = 12 * time.Second
	}
	client := newSafeProbeClient(timeout)
	start := time.Now()
	resp, err := client.Do(outReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":            false,
			"upstream_name": up.Name,
			"target_url":    redactTargetURL(outReq.URL, up),
			"latency_ms":    latency,
			"error":         err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Encoding")), "gzip") {
		if gr, err := gzip.NewReader(bytes.NewReader(respBytes)); err == nil {
			if dec, err := io.ReadAll(io.LimitReader(gr, 64*1024)); err == nil {
				respBytes = dec
			}
			_ = gr.Close()
		}
	}
	respHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		respHeaders[k] = strings.Join(vals, ", ")
	}

	charged := evaluateTestCharge(rt.BillingSpec.Data, resp.StatusCode, respBytes)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"upstream_name":    up.Name,
		"target_url":       redactTargetURL(outReq.URL, up),
		"status_code":      resp.StatusCode,
		"latency_ms":       latency,
		"charged":          charged,
		"response_headers": respHeaders,
		"response_body":    string(respBytes),
	})
}

func evaluateTestCharge(spec model.BillingSpec, status int, body []byte) bool {
	switch strings.ToLower(spec.Mode) {
	case "", "free":
		return false
	case "per_call":
		return true
	case "per_success":
		cond := spec.ChargeCondition
		if len(cond.HTTPStatus) > 0 {
			ok := false
			for _, s := range cond.HTTPStatus {
				if s == status {
					ok = true
					break
				}
			}
			if !ok {
				return false
			}
		} else if status != http.StatusOK {
			return false
		}
		if cond.JSONMatch != nil && cond.JSONMatch.Path != "" {
			res := gjson.GetBytes(body, cond.JSONMatch.Path)
			switch strings.ToLower(cond.JSONMatch.Operator) {
			case "exists":
				return res.Exists()
			case "ne":
				return res.Exists() && fmt.Sprintf("%v", res.Value()) != fmt.Sprintf("%v", cond.JSONMatch.Value)
			default:
				return res.Exists() && fmt.Sprintf("%v", res.Value()) == fmt.Sprintf("%v", cond.JSONMatch.Value)
			}
		}
		return true
	default:
		return false
	}
}

// handleStatsTrend returns daily aggregated request/revenue/error series for the last N days (DB-agnostic).
func (s *Server) handleStatsTrend(adminScope bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := currentClaims(r)
		days := 7
		if d, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && d >= 1 && d <= 30 {
			days = d
		}

		now := time.Now()
		startDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(days - 1))

		q := s.db.WithContext(r.Context()).Model(&model.UsageLog{}).Where("created_at >= ?", startDay)
		if !adminScope {
			q = q.Where("user_id = ?", c.UserID)
		}

		dayExpr := "SUBSTR(created_at, 1, 10)"
		switch s.db.Dialector.Name() {
		case "postgres":
			dayExpr = "TO_CHAR(created_at, 'YYYY-MM-DD')"
		case "mysql":
			dayExpr = "DATE_FORMAT(created_at, '%Y-%m-%d')"
		}

		var rows []struct {
			Day      string
			Requests int64
			Charged  int64
			Revenue  int64
			Cost     int64
			Errors   int64
		}
		if err := q.Select(
			dayExpr + " AS day, " +
				"COUNT(*) AS requests, " +
				"COALESCE(SUM(CASE WHEN charged = true THEN 1 ELSE 0 END), 0) AS charged, " +
				"COALESCE(SUM(CASE WHEN charged = true THEN charge_amount ELSE 0 END), 0) AS revenue, " +
				"COALESCE(SUM(CASE WHEN charged = true THEN cost_amount ELSE 0 END), 0) AS cost, " +
				"COALESCE(SUM(CASE WHEN gateway_status >= 400 THEN 1 ELSE 0 END), 0) AS errors",
		).Group("day").Scan(&rows).Error; err != nil {
			writeServerErr(w, err)
			return
		}

		type dayBucket struct {
			Date     string `json:"date"`
			Requests int64  `json:"requests"`
			Charged  int64  `json:"charged"`
			Revenue  int64  `json:"revenue"`
			Cost     *int64 `json:"cost,omitempty"`
			Errors   int64  `json:"errors"`
		}

		buckets := make(map[string]*dayBucket, days)
		order := make([]string, 0, days)
		for i := 0; i < days; i++ {
			ds := startDay.AddDate(0, 0, i).Format("2006-01-02")
			b := &dayBucket{Date: ds}
			if adminScope {
				zero := int64(0)
				b.Cost = &zero
			}
			buckets[ds] = b
			order = append(order, ds)
		}

		for _, row := range rows {
			if b, ok := buckets[row.Day]; ok {
				b.Requests = row.Requests
				b.Charged = row.Charged
				b.Revenue = row.Revenue
				if adminScope {
					cost := row.Cost
					b.Cost = &cost
				}
				b.Errors = row.Errors
			}
		}

		series := make([]dayBucket, 0, days)
		for _, ds := range order {
			series = append(series, *buckets[ds])
		}
		writeJSON(w, http.StatusOK, map[string]any{"days": days, "series": series})
	}
}

func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

// writeLogsCSV streams UsageLog rows as a downloadable CSV file.
func writeLogsCSV(w http.ResponseWriter, items []model.UsageLog) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage_logs.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Excel compatibility
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"ID", "Time", "UserID", "KeyID", "RouteID", "Method", "Path", "GatewayStatus", "UpstreamStatus", "Charged", "ChargeMicro", "LatencyMs", "ClientIP", "Error"})
	for _, it := range items {
		_ = cw.Write([]string{
			strconv.FormatUint(uint64(it.ID), 10),
			it.CreatedAt.Format(time.RFC3339),
			strconv.FormatUint(uint64(it.UserID), 10),
			strconv.FormatUint(uint64(it.APIKeyID), 10),
			strconv.FormatUint(uint64(it.RouteID), 10),
			sanitizeCSVCell(it.Method),
			sanitizeCSVCell(it.RequestPath),
			strconv.Itoa(it.GatewayStatus),
			strconv.Itoa(it.UpstreamStatus),
			strconv.FormatBool(it.Charged),
			strconv.FormatInt(it.ChargeAmount, 10),
			strconv.FormatInt(it.LatencyMs, 10),
			sanitizeCSVCell(it.ClientIP),
			sanitizeCSVCell(it.ErrorMessage),
		})
	}
	cw.Flush()
}
