package database

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-gateway/internal/config"
	"api-gateway/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

func Open(cfg config.DatabaseConfig) (*gorm.DB, error) {
	gormLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  parseLogLevel(cfg.LogLevel),
			IgnoreRecordNotFoundError: true,
			Colorful:                  true,
		},
	)
	gormCfg := &gorm.Config{
		Logger: gormLogger,
	}
	driver := strings.ToLower(strings.TrimSpace(cfg.Driver))
	dialector, err := buildDialector(driver, cfg.DSN)
	if err != nil {
		return nil, err
	}
	db, err := gorm.Open(dialector, gormCfg)
	if err != nil {
		return nil, fmt.Errorf("open %s database: %w", cfg.Driver, err)
	}
	if err := configurePool(db, driver, cfg); err != nil {
		return nil, err
	}
	if err := AutoMigrate(db); err != nil {
		return nil, err
	}
	if err := seedDefaults(db); err != nil {
		return nil, err
	}
	return db, nil
}

func buildDialector(driver, dsn string) (gorm.Dialector, error) {
	switch driver {
	case "", "sqlite", "sqlite3":
		if dsn == "" {
			dsn = "data/gateway.db"
		}
		if dsn != ":memory:" && !strings.Contains(dsn, "mode=memory") {
			if dir := filepath.Dir(dsn); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return nil, fmt.Errorf("create sqlite dir: %w", err)
				}
			}
		}
		return sqlite.Open(dsn), nil
	case "postgres", "postgresql":
		return postgres.Open(dsn), nil
	case "mysql":
		return mysql.Open(dsn), nil
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", driver)
	}
}

func configurePool(db *gorm.DB, driver string, cfg config.DatabaseConfig) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	if driver == "" || driver == "sqlite" || driver == "sqlite3" {
		// SQLite supports a single writer at a time; pinning the pool to 1 connection
		// guarantees PRAGMA busy_timeout applies to every query and avoids SQLITE_BUSY.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		db.Exec("PRAGMA journal_mode=WAL;")
		db.Exec("PRAGMA busy_timeout=5000;")
		return nil
	}
	if cfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	return nil
}

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.UserGroup{},
		&model.User{},
		&model.APIKey{},
		&model.Upstream{},
		&model.Route{},
		&model.RouteBinding{},
		&model.UsageLog{},
		&model.BillingTransaction{},
		&model.RedemptionCode{},
		&model.SystemOption{},
		&model.AuditLog{},
	)
}

func seedDefaults(db *gorm.DB) error {
	var count int64
	if err := db.Model(&model.UserGroup{}).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		if err := db.Create(&model.UserGroup{
			Name:         "default",
			DiscountRate: 10000,
			DefaultRPM:   0,
		}).Error; err != nil {
			return err
		}
	}

	defaults := []model.SystemOption{
		{Key: "site_name", Value: "API Gateway"},
		{Key: "site_icon", Value: ""},
		{Key: "allow_register", Value: "true"},
		{Key: "register_bonus_micro", Value: "0"},
		{Key: "currency_symbol", Value: "¥"},
		{Key: "notice", Value: ""},
		{Key: "home_title", Value: "统一 HTTP API 聚合与商业化网关"},
		{Key: "home_subtitle", Value: "一站式管理多源上游接口、动态路由改写、Key 鉴权限流与按次精准计费。"},
		{Key: "home_content", Value: ""},
		{Key: "footer_text", Value: "Powered by API Gateway"},
	}
	for _, opt := range defaults {
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&opt).Error; err != nil {
			return err
		}
	}
	return nil
}

func parseLogLevel(lvl string) logger.LogLevel {
	switch strings.ToLower(lvl) {
	case "silent":
		return logger.Silent
	case "error":
		return logger.Error
	case "info":
		return logger.Info
	default:
		return logger.Warn
	}
}
