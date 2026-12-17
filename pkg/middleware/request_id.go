package auth_middleware

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/wamux-dev/wamux/pkg/applog"
)

const (
	// RequestIDHeader is the HTTP header carrying the request identifier in and
	// out of the gateway.
	RequestIDHeader = "X-Request-ID"

	requestIDContextKey = "request_id"
	maxRequestIDLen     = 128
)

// RequestID accepts an inbound X-Request-ID when it is short and safe, or
// generates a UUID when it is missing or invalid. The identifier is echoed on
// the response, stored on the gin context and carried in the request context so
// applog/log lines can attach it as request_id.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)
		if !validRequestID(id) {
			id = uuid.NewString()
		}
		c.Set(requestIDContextKey, id)
		c.Header(RequestIDHeader, id)
		if c.Request != nil {
			c.Request = c.Request.WithContext(applog.WithRequestID(c.Request.Context(), id))
		}
		c.Next()
	}
}

// validRequestID bounds the client-supplied value and allows only characters
// that are safe to echo in headers and log lines. Anything else is replaced by
// a generated UUID, so a hostile header cannot inject log lines.
func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if (b >= 'a' && b <= 'z') ||
			(b >= 'A' && b <= 'Z') ||
			(b >= '0' && b <= '9') ||
			b == '-' || b == '_' || b == '.' {
			continue
		}
		return false
	}
	return true
}

// RequestIDFromContext returns the request identifier attached to the gin
// context by RequestID. It is empty when the middleware did not run.
func RequestIDFromContext(c *gin.Context) string {
	if c == nil {
		return ""
	}
	if v, ok := c.Get(requestIDContextKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// RequestIDFromStdContext returns the request identifier stored in a standard
// context by the RequestID middleware.
func RequestIDFromStdContext(ctx context.Context) string {
	return applog.CorrelationFromContext(ctx).RequestID
}
