package user

import "github.com/Dzdrgl/go-auth-api/internal/modules/user/dto"

// ToUserResponse maps a user for the API. publicURL turns the stored object key into a URL.
func ToUserResponse(u *User, publicURL func(key string) *string) dto.UserResponse {
	resp := dto.UserResponse{
		ID:          u.ID.String(),
		Email:       u.Email,
		FullName:    u.FullName,
		IsActive:    u.IsActive,
		LastLoginAt: u.LastLoginAt,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
	if u.AvatarURL != nil && publicURL != nil {
		resp.AvatarURL = publicURL(*u.AvatarURL)
	}
	return resp
}
