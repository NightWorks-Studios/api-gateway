package store

import (
	"context"
	"time"
)

// CacheStore abstracts key/user metadata caching (memory for single-node, Redis for cluster).
type CacheStore interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}

// RateLimiter enforces per-key / per-route RPM & QPS limits.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, error)
}

// QuotaGuard coordinates atomic balance & per-key quota pre-deduction, refunds, and credits under concurrency.
type QuotaGuard interface {
	Reserve(ctx context.Context, userID uint, amount int64, loader func(ctx context.Context, userID uint) (int64, error)) (bool, error)
	Refund(ctx context.Context, userID uint, amount int64) error
	Credit(ctx context.Context, userID uint, delta int64) error
	SetBalance(ctx context.Context, userID uint, balance int64) error
	ReserveKey(ctx context.Context, keyID uint, limit int64, amount int64, loader func(ctx context.Context, keyID uint) (int64, error)) (bool, error)
	RefundKey(ctx context.Context, keyID uint, amount int64) error
}

// EventBus broadcasts config reload events (in-process callback or Redis Pub/Sub).
type EventBus interface {
	Publish(ctx context.Context, topic string, payload string) error
	Subscribe(ctx context.Context, topic string, handler func(payload string)) error
}

// Bundle groups all pluggable runtime state components.
type Bundle struct {
	Cache   CacheStore
	Limiter RateLimiter
	Quota   QuotaGuard
	Bus     EventBus
}
