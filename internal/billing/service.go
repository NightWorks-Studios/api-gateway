package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"api-gateway/internal/config"
	"api-gateway/internal/gateway"
	"api-gateway/internal/model"
	"api-gateway/internal/store"

	"gorm.io/gorm"
)

type settleEvent struct {
	log          model.UsageLog
	userID       uint
	apiKeyID     uint
	chargeAmount int64
}

// Service implements gateway.Guard and asynchronously persists usage logs and balance deductions.
type Service struct {
	db    *gorm.DB
	store *store.Bundle
	cfg   config.GatewayConfig

	ch     chan settleEvent
	stopCh chan struct{}
	wg     sync.WaitGroup
	once   sync.Once
}

func NewService(db *gorm.DB, st *store.Bundle, cfg config.GatewayConfig) *Service {
	s := &Service{
		db:     db,
		store:  st,
		cfg:    cfg,
		ch:     make(chan settleEvent, 4096),
		stopCh: make(chan struct{}),
	}
	s.wg.Add(1)
	go s.runWorker()
	return s
}

// Close flushes all pending usage logs and balance updates before returning.
func (s *Service) Close() {
	s.once.Do(func() {
		close(s.stopCh)
		s.wg.Wait()
	})
}

func EffectivePrice(spec model.BillingSpec, discountRate int) int64 {
	if spec.Mode == "" || spec.Mode == "free" || spec.PriceMicro <= 0 {
		return 0
	}
	if discountRate <= 0 {
		discountRate = 10000
	}
	price := spec.PriceMicro * int64(discountRate) / 10000
	if price < 0 {
		return 0
	}
	return price
}

