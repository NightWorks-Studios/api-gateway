package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Store    StoreConfig    `yaml:"store"`
	Gateway  GatewayConfig  `yaml:"gateway"`
}

type ServerConfig struct {
	Listen          string   `yaml:"listen"`
	ConsolePrefix   string   `yaml:"console_prefix"`
	ReadTimeoutSec  int      `yaml:"read_timeout_sec"`
	WriteTimeoutSec int      `yaml:"write_timeout_sec"`
	TrustedProxies  []string `yaml:"trusted_proxies"`
	AllowedOrigins  []string `yaml:"allowed_origins"`
}

type DatabaseConfig struct {
	Driver       string `yaml:"driver"` // sqlite | postgres | mysql
	DSN          string `yaml:"dsn"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
	LogLevel     string `yaml:"log_level"`
}

type StoreConfig struct {
	Driver string      `yaml:"driver"` // memory | redis
	Redis  RedisConfig `yaml:"redis"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
	Prefix   string `yaml:"prefix"`
}

type GatewayConfig struct {
	KeyHeader        string   `yaml:"key_header"`
	KeyQuery         string   `yaml:"key_query"`
	DefaultTimeoutMs int      `yaml:"default_timeout_ms"`
	MaxInspectBytes  int64    `yaml:"max_inspect_bytes"`
	TrustedProxies   []string `yaml:"trusted_proxies"`
}

func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Listen:          ":8080",
			ConsolePrefix:   "/console",
			ReadTimeoutSec:  30,
			WriteTimeoutSec: 60,
		},
		Database: DatabaseConfig{
			Driver:       "sqlite",
			DSN:          "data/gateway.db",
			MaxOpenConns: 25,
			MaxIdleConns: 10,
			LogLevel:     "warn",
		},
		Store: StoreConfig{
			Driver: "memory",
		},
		Gateway: GatewayConfig{
			KeyHeader:        "X-API-Key",
			KeyQuery:         "api_key",
			DefaultTimeoutMs: 15000,
			MaxInspectBytes:  2 << 20,
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	applyEnvOverrides(cfg)
	cfg.Server.ConsolePrefix = NormalizePrefix(cfg.Server.ConsolePrefix)
	return cfg, nil
}

func NormalizePrefix(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/console"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("GW_LISTEN"); v != "" {
		cfg.Server.Listen = v
	}
	if v := os.Getenv("GW_CONSOLE_PREFIX"); v != "" {
		cfg.Server.ConsolePrefix = v
	}
	if v := os.Getenv("GW_DB_DRIVER"); v != "" {
		cfg.Database.Driver = v
	}
	if v := os.Getenv("GW_DB_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v := os.Getenv("GW_STORE_DRIVER"); v != "" {
		cfg.Store.Driver = v
	}
	if v := os.Getenv("GW_REDIS_ADDR"); v != "" {
		cfg.Store.Redis.Addr = v
	}
	if v := os.Getenv("GW_TRUSTED_PROXIES"); v != "" {
		cfg.Server.TrustedProxies = splitCSV(v)
	}
	if v := os.Getenv("GW_ALLOWED_ORIGINS"); v != "" {
		cfg.Server.AllowedOrigins = splitCSV(v)
	}
	if len(cfg.Gateway.TrustedProxies) == 0 && len(cfg.Server.TrustedProxies) > 0 {
		cfg.Gateway.TrustedProxies = append([]string(nil), cfg.Server.TrustedProxies...)
	}
}

func splitCSV(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
