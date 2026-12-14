package admin

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"api-gateway/internal/model"
)

const redactedSecret = "********"

func validateBaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid base_url")
	}
	switch u.Scheme {
	case "http", "https":
	default:
		return fmt.Errorf("base_url must use http or https scheme")
	}
	if strings.TrimSpace(u.Host) == "" {
		return fmt.Errorf("base_url must include a host")
	}
	return nil
}

func validateUpstreamBounds(u model.Upstream) error {
	if u.TimeoutMs < 0 || u.TimeoutMs > 300000 {
		return fmt.Errorf("timeout_ms must be 0..300000")
	}
	if u.MaxRetries < 0 || u.MaxRetries > 5 {
		return fmt.Errorf("max_retries must be 0..5")
	}
	if u.MaxConcurrency < 0 || u.CBFailThreshold < 0 {
		return fmt.Errorf("max_concurrency and cb_fail_threshold must be >= 0")
	}
	if u.RateLimitQPS < 0 || u.RateLimitRPM < 0 || u.RateLimitRPD < 0 {
		return fmt.Errorf("upstream rate limits must be >= 0")
	}
	return nil
}

func validateRouteBounds(rt model.Route) error {
	if rt.RateLimitQPS < 0 || rt.RateLimitRPM < 0 || rt.RateLimitRPD < 0 {
		return fmt.Errorf("rate limits must be >= 0")
	}
	if rt.BillingSpec.Data.PriceMicro < 0 {
		return fmt.Errorf("price_micro must be >= 0")
	}
	for k, rule := range rt.GroupLimits.Data {
		if rule.QPS < 0 || rule.RPM < 0 || rule.RPD < 0 {
			return fmt.Errorf("group_limits[%s] values must be >= 0", k)
		}
	}
	if err := validateOpenAPISpec(rt.OpenAPISpec.Data); err != nil {
		return err
	}
	return nil
}

func validateBindingBounds(b model.RouteBinding) error {
	if b.Weight < 0 || b.CostPrice < 0 {
		return fmt.Errorf("weight and cost_price must be >= 0")
	}
	return nil
}

func redactUpstream(u model.Upstream) model.Upstream {
	if u.AuthConfig.Data.Token != "" {
		u.AuthConfig.Data.Token = redactedSecret
	}
	if u.AuthConfig.Data.Password != "" {
		u.AuthConfig.Data.Password = redactedSecret
	}
	if len(u.AuthConfig.Data.Vars) > 0 {
		redactedVars := make(map[string]string, len(u.AuthConfig.Data.Vars))
		for k, v := range u.AuthConfig.Data.Vars {
			if v != "" {
				redactedVars[k] = redactedSecret
			} else {
				redactedVars[k] = ""
			}
		}
		u.AuthConfig.Data.Vars = redactedVars
	}
	return u
}

// --- Upstreams ---

func (s *Server) handleListUpstreams(w http.ResponseWriter, r *http.Request) {
	var list []model.Upstream
	if err := s.db.WithContext(r.Context()).Order("id desc").Find(&list).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	for i := range list {
		list[i] = redactUpstream(list[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateUpstream(w http.ResponseWriter, r *http.Request) {
	var item model.Upstream
	if err := decodeJSON(r, &item); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	item.ID = 0
	if item.Name == "" || item.BaseURL == "" {
		writeErr(w, http.StatusBadRequest, "name and base_url are required")
		return
	}
	if err := validateBaseURL(item.BaseURL); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateUpstreamBounds(item); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.WithContext(r.Context()).Create(&item).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "create upstream failed")
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "create_upstream", "upstream", strconv.FormatUint(uint64(item.ID), 10), "name="+item.Name)
	writeJSON(w, http.StatusCreated, redactUpstream(item))
}

func (s *Server) handleUpdateUpstream(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var existing model.Upstream
	if err := s.db.WithContext(r.Context()).First(&existing, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "upstream not found")
		return
	}
	var payload model.Upstream
	if err := decodeJSON(r, &payload); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := validateBaseURL(payload.BaseURL); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateUpstreamBounds(payload); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if payload.AuthConfig.Data.Token == "" || payload.AuthConfig.Data.Token == redactedSecret {
		payload.AuthConfig.Data.Token = existing.AuthConfig.Data.Token
	}
	if payload.AuthConfig.Data.Password == "" || payload.AuthConfig.Data.Password == redactedSecret {
		payload.AuthConfig.Data.Password = existing.AuthConfig.Data.Password
	}
	if len(payload.AuthConfig.Data.Vars) > 0 && len(existing.AuthConfig.Data.Vars) > 0 {
		for k, v := range payload.AuthConfig.Data.Vars {
			if v == redactedSecret {
				if orig, exists := existing.AuthConfig.Data.Vars[k]; exists {
					payload.AuthConfig.Data.Vars[k] = orig
				}
			}
		}
	}
	payload.ID = id
	payload.CreatedAt = existing.CreatedAt
	if err := s.db.WithContext(r.Context()).Save(&payload).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "update upstream failed")
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "update_upstream", "upstream", strconv.FormatUint(uint64(id), 10), "name="+payload.Name)
	writeJSON(w, http.StatusOK, redactUpstream(payload))
}

