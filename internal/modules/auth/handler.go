package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/common"
	"github.com/Dzdrgl/go-auth-api/internal/middleware"
	"github.com/Dzdrgl/go-auth-api/internal/modules/auth/dto"
	"github.com/Dzdrgl/go-auth-api/internal/modules/user"
)

type Handler struct {
	log        *zap.Logger
	users      user.Repository
	sessions   SessionRepository
	audit      AuditRepository
	jwt        *common.JWTMaker
	accessTTL  time.Duration
	refreshTTL time.Duration
	pepper     []byte
	blacklist  app.TokenBlacklist
}

func NewHandler(a *app.App) *Handler {
	cfg := a.Config()
	return &Handler{
		log:        a.Logger(),
		users:      user.NewRepository(a.DB()),
		sessions:   NewSessionRepository(a.DB()),
		audit:      NewAuditRepository(a.DB()),
		jwt:        a.JWT(),
		accessTTL:  cfg.JWTAccessTTL,
		refreshTTL: cfg.RefreshTTL,
		pepper:     []byte(cfg.RefreshPepper),
		blacklist:  a.Blacklist(),
	}
}

// @Summary      Log in
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      dto.LoginRequest  true  "payload"
// @Success      200   {object}  apidoc.TokenEnvelope
// @Failure      400   {object}  apidoc.ErrorEnvelope
// @Failure      401   {object}  apidoc.ErrorEnvelope
// @Failure      429   {object}  apidoc.ErrorEnvelope
// @Router       /auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.WriteError(c, http.StatusBadRequest, common.ValidationFrom(err))
		return
	}
	ctx := c.Request.Context()

	u, err := h.users.GetByEmail(ctx, strings.ToLower(strings.TrimSpace(req.Email)))
	if err != nil && !errors.Is(err, user.ErrNotFound) {
		h.internal(c, "auth.login.get_user", err)
		return
	}
	// The answer is the same for an unknown email, a wrong password and a disabled account.
	if err != nil || !u.IsActive || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		h.record(c, "login_failed", nil, nil)
		h.unauthorized(c, "invalid credentials")
		return
	}

	now := time.Now().UTC()
	refresh := rand.Text() + rand.Text()
	session := &UserSession{
		ID:          uuid.New(),
		UserID:      u.ID,
		DeviceID:    req.DeviceID,
		RefreshHash: common.HashRefreshToken(refresh, h.pepper),
		IssuedAt:    now,
		ExpiresAt:   now.Add(h.refreshTTL),
		LastUsedAt:  now,
		IP:          c.ClientIP(),
		UserAgent:   truncate(c.Request.UserAgent(), 256),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := h.sessions.Create(ctx, session); err != nil {
		h.internal(c, "auth.login.create_session", err)
		return
	}
	if err := h.users.TouchLastLogin(ctx, u.ID, now); err != nil {
		h.log.Warn("auth.login.last_login", zap.Error(err))
	}
	h.record(c, "login", &u.ID, &session.ID)
	h.writeTokens(c, session, refresh)
}

// @Summary      Rotate the refresh token
// @Description  Each refresh token works once. Using an old one again closes the session.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      dto.RefreshRequest  true  "payload"
// @Success      200   {object}  apidoc.TokenEnvelope
// @Failure      400   {object}  apidoc.ErrorEnvelope
// @Failure      401   {object}  apidoc.ErrorEnvelope
// @Failure      429   {object}  apidoc.ErrorEnvelope
// @Router       /auth/refresh [post]
func (h *Handler) Refresh(c *gin.Context) {
	var req dto.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.WriteError(c, http.StatusBadRequest, common.ValidationFrom(err))
		return
	}
	ctx := c.Request.Context()
	now := time.Now().UTC()
	oldHash := common.HashRefreshToken(req.RefreshToken, h.pepper)
	refresh := rand.Text() + rand.Text()

	session, err := h.sessions.Rotate(ctx, oldHash, common.HashRefreshToken(refresh, h.pepper), req.DeviceID, now, now.Add(h.refreshTTL))
	if errors.Is(err, ErrSessionNotFound) {
		h.rejectRefresh(c, oldHash)
		return
	}
	if err != nil {
		h.internal(c, "auth.refresh.rotate", err)
		return
	}
	h.record(c, "refresh", &session.UserID, &session.ID)
	h.writeTokens(c, session, refresh)
}

