package gateway

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"strings"
	"time"

	"api-gateway/internal/config"
	"api-gateway/internal/model"
	"api-gateway/internal/store"

	"github.com/tidwall/gjson"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type multiReadCloser struct {
	io.Reader
	io.Closer
}

type BillingResult struct {
	Route          model.Route
	Binding        CompiledBinding
	UpstreamStatus int
	GatewayStatus  int
	Charged        bool
	ChargeAmount   int64
	Latency        time.Duration
	Err            error
}

type OnRequestDone func(ctx context.Context, r *http.Request, res BillingResult)

// Engine is the core HTTP data-plane handler.
type Engine struct {
	cfg         config.GatewayConfig
	snapshots   *SnapshotManager
	selector    *Selector
	transport   *http.Transport
	guard       Guard
	rateLimiter store.RateLimiter
	onDone      OnRequestDone
}

// IsBlockedUpstreamHost rejects cloud metadata hostnames and link-local IPs to prevent SSRF.
func IsBlockedUpstreamHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return true
	}
	switch h {
	case "metadata.google.internal", "metadata.goog", "metadata", "100.100.100.200":
		return true
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		unmapped := addr.Unmap()
		if unmapped.IsLinkLocalUnicast() || unmapped.IsLinkLocalMulticast() {
			return true
		}
		if unmapped.String() == "fd00:ec2::254" || unmapped.String() == "100.100.100.200" {
			return true
		}
	}
	return false
}

