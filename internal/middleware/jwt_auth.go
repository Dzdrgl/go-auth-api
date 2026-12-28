package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Dzdrgl/go-auth-api/internal/common"
)

const claimsKey = "claims"

// JWTAuth accepts only valid access tokens that have not been revoked by a logout.
func JWTAuth(maker *common.JWTMaker, bl interface{ Has(string) bool }) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, raw, _ := strings.Cut(c.GetHeader("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || raw == "" {
			unauthorized(c, "missing bearer token")
			return
		}
		claims, err := maker.Parse(strings.TrimSpace(raw))
		if err != nil {
			unauthorized(c, "invalid token")
			return
		}
		if bl != nil && bl.Has(claims.ID) {
			unauthorized(c, "token revoked")
			return
		}
		c.Set(claimsKey, claims)
		c.Set("user_id", claims.UserID)
		c.Next()
	}
}

// ClaimsFrom returns the claims stored by JWTAuth.
func ClaimsFrom(c *gin.Context) (*common.Claims, bool) {
	claims, ok := c.Get(claimsKey)
	if !ok {
		return nil, false
	}
	typed, ok := claims.(*common.Claims)
	return typed, ok
}

func unauthorized(c *gin.Context, message string) {
	common.WriteError(c, http.StatusUnauthorized, &common.APIError{Code: common.CodeUnauthorized, Message: message})
	c.Abort()
}
