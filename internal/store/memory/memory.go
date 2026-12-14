package memory

import (
	"context"
	"sync"
	"time"

	"api-gateway/internal/store"
)

const (
	maxCacheEntries        = 10000
	maxLimiterKeysPerShard = 4096
)

func NewBundle() *store.Bundle {
	return &store.Bundle{
		Cache:   NewCache(),
		Limiter: NewRateLimiter(),
		Quota:   NewQuotaGuard(),
		Bus:     NewEventBus(),
	}
}

type cacheItem struct {
	val       []byte
	expiresAt time.Time
}

type Cache struct {
	mu    sync.RWMutex
	items map[string]cacheItem
}

func NewCache() *Cache {
	c := &Cache{items: make(map[string]cacheItem)}
	go c.evictLoop()
	return c
}

func (c *Cache) evictLoop() {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		c.mu.Lock()
		for k, it := range c.items {
			if !it.expiresAt.IsZero() && now.After(it.expiresAt) {
				delete(c.items, k)
			}
		}
		c.mu.Unlock()
	}
}

func (c *Cache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.RLock()
	it, ok := c.items[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false, nil
	}
	if !it.expiresAt.IsZero() && time.Now().After(it.expiresAt) {
		c.mu.Lock()
		delete(c.items, key)
		c.mu.Unlock()
		return nil, false, nil
	}
	cp := make([]byte, len(it.val))
	copy(cp, it.val)
	return cp, true, nil
}

func (c *Cache) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	cp := make([]byte, len(value))
	copy(cp, value)
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	c.mu.Lock()
	if len(c.items) >= maxCacheEntries {
		now := time.Now()
		for k, it := range c.items {
			if !it.expiresAt.IsZero() && now.After(it.expiresAt) {
				delete(c.items, k)
			}
		}
		// If still at capacity, evict an arbitrary subset to bound memory.
		if len(c.items) >= maxCacheEntries {
			evicted := 0
			for k := range c.items {
				delete(c.items, k)
				evicted++
				if evicted >= 256 {
					break
				}
			}
		}
	}
	c.items[key] = cacheItem{val: cp, expiresAt: exp}
	c.mu.Unlock()
	return nil
}

func (c *Cache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
	return nil
}

type rlEntry struct {
	timestamps []int64
	expiresAt  int64
}

type RateLimiter struct {
	shards [32]struct {
		mu      sync.Mutex
		windows map[string]*rlEntry
	}
}

func NewRateLimiter() *RateLimiter {
	rl := &RateLimiter{}
	for i := range rl.shards {
		rl.shards[i].windows = make(map[string]*rlEntry)
	}
	go rl.evictLoop()
	return rl
}

func (rl *RateLimiter) evictLoop() {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now().UnixNano()
		for i := range rl.shards {
			s := &rl.shards[i]
			s.mu.Lock()
			for k, e := range s.windows {
				if e.expiresAt <= now {
					delete(s.windows, k)
				}
			}
			s.mu.Unlock()
		}
	}
}

func (rl *RateLimiter) shardFor(key string) int {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return int(h % uint32(len(rl.shards)))
}

func (rl *RateLimiter) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	s := &rl.shards[rl.shardFor(key)]
	now := time.Now().UnixNano()
	cutoff := now - window.Nanoseconds()

	s.mu.Lock()
	defer s.mu.Unlock()

	entry, exists := s.windows[key]
	if !exists {
		if len(s.windows) >= maxLimiterKeysPerShard {
			for k, e := range s.windows {
				if e.expiresAt <= now {
					delete(s.windows, k)
				}
			}
			// Hard cap to prevent unbounded memory growth (OOM DoS) under high-cardinality attacks.
			if len(s.windows) >= maxLimiterKeysPerShard {
				evicted := 0
				for k := range s.windows {
					delete(s.windows, k)
					evicted++
					if evicted >= 256 {
						break
					}
				}
			}
		}
		entry = &rlEntry{}
		s.windows[key] = entry
	}

	ts := entry.timestamps
	keep := ts[:0]
	for _, t := range ts {
		if t > cutoff {
			keep = append(keep, t)
		}
	}
	if len(keep) >= limit {
		entry.timestamps = keep
		entry.expiresAt = now + window.Nanoseconds()
		return false, nil
	}
	keep = append(keep, now)
	entry.timestamps = keep
	entry.expiresAt = now + window.Nanoseconds()
	return true, nil
}

