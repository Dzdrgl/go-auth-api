package apidoc

import (
	"github.com/Dzdrgl/go-auth-api/internal/common"
	"github.com/Dzdrgl/go-auth-api/internal/modules/user/dto"
)

type UserEnvelope struct {
	Data dto.UserResponse `json:"data"`
} // @name UserEnvelope

type UploadURLEnvelope struct {
	Data dto.CreateUploadURLResponse `json:"data"`
} // @name UploadURLEnvelope

type AvatarEnvelope struct {
	Data dto.ConfirmAvatarResponse `json:"data"`
} // @name AvatarEnvelope

type ErrorEnvelope struct {
	Error common.APIError `json:"error"`
} // @name ErrorEnvelope
