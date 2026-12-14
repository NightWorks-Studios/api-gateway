package billing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"api-gateway/internal/store/memory"
)

func TestClientIPWithTrustedSpoofing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://gw.local/test", nil)
	req.RemoteAddr = "203.0.113.5:54321"
	req.Header.Set("X-Forwarded-For", "198.51.100.9")
	req.Header.Set("X-Real-IP", "198.51.100.10")

	// Untrusted proxy: must ignore spoofed headers
	if got := ClientIPWithTrusted(req, nil); got != "203.0.113.5" {
		t.Fatalf("untrusted remote should return RemoteAddr, got %s", got)
	}
	if got := ClientIPWithTrusted(req, []string{"10.0.0.0/8"}); got != "203.0.113.5" {
		t.Fatalf("non-matching trusted CIDR should ignore XFF, got %s", got)
	}

	// Trusted proxy: should honor rightmost non-trusted IP in X-Forwarded-For
	reqProxy := httptest.NewRequest(http.MethodGet, "http://gw.local/test", nil)
	reqProxy.RemoteAddr = "10.1.2.3:4444"
	reqProxy.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.9, 10.1.2.3")
	if got := ClientIPWithTrusted(reqProxy, []string{"10.0.0.0/8"}); got != "198.51.100.9" {
		t.Fatalf("trusted proxy should return rightmost non-trusted XFF IP, got %s", got)
	}

	// IPv4-mapped IPv6 remote and whitelist matching
	reqV6Mapped := httptest.NewRequest(http.MethodGet, "http://gw.local/test", nil)
	reqV6Mapped.RemoteAddr = "[::ffff:10.1.2.3]:4444"
	reqV6Mapped.Header.Set("X-Forwarded-For", "::ffff:198.51.100.9")
	if got := ClientIPWithTrusted(reqV6Mapped, []string{"10.0.0.0/8"}); got != "198.51.100.9" {
		t.Fatalf("ipv4-mapped ipv6 should unmap properly, got %s", got)
	}
	if !isIPAllowed("::ffff:127.0.0.1", []string{"127.0.0.1"}) {
		t.Fatalf("ipv4-mapped ipv6 should match ipv4 whitelist entry")
	}
}

func TestAtomicKeyQuotaAndCredit(t *testing.T) {
	b := memory.NewBundle()
	ctx := context.Background()

	// Concurrent ReserveKey against limit=500 with amount=100: at most 5 must succeed
	var okCount int64
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := b.Quota.ReserveKey(ctx, 42, 500, 100, func(context.Context, uint) (int64, error) {
				return 0, nil
			})
			if err != nil {
				t.Errorf("ReserveKey error: %v", err)
				return
			}
			if ok {
				atomic.AddInt64(&okCount, 1)
			}
		}()
	}
	wg.Wait()
	if okCount != 5 {
		t.Fatalf("expected exactly 5 ReserveKey successes, got %d", okCount)
	}

	// Refund 100 should allow 1 more
	if err := b.Quota.RefundKey(ctx, 42, 100); err != nil {
		t.Fatalf("RefundKey error: %v", err)
	}
	ok, err := b.Quota.ReserveKey(ctx, 42, 500, 100, func(context.Context, uint) (int64, error) {
		return 0, nil
	})
	if err != nil || !ok {
		t.Fatalf("expected ReserveKey to succeed after refund, ok=%v err=%v", ok, err)
	}

	// Credit should add atomically without overwriting existing reservations
	_ = b.Quota.SetBalance(ctx, 7, 1000)
	_, _ = b.Quota.Reserve(ctx, 7, 300, func(context.Context, uint) (int64, error) { return 1000, nil })
	_ = b.Quota.Credit(ctx, 7, 500) // expected balance: 1000 - 300 + 500 = 1200
	ok, err = b.Quota.Reserve(ctx, 7, 1200, func(context.Context, uint) (int64, error) { return 0, nil })
	if err != nil || !ok {
		t.Fatalf("expected atomic balance 1200 after Credit, got ok=%v err=%v", ok, err)
	}
	// Next reserve of 1 must fail (balance is now 0)
	ok, _ = b.Quota.Reserve(ctx, 7, 1, func(context.Context, uint) (int64, error) { return 0, nil })
	if ok {
		t.Fatalf("expected balance exhausted after reserving full 1200")
	}
}
