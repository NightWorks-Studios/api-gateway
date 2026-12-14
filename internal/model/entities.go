package model

import "time"

const (
	StatusDisabled = 0
	StatusEnabled  = 1
)

type Upstream struct {
	ID              uint                         `gorm:"primaryKey" json:"id"`
	Name            string                       `gorm:"size:128;uniqueIndex;not null" json:"name"`
	BaseURL         string                       `gorm:"size:512;not null" json:"base_url"`
	AuthType        string                       `gorm:"size:32;default:none" json:"auth_type"` // none | bearer | api_key_header | api_key_query | basic
	AuthConfig      JSONField[AuthConfig]        `gorm:"type:text" json:"auth_config"`
	DefaultHeaders  JSONField[map[string]string] `gorm:"type:text" json:"default_headers"`
	DefaultQuery    JSONField[map[string]string] `gorm:"type:text" json:"default_query"`
	TimeoutMs       int                          `gorm:"default:15000" json:"timeout_ms"`
	MaxRetries      int                          `gorm:"default:0" json:"max_retries"`
	MaxConcurrency  int                          `gorm:"default:0" json:"max_concurrency"`
	CBFailThreshold int                          `gorm:"default:5" json:"cb_fail_threshold"`
	RateLimitQPS    int                          `gorm:"default:0" json:"rate_limit_qps"`
	RateLimitRPM    int                          `gorm:"default:0" json:"rate_limit_rpm"`
	RateLimitRPD    int                          `gorm:"default:0" json:"rate_limit_rpd"`
	Status          int                          `gorm:"default:1;index" json:"status"`
	CreatedAt       time.Time                    `json:"created_at"`
	UpdatedAt       time.Time                    `json:"updated_at"`
}

