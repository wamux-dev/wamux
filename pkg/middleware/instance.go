package auth_middleware

import (
	"net/http"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	"github.com/gin-gonic/gin"
)

// Instance returns the instance the Auth middleware attached to the request,
// writing the standard 500 response when it is missing or mistyped. It is the
// single copy of the extraction every handler used to inline. Get (not
// MustGet) keeps a missing instance a clean 500 instead of a panic.
func Instance(c *gin.Context) (*instance_model.Instance, bool) {
	v, ok := c.Get("instance")
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return nil, false
	}
	instance, ok := v.(*instance_model.Instance)
	if !ok || instance == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "instance not found"})
		return nil, false
	}
	return instance, true
}