// SafeDialContext wraps a net.Dialer to block dialing cloud metadata / link-local destinations.
func SafeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if IsBlockedUpstreamHost(host) {
			return nil, fmt.Errorf("blocked upstream target host: %s", host)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP resolved for host: %s", host)
		}
		for _, ipAddr := range ips {
			if parsed, ok := netip.AddrFromSlice(ipAddr.IP); ok {
				unmapped := parsed.Unmap()
				if IsBlockedUpstreamHost(unmapped.String()) {
					return nil, fmt.Errorf("blocked upstream target IP: %s", unmapped.String())
				}
			}
		}
		var lastErr error
		for _, ipAddr := range ips {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func NewEngine(cfg config.GatewayConfig, snapshots *SnapshotManager, onDone OnRequestDone) *Engine {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		DialContext:         SafeDialContext(dialer),
		MaxIdleConns:        256,
		MaxIdleConnsPerHost: 64,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Engine{
		cfg:       cfg,
		snapshots: snapshots,
		selector:  NewSelector(30 * time.Second),
		transport: tr,
		onDone:    onDone,
	}
}

func (e *Engine) SetGuard(g Guard) {
	e.guard = g
}

func (e *Engine) SetRateLimiter(rl store.RateLimiter) {
	e.rateLimiter = rl
}

func (e *Engine) allowUpstream(ctx context.Context, up model.Upstream) bool {
	if e.rateLimiter == nil {
		return true
	}
	if up.RateLimitQPS > 0 {
		ok, err := e.rateLimiter.Allow(ctx, fmt.Sprintf("rl:upstream:%d:qps", up.ID), up.RateLimitQPS, time.Second)
		if err == nil {
			if !ok {
				return false
			}
		}
	}
	if up.RateLimitRPM > 0 {
		ok, err := e.rateLimiter.Allow(ctx, fmt.Sprintf("rl:upstream:%d:rpm", up.ID), up.RateLimitRPM, time.Minute)
		if err == nil {
			if !ok {
				return false
			}
		}
	}
	if up.RateLimitRPD > 0 {
		ok, err := e.rateLimiter.Allow(ctx, fmt.Sprintf("rl:upstream:%d:rpd", up.ID), up.RateLimitRPD, 24*time.Hour)
		if err == nil {
			if !ok {
				return false
			}
		}
	}
	return true
}

func (e *Engine) selectBindingWithLimit(ctx context.Context, bindings []CompiledBinding) (CompiledBinding, bool, bool) {
	remaining := bindings
	rateLimited := false
	for len(remaining) > 0 {
		b, ok := e.selector.Select(remaining)
		if !ok {
			break
		}
		if e.allowUpstream(ctx, b.Upstream) {
			return b, true, false
		}
		rateLimited = true
		next := make([]CompiledBinding, 0, len(remaining)-1)
		for _, cand := range remaining {
			if cand.Upstream.ID != b.Upstream.ID {
				next = append(next, cand)
			}
		}
		remaining = next
	}
	return CompiledBinding{}, false, rateLimited
}

func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	snap := e.snapshots.Current()
	match, ok := snap.Matcher.Match(r.Method, r.URL.Path)
	if !ok {
		writeJSONError(w, http.StatusNotFound, "route not found")
		return
	}

	var decision *AccessDecision
	if e.guard != nil {
		var err error
		decision, err = e.guard.BeforeProxy(r.Context(), r, match.Compiled.Route)
		if err != nil {
			var ge *GuardError
			if errors.As(err, &ge) {
				writeJSONError(w, ge.Status, ge.Message)
			} else {
				writeJSONError(w, http.StatusInternalServerError, "access control failed")
			}
			return
		}
		if decision != nil && decision.RequestID != "" {
			w.Header().Set("X-Request-ID", decision.RequestID)
		}
	}

	binding, ok, rateLimited := e.selectBindingWithLimit(r.Context(), match.Compiled.Bindings)
	if !ok {
		status := http.StatusBadGateway
		msg := "no healthy upstream available"
		if rateLimited {
			status = http.StatusTooManyRequests
			msg = "upstream rate limit exceeded"
		}
		res := BillingResult{
			Route:         match.Compiled.Route,
			GatewayStatus: status,
			Latency:       time.Since(start),
			Err:           errors.New(msg),
		}
		if e.guard != nil {
			e.guard.AfterProxy(r.Context(), r, decision, res)
		}
		writeJSONError(w, status, msg)
		return
	}

	timeoutMs := binding.Upstream.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = e.cfg.DefaultTimeoutMs
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	req := r.WithContext(ctx)

	result := BillingResult{
		Route:   match.Compiled.Route,
		Binding: binding,
	}

	var rewriteErr error
	rp := &httputil.ReverseProxy{
		Transport: roundTripperFunc(func(outReq *http.Request) (*http.Response, error) {
			if rewriteErr != nil {
				return nil, rewriteErr
			}
			return e.transport.RoundTrip(outReq)
		}),
		Rewrite: func(pr *httputil.ProxyRequest) {
			err := RewriteRequest(pr.Out, pr.In, binding.Binding.TransformSpec.Data, RewriteContext{
				Params:    match.Params,
				Wildcard:  match.Wildcard,
				Upstream:  binding.Upstream,
				KeyHeader: e.cfg.KeyHeader,
				KeyQuery:  e.cfg.KeyQuery,
			})
			if err != nil {
				rewriteErr = err
				result.Err = err
				return
			}
			// Request uncompressed response when JSON body inspection is needed for billing.
			bspec := match.Compiled.Route.BillingSpec.Data
			if strings.EqualFold(bspec.Mode, "per_success") && bspec.ChargeCondition.JSONMatch != nil && bspec.ChargeCondition.JSONMatch.Path != "" {
				pr.Out.Header.Set("Accept-Encoding", "identity")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			result.UpstreamStatus = resp.StatusCode
			result.GatewayStatus = resp.StatusCode
			if resp.StatusCode >= 500 {
				e.selector.RecordFailure(binding.Upstream.ID, binding.Upstream.CBFailThreshold)
			} else {
				e.selector.RecordSuccess(binding.Upstream.ID)
			}

			spec := match.Compiled.Route.BillingSpec.Data
			charged, err := EvaluateCharge(spec, resp, e.cfg.MaxInspectBytes)
			if err != nil {
				return err
			}
			result.Charged = charged
			if charged {
				if decision != nil && decision.ReservedMicro > 0 {
					result.ChargeAmount = decision.ReservedMicro
				} else {
					result.ChargeAmount = spec.PriceMicro
				}
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, err error) {
			if rewriteErr != nil {
				result.Err = rewriteErr
				result.GatewayStatus = http.StatusBadRequest
				writeJSONError(rw, http.StatusBadRequest, "invalid request path or upstream")
				return
			}
			e.selector.RecordFailure(binding.Upstream.ID, binding.Upstream.CBFailThreshold)
			result.Err = err
			result.GatewayStatus = http.StatusBadGateway
			writeJSONError(rw, http.StatusBadGateway, "upstream request failed")
		},
	}

	rp.ServeHTTP(w, req)
	result.Latency = time.Since(start)
	afterCtx := context.WithoutCancel(r.Context())
	if e.guard != nil {
		e.guard.AfterProxy(afterCtx, r, decision, result)
	}
	if e.onDone != nil {
		e.onDone(afterCtx, r, result)
	}
}

// EvaluateCharge determines whether a response satisfies BillingSpec charge conditions.
func EvaluateCharge(spec model.BillingSpec, resp *http.Response, defaultMaxBytes int64) (bool, error) {
	mode := strings.ToLower(strings.TrimSpace(spec.Mode))
	if mode == "" || mode == "free" || spec.PriceMicro <= 0 {
		return false, nil
	}
	if mode == "per_call" {
		return true, nil
	}

	statuses := spec.ChargeCondition.HTTPStatus
	if len(statuses) == 0 {
		statuses = []int{http.StatusOK}
	}
	statusOK := false
	for _, s := range statuses {
		if resp.StatusCode == s {
			statusOK = true
			break
		}
	}
	if !statusOK {
		return false, nil
	}

	jm := spec.ChargeCondition.JSONMatch
	if jm == nil || jm.Path == "" {
		return true, nil
	}

	maxBytes := spec.MaxInspectBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}

	origBody := resp.Body
	prefix, err := io.ReadAll(io.LimitReader(origBody, maxBytes+1))
	if err != nil {
		_ = origBody.Close()
		return false, err
	}
	// Reconstruct full body without truncating responses larger than maxBytes.
	if int64(len(prefix)) > maxBytes {
		resp.Body = &multiReadCloser{
			Reader: io.MultiReader(bytes.NewReader(prefix), origBody),
			Closer: origBody,
		}
		return false, nil
	}
	_ = origBody.Close()
	resp.Body = io.NopCloser(bytes.NewReader(prefix))

	inspectBytes := prefix
	if strings.EqualFold(strings.TrimSpace(resp.Header.Get("Content-Encoding")), "gzip") {
		if gr, err := gzip.NewReader(bytes.NewReader(prefix)); err == nil {
			decompressed, derr := io.ReadAll(io.LimitReader(gr, maxBytes+1))
			_ = gr.Close()
			if derr == nil && int64(len(decompressed)) <= maxBytes {
				inspectBytes = decompressed
			}
		}
	}

	val := gjson.GetBytes(inspectBytes, jm.Path)
	switch jm.Operator {
	case "exists":
		return val.Exists(), nil
	case "ne":
		return val.Exists() && fmt.Sprintf("%v", val.Value()) != fmt.Sprintf("%v", jm.Value), nil
	default:
		return val.Exists() && fmt.Sprintf("%v", val.Value()) == fmt.Sprintf("%v", jm.Value), nil
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": msg,
	})
}
