package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/Dzdrgl/go-auth-api/internal/common"
)

// RateLimitByIP allows max requests per client IP in each fixed window.
func RateLimitByIP(rc *redis.Client, namespace string, max int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if max <= 0 {
			c.Next()
			return
		}
		ctx := c.Request.Context()
		key := namespace + c.ClientIP()

		pipe := rc.TxPipeline()
		count := pipe.Incr(ctx, key)
		pipe.ExpireNX(ctx, key, window) // only the first request starts the window
		if _, err := pipe.Exec(ctx); err != nil {
			common.WriteError(c, http.StatusServiceUnavailable, &common.APIError{
				Code: common.CodeInternal, Message: "temporarily unavailable",
			})
			c.Abort()
			return
		}
		if count.Val() > int64(max) {
			common.WriteError(c, http.StatusTooManyRequests, &common.APIError{
				Code: common.CodeTooManyRequests, Message: "too many requests",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
