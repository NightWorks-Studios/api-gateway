package billing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"api-gateway/internal/model"
)

type AuthBundle struct {
	Key   model.APIKey    `json:"key"`
	User  model.User      `json:"user"`
	Group model.UserGroup `json:"group"`
}

// HashKey returns the lowercase hex SHA-256 hash of a raw API key.
func HashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIKey creates a new random API key (e.g., gw-xxxx...), its display prefix, and SHA-256 hash.
func GenerateAPIKey(prefix string) (rawKey, keyPrefix, keyHash string, err error) {
	if prefix == "" {
		prefix = "gw-"
	}
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	rawKey = prefix + hex.EncodeToString(buf)
	if len(rawKey) > 12 {
		keyPrefix = rawKey[:12]
	} else {
		keyPrefix = rawKey
	}
	keyHash = HashKey(rawKey)
	return rawKey, keyPrefix, keyHash, nil
}

// ExtractAPIKey reads the client gateway key from configured header, Bearer Authorization, or query param.
func ExtractAPIKey(r *http.Request, headerName, queryName string) string {
	if headerName != "" {
		if v := strings.TrimSpace(r.Header.Get(headerName)); v != "" {
			return v
		}
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if queryName != "" {
		if v := strings.TrimSpace(r.URL.Query().Get(queryName)); v != "" {
			return v
		}
	}
	return ""
}

// ClientIP extracts the client IP from RemoteAddr (safe default; does not trust spoofable proxy headers).
func ClientIP(r *http.Request) string {
	return ClientIPWithTrusted(r, nil)
}

// ClientIPWithTrusted trusts X-Forwarded-For / X-Real-IP ONLY when RemoteAddr belongs to trustedProxies.
// It walks X-Forwarded-For from right to left, skipping trusted proxy hops to prevent client-side spoofing.
func ClientIPWithTrusted(r *http.Request, trustedProxies []string) string {
	remoteHost := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(remoteHost); err == nil {
		remoteHost = host
	}
	if addr, err := netip.ParseAddr(remoteHost); err == nil {
		remoteHost = addr.Unmap().String()
	}
	if len(trustedProxies) > 0 && isIPAllowed(remoteHost, trustedProxies) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				addr, err := netip.ParseAddr(cand)
				if err != nil {
					continue
				}
				unmapped := addr.Unmap().String()
				if !isIPAllowed(unmapped, trustedProxies) {
					return unmapped
				}
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if addr, err := netip.ParseAddr(xri); err == nil {
				return addr.Unmap().String()
			}
		}
	}
	return remoteHost
}

func isIPAllowed(clientIP string, whitelist []string) bool {
	if len(whitelist) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(clientIP)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, entry := range whitelist {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if prefix, err := netip.ParsePrefix(entry); err == nil && prefix.Contains(addr) {
				return true
			}
		} else if allowed, err := netip.ParseAddr(entry); err == nil && allowed.Unmap() == addr {
			return true
		}
	}
	return false
}

func isRouteAllowed(routeID uint, allowed []uint) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, id := range allowed {
		if id == routeID {
			return true
		}
	}
	return false
}

func (s *Service) lookupAuth(ctx context.Context, rawKey string) (*AuthBundle, error) {
	hash := HashKey(rawKey)
	cacheKey := "auth:key:" + hash

	if s.store != nil && s.store.Cache != nil {
		if raw, ok, err := s.store.Cache.Get(ctx, cacheKey); err == nil && ok {
			var b AuthBundle
			if err := json.Unmarshal(raw, &b); err == nil {
				return &b, nil
			}
		}
	}

	var key model.APIKey
	if err := s.db.WithContext(ctx).Where("key_hash = ?", hash).First(&key).Error; err != nil {
		return nil, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).First(&user, key.UserID).Error; err != nil {
		return nil, err
	}
	var group model.UserGroup
	if err := s.db.WithContext(ctx).First(&group, user.GroupID).Error; err != nil {
		group = model.UserGroup{ID: user.GroupID, Name: "default", DiscountRate: 10000, DefaultRPM: 60}
	}

	bundle := &AuthBundle{Key: key, User: user, Group: group}
	if s.store != nil && s.store.Cache != nil {
		if raw, err := json.Marshal(bundle); err == nil {
			_ = s.store.Cache.Set(ctx, cacheKey, raw, 30*time.Second)
		}
	}
	return bundle, nil
}
