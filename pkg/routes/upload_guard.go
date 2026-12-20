package routes

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	localmedia "github.com/wamux-dev/wamux/pkg/media"
)

// uploadWindow replaces the server's read and write timeouts on upload routes.
// Sending a large file means receiving it and then uploading it to WhatsApp, inside
// one request. Auth runs first, so only a known caller can hold a connection this long.
const uploadWindow = time.Hour

const multipartMemory = 32 << 20

// MaxJSONUploadBodyBytes caps JSON upload bodies (base64 media). The JSON
// binder materializes the whole body plus the base64 string in memory before
// the service streams it to disk, so allowing MAX_UPLOAD_BYTES (2 GiB default)
// here lets a single request OOM the process. Larger media should use
// multipart/form-data, which streams parts to disk.
const MaxJSONUploadBodyBytes int64 = 128 << 20

// uploadGuard refuses a file over maxBytes and gives the request time to finish.
func uploadGuard(maxBytes int64) gin.HandlerFunc {
	return bodyGuard(maxBytes, uploadWindow)
}

// bodyGuard caps the body at maxBytes and parses a multipart form. A window
// above zero replaces the server's read and write timeouts; zero keeps them, so
// a client that stalls is dropped at the usual ReadTimeout.
func bodyGuard(maxBytes int64, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		tooLarge := func() {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": fmt.Sprintf("file exceeds the limit of %d bytes (MAX_UPLOAD_BYTES)", maxBytes),
			})
		}
		if c.Request.ContentLength > maxBytes {
			tooLarge()
			return
		}

		if window > 0 {
			// Not every writer supports deadlines. The server's defaults then apply.
			controller := http.NewResponseController(c.Writer)
			deadline := time.Now().Add(window)
			_ = controller.SetReadDeadline(deadline)
			_ = controller.SetWriteDeadline(deadline)
		}

		if !strings.HasPrefix(c.ContentType(), "multipart/form-data") {
			// JSON (base64 media) is bound in memory: keep it under the tighter
			// JSON cap even when the multipart upload limit is larger.
			limit := maxBytes
			if limit > MaxJSONUploadBodyBytes {
				limit = MaxJSONUploadBodyBytes
			}
			if c.Request.ContentLength > limit {
				if maxBytes > MaxJSONUploadBodyBytes {
					c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
						"error": fmt.Sprintf("JSON request body exceeds %d bytes; use multipart/form-data for larger files", MaxJSONUploadBodyBytes),
					})
				} else {
					tooLarge()
				}
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
			c.Next()
			return
		}

		// Content-Length is only a claim: a chunked body has none. Every body
		// is read through the cap, multipart parts spooling large files to disk.
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)

		// The multipart parser spools large parts to the OS temp dir; refuse
		// up front when that filesystem cannot hold the declared size
		// instead of failing mid-parse with ENOSPC.
		if err := localmedia.EnsureFreeSpace(os.TempDir(), c.Request.ContentLength); err != nil {
			c.AbortWithStatusJSON(http.StatusInsufficientStorage, gin.H{"error": err.Error()})
			return
		}

		// Parsed here because later steps ignore this error: a chunked body over the
		// limit would read as a request with no fields.
		if err := c.Request.ParseMultipartForm(multipartMemory); err != nil {
			if c.Request.MultipartForm != nil {
				_ = c.Request.MultipartForm.RemoveAll()
			}
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				tooLarge()
				return
			}
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid multipart form"})
			return
		}
		// Temp parts are removed only after the handler has consumed them:
		// handlers read them synchronously inside the request.
		defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
		c.Next()
	}
}
