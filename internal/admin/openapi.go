package admin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"api-gateway/internal/model"
)

const maxOpenAPISpecBytes = 65536

func validateOpenAPISpec(spec map[string]any) error {
	if len(spec) == 0 {
		return nil
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return fmt.Errorf("invalid openapi_spec")
	}
	if len(raw) > maxOpenAPISpecBytes {
		return fmt.Errorf("openapi_spec exceeds 64 KiB limit")
	}
	if params, ok := spec["parameters"]; ok && params != nil {
		if _, ok := params.([]any); !ok {
			return fmt.Errorf("openapi_spec.parameters must be an array")
		}
	}
	return nil
}

// toOpenAPIPath converts gateway route patterns (:id, *filepath) to OpenAPI 3.0 path templates ({id}, {filepath}).
func toOpenAPIPath(p string) string {
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		if strings.HasPrefix(seg, ":") && len(seg) > 1 {
			segs[i] = "{" + seg[1:] + "}"
		} else if strings.HasPrefix(seg, "*") {
			name := seg[1:]
			if name == "" {
				name = "wildcard"
			}
			segs[i] = "{" + name + "}"
		}
	}
	out := strings.Join(segs, "/")
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	return out
}

func cloneMap(src map[string]any) map[string]any {
	if len(src) == 0 {
		return map[string]any{}
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return map[string]any{}
	}
	var dst map[string]any
	if err := json.Unmarshal(raw, &dst); err != nil {
		return map[string]any{}
	}
	return dst
}

// handlePublicOpenAPI aggregates all enabled routes into a standard OpenAPI 3.0.3 JSON document.
func (s *Server) handlePublicOpenAPI(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	opts := s.getOptionsMap(ctx)
	var routes []model.Route
	if err := s.db.WithContext(ctx).Where("status = ?", model.StatusEnabled).Order("id asc").Find(&routes).Error; err != nil {
		writeServerErr(w, err)
		return
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	serverURL := scheme + "://" + r.Host

	paths := make(map[string]map[string]any, len(routes))
	for _, rt := range routes {
		oaPath := toOpenAPIPath(rt.Path)
		if paths[oaPath] == nil {
			paths[oaPath] = map[string]any{}
		}
		methods := rt.Methods.Data
		if len(methods) == 0 {
			methods = []string{"GET"}
		}
		for _, m := range methods {
			ml := strings.ToLower(strings.TrimSpace(m))
			if ml == "" {
				continue
			}
			op := cloneMap(rt.OpenAPISpec.Data)
			if _, ok := op["summary"]; !ok {
				op["summary"] = rt.Name
			}
			if _, ok := op["description"]; !ok && rt.Description != "" {
				op["description"] = rt.Description
			}
			if _, ok := op["operationId"]; !ok {
				op["operationId"] = fmt.Sprintf("route_%d_%s", rt.ID, ml)
			}
			if _, ok := op["responses"]; !ok {
				op["responses"] = map[string]any{
					"200": map[string]any{"description": "Success"},
				}
			}
			if rt.RequireAuth {
				if _, ok := op["security"]; !ok {
					op["security"] = []map[string]any{{"BearerAuth": []string{}}}
				}
			} else {
				op["security"] = []any{}
			}
			mode := rt.BillingSpec.Data.Mode
			if mode == "" {
				mode = "free"
			}
			op["x-billing"] = map[string]any{
				"mode":        mode,
				"price_micro": rt.BillingSpec.Data.PriceMicro,
			}
			paths[oaPath][ml] = op
		}
	}

	doc := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       optOr(opts, "site_name", "API Gateway"),
			"version":     "1.0.0",
			"description": optOr(opts, "home_subtitle", "统一 HTTP API 聚合与商业化网关"),
		},
		"servers": []map[string]any{
			{"url": serverURL},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"BearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "API Key (gw-...)",
					"description":  "在请求头中传入 Authorization: Bearer <API_KEY>",
				},
			},
		},
		"paths": paths,
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc)
}
