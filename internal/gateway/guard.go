package gateway

import (
	"context"
	"net/http"

	"api-gateway/internal/model"
)

// AccessDecision carries authenticated identity and pre-deducted reservation metadata across the proxy call.
type AccessDecision struct {
	RequestID     string
	UserID        uint
	APIKeyID      uint
	ClientIP      string
	ReservedMicro int64
	DiscountRate  int
}

// GuardError represents a structured HTTP rejection before proxying (401/402/403/429).
type GuardError struct {
	Status  int
	Message string
}

func (e *GuardError) Error() string {
	return e.Message
}

// Guard abstracts authentication, rate limiting, quota pre-deduction, and post-proxy settlement.
type Guard interface {
	BeforeProxy(ctx context.Context, r *http.Request, route model.Route) (*AccessDecision, error)
	AfterProxy(ctx context.Context, r *http.Request, decision *AccessDecision, res BillingResult)
}