type QuotaGuard struct {
	shards [64]struct {
		mu       sync.Mutex
		balances map[uint]int64
		keyUsed  map[uint]int64
	}
}

func NewQuotaGuard() *QuotaGuard {
	qg := &QuotaGuard{}
	for i := range qg.shards {
		qg.shards[i].balances = make(map[uint]int64)
		qg.shards[i].keyUsed = make(map[uint]int64)
	}
	return qg
}

func (qg *QuotaGuard) Reserve(ctx context.Context, userID uint, amount int64, loader func(ctx context.Context, userID uint) (int64, error)) (bool, error) {
	if amount <= 0 {
		return true, nil
	}
	s := &qg.shards[userID%uint(len(qg.shards))]
	s.mu.Lock()
	defer s.mu.Unlock()

	bal, ok := s.balances[userID]
	if !ok {
		loaded, err := loader(ctx, userID)
		if err != nil {
			return false, err
		}
		bal = loaded
		s.balances[userID] = bal
	}
	if bal < amount {
		return false, nil
	}
	s.balances[userID] = bal - amount
	return true, nil
}

func (qg *QuotaGuard) Refund(_ context.Context, userID uint, amount int64) error {
	if amount <= 0 {
		return nil
	}
	s := &qg.shards[userID%uint(len(qg.shards))]
	s.mu.Lock()
	if bal, ok := s.balances[userID]; ok {
		s.balances[userID] = bal + amount
	}
	s.mu.Unlock()
	return nil
}

// Credit atomically adds delta (positive or negative) to an already-loaded user balance without overwriting in-flight deductions.
func (qg *QuotaGuard) Credit(_ context.Context, userID uint, delta int64) error {
	if delta == 0 {
		return nil
	}
	s := &qg.shards[userID%uint(len(qg.shards))]
	s.mu.Lock()
	if bal, ok := s.balances[userID]; ok {
		s.balances[userID] = bal + delta
	}
	s.mu.Unlock()
	return nil
}

func (qg *QuotaGuard) SetBalance(_ context.Context, userID uint, balance int64) error {
	s := &qg.shards[userID%uint(len(qg.shards))]
	s.mu.Lock()
	s.balances[userID] = balance
	s.mu.Unlock()
	return nil
}

// ReserveKey atomically enforces an API key's QuotaLimit under concurrency.
func (qg *QuotaGuard) ReserveKey(ctx context.Context, keyID uint, limit int64, amount int64, loader func(ctx context.Context, keyID uint) (int64, error)) (bool, error) {
	if limit < 0 || amount <= 0 {
		return true, nil
	}
	s := &qg.shards[keyID%uint(len(qg.shards))]
	s.mu.Lock()
	defer s.mu.Unlock()

	used, ok := s.keyUsed[keyID]
	if !ok {
		loaded, err := loader(ctx, keyID)
		if err != nil {
			return false, err
		}
		used = loaded
		s.keyUsed[keyID] = used
	}
	if used+amount > limit {
		return false, nil
	}
	s.keyUsed[keyID] = used + amount
	return true, nil
}

func (qg *QuotaGuard) RefundKey(_ context.Context, keyID uint, amount int64) error {
	if amount <= 0 {
		return nil
	}
	s := &qg.shards[keyID%uint(len(qg.shards))]
	s.mu.Lock()
	if used, ok := s.keyUsed[keyID]; ok {
		next := used - amount
		if next < 0 {
			next = 0
		}
		s.keyUsed[keyID] = next
	}
	s.mu.Unlock()
	return nil
}

type EventBus struct {
	mu       sync.RWMutex
	handlers map[string][]func(string)
}

func NewEventBus() *EventBus {
	return &EventBus{handlers: make(map[string][]func(string))}
}

func (b *EventBus) Publish(_ context.Context, topic string, payload string) error {
	b.mu.RLock()
	hs := append([]func(string){}, b.handlers[topic]...)
	b.mu.RUnlock()
	for _, h := range hs {
		h(payload)
	}
	return nil
}

func (b *EventBus) Subscribe(_ context.Context, topic string, handler func(payload string)) error {
	b.mu.Lock()
	b.handlers[topic] = append(b.handlers[topic], handler)
	b.mu.Unlock()
	return nil
}
