package app

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Dzdrgl/go-auth-api/internal/common"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TokenBlacklist keeps the IDs of access tokens revoked before they expire.
type TokenBlacklist interface {
	Add(jti string, ttl time.Duration) error
	Has(jti string) bool
}

type App struct {
	logger    *zap.Logger
	db        *gorm.DB
	cfg       *Config
	redis     *redis.Client
	storage   ObjectStorage
	jwtMaker  *common.JWTMaker
	blacklist TokenBlacklist
}

func New(logger *zap.Logger, db *gorm.DB, cfg *Config, rc *redis.Client, store ObjectStorage) (*App, error) {
	if logger == nil || db == nil || cfg == nil {
		return nil, fmt.Errorf("logger, db and cfg are required")
	}
	jwtMaker := &common.JWTMaker{
		Secret:   []byte(cfg.JWTSecret),
		Issuer:   cfg.JWTIssuer,
		Audience: cfg.JWTAudience,
	}
	return &App{
		logger:   logger,
		db:       db,
		cfg:      cfg,
		redis:    rc,
		storage:  store,
		jwtMaker: jwtMaker,
	}, nil
}

func (a *App) SetBlacklist(bl TokenBlacklist) { a.blacklist = bl }
func (a *App) Blacklist() TokenBlacklist      { return a.blacklist }
func (a *App) JWT() *common.JWTMaker          { return a.jwtMaker }
func (a *App) Storage() ObjectStorage         { return a.storage }
func (a *App) Logger() *zap.Logger            { return a.logger }
func (a *App) DB() *gorm.DB                   { return a.db }
func (a *App) Config() *Config                { return a.cfg }
func (a *App) Redis() *redis.Client           { return a.redis }

func (a *App) Close(ctx context.Context) error {
	var firstErr error

	// GORM -> *sql.DB
	if a.db != nil {
		if sqlDB, err := a.db.DB(); err == nil && sqlDB != nil {
			done := make(chan struct{})
			go func(db *sql.DB) {
				_ = db.Close()
				close(done)
			}(sqlDB)

			select {
			case <-done:
			case <-ctx.Done():
				firstErr = ctx.Err()
			}
		} else if err != nil {
			firstErr = err
		}
	}

	if a.redis != nil {
		_ = a.redis.Close()
	}

	// Logger flush
	if a.logger != nil {
		_ = a.logger.Sync()
	}
	return firstErr
}
