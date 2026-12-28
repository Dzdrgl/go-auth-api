package router

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/common"
	"github.com/Dzdrgl/go-auth-api/internal/middleware"
	"github.com/Dzdrgl/go-auth-api/internal/modules/auth"
	userhttp "github.com/Dzdrgl/go-auth-api/internal/modules/user/http"
)

// Module lets a new feature add its routes without touching the others.
type Module interface {
	Name() string
	RegisterRoutes(public, protected *gin.RouterGroup) error
}

func New(a *app.App) (*gin.Engine, error) {
	r := gin.New()
	r.HandleMethodNotAllowed = true

	// Without this Gin believes any X-Forwarded-For header, which defeats the rate limits.
	var proxies []string
	for _, p := range strings.Split(a.Config().TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		return nil, fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}

	r.Use(middleware.CORS(), middleware.RequestID(), middleware.Logging(a.Logger()), middleware.RecoveryJSON(a.Logger()))
	r.NoRoute(middleware.HandleNoRoute())
	r.NoMethod(middleware.HandleNoMethod())
	r.GET("/healthz", health(a))
	if a.Config().AppEnv != "production" {
		r.GET("/docs/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	public := r.Group("/api/v1")
	protected := public.Group("", middleware.JWTAuth(a.JWT(), a.Blacklist()))
	for _, m := range []Module{auth.NewModule(a), userhttp.NewModule(a)} {
		if err := m.RegisterRoutes(public, protected); err != nil {
			return nil, fmt.Errorf("module %s: %w", m.Name(), err)
		}
	}
	return r, nil
}

func health(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		res := gin.H{"status": "healthy", "postgres": "ok", "redis": "ok"}
		status := http.StatusOK
		if db, err := a.DB().DB(); err != nil || db.PingContext(ctx) != nil {
			res["postgres"], res["status"], status = "down", "degraded", http.StatusServiceUnavailable
		}
		if a.Redis().Ping(ctx).Err() != nil {
			res["redis"], res["status"], status = "down", "degraded", http.StatusServiceUnavailable
		}
		common.WriteOK(c, status, &res, nil)
	}
}