func (h *Handler) rejectRefresh(c *gin.Context, hash string) {
	reused, err := h.sessions.RevokeReused(c.Request.Context(), hash)
	switch {
	case err == nil:
		h.log.Warn("refresh token reuse detected", zap.String("session_id", reused.ID.String()))
		h.record(c, "reuse_detected", &reused.UserID, &reused.ID)
	case errors.Is(err, ErrSessionNotFound):
		h.record(c, "refresh_failed", nil, nil)
	default:
		h.internal(c, "auth.refresh.revoke_reused", err)
		return
	}
	h.unauthorized(c, "invalid refresh token")
}

// @Summary      Log out of the current session
// @Tags         auth
// @Produce      json
// @Success      204
// @Failure      401  {object}  apidoc.ErrorEnvelope
// @Router       /auth/logout [post]
// @Security     BearerAuth
func (h *Handler) Logout(c *gin.Context) {
	claims, ok := middleware.ClaimsFrom(c)
	if !ok {
		h.unauthorized(c, "missing token")
		return
	}
	userID, errUser := uuid.Parse(claims.UserID)
	sessionID, errSession := uuid.Parse(claims.SessionID)
	if errUser != nil || errSession != nil {
		h.unauthorized(c, "invalid token")
		return
	}
	if err := h.sessions.Revoke(c.Request.Context(), sessionID, userID); err != nil {
		h.internal(c, "auth.logout.revoke", err)
		return
	}
	if err := h.blacklist.Add(claims.ID, time.Until(claims.ExpiresAt.Time)); err != nil {
		h.internal(c, "auth.logout.blacklist", err)
		return
	}
	h.record(c, "logout", &userID, &sessionID)
	c.Status(http.StatusNoContent)
}

func (h *Handler) writeTokens(c *gin.Context, s *UserSession, refresh string) {
	access, accessExp, err := h.jwt.GenerateAccess(s.UserID.String(), s.ID.String(), h.accessTTL)
	if err != nil {
		h.internal(c, "auth.jwt", err)
		return
	}
	common.WriteOK(c, http.StatusOK, &dto.TokenResponse{
		AccessToken:  access,
		AccessExp:    accessExp.Unix(),
		RefreshToken: refresh,
		RefreshExp:   s.ExpiresAt.Unix(),
		SessionID:    s.ID.String(),
	}, nil)
}

// record writes an audit event. A failure is logged but does not fail the request.
func (h *Handler) record(c *gin.Context, event string, userID, sessionID *uuid.UUID) {
	err := h.audit.Add(context.WithoutCancel(c.Request.Context()), &AuditEvent{
		UserID: userID, SessionID: sessionID, Event: event,
		IP: c.ClientIP(), UserAgent: truncate(c.Request.UserAgent(), 256), CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		h.log.Error("audit", zap.String("event", event), zap.Error(err))
	}
}

func (h *Handler) unauthorized(c *gin.Context, message string) {
	common.WriteError(c, http.StatusUnauthorized, &common.APIError{Code: common.CodeUnauthorized, Message: message})
}

func (h *Handler) internal(c *gin.Context, event string, err error) {
	h.log.Error(event, zap.Error(err))
	common.WriteError(c, http.StatusInternalServerError, &common.APIError{Code: common.CodeInternal, Message: "internal server error"})
}

func truncate(s string, max int) string {
	r := []rune(strings.ToValidUTF8(s, ""))
	if len(r) > max {
		r = r[:max]
	}
	return string(r)
}
