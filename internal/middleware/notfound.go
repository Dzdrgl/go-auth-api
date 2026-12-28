package middleware

import (
	"net/http"

	"github.com/Dzdrgl/go-auth-api/internal/common"
	"github.com/gin-gonic/gin"
)

func HandleNoRoute() gin.HandlerFunc {
	return func(c *gin.Context) {
		common.WriteError(c, http.StatusNotFound, &common.APIError{
			Code:    common.CodeNotFound,
			Message: "route not found",
		})
	}
}

func HandleNoMethod() gin.HandlerFunc {
	return func(c *gin.Context) {
		common.WriteError(c, http.StatusMethodNotAllowed, &common.APIError{
			Code:    common.CodeBadRequest,
			Message: "method not allowed",
		})
	}
}
