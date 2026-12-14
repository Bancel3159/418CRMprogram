package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"crm-backend/pkg/logger"
)

// CORS 跨域中间件:只放行白名单里的 Origin
//
// ⚠️ 之前是把请求里的 Origin 原样回显 + Allow-Credentials: true
// —— 等于对任意网站开放带凭证的跨域访问(任何页面都能拿用户 cookie/凭证调我们的接口)。
// 现在只有白名单里的 Origin 才拿到 CORS 头,白名单外的预检直接 403。
//
// 白名单来自配置(cfg.CORS.Origins / CRM_CORS_ORIGINS)。
func CORS(allowed []string) gin.HandlerFunc {
	set := make(map[string]bool, len(allowed))
	for _, o := range allowed {
		if s := strings.TrimSpace(o); s != "" {
			set[strings.ToLower(s)] = true
		}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		// 缓存要按 Origin 分开,不然代理/浏览器会把 A 站的响应喂给 B 站
		c.Header("Vary", "Origin")

		allowedOrigin := origin != "" && set[strings.ToLower(origin)]
		if allowedOrigin {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
			c.Header("Access-Control-Max-Age", "86400")
		}

		if c.Request.Method == "OPTIONS" {
			if !allowedOrigin {
				// 白名单外的预检:直接拒(浏览器会看到失败,不会把响应交给页面)
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// Logger 日志中间件
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		if logger.L != nil {
			logger.L.Info("http",
				zap.String("method", method),
				zap.String("path", path),
				zap.Int("status", status),
				zap.Duration("latency", latency),
				zap.String("ip", c.ClientIP()),
			)
		}
	}
}

// Recovery 恢复中间件
func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				if logger.L != nil {
					logger.L.Error("panic recovered",
						zap.Any("error", err),
						zap.String("path", c.Request.URL.Path),
					)
				}
				c.AbortWithStatus(500)
			}
		}()
		c.Next()
	}
}