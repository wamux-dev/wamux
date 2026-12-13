package httpguard

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// DefaultMaxBodyBytes caps a request body on every route that does not carry
// files. JSON bodies are bound in memory, so without a cap one request (or a
// chunked one, which declares no length) could hold gigabytes. 16 MiB is far
// above any legitimate JSON call, base64 profile and group pictures included.
const DefaultMaxBodyBytes int64 = 16 << 20

// BodyLimit reads every request body through http.MaxBytesReader, except on
// the routes in exempt (by Gin route pattern), which enforce their own, larger
// limit. A nested MaxBytesReader keeps the smaller cap, so an exempt route must
// not be wrapped here at all.
func BodyLimit(limit int64, exempt map[string]struct{}) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := exempt[c.FullPath()]; ok || c.Request.Body == nil || c.Request.Body == http.NoBody {
			c.Next()
			return
		}
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}
