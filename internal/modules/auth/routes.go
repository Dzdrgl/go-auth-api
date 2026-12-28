package auth

import (
	"github.com/gin-gonic/gin"

	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/middleware"
)

type Module struct{ app *app.App }

func NewModule(a *app.App) *Module { return &Module{app: a} }

func (m *Module) Name() string { return "auth" }

func (m *Module) RegisterRoutes(public, protected *gin.RouterGroup) error {
	h := NewHandler(m.app)
	cfg, rc := m.app.Config(), m.app.Redis()
	public.POST("/auth/login", middleware.RateLimitByIP(rc, "rl:login:", cfg.LoginRate, cfg.RateWindow), h.Login)
	public.POST("/auth/refresh", middleware.RateLimitByIP(rc, "rl:refresh:", cfg.RefreshRate, cfg.RateWindow), h.Refresh)
	protected.POST("/auth/logout", h.Logout)
	return nil
}
