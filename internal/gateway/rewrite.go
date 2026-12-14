package gateway

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"

	"api-gateway/internal/model"
)

type RewriteContext struct {
	Params    map[string]string
	Wildcard  string
	Upstream  model.Upstream
	KeyHeader string
	KeyQuery  string
}

func hasPathTraversal(p string) bool {
	if p == "" {
		return false
	}
	for _, seg := range strings.Split(strings.ReplaceAll(p, "\\", "/"), "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// RewriteRequest transforms an incoming HTTP request according to Upstream and TransformSpec rules.
func RewriteRequest(outReq *http.Request, inReq *http.Request, spec model.TransformSpec, rctx RewriteContext) error {
	base, err := url.Parse(strings.TrimRight(rctx.Upstream.BaseURL, "/"))
	if err != nil {
		return err
	}
	scheme := strings.ToLower(base.Scheme)
	if (scheme != "http" && scheme != "https") || base.Host == "" {
		return errors.New("invalid upstream base_url")
	}

	if hasPathTraversal(inReq.URL.Path) || hasPathTraversal(rctx.Wildcard) {
		return errors.New("invalid path traversal segment")
	}
	for _, v := range rctx.Params {
		if hasPathTraversal(v) {
			return errors.New("invalid path parameter")
		}
	}

	targetPath := rewritePath(inReq.URL.Path, spec.PathRewrite, rctx)
	cleanTarget := path.Clean("/" + targetPath)
	if strings.HasSuffix(targetPath, "/") && cleanTarget != "/" {
		cleanTarget += "/"
	}
	fullPath := joinURLPath(base.Path, cleanTarget)

	outReq.URL.Scheme = base.Scheme
	outReq.URL.Host = base.Host
	outReq.URL.Path = fullPath
	outReq.URL.RawPath = ""
	outReq.Host = base.Host

	outReq.Header = rewriteHeaders(inReq.Header, spec.Headers, rctx)
	q := rewriteQuery(inReq.URL.Query(), spec.Query, rctx)
	applyUpstreamAuth(outReq.Header, q, rctx.Upstream)
	outReq.URL.RawQuery = q.Encode()

	return nil
}

func rewritePath(inPath string, spec model.PathRewriteSpec, rctx RewriteContext) string {
	switch strings.ToLower(spec.Mode) {
	case "exact":
		if spec.Target != "" {
			return spec.Target
		}
		return inPath
	case "prefix_strip":
		stripped := strings.TrimPrefix(inPath, spec.StripPrefix)
		if !strings.HasPrefix(stripped, "/") {
			stripped = "/" + stripped
		}
		if spec.Target == "" {
			return stripped
		}
		return joinURLPath(spec.Target, stripped)
	case "template":
		return interpolate(spec.Target, rctx)
	default:
		if spec.Target != "" {
			return interpolate(spec.Target, rctx)
		}
		return inPath
	}
}

func rewriteHeaders(in http.Header, spec model.HeaderRuleSpec, rctx RewriteContext) http.Header {
	out := make(http.Header)

	dropSet := map[string]struct{}{
		"authorization":       {},
		"host":                {},
		"connection":          {},
		"keep-alive":          {},
		"proxy-authenticate":  {},
		"proxy-authorization": {},
		"te":                  {},
		"trailers":            {},
		"transfer-encoding":   {},
		"upgrade":             {},
	}
	for _, connVal := range in.Values("Connection") {
		for _, field := range strings.Split(connVal, ",") {
			if f := strings.ToLower(strings.TrimSpace(field)); f != "" {
				dropSet[f] = struct{}{}
			}
		}
	}
	if rctx.KeyHeader != "" {
		dropSet[strings.ToLower(rctx.KeyHeader)] = struct{}{}
	}
	for _, d := range spec.Drop {
		dropSet[strings.ToLower(d)] = struct{}{}
	}

	allowSet := make(map[string]struct{}, len(spec.Passthrough))
	for _, a := range spec.Passthrough {
		allowSet[strings.ToLower(a)] = struct{}{}
	}

	for k, vals := range in {
		lk := strings.ToLower(k)
		if _, dropped := dropSet[lk]; dropped {
			continue
		}
		if spec.PassthroughAll || hasKey(allowSet, lk) {
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[http.CanonicalHeaderKey(k)] = cp
		}
	}

	for oldK, newK := range spec.Rename {
		if vals := in.Values(oldK); len(vals) > 0 {
			out.Del(oldK)
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[http.CanonicalHeaderKey(newK)] = cp
		}
	}

	for k, v := range rctx.Upstream.DefaultHeaders.Data {
		out.Set(k, interpolate(v, rctx))
	}
	for k, v := range spec.Set {
		out.Set(k, interpolate(v, rctx))
	}
	return out
}

func rewriteQuery(in url.Values, spec model.QueryRuleSpec, rctx RewriteContext) url.Values {
	out := make(url.Values)

	dropSet := make(map[string]struct{}, len(spec.Drop)+1)
	if rctx.KeyQuery != "" {
		dropSet[rctx.KeyQuery] = struct{}{}
	}
	for _, d := range spec.Drop {
		dropSet[d] = struct{}{}
	}

	allowSet := make(map[string]struct{}, len(spec.Passthrough))
	for _, a := range spec.Passthrough {
		allowSet[a] = struct{}{}
	}

	passAll := spec.PassthroughAll || len(spec.Passthrough) == 0

	for k, vals := range in {
		if _, dropped := dropSet[k]; dropped {
			continue
		}
		if passAll || hasKey(allowSet, k) {
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[k] = cp
		}
	}

	for oldK, newK := range spec.Rename {
		if vals, ok := in[oldK]; ok {
			out.Del(oldK)
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[newK] = cp
		}
	}

	for k, v := range rctx.Upstream.DefaultQuery.Data {
		out.Set(k, interpolate(v, rctx))
	}
	for k, v := range spec.Set {
		out.Set(k, interpolate(v, rctx))
	}
	return out
}

func applyUpstreamAuth(h http.Header, q url.Values, u model.Upstream) {
	cfg := u.AuthConfig.Data
	switch strings.ToLower(u.AuthType) {
	case "bearer":
		if cfg.Token != "" {
			h.Set("Authorization", "Bearer "+cfg.Token)
		}
	case "api_key_header":
		name := cfg.HeaderName
		if name == "" {
			name = "X-API-Key"
		}
		if cfg.Token != "" {
			h.Set(name, cfg.Token)
		}
	case "api_key_query":
		name := cfg.QueryName
		if name == "" {
			name = "api_key"
		}
		if cfg.Token != "" {
			q.Set(name, cfg.Token)
		}
	case "basic":
		if cfg.Username != "" || cfg.Password != "" {
			cred := base64.StdEncoding.EncodeToString([]byte(cfg.Username + ":" + cfg.Password))
			h.Set("Authorization", "Basic "+cred)
		}
	}
}

func interpolate(tmpl string, rctx RewriteContext) string {
	if !strings.Contains(tmpl, "${") {
		return tmpl
	}
	// Single-pass replacement prevents second-order template injection (e.g. user param containing ${upstream.token}).
	pairs := make([]string, 0, 2*(len(rctx.Params)+len(rctx.Upstream.AuthConfig.Data.Vars)+3))
	pairs = append(pairs, "${wildcard}", rctx.Wildcard)
	for k, v := range rctx.Params {
		pairs = append(pairs, "${param."+k+"}", v)
	}
	if rctx.Upstream.AuthConfig.Data.Token != "" {
		pairs = append(pairs,
			"${upstream.token}", rctx.Upstream.AuthConfig.Data.Token,
			"${upstream.secret}", rctx.Upstream.AuthConfig.Data.Token,
		)
	}
	for k, v := range rctx.Upstream.AuthConfig.Data.Vars {
		pairs = append(pairs, "${upstream."+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(tmpl)
}

func joinURLPath(a, b string) string {
	aslash := strings.HasSuffix(a, "/")
	bslash := strings.HasPrefix(b, "/")
	switch {
	case aslash && bslash:
		return a + b[1:]
	case !aslash && !bslash:
		if a == "" {
			return "/" + b
		}
		return a + "/" + b
	default:
		return a + b
	}
}

func hasKey(m map[string]struct{}, k string) bool {
	_, ok := m[k]
	return ok
}