func (s *Server) handleDeleteUpstream(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.db.WithContext(r.Context()).Where("upstream_id = ?", id).Delete(&model.RouteBinding{}).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	if err := s.db.WithContext(r.Context()).Delete(&model.Upstream{}, id).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "delete_upstream", "upstream", strconv.FormatUint(uint64(id), 10), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- Routes ---

func (s *Server) handleListRoutes(w http.ResponseWriter, r *http.Request) {
	var routes []model.Route
	if err := s.db.WithContext(r.Context()).Order("id desc").Find(&routes).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": routes})
}

func (s *Server) handleCreateRoute(w http.ResponseWriter, r *http.Request) {
	var item model.Route
	if err := decodeJSON(r, &item); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	item.ID = 0
	if item.Name == "" || item.Path == "" {
		writeErr(w, http.StatusBadRequest, "name and path are required")
		return
	}
	if err := validateRouteBounds(item); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.WithContext(r.Context()).Create(&item).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "create route failed")
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "create_route", "route", strconv.FormatUint(uint64(item.ID), 10), "path="+item.Path)
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var existing model.Route
	if err := s.db.WithContext(r.Context()).First(&existing, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "route not found")
		return
	}
	var payload model.Route
	if err := decodeJSON(r, &payload); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := validateRouteBounds(payload); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	payload.ID = id
	payload.CreatedAt = existing.CreatedAt
	if err := s.db.WithContext(r.Context()).Save(&payload).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "update route failed")
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "update_route", "route", strconv.FormatUint(uint64(id), 10), "path="+payload.Path)
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleDeleteRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.db.WithContext(r.Context()).Where("route_id = ?", id).Delete(&model.RouteBinding{}).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	if err := s.db.WithContext(r.Context()).Delete(&model.Route{}, id).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "delete_route", "route", strconv.FormatUint(uint64(id), 10), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- RouteBindings ---

func (s *Server) handleListBindings(w http.ResponseWriter, r *http.Request) {
	q := s.db.WithContext(r.Context()).Model(&model.RouteBinding{})
	ridStr := r.URL.Query().Get("route_id")
	if ridStr == "" {
		ridStr = r.PathValue("id")
	}
	if ridStr != "" {
		if rid, err := strconv.ParseUint(ridStr, 10, 64); err == nil {
			q = q.Where("route_id = ?", rid)
		}
	}
	var list []model.RouteBinding
	if err := q.Order("priority desc, id asc").Find(&list).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateBinding(w http.ResponseWriter, r *http.Request) {
	var item model.RouteBinding
	if err := decodeJSON(r, &item); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	item.ID = 0
	if item.RouteID == 0 {
		if rid, ok := parseID(r); ok {
			item.RouteID = rid
		}
	}
	if item.RouteID == 0 || item.UpstreamID == 0 {
		writeErr(w, http.StatusBadRequest, "route_id and upstream_id are required")
		return
	}
	if err := validateBindingBounds(item); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.WithContext(r.Context()).Create(&item).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "create binding failed")
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "create_binding", "binding", strconv.FormatUint(uint64(item.ID), 10), fmt.Sprintf("route=%d upstream=%d", item.RouteID, item.UpstreamID))
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) handleUpdateBinding(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var existing model.RouteBinding
	if err := s.db.WithContext(r.Context()).First(&existing, id).Error; err != nil {
		writeErr(w, http.StatusNotFound, "binding not found")
		return
	}
	var payload model.RouteBinding
	if err := decodeJSON(r, &payload); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := validateBindingBounds(payload); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	payload.ID = id
	if payload.RouteID == 0 {
		payload.RouteID = existing.RouteID
	}
	payload.CreatedAt = existing.CreatedAt
	if err := s.db.WithContext(r.Context()).Save(&payload).Error; err != nil {
		writeErr(w, http.StatusBadRequest, "update binding failed")
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "update_binding", "binding", strconv.FormatUint(uint64(id), 10), fmt.Sprintf("route=%d upstream=%d", payload.RouteID, payload.UpstreamID))
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleDeleteBinding(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.db.WithContext(r.Context()).Delete(&model.RouteBinding{}, id).Error; err != nil {
		writeServerErr(w, err)
		return
	}
	s.triggerReload(r.Context())
	s.recordAudit(r, "delete_binding", "binding", strconv.FormatUint(uint64(id), 10), "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
