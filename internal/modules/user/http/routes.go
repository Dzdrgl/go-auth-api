package http

import (
	"github.com/gin-gonic/gin"

	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/middleware"
)

type Module struct{ app *app.App }

func NewModule(a *app.App) *Module { return &Module{app: a} }

func (m *Module) Name() string { return "user" }

func (m *Module) RegisterRoutes(public, protected *gin.RouterGroup) error {
	h, err := NewUserHandler(m.app)
	if err != nil {
		return err
	}
	cfg := m.app.Config()
	public.POST("/users", middleware.RateLimitByIP(m.app.Redis(), "rl:register:", cfg.RegisterRate, cfg.RateWindow), h.Create)
	protected.GET("/users/me", h.Me)

	if m.app.Storage() == nil {
		return nil
	}
	avatar, err := NewAvatarHandler(m.app)
	if err != nil {
		return err
	}
	g := protected.Group("/users/avatar")
	g.POST("/upload-url", avatar.CreateUploadURL)
	g.POST("/confirm", avatar.Confirm)
	g.DELETE("", avatar.Delete)
	return nil
}
