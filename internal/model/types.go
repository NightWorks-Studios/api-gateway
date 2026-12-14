package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// JSONField wraps any Go value for portable JSON storage across SQLite, PostgreSQL, and MySQL.
type JSONField[T any] struct {
	Data T
}

func NewJSON[T any](v T) JSONField[T] {
	return JSONField[T]{Data: v}
}

func (j JSONField[T]) Value() (driver.Value, error) {
	b, err := json.Marshal(j.Data)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

func (j *JSONField[T]) Scan(src any) error {
	if src == nil {
		var zero T
		j.Data = zero
		return nil
	}
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported JSONField scan type %T", src)
	}
	if len(raw) == 0 {
		var zero T
		j.Data = zero
		return nil
	}
	return json.Unmarshal(raw, &j.Data)
}

func (j JSONField[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(j.Data)
}

func (j *JSONField[T]) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &j.Data)
}

// AuthConfig stores upstream authentication credentials and template variables.
type AuthConfig struct {
	Token      string            `json:"token,omitempty"`
	HeaderName string            `json:"header_name,omitempty"`
	QueryName  string            `json:"query_name,omitempty"`
	Username   string            `json:"username,omitempty"`
	Password   string            `json:"password,omitempty"`
	Vars       map[string]string `json:"vars,omitempty"`
}

// TransformSpec defines how a client request is rewritten before forwarding upstream.
type TransformSpec struct {
	PathRewrite PathRewriteSpec `json:"path_rewrite"`
	Headers     HeaderRuleSpec  `json:"headers"`
	Query       QueryRuleSpec   `json:"query"`
}

type PathRewriteSpec struct {
	Mode        string `json:"mode"` // exact | prefix_strip | template
	Target      string `json:"target"`
	StripPrefix string `json:"strip_prefix,omitempty"`
}

type HeaderRuleSpec struct {
	PassthroughAll bool              `json:"passthrough_all"`
	Passthrough    []string          `json:"passthrough,omitempty"`
	Drop           []string          `json:"drop,omitempty"`
	Set            map[string]string `json:"set,omitempty"`
	Rename         map[string]string `json:"rename,omitempty"`
}

type QueryRuleSpec struct {
	PassthroughAll bool              `json:"passthrough_all"`
	Passthrough    []string          `json:"passthrough,omitempty"`
	Drop           []string          `json:"drop,omitempty"`
	Set            map[string]string `json:"set,omitempty"`
	Rename         map[string]string `json:"rename,omitempty"`
}

// BillingSpec defines pricing and charge evaluation criteria for a route.
type BillingSpec struct {
	Mode            string          `json:"mode"` // free | per_request | per_kb | per_item
	PriceMicro      int64           `json:"price_micro"`
	MaxInspectBytes int64           `json:"max_inspect_bytes,omitempty"`
	ChargeCondition ChargeCondition `json:"charge_condition"`
}

type ChargeCondition struct {
	HTTPStatus []int          `json:"http_status,omitempty"`
	JSONMatch  *JSONMatchRule `json:"json_match,omitempty"`
}

type JSONMatchRule struct {
	Path     string `json:"path"`
	Operator string `json:"operator"` // eq | ne | exists
	Value    any    `json:"value,omitempty"`
}


// RateLimitRule defines QPS, RPM, and RPD limits (0 means unlimited).
type RateLimitRule struct {
	QPS int `json:"qps,omitempty"`
	RPM int `json:"rpm,omitempty"`
	RPD int `json:"rpd,omitempty"`
}