type Route struct {
	ID           uint                   `gorm:"primaryKey" json:"id"`
	Name         string                 `gorm:"size:128;uniqueIndex;not null" json:"name"`
	Path         string                 `gorm:"size:256;not null;index" json:"path"`
	Methods      JSONField[[]string]    `gorm:"type:text" json:"methods"`
	RequireAuth  bool                   `gorm:"default:true" json:"require_auth"`
	BillingSpec  JSONField[BillingSpec] `gorm:"type:text" json:"billing_spec"`
	RateLimitRPM int                    `gorm:"default:0" json:"rate_limit_rpm"`
	RateLimitQPS int                              `gorm:"default:0" json:"rate_limit_qps"`
	RateLimitRPD int                              `gorm:"default:0" json:"rate_limit_rpd"`
	GroupLimits  JSONField[map[string]RateLimitRule] `gorm:"type:text" json:"group_limits"`
	OpenAPISpec  JSONField[map[string]any]           `gorm:"type:text" json:"openapi_spec,omitempty"`
	Description  string                              `gorm:"size:512" json:"description"`
	Status       int                    `gorm:"default:1;index" json:"status"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
}

type RouteBinding struct {
	ID            uint                     `gorm:"primaryKey" json:"id"`
	RouteID       uint                     `gorm:"not null;index" json:"route_id"`
	UpstreamID    uint                     `gorm:"not null;index" json:"upstream_id"`
	Priority      int                      `gorm:"default:100;index" json:"priority"`
	Weight        int                      `gorm:"default:100" json:"weight"`
	TransformSpec JSONField[TransformSpec] `gorm:"type:text" json:"transform_spec"`
	CostPrice     int64                    `gorm:"default:0" json:"cost_price"`
	Status        int                      `gorm:"default:1;index" json:"status"`
	CreatedAt     time.Time                `json:"created_at"`
	UpdatedAt     time.Time                `json:"updated_at"`
}

type UserGroup struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Name         string    `gorm:"size:64;uniqueIndex;not null" json:"name"`
	DiscountRate int       `gorm:"default:10000" json:"discount_rate"` // 10000 = 100%
	DefaultRPM   int       `gorm:"default:0" json:"default_rpm"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"size:64;uniqueIndex;not null" json:"username"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	Email        string    `gorm:"size:128;index" json:"email"`
	Role         string    `gorm:"size:16;default:user" json:"role"` // admin | user
	GroupID      uint      `gorm:"default:1;index" json:"group_id"`
	Balance      int64     `gorm:"default:0" json:"balance"`
	UsedQuota    int64     `gorm:"default:0" json:"used_quota"`
	Status       int       `gorm:"default:1;index" json:"status"`
	TokenVersion uint      `gorm:"default:1;not null" json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type APIKey struct {
	ID            uint                `gorm:"primaryKey" json:"id"`
	UserID        uint                `gorm:"not null;index" json:"user_id"`
	Name          string              `gorm:"size:128;not null" json:"name"`
	KeyPrefix     string              `gorm:"size:24;not null" json:"key_prefix"`
	KeyHash       string              `gorm:"size:64;uniqueIndex;not null" json:"-"`
	QuotaLimit    int64               `gorm:"default:-1" json:"quota_limit"`
	QuotaUsed     int64               `gorm:"default:0" json:"quota_used"`
	AllowedRoutes JSONField[[]uint]   `gorm:"type:text" json:"allowed_routes"`
	IPWhitelist   JSONField[[]string] `gorm:"type:text" json:"ip_whitelist"`
	RateLimitRPM  int                 `gorm:"default:0" json:"rate_limit_rpm"`
	RateLimitQPS  int                 `gorm:"default:0" json:"rate_limit_qps"`
	RateLimitRPD  int                 `gorm:"default:0" json:"rate_limit_rpd"`
	ExpiresAt     *time.Time          `json:"expires_at"`
	Status        int                 `gorm:"default:1;index" json:"status"`
	CreatedAt     time.Time           `json:"created_at"`
	UpdatedAt     time.Time           `json:"updated_at"`
}

type UsageLog struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	RequestID      string    `gorm:"size:64;index" json:"request_id"`
	UserID         uint      `gorm:"index" json:"user_id"`
	APIKeyID       uint      `gorm:"index" json:"api_key_id"`
	RouteID        uint      `gorm:"index" json:"route_id"`
	UpstreamID     uint      `gorm:"index" json:"upstream_id"`
	BindingID      uint      `json:"binding_id"`
	Method         string    `gorm:"size:16" json:"method"`
	RequestPath    string    `gorm:"size:256" json:"request_path"`
	UpstreamStatus int       `json:"upstream_status"`
	GatewayStatus  int       `json:"gateway_status"`
	Charged        bool      `gorm:"index" json:"charged"`
	ChargeAmount   int64     `json:"charge_amount"`
	CostAmount     int64     `json:"cost_amount"`
	LatencyMs      int64     `json:"latency_ms"`
	ClientIP       string    `gorm:"size:64" json:"client_ip"`
	ErrorMessage   string    `gorm:"size:512" json:"error_message"`
	CreatedAt      time.Time `gorm:"index" json:"created_at"`
}

type BillingTransaction struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	UserID       uint      `gorm:"not null;index" json:"user_id"`
	Type         string    `gorm:"size:32;not null;index" json:"type"`
	Amount       int64     `gorm:"not null" json:"amount"`
	BalanceAfter int64     `gorm:"not null" json:"balance_after"`
	RefID        string    `gorm:"size:128" json:"ref_id"`
	Remark       string    `gorm:"size:255" json:"remark"`
	CreatedAt    time.Time `gorm:"index" json:"created_at"`
}

type RedemptionCode struct {
	ID        uint       `gorm:"primaryKey" json:"id"`
	Code      string     `gorm:"size:64;uniqueIndex;not null" json:"code"`
	Amount    int64      `gorm:"not null" json:"amount"`
	UsedBy    *uint      `gorm:"index" json:"used_by"`
	UsedAt    *time.Time `json:"used_at"`
	Status    int        `gorm:"default:1;index" json:"status"`
	CreatedAt time.Time  `json:"created_at"`
}

type SystemOption struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"type:text" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}


type AuditLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	UserID     uint      `gorm:"index" json:"user_id"`
	Username   string    `gorm:"size:64;index" json:"username"`
	Action     string    `gorm:"size:64;index" json:"action"`
	TargetType string    `gorm:"size:32;index" json:"target_type"`
	TargetID   string    `gorm:"size:64" json:"target_id"`
	Detail     string    `gorm:"type:text" json:"detail"`
	ClientIP   string    `gorm:"size:64" json:"client_ip"`
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
}