func (s *Service) BeforeProxy(ctx context.Context, r *http.Request, route model.Route) (*gateway.AccessDecision, error) {
	clientIP := ClientIPWithTrusted(r, s.cfg.TrustedProxies)
	dec := &gateway.AccessDecision{
		RequestID:    newRequestID(),
		ClientIP:     clientIP,
		DiscountRate: 10000,
	}

	rawKey := ExtractAPIKey(r, s.cfg.KeyHeader, s.cfg.KeyQuery)
	if !route.RequireAuth {
		if rawKey == "" {
			if err := s.checkRateLimit(ctx, fmt.Sprintf("rl:route:%d:ip:%s", route.ID, clientIP), route.RateLimitQPS, route.RateLimitRPM, route.RateLimitRPD); err != nil {
				return nil, err
			}
			return dec, nil
		}
	}

	if rawKey == "" {
		return nil, &gateway.GuardError{Status: http.StatusUnauthorized, Message: "missing api key"}
	}

	bundle, err := s.lookupAuth(ctx, rawKey)
	if err != nil {
		return nil, &gateway.GuardError{Status: http.StatusUnauthorized, Message: "invalid api key"}
	}

	if bundle.Key.Status != model.StatusEnabled {
		return nil, &gateway.GuardError{Status: http.StatusUnauthorized, Message: "api key disabled"}
	}
	if bundle.Key.ExpiresAt != nil && time.Now().After(*bundle.Key.ExpiresAt) {
		return nil, &gateway.GuardError{Status: http.StatusUnauthorized, Message: "api key expired"}
	}
	if bundle.User.Status != model.StatusEnabled {
		return nil, &gateway.GuardError{Status: http.StatusForbidden, Message: "user account disabled"}
	}
	if !isRouteAllowed(route.ID, bundle.Key.AllowedRoutes.Data) {
		return nil, &gateway.GuardError{Status: http.StatusForbidden, Message: "api key not allowed for this route"}
	}
	if !isIPAllowed(clientIP, bundle.Key.IPWhitelist.Data) {
		return nil, &gateway.GuardError{Status: http.StatusForbidden, Message: "client ip not in whitelist"}
	}

	// 1) Route + Group per-user rate limit (prevents multi-key bypass)
	rQPS, rRPM, rRPD := route.RateLimitQPS, route.RateLimitRPM, route.RateLimitRPD
	if route.GroupLimits.Data != nil {
		if gRule, ok := route.GroupLimits.Data[strconv.FormatUint(uint64(bundle.User.GroupID), 10)]; ok {
			if gRule.QPS > 0 {
				rQPS = gRule.QPS
			}
			if gRule.RPM > 0 {
				rRPM = gRule.RPM
			}
			if gRule.RPD > 0 {
				rRPD = gRule.RPD
			}
		}
	}
	if err := s.checkRateLimit(ctx, fmt.Sprintf("rl:route:%d:user:%d", route.ID, bundle.User.ID), rQPS, rRPM, rRPD); err != nil {
		return nil, err
	}

	// 2) Explicit per-key rate limit (optional stricter cap for sub-keys)
	if err := s.checkRateLimit(ctx, fmt.Sprintf("rl:key:%d", bundle.Key.ID), bundle.Key.RateLimitQPS, bundle.Key.RateLimitRPM, bundle.Key.RateLimitRPD); err != nil {
		return nil, err
	}

	cost := EffectivePrice(route.BillingSpec.Data, bundle.Group.DiscountRate)
	if cost > 0 {
		keyReserved := false
		if bundle.Key.QuotaLimit >= 0 {
			if s.store != nil && s.store.Quota != nil {
				ok, err := s.store.Quota.ReserveKey(ctx, bundle.Key.ID, bundle.Key.QuotaLimit, cost, s.loadKeyQuotaUsed)
				if err != nil {
					return nil, &gateway.GuardError{Status: http.StatusInternalServerError, Message: "key quota check failed"}
				}
				if !ok {
					return nil, &gateway.GuardError{Status: http.StatusPaymentRequired, Message: "api key quota exceeded"}
				}
				keyReserved = true
			} else if bundle.Key.QuotaUsed+cost > bundle.Key.QuotaLimit {
				return nil, &gateway.GuardError{Status: http.StatusPaymentRequired, Message: "api key quota exceeded"}
			}
		}
		if s.store != nil && s.store.Quota != nil {
			ok, err := s.store.Quota.Reserve(ctx, bundle.User.ID, cost, s.loadUserBalance)
			if err != nil {
				if keyReserved {
					_ = s.store.Quota.RefundKey(ctx, bundle.Key.ID, cost)
				}
				return nil, &gateway.GuardError{Status: http.StatusInternalServerError, Message: "quota check failed"}
			}
			if !ok {
				if keyReserved {
					_ = s.store.Quota.RefundKey(ctx, bundle.Key.ID, cost)
				}
				return nil, &gateway.GuardError{Status: http.StatusPaymentRequired, Message: "insufficient balance"}
			}
		}
	}

	dec.UserID = bundle.User.ID
	dec.APIKeyID = bundle.Key.ID
	dec.ReservedMicro = cost
	dec.DiscountRate = bundle.Group.DiscountRate
	return dec, nil
}

func (s *Service) AfterProxy(ctx context.Context, r *http.Request, dec *gateway.AccessDecision, res gateway.BillingResult) {
	if dec == nil {
		return
	}

	var chargedAmt int64
	if res.Charged && dec.ReservedMicro > 0 {
		chargedAmt = dec.ReservedMicro
	} else if dec.ReservedMicro > 0 && s.store != nil && s.store.Quota != nil {
		_ = s.store.Quota.Refund(ctx, dec.UserID, dec.ReservedMicro)
		if dec.APIKeyID > 0 {
			_ = s.store.Quota.RefundKey(ctx, dec.APIKeyID, dec.ReservedMicro)
		}
	}

	var errMsg string
	if res.Err != nil {
		errMsg = res.Err.Error()
		if len(errMsg) > 500 {
			errMsg = errMsg[:500]
		}
	}

	ev := settleEvent{
		log: model.UsageLog{
			RequestID:      dec.RequestID,
			UserID:         dec.UserID,
			APIKeyID:       dec.APIKeyID,
			RouteID:        res.Route.ID,
			UpstreamID:     res.Binding.Upstream.ID,
			BindingID:      res.Binding.Binding.ID,
			Method:         r.Method,
			RequestPath:    r.URL.Path,
			UpstreamStatus: res.UpstreamStatus,
			GatewayStatus:  res.GatewayStatus,
			Charged:        chargedAmt > 0,
			ChargeAmount:   chargedAmt,
			CostAmount:     res.Binding.Binding.CostPrice,
			LatencyMs:      res.Latency.Milliseconds(),
			ClientIP:       dec.ClientIP,
			ErrorMessage:   errMsg,
			CreatedAt:      time.Now(),
		},
		userID:       dec.UserID,
		apiKeyID:     dec.APIKeyID,
		chargeAmount: chargedAmt,
	}

	select {
	case s.ch <- ev:
	default:
		// Channel full: flush synchronously to avoid losing billing data
		s.flushBatch([]settleEvent{ev})
	}
}

