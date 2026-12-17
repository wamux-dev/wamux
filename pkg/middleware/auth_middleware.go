package auth_middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/wamux-dev/wamux/pkg/config"
	instance_service "github.com/wamux-dev/wamux/pkg/instance/service"
	"github.com/wamux-dev/wamux/pkg/rbac"
)

// ScopedTokenResolver authenticates an RBAC token (implemented by *rbac.Service).
type ScopedTokenResolver interface {
	ResolveToken(raw string) (*rbac.Principal, error)
}

type Middleware interface {
	Auth(ctx *gin.Context)
	AuthAdmin(ctx *gin.Context)
	SetScopedTokens(resolver ScopedTokenResolver)
}

type middleware struct {
	config          *config.Config
	instanceService instance_service.InstanceService
	scoped          ScopedTokenResolver
}

// SetScopedTokens wires optional RBAC token resolution. Nil keeps the
// historical instance-token + global-key behaviour only.
func (m *middleware) SetScopedTokens(resolver ScopedTokenResolver) {
	m.scoped = resolver
}

func (m middleware) scopedPrincipal(token string) (*rbac.Principal, bool) {
	if m.scoped == nil || !strings.HasPrefix(token, rbac.TokenPrefix) {
		return nil, false
	}
	p, err := m.scoped.ResolveToken(token)
	if err != nil || p == nil {
		return nil, false
	}
	return p, true
}

func readSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// authCacheTTL bounds the token-hash lookup cache in the service layer.
//
// # TIMING
//
// The instance token is looked up by its deterministic HMAC-SHA256 (see
// pkg/tokencrypt), so the database compares hashes, not the secret itself. An
// attacker cannot learn the token byte-by-byte from timing because they would
// have to invert HMAC to relate a timing difference to a candidate token. The
// admin key comparison (AuthAdmin) still uses subtle.ConstantTimeCompare because
// it compares the raw secret in-process.
func (m middleware) Auth(ctx *gin.Context) {
	token := ctx.GetHeader("apikey")
	if token == "" {
		// Browser WebSocket clients cannot send headers. The call media
		// bridge authenticates via ?ticket= in its handler, so let those
		// requests through without an instance in context; a missing or
		// invalid ticket is rejected there.
		if ctx.Query("ticket") != "" && strings.HasPrefix(ctx.Request.URL.Path, "/call/media/") {
			ctx.Next()
			return
		}
		ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return
	}

	instance, err := m.instanceService.GetInstanceByToken(token)
	if err == nil && instance != nil {
		ctx.Set("instance", instance)
		ctx.Next()
		return
	}

	// Optional RBAC token: resolves to a principal with role and instance scope.
	if principal, ok := m.scopedPrincipal(token); ok {
		if principal.ReadOnly && !readSafeMethod(ctx.Request.Method) {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden: read-only token"})
			return
		}
		instanceID := strings.TrimSpace(ctx.GetHeader("X-Instance-Id"))
		if instanceID == "" {
			instanceID = strings.TrimSpace(ctx.Query("instanceId"))
		}
		if instanceID == "" {
			if len(principal.InstanceIDs) == 1 {
				instanceID = principal.InstanceIDs[0]
			} else {
				ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "instanceId header or query is required for this scoped token"})
				return
			}
		}
		if !principal.CanAccessInstance(instanceID) {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden: instance outside token scope"})
			return
		}
		inst, ierr := m.instanceService.Info(instanceID)
		if ierr != nil || inst == nil {
			ctx.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "instance not found"})
			return
		}
		ctx.Set("instance", inst)
		ctx.Set("principal", principal)
		ctx.Next()
		return
	}

	ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
}

func (m middleware) AuthAdmin(ctx *gin.Context) {
	token := ctx.GetHeader("apikey")
	if token == "" {
		ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return
	}

	// Constant-time comparison so the admin key cannot be recovered byte by
	// byte through response-timing differences.
	if subtle.ConstantTimeCompare([]byte(token), []byte(m.config.GlobalApiKey)) == 1 {
		ctx.Next()
		return
	}

	if principal, ok := m.scopedPrincipal(token); ok {
		if !principal.IsAdmin() {
			ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden: admin role required"})
			return
		}
		ctx.Set("principal", principal)
		ctx.Next()
		return
	}

	ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
}

func NewMiddleware(config *config.Config, instanceService instance_service.InstanceService) *middleware {
	return &middleware{config: config, instanceService: instanceService}
}

// RequireAdminKey is a bare Gin middleware that requires the global API key,
// using the same constant-time comparison as AuthAdmin. It is used for routes
// mounted outside the normal router groups (e.g. the optional /debug/pprof
// handlers) so they are not left unauthenticated.
func RequireAdminKey(globalKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token := ctx.GetHeader("apikey")
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(globalKey)) != 1 {
			ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
			return
		}
		ctx.Next()
	}
}
