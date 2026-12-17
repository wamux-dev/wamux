package httpguard

import (
	"time"

	"github.com/gin-gonic/gin"
)

// HTTPMetricsObserver records request counts and latency. Implemented by
// server_handler.Observability.
type HTTPMetricsObserver interface {
	ObserveHTTP(method, route string, status int, d time.Duration)
}

// Metrics returns a Gin middleware that records every request by method,
// matched route template and status. Unmatched routes are labelled "unmatched"
// so the label cardinality stays bounded (a raw path would grow forever).
func Metrics(observer HTTPMetricsObserver) gin.HandlerFunc {
	return func(c *gin.Context) {
		if observer == nil {
			c.Next()
			return
		}
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		observer.ObserveHTTP(c.Request.Method, route, c.Writer.Status(), time.Since(start))
	}
}