func (s *Service) checkRateLimit(ctx context.Context, prefix string, qps, rpm, rpd int) error {
	if s.store == nil || s.store.Limiter == nil {
		return nil
	}
	if qps > 0 {
		ok, err := s.store.Limiter.Allow(ctx, prefix+":qps", qps, time.Second)
		if err != nil || !ok {
			return &gateway.GuardError{Status: http.StatusTooManyRequests, Message: "rate limit exceeded (qps)"}
		}
	}
	if rpm > 0 {
		ok, err := s.store.Limiter.Allow(ctx, prefix+":rpm", rpm, time.Minute)
		if err != nil || !ok {
			return &gateway.GuardError{Status: http.StatusTooManyRequests, Message: "rate limit exceeded (rpm)"}
		}
	}
	if rpd > 0 {
		ok, err := s.store.Limiter.Allow(ctx, prefix+":rpd", rpd, 24*time.Hour)
		if err != nil || !ok {
			return &gateway.GuardError{Status: http.StatusTooManyRequests, Message: "rate limit exceeded (rpd)"}
		}
	}
	return nil
}

func (s *Service) loadUserBalance(ctx context.Context, userID uint) (int64, error) {
	var u model.User
	if err := s.db.WithContext(ctx).Select("balance").First(&u, userID).Error; err != nil {
		return 0, err
	}
	return u.Balance, nil
}

func (s *Service) loadKeyQuotaUsed(ctx context.Context, keyID uint) (int64, error) {
	var k model.APIKey
	if err := s.db.WithContext(ctx).Select("quota_used").First(&k, keyID).Error; err != nil {
		return 0, err
	}
	return k.QuotaUsed, nil
}

func (s *Service) runWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	batch := make([]settleEvent, 0, 100)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		s.flushBatch(batch)
		batch = batch[:0]
	}

	for {
		select {
		case ev := <-s.ch:
			batch = append(batch, ev)
			if len(batch) >= 100 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-s.stopCh:
			for {
				select {
				case ev := <-s.ch:
					batch = append(batch, ev)
					if len(batch) >= 100 {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

func (s *Service) flushBatch(events []settleEvent) {
	logs := make([]model.UsageLog, 0, len(events))
	userSpend := make(map[uint]int64)
	keySpend := make(map[uint]int64)

	for _, ev := range events {
		logs = append(logs, ev.log)
		if ev.chargeAmount > 0 {
			if ev.userID > 0 {
				userSpend[ev.userID] += ev.chargeAmount
			}
			if ev.apiKeyID > 0 {
				keySpend[ev.apiKeyID] += ev.chargeAmount
			}
		}
	}

	var err error
	backoff := 50 * time.Millisecond
	for attempt := 0; attempt < 3; attempt++ {
		err = s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.CreateInBatches(&logs, 100).Error; err != nil {
				return err
			}
			for uid, amt := range userSpend {
				if err := tx.Model(&model.User{}).Where("id = ?", uid).Updates(map[string]any{
					"balance":    gorm.Expr("balance - ?", amt),
					"used_quota": gorm.Expr("used_quota + ?", amt),
				}).Error; err != nil {
					return err
				}
			}
			for kid, amt := range keySpend {
				if err := tx.Model(&model.APIKey{}).Where("id = ?", kid).Update("quota_used", gorm.Expr("quota_used + ?", amt)).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			return
		}
		time.Sleep(backoff)
		backoff *= 3
	}
	log.Printf("billing flushBatch failed after retries (%d events): %v", len(events), err)
}

func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
