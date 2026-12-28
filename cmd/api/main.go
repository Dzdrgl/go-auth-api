// @title           Go Auth API
// @version         1.0
// @description     Registration, login and rotating refresh sessions.
// @BasePath        /api/v1

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
package main

import (
	"context"
	"log"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	_ "github.com/Dzdrgl/go-auth-api/internal/apidocs"
	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/modules/auth"
	"github.com/Dzdrgl/go-auth-api/internal/router"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := app.LoadConfig()
	if err != nil {
		return err
	}
	logger, err := app.NewLogger(cfg.LogLevel)
	if err != nil {
		return err
	}
	if cfg.AutoMigrate {
		if err := app.RunMigrations(cfg.DatabaseURL, cfg.MigrationsDir); err != nil {
			return err
		}
	}
	db, err := app.InitGorm(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	rc, err := app.InitRedis(cfg.RedisAddr, cfg.RedisPass, cfg.RedisDB)
	if err != nil {
		return err
	}
	var store app.ObjectStorage
	if cfg.StorageEnabled {
		minio, err := app.InitMinio(cfg)
		if err != nil {
			logger.Warn("object storage disabled", zap.Error(err))
		} else {
			store = minio
		}
	}

	a, err := app.New(logger, db, cfg, rc, store)
	if err != nil {
		return err
	}
	a.SetBlacklist(auth.NewRedisBlacklist(rc, "bl:jti:"))
	defer a.Close(context.Background())

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r, err := router.New(a)
	if err != nil {
		return err
	}
	app.RunHTTPServer(logger, app.NewHTTPServer(r, cfg.AppPort), cfg.ShutdownWait)
	return nil
}
