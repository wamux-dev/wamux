package routes

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/felipeestevanatto/wamux/pkg/channel"
	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
)

// cloudOnly is the inverse of whatsAppWebOnly: it rejects a WhatsApp Web
// (Baileys) instance on a route that only the Cloud API transport can
// serve (credentials, templates, business assets...). Without it a Baileys
// token reached handlers that then failed on missing Meta credentials with
// an opaque error instead of the same 422 unsupported_on_channel the send
// routes give. It must run after the auth middleware.
func cloudOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		value, ok := c.Get("instance")
		if !ok {
			c.Next()
			return
		}
		instance, ok := value.(*instance_model.Instance)
		if !ok || instance == nil || channel.Normalize(instance.Integration) == channel.KindCloud {
			c.Next()
			return
		}
		err := &channel.UnsupportedError{Channel: channel.KindWhatsAppWeb, Op: strings.TrimPrefix(c.FullPath(), "/")}
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
			"error":   "unsupported_on_channel",
			"message": err.Error(),
		})
	}
}

// whatsAppWebOnly rejects a Cloud API instance on a route that only the
// whatsmeow (WhatsApp Web) transport can serve.
//
// Without it the request reached a service that, finding no whatsmeow client,
// started one: for a Cloud instance that created a brand-new WhatsApp Web device
// and began QR pairing, wrote the global proxy into the instance row, and then
// failed after a two-second wait with "no active session found". Cloud has no
// equivalent for these routes, so the answer is the same 422 the send routes
// give for an unsupported message type.
//
// It must run after authMiddleware.Auth, which puts the instance in the context.
func whatsAppWebOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		value, ok := c.Get("instance")
		if !ok {
			c.Next()
			return
		}
		instance, ok := value.(*instance_model.Instance)
		if !ok || instance == nil || channel.Normalize(instance.Integration) != channel.KindCloud {
			c.Next()
			return
		}
		err := &channel.UnsupportedError{Channel: channel.KindCloud, Op: strings.TrimPrefix(c.FullPath(), "/")}
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{
			"error":   "unsupported_on_channel",
			"message": err.Error(),
		})
	}
}
