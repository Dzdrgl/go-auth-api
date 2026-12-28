package http

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/Dzdrgl/go-auth-api/internal/app"
	"github.com/Dzdrgl/go-auth-api/internal/common"
	"github.com/Dzdrgl/go-auth-api/internal/modules/user"
	"github.com/Dzdrgl/go-auth-api/internal/modules/user/dto"
)

type UserHandler interface {
	Create(c *gin.Context)
	Me(c *gin.Context)
}

type userHandler struct {
	log       *zap.Logger
	svc       user.Service
	publicURL func(key string) *string
}

func NewUserHandler(a *app.App) (UserHandler, error) {
	if a == nil || a.Logger() == nil || a.DB() == nil {
		return nil, fmt.Errorf("app, logger and db are required")
	}
	h := &userHandler{log: a.Logger(), svc: user.NewService(user.NewRepository(a.DB()))}
	if a.Storage() != nil {
		h.publicURL = a.Storage().PublicURL
	}
	return h, nil
}

// @Summary      Register
// @Tags         users
// @Accept       json
// @Produce      json
// @Param        body  body      dto.CreateUserRequest  true  "payload"
// @Success      201   {object}  apidoc.UserEnvelope
// @Failure      400   {object}  apidoc.ErrorEnvelope
// @Failure      409   {object}  apidoc.ErrorEnvelope
// @Failure      429   {object}  apidoc.ErrorEnvelope
// @Router       /users [post]
func (h *userHandler) Create(c *gin.Context) {
	var req dto.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.WriteError(c, http.StatusBadRequest, common.ValidationFrom(err))
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		common.WriteError(c, http.StatusBadRequest, &common.APIError{Code: common.CodeValidation, Message: "password is longer than 72 bytes"})
		return
	}
	if err != nil {
		h.internal(c, "user.hash_password", err)
		return
	}

	u, err := h.svc.Create(c.Request.Context(), req.Email, req.FullName, string(hash))
	if errors.Is(err, user.ErrEmailExists) {
		common.WriteError(c, http.StatusConflict, &common.APIError{Code: common.CodeConflict, Message: "email already exists"})
		return
	}
	if err != nil {
		h.internal(c, "user.create", err)
		return
	}

	resp := user.ToUserResponse(u, h.publicURL)
	common.WriteOK(c, http.StatusCreated, &resp, nil)
}

// @Summary      Current user
// @Tags         users
// @Produce      json
// @Success      200  {object}  apidoc.UserEnvelope
// @Failure      401  {object}  apidoc.ErrorEnvelope
// @Router       /users/me [get]
// @Security     BearerAuth
func (h *userHandler) Me(c *gin.Context) {
	id, err := uuid.Parse(c.GetString("user_id"))
	if err != nil {
		common.WriteError(c, http.StatusUnauthorized, &common.APIError{Code: common.CodeUnauthorized, Message: "invalid user id"})
		return
	}
	u, err := h.svc.GetByID(c.Request.Context(), id)
	if errors.Is(err, user.ErrNotFound) {
		common.WriteError(c, http.StatusNotFound, &common.APIError{Code: common.CodeNotFound, Message: "user not found"})
		return
	}
	if err != nil {
		h.internal(c, "user.me", err)
		return
	}
	resp := user.ToUserResponse(u, h.publicURL)
	common.WriteOK(c, http.StatusOK, &resp, nil)
}

func (h *userHandler) internal(c *gin.Context, event string, err error) {
	h.log.Error(event, zap.Error(err))
	common.WriteError(c, http.StatusInternalServerError, &common.APIError{Code: common.CodeInternal, Message: "internal server error"})
}
