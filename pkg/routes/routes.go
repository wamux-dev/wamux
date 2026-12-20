package routes

import (
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "github.com/wamux-dev/wamux/docs"
	aiagent_handler "github.com/wamux-dev/wamux/pkg/aiagent/handler"
	call_handler "github.com/wamux-dev/wamux/pkg/call/handler"
	chat_handler "github.com/wamux-dev/wamux/pkg/chat/handler"
	chatwoot_handler "github.com/wamux-dev/wamux/pkg/chatwoot/handler"
	cloud_handler "github.com/wamux-dev/wamux/pkg/cloud/handler"
	community_handler "github.com/wamux-dev/wamux/pkg/community/handler"
	config "github.com/wamux-dev/wamux/pkg/config"
	group_handler "github.com/wamux-dev/wamux/pkg/group/handler"
	"github.com/wamux-dev/wamux/pkg/httpguard"
	"github.com/wamux-dev/wamux/pkg/idempotency"
	instance_handler "github.com/wamux-dev/wamux/pkg/instance/handler"
	label_handler "github.com/wamux-dev/wamux/pkg/label/handler"
	message_handler "github.com/wamux-dev/wamux/pkg/message/handler"
	auth_middleware "github.com/wamux-dev/wamux/pkg/middleware"
	newsletter_handler "github.com/wamux-dev/wamux/pkg/newsletter/handler"
	"github.com/wamux-dev/wamux/pkg/outbox"
	poll_handler "github.com/wamux-dev/wamux/pkg/poll/handler"
	proxy_pool_handler "github.com/wamux-dev/wamux/pkg/proxypool/handler"
	rbac_handler "github.com/wamux-dev/wamux/pkg/rbac/handler"
	send_handler "github.com/wamux-dev/wamux/pkg/sendMessage/handler"
	server_handler "github.com/wamux-dev/wamux/pkg/server/handler"
	typebot_handler "github.com/wamux-dev/wamux/pkg/typebot/handler"
	user_handler "github.com/wamux-dev/wamux/pkg/user/handler"
)

// servePage serves an HTML page that must never go stale after a deploy. Without
// a Cache-Control header browsers guess a lifetime from Last-Modified, so a page
// untouched for weeks stays "fresh" for days. no-cache still allows a cheap 304.
func servePage(file string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		c.File(file)
	}
}

// managerAssetPath maps the manager's known PWA files to fixed paths under
// dist. Keeping this as an allowlist means no part of the request path is ever
// joined into a filesystem path.
func managerAssetPath(rest string) (string, bool) {
	switch rest {
	case "sw.js":
		return "./manager/dist/sw.js", true
	case "manifest.webmanifest":
		return "./manager/dist/manifest.webmanifest", true
	case "icons/icon-192.png":
		return "./manager/dist/icons/icon-192.png", true
	case "icons/icon-512.png":
		return "./manager/dist/icons/icon-512.png", true
	default:
		return "", false
	}
}

// serveManager serves the manager SPA plus its PWA files (service worker,
// manifest, icons). Those live beside index.html in dist but must be
// reachable under /manager/ (the worker's scope), which the /assets static
// mount and the SPA fallback cannot both express — a dedicated handler
// intercepts the known filenames and falls back to index.html otherwise.
func serveManager() gin.HandlerFunc {
	return func(c *gin.Context) {
		rest := strings.TrimPrefix(c.Request.URL.Path, "/manager/")
		if file, ok := managerAssetPath(rest); ok {
			switch {
			case rest == "sw.js":
				// Never cache the worker itself, or updates would never arrive.
				c.Header("Cache-Control", "no-cache")
			case rest == "manifest.webmanifest":
				// Go's mime table has no .webmanifest entry (serves text/plain);
				// installability checks want the manifest type explicitly.
				c.Header("Content-Type", "application/manifest+json")
			case strings.HasPrefix(rest, "icons/"):
				c.Header("Cache-Control", "public, max-age=86400")
			}
			c.File(file)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Header("Content-Security-Policy", managerCSP("./manager/dist/index.html"))
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.File("./manager/dist/index.html")
	}
}

// managerCSPBase is the manager's Content-Security-Policy without its inline
// script hashes. The manager keeps the global API key in localStorage, so the
// point is that only this origin's bundles ever run as script. Images, media and
// API calls stay open: avatars come from WhatsApp's CDN, media may come from an
// operator's S3 and the manager can be pointed at another API URL.
const managerCSPBase = "default-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https: http:; " +
	"media-src 'self' data: blob: https: http:; " +
	"font-src 'self' data:; " +
	"connect-src * ws: wss: data: blob:; " +
	"worker-src 'self'; manifest-src 'self'; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

var (
	inlineScriptRe = regexp.MustCompile(`(?s)<script>(.*?)</script>`)
	managerCSPMu   sync.Mutex
	managerCSPKey  struct {
		path string
		mod  time.Time
		size int64
	}
	managerCSPValue string
)

// managerCSP returns the policy for index.html, allowing exactly its inline
// scripts by hash. They are hashed from the file itself (re-read when it
// changes), so a rebuilt manager never needs this list edited by hand. If the
// file cannot be read the inline scripts are simply not allowed, which costs a
// theme flash, not the app.
func managerCSP(indexPath string) string {
	info, err := os.Stat(indexPath)
	if err != nil {
		return managerCSPBase + "; script-src 'self'"
	}
	managerCSPMu.Lock()
	defer managerCSPMu.Unlock()
	if managerCSPValue != "" && indexPath == managerCSPKey.path && info.ModTime().Equal(managerCSPKey.mod) && info.Size() == managerCSPKey.size {
		return managerCSPValue
	}
	html, err := os.ReadFile(indexPath)
	if err != nil {
		return managerCSPBase + "; script-src 'self'"
	}
	script := "script-src 'self'"
	for _, m := range inlineScriptRe.FindAllSubmatch(html, -1) {
		sum := sha256.Sum256(m[1])
		script += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	managerCSPKey.path, managerCSPKey.mod, managerCSPKey.size = indexPath, info.ModTime(), info.Size()
	managerCSPValue = managerCSPBase + "; " + script
	return managerCSPValue
}

func (r *Routes) uploadLimit() int64 {
	if r.config != nil && r.config.MaxUploadBytes > 0 {
		return r.config.MaxUploadBytes
	}
	return int64(config.DefaultMaxUploadBytes)
}

func (r *Routes) uploadGuard() gin.HandlerFunc {
	return uploadGuard(r.uploadLimit())
}

// transcribeGuard caps the audio like an upload but keeps the server's
// timeouts: a voice note arrives in seconds, so a client that stalls
// should not hold a connection for the hour an upload gets.
func (r *Routes) transcribeGuard() gin.HandlerFunc {
	return bodyGuard(r.uploadLimit(), 0)
}

type Routes struct {
	config                  *config.Config
	authMiddleware          auth_middleware.Middleware
	jidValidationMiddleware *auth_middleware.JIDValidationMiddleware
	instanceHandler         instance_handler.InstanceHandler
	userHandler             user_handler.UserHandler
	sendHandler             send_handler.SendHandler
	messageHandler          message_handler.MessageHandler
	chatHandler             chat_handler.ChatHandler
	groupHandler            group_handler.GroupHandler
	callHandler             call_handler.CallHandler
	communityHandler        community_handler.CommunityHandler
	labelHandler            label_handler.LabelHandler
	newsletterHandler       newsletter_handler.NewsletterHandler
	pollHandler             *poll_handler.PollHandler
	serverHandler           server_handler.ServerHandler
	typebotHandler          typebot_handler.TypebotHandler
	chatwootHandler         chatwoot_handler.ChatwootHandler
	aiHandler               aiagent_handler.AIHandler
	rbacHandler             rbac_handler.Handler
	sendGuard               *httpguard.SendGuard
	idempotency             *idempotency.Handler
	outbox                  *outbox.Handler
	proxyPool               proxy_pool_handler.Handler
	cloudHandler            *cloud_handler.Handler
}

// SetIdempotency installs the Idempotency-Key middleware and the operation
// status route. It is called before AssignRoutes; nil keeps the old behaviour.
func (r *Routes) SetIdempotency(h *idempotency.Handler) {
	r.idempotency = h
}

// SetOutbox registers the async-send outbox handler; without it the
// /send/async/* routes are not registered.
func (r *Routes) SetOutbox(h *outbox.Handler) {
	r.outbox = h
}

// SetProxyPool registers the admin proxy-pool handler; nil keeps the pool
// routes unregistered (existing per-instance proxy routes are unaffected).
func (r *Routes) SetProxyPool(h proxy_pool_handler.Handler) {
	r.proxyPool = h
}

// withIdempotency runs the Idempotency-Key middleware in front of a JSON send.
// Without a configured handler the route behaves as before.
func (r *Routes) withIdempotency(handlers ...gin.HandlerFunc) []gin.HandlerFunc {
	if r.idempotency == nil {
		return handlers
	}
	out := make([]gin.HandlerFunc, 0, len(handlers)+1)
	out = append(out, r.idempotency.Middleware())
	return append(out, handlers...)
}

// withUploadIdempotency puts the upload guard before the Idempotency-Key
// middleware. The guard enforces MAX_UPLOAD_BYTES and parses/spools the
// multipart form once; the middleware then hashes fields and files from the
// parsed form without buffering a large file in memory.
func (r *Routes) withUploadIdempotency(upload gin.HandlerFunc, handlers ...gin.HandlerFunc) []gin.HandlerFunc {
	if r.idempotency == nil {
		return append([]gin.HandlerFunc{upload}, handlers...)
	}
	out := make([]gin.HandlerFunc, 0, len(handlers)+2)
	out = append(out, upload, r.idempotency.Middleware())
	return append(out, handlers...)
}

// LargeBodyRoutes are the routes allowed past httpguard.BodyLimit: they carry
// files and enforce MAX_UPLOAD_BYTES themselves (uploadGuard), or, for Meta's
// webhook, CLOUD_API_MAX_WEBHOOK_BYTES. A route added with uploadGuard must be
// listed here, or the default cap would cut its uploads short
// (TestLargeBodyRoutesAreRegistered catches typos).
var LargeBodyRoutes = map[string]struct{}{
	"/send/media":           {},
	"/send/album":           {},
	"/send/status/media":    {},
	"/send/async/media":     {},
	"/send/transcribe":      {},
	"/webhook/cloud":        {},
	"/webhook/cloud/:appId": {},
}

// loopbackOnly admits a scrape only from a loopback TCP peer. It deliberately
// uses RemoteAddr rather than ClientIP: a forwarded header must not turn a
// public request into a local one.
func loopbackOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			host = c.Request.RemoteAddr
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "metrics are restricted to loopback"})
			return
		}
		c.Next()
	}
}

func (r *Routes) AssignRoutes(eng *gin.Engine) {
	// CORS and rate limiting are applied in main.go (before the public
	// passkey/license routes) so they cover every route, not just these.

	// Swagger docs. Public (no apikey); enabled by default, disable with
	// SWAGGER_ENABLED=false to avoid exposing the API surface on a public host.
	if r.config == nil || r.config.SwaggerEnabled {
		eng.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	eng.GET("/favicon.ico", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	// Rotas para o gerenciador React (sem autenticação). Vite fingerprints
	// every file in /assets, so the URL changes whenever the content does:
	// serve them immutable so revisits and the PWA worker skip revalidation.
	assetsFS := gin.Dir("./manager/dist/assets", false)
	serveAsset := func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		c.FileFromFS(c.Param("filepath"), assetsFS)
	}
	eng.GET("/assets/*filepath", serveAsset)
	eng.HEAD("/assets/*filepath", serveAsset)

	// Ajuste nas rotas do manager para suportar client-side routing do React
	eng.GET("/manager/*any", serveManager())
	eng.GET("/manager", serveManager())

	// Public: the signed link is the credential, because a browser download cannot
	// send an API key.
	eng.GET("/download/:messageId", r.messageHandler.DownloadStoredMedia)

	// Meta's Cloud API webhook is public by design. POST is authenticated by
	// X-Hub-Signature-256, not by a WaMux API key.
	if r.cloudHandler != nil {
		eng.GET("/webhook/cloud", r.cloudHandler.WebhookVerify)
		eng.POST("/webhook/cloud", r.cloudHandler.WebhookReceive)
		eng.GET("/webhook/cloud/:appId", r.cloudHandler.WebhookVerify)
		eng.POST("/webhook/cloud/:appId", r.cloudHandler.WebhookReceive)
		eng.GET("/cloud/embedded/callback", r.cloudHandler.EmbeddedCallback)
		r.cloudHandler.RegisterPublicFeatureRoutes(eng)
	}

	if r.cloudHandler != nil {
		adminCloud := eng.Group("/cloud/admin")
		adminCloud.Use(r.authMiddleware.AuthAdmin)
		adminCloud.GET("/instances/:instanceId/diagnostics", r.cloudHandler.AdminDiagnostics)
	}

	eng.GET("/", r.serverHandler.Root)
	eng.GET("/server/ok", r.serverHandler.ServerOk)
	// Observability. /server/health is a compact JSON readiness probe; /metrics
	// is the Prometheus text format. Both are public (no apikey) like the other
	// health endpoints, and expose no message contents — only counts.
	eng.GET("/server/health", r.serverHandler.HealthHandler)
	// Explicit readiness probe: same payload, 503 when a critical check fails.
	eng.GET("/server/ready", r.serverHandler.ReadyHandler)
	// RBAC administration (global admin key or an admin RBAC token).
	if r.rbacHandler != nil {
		// Public password login (bcrypt) issuing a 24h RBAC session token.
		eng.POST("/rbac/login", r.rbacHandler.Login)
		rag := eng.Group("/rbac")
		rag.Use(r.authMiddleware.AuthAdmin)
		rag.GET("/users", r.rbacHandler.ListUsers)
		rag.POST("/users", r.rbacHandler.CreateUser)
		rag.PUT("/users/:id", r.rbacHandler.UpdateUser)
		rag.DELETE("/users/:id", r.rbacHandler.DeleteUser)
		rag.GET("/tokens", r.rbacHandler.ListTokens)
		rag.POST("/tokens", r.rbacHandler.CreateToken)
		rag.DELETE("/tokens/:id", r.rbacHandler.RevokeToken)
	}
	metricsAuth := "admin"
	if r.config != nil {
		metricsAuth = strings.ToLower(strings.TrimSpace(r.config.MetricsAuth))
	}
	switch metricsAuth {
	case "none":
		eng.GET("/metrics", r.serverHandler.MetricsHandler)
	case "loopback":
		eng.GET("/metrics", loopbackOnly(), r.serverHandler.MetricsHandler)
	default:
		eng.GET("/metrics", r.authMiddleware.AuthAdmin, r.serverHandler.MetricsHandler)
	}

	// The dashboard lives in the manager now; old links and bookmarks still land.
	eng.GET("/dashboard", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/manager")
	})
	// The system/message metrics the dashboard reads. Auth: Global API Key.
	eng.GET("/server/stats", r.authMiddleware.AuthAdmin, r.serverHandler.Stats)
	eng.GET("/server/audit", r.authMiddleware.AuthAdmin, r.serverHandler.Audit)

	routes := eng.Group("/instance")
	{
		routes.Use(r.authMiddleware.AuthAdmin)
		{
			routes.POST("/create", r.instanceHandler.Create)
			routes.GET("/all", r.instanceHandler.All)
			routes.GET("/inventory", r.instanceHandler.Inventory)
			routes.GET("/info/:instanceId", r.instanceHandler.Info)
			routes.PUT("/name/:instanceId", r.instanceHandler.Rename)
			routes.DELETE("/delete/:instanceId", r.instanceHandler.Delete)
			routes.POST("/proxy/:instanceId", r.instanceHandler.SetProxy)
			routes.GET("/proxy/:instanceId", r.instanceHandler.GetProxy)
			routes.POST("/proxy/:instanceId/test", r.instanceHandler.TestProxy)
			routes.POST("/proxy/:instanceId/reconnect", r.instanceHandler.ReconnectProxy)
			routes.DELETE("/proxy/:instanceId", r.instanceHandler.DeleteProxy)
			if r.proxyPool != nil {
				// Admin proxy pool: sticky least-loaded assignment for instances
				// without an explicit proxy.
				routes.GET("/proxy-pool", r.proxyPool.List)
				routes.POST("/proxy-pool", r.proxyPool.Create)
				routes.PUT("/proxy-pool/:id", r.proxyPool.Update)
				routes.DELETE("/proxy-pool/:id", r.proxyPool.Delete)
				routes.POST("/proxy-pool/release/:instanceId", r.proxyPool.Release)
			}
			routes.GET("/limits/:instanceId", r.instanceHandler.Limits)
			routes.POST("/forcereconnect/:instanceId", r.instanceHandler.ForceReconnect)
			routes.GET("/logs/:instanceId", r.instanceHandler.GetLogs)
			// Dashboard per-instance summaries (own profile picture + contact count).
			routes.GET("/overview/:instanceId", r.serverHandler.InstanceOverview)
			routes.GET("/overviews", r.serverHandler.InstanceOverviews)
		}
	}

	routes = eng.Group("/instance")
	{
		routes.Use(r.authMiddleware.Auth)
		{
			routes.POST("/connect", r.instanceHandler.Connect)
			routes.PUT("/settings", r.instanceHandler.UpdateSettings)
			routes.GET("/status", r.instanceHandler.Status)
			routes.GET("/qr", r.instanceHandler.Qr)
			routes.POST("/pair", r.jidValidationMiddleware.ValidateNumberField(), r.instanceHandler.Pair)
			routes.POST("/disconnect", r.instanceHandler.Disconnect)
			routes.POST("/reconnect", r.instanceHandler.Reconnect)
			routes.DELETE("/logout", r.instanceHandler.Logout)
			routes.GET("/:instanceId/advanced-settings", r.instanceHandler.GetAdvancedSettings)
			routes.PUT("/:instanceId/advanced-settings", r.instanceHandler.UpdateAdvancedSettings)
			if r.cloudHandler != nil {
				// Plan-compatible aliases; the token identifies the instance.
				routes.GET("/cloud/credentials", cloudOnly(), r.cloudHandler.GetCredentials)
				routes.PUT("/cloud/credentials", cloudOnly(), r.cloudHandler.SetCredentials)
				routes.POST("/cloud/verify", cloudOnly(), r.cloudHandler.Verify)
				routes.POST("/cloud/register", cloudOnly(), r.cloudHandler.Register)
				routes.POST("/cloud/deregister", cloudOnly(), r.cloudHandler.Deregister)
				routes.POST("/cloud/embedded/start", cloudOnly(), r.cloudHandler.StartEmbeddedSignup)
				routes.GET("/cloud/embedded/assets", cloudOnly(), r.cloudHandler.EmbeddedAssets)
				routes.POST("/cloud/embedded/select", cloudOnly(), r.cloudHandler.SelectEmbeddedAsset)
				routes.POST("/cloud/read", cloudOnly(), r.cloudHandler.MarkRead)
				routes.GET("/cloud/diagnostics", cloudOnly(), r.cloudHandler.Diagnostics)
				routes.GET("/cloud/contacts/:contactId", cloudOnly(), r.cloudHandler.GetContact)
				routes.POST("/cloud/contacts/:contactId/reconcile", cloudOnly(), r.cloudHandler.ReconcileContact)
				routes.GET("/cloud/identity-events", cloudOnly(), r.cloudHandler.ListIdentityEvents)
				routes.GET("/cloud/account-events", cloudOnly(), r.cloudHandler.ListAccountEvents)
				routes.GET("/cloud/account-events/:id", cloudOnly(), r.cloudHandler.GetAccountEvent)
				routes.GET("/cloud/business/phone-numbers", cloudOnly(), r.cloudHandler.ListBusinessPhoneNumbers)
				routes.GET("/cloud/business/phone-numbers/:id", cloudOnly(), r.cloudHandler.GetBusinessPhone)
				routes.POST("/cloud/business/phone-numbers/:id/register", cloudOnly(), r.cloudHandler.RegisterBusinessPhone)
				routes.POST("/cloud/business/phone-numbers/:id/deregister", cloudOnly(), r.cloudHandler.DeregisterBusinessPhone)
				routes.POST("/cloud/business/phone-numbers/:id/request-code", cloudOnly(), r.cloudHandler.RequestBusinessCode)
				routes.POST("/cloud/business/phone-numbers/:id/verify-code", cloudOnly(), r.cloudHandler.VerifyBusinessCode)
				routes.GET("/cloud/business/waba", cloudOnly(), r.cloudHandler.GetBusinessWABA)
				routes.GET("/cloud/business/wabas", cloudOnly(), r.cloudHandler.ListBusinessWABAs)
				routes.GET("/cloud/business/analytics", cloudOnly(), r.cloudHandler.GetBusinessAnalytics)
				routes.GET("/cloud/business/catalogs", cloudOnly(), r.cloudHandler.ListBusinessCatalogs)
				routes.POST("/cloud/business/catalogs", cloudOnly(), r.cloudHandler.CreateBusinessCatalog)
				routes.GET("/cloud/business/catalogs/:id/products", cloudOnly(), r.cloudHandler.ListBusinessProducts)
				routes.POST("/cloud/business/catalogs/:id/products", cloudOnly(), r.cloudHandler.CreateBusinessProduct)

				routes.GET("/cloud/templates", cloudOnly(), r.cloudHandler.ListTemplates)
				routes.GET("/cloud/templates/:name/:language", cloudOnly(), r.cloudHandler.GetTemplate)
				routes.POST("/cloud/templates/sync", cloudOnly(), r.cloudHandler.SyncTemplates)
				routes.POST("/cloud/templates", cloudOnly(), r.cloudHandler.CreateTemplate)
				routes.PUT("/cloud/templates/:name/:language", cloudOnly(), r.cloudHandler.UpdateTemplate)
				routes.DELETE("/cloud/templates/:name/:language", cloudOnly(), r.cloudHandler.DeleteTemplate)
				cloudFeature := routes.Group("/cloud")
				cloudFeature.Use(cloudOnly())
				r.cloudHandler.RegisterFeatureRoutes(cloudFeature)
			}
			// Per-instance webhook HMAC signing. The authenticated instance is
			// implied by the token, so no instance id is in the path.
			routes.POST("/hmac", r.instanceHandler.SetHmac)
			routes.GET("/hmac", r.instanceHandler.GetHmac)
			routes.DELETE("/hmac", r.instanceHandler.DeleteHmac)
			// Per-instance S3 media storage.
			routes.POST("/s3", r.instanceHandler.SetS3)
			routes.GET("/s3", r.instanceHandler.GetS3)
			routes.DELETE("/s3", r.instanceHandler.DeleteS3)
			routes.POST("/s3/test", r.instanceHandler.TestS3)
		}
	}

	if r.cloudHandler != nil {
		apps := eng.Group("/cloud")
		{
			apps.Use(r.authMiddleware.AuthAdmin)
			apps.GET("/apps", r.cloudHandler.ListApps)
			apps.POST("/apps", r.cloudHandler.SaveApp)
			apps.PUT("/apps/:appId", r.cloudHandler.SaveApp)
			apps.DELETE("/apps/:appId", r.cloudHandler.DeleteApp)
		}
		cloudRoutes := eng.Group("/cloud")
		{
			cloudRoutes.Use(r.authMiddleware.Auth)
			cloudRoutes.Use(cloudOnly())
			cloudRoutes.GET("/credentials", r.cloudHandler.GetCredentials)
			cloudRoutes.PUT("/credentials", r.cloudHandler.SetCredentials)
			cloudRoutes.POST("/verify", r.cloudHandler.Verify)
			cloudRoutes.POST("/register", r.cloudHandler.Register)
			cloudRoutes.POST("/deregister", r.cloudHandler.Deregister)
			cloudRoutes.POST("/embedded/start", r.cloudHandler.StartEmbeddedSignup)
			cloudRoutes.GET("/embedded/assets", r.cloudHandler.EmbeddedAssets)
			cloudRoutes.POST("/embedded/select", r.cloudHandler.SelectEmbeddedAsset)
			cloudRoutes.POST("/read", r.cloudHandler.MarkRead)
			cloudRoutes.GET("/diagnostics", r.cloudHandler.Diagnostics)
			cloudRoutes.GET("/profile", r.cloudHandler.GetBusinessProfile)
			cloudRoutes.POST("/profile", r.cloudHandler.UpdateBusinessProfile)
			cloudRoutes.POST("/profile/picture", r.cloudHandler.SetBusinessProfilePicture)
			cloudRoutes.POST("/coexistence/sync", r.cloudHandler.RequestCoexistenceSync)
			cloudRoutes.GET("/marketing-messages/status", r.cloudHandler.MarketingMessagesStatus)
			cloudRoutes.GET("/contacts/:contactId", r.cloudHandler.GetContact)
			cloudRoutes.POST("/contacts/:contactId/reconcile", r.cloudHandler.ReconcileContact)
			cloudRoutes.GET("/identity-events", r.cloudHandler.ListIdentityEvents)
			cloudRoutes.GET("/account-events", r.cloudHandler.ListAccountEvents)
			cloudRoutes.GET("/account-events/:id", r.cloudHandler.GetAccountEvent)
			cloudRoutes.GET("/business/phone-numbers", r.cloudHandler.ListBusinessPhoneNumbers)
			cloudRoutes.GET("/business/phone-numbers/:id", r.cloudHandler.GetBusinessPhone)
			cloudRoutes.POST("/business/phone-numbers/:id/register", r.cloudHandler.RegisterBusinessPhone)
			cloudRoutes.POST("/business/phone-numbers/:id/deregister", r.cloudHandler.DeregisterBusinessPhone)
			cloudRoutes.POST("/business/phone-numbers/:id/request-code", r.cloudHandler.RequestBusinessCode)
			cloudRoutes.POST("/business/phone-numbers/:id/verify-code", r.cloudHandler.VerifyBusinessCode)
			cloudRoutes.GET("/business/waba", r.cloudHandler.GetBusinessWABA)
			cloudRoutes.GET("/business/wabas", r.cloudHandler.ListBusinessWABAs)
			cloudRoutes.GET("/business/analytics", r.cloudHandler.GetBusinessAnalytics)
			cloudRoutes.GET("/business/catalogs", r.cloudHandler.ListBusinessCatalogs)
			cloudRoutes.POST("/business/catalogs", r.cloudHandler.CreateBusinessCatalog)
			cloudRoutes.GET("/business/catalogs/:id/products", r.cloudHandler.ListBusinessProducts)
			cloudRoutes.POST("/business/catalogs/:id/products", r.cloudHandler.CreateBusinessProduct)

			cloudRoutes.GET("/templates", r.cloudHandler.ListTemplates)
			cloudRoutes.GET("/templates/:name/:language", r.cloudHandler.GetTemplate)
			cloudRoutes.POST("/templates/sync", r.cloudHandler.SyncTemplates)
			cloudRoutes.POST("/templates", r.cloudHandler.CreateTemplate)
			cloudRoutes.PUT("/templates/:name/:language", r.cloudHandler.UpdateTemplate)
			cloudRoutes.DELETE("/templates/:name/:language", r.cloudHandler.DeleteTemplate)
			r.cloudHandler.RegisterFeatureRoutes(cloudRoutes)
		}
		templates := eng.Group("/template")
		{
			templates.Use(r.authMiddleware.Auth)
			templates.Use(cloudOnly())
			templates.GET("", r.cloudHandler.ListTemplates)
			templates.POST("", r.cloudHandler.CreateTemplate)
			templates.POST("/sync", r.cloudHandler.SyncTemplates)
			templates.PUT("/:name/:language", r.cloudHandler.UpdateTemplate)
			templates.DELETE("/:name/:language", r.cloudHandler.DeleteTemplate)
		}
	}

	routes = eng.Group("/send")
	{
		routes.Use(r.authMiddleware.Auth)
		// Observing an idempotent send is not a send: it must not consume the
		// per-instance send budget below.
		if r.idempotency != nil {
			routes.GET("/operations", r.idempotency.Operations)
			routes.GET("/operations/:operationId", r.idempotency.Operation)
		}
		// Per-instance send limits (MAX_INSTANCES-style tenant protection):
		// rate limit + concurrency cap, keyed by the authenticated instance.
		if r.sendGuard != nil {
			routes.Use(r.sendGuard.Middleware())
		}
		{
			// Every JSON send replays a repeated Idempotency-Key. Multipart media
			// uploads are guarded first and hashed from the spooled form. An album
			// is the exception: it is several WhatsApp messages, and the handler
			// rejects the header.
			routes.POST("/text", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendText)...)
			routes.POST("/link", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendLink)...)
			routes.POST("/template", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberField(), r.sendHandler.SendTemplate)...)
			routes.POST("/media", r.withUploadIdempotency(r.uploadGuard(), r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendMedia)...)
			routes.POST("/album", r.uploadGuard(), r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendAlbum)
			routes.POST("/poll", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendPoll)...)
			routes.POST("/poll/vote", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendPollVote)...)
			routes.POST("/sticker", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendSticker)...)
			routes.POST("/location", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendLocation)...)
			routes.POST("/contact", r.withIdempotency(r.jidValidationMiddleware.ValidateContactFields(), r.sendHandler.SendContact)...)
			routes.POST("/button", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendButton)...)
			routes.POST("/list", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendList)...)
			routes.POST("/carousel", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendCarousel)...)
			routes.POST("/event", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendEvent)...)
			routes.POST("/product", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendProduct)...)
			routes.POST("/product-list", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendProductList)...)
			routes.POST("/catalog", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendCatalog)...)
			routes.POST("/contact-request", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendContactRequest)...)
			routes.POST("/request-contact-info", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendContactRequest)...)
			routes.POST("/location-request", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendLocationRequest)...)
			routes.POST("/call-button", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendCallButton)...)
			routes.POST("/address", r.withIdempotency(r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.sendHandler.SendAddress)...)
			routes.POST("/status/text", r.withIdempotency(r.sendHandler.SendStatusText)...)
			routes.POST("/status/media", r.withUploadIdempotency(r.uploadGuard(), r.sendHandler.SendStatusMedia)...)
			if r.outbox != nil {
				routes.POST("/async/text", r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.outbox.CreateText)
				routes.POST("/async/media", r.uploadGuard(), r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.outbox.CreateMedia)
				routes.GET("/async/:jobId", r.outbox.GetJob)
			}
			// Carries base64 audio, so it gets the upload cap rather than the
			// default body cap.
			routes.POST("/transcribe", r.transcribeGuard(), r.sendHandler.TranscribeAudio)
		}
	}
	routes = eng.Group("/user")
	{
		routes.Use(r.authMiddleware.Auth)
		// block, unblock, blocklist, profileStatus and profilePicture also serve
		// Cloud instances (pkg/user/router); the rest need WhatsApp Web.
		{
			routes.POST("/info", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.userHandler.GetUser)
			routes.POST("/check", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberFieldWithFormatJid(), r.userHandler.CheckUser)
			routes.POST("/avatar", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.userHandler.GetAvatar)
			routes.POST("/avatars", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.userHandler.GetAvatars)
			routes.GET("/contacts", whatsAppWebOnly(), r.userHandler.GetContacts)
			routes.POST("/savecontact", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.userHandler.SaveContact)
			routes.POST("/contacts", whatsAppWebOnly(), r.userHandler.SaveContact) // legacy alias for /savecontact
			routes.GET("/privacy", whatsAppWebOnly(), r.userHandler.GetPrivacy)
			routes.POST("/privacy", whatsAppWebOnly(), r.userHandler.SetPrivacy)
			routes.POST("/block", r.jidValidationMiddleware.ValidateNumberField(), r.userHandler.BlockContact)
			routes.POST("/unblock", r.jidValidationMiddleware.ValidateNumberField(), r.userHandler.UnblockContact)
			routes.GET("/blocklist", r.userHandler.GetBlockList)
			routes.POST("/profilePicture", r.userHandler.SetProfilePicture)
			routes.POST("/profileName", whatsAppWebOnly(), r.userHandler.SetProfileName)
			routes.POST("/profileStatus", r.userHandler.SetProfileStatus)
			routes.POST("/lid", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateJIDFields("lid", "groupJid"), r.userHandler.ResolveLid)
		}
	}
	routes = eng.Group("/message")
	{
		routes.Use(r.authMiddleware.Auth)
		// react and markread also serve Cloud instances (the handler routes them);
		// the rest need WhatsApp Web.
		{
			routes.POST("/react", r.jidValidationMiddleware.ValidateJIDFields("number"), r.messageHandler.React)
			routes.POST("/presence", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.messageHandler.ChatPresence)
			routes.POST("/subscribe", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.messageHandler.SubscribePresence)
			routes.POST("/markread", r.jidValidationMiddleware.ValidateNumberField(), r.messageHandler.MarkRead)
			routes.POST("/markplayed", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.messageHandler.MarkPlayed)
			routes.POST("/downloadmedia", whatsAppWebOnly(), r.messageHandler.DownloadMedia)
			routes.POST("/status", whatsAppWebOnly(), r.messageHandler.GetMessageStatus)
			routes.POST("/delete", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.messageHandler.DeleteMessageEveryone)
			routes.POST("/edit", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.messageHandler.EditMessage)
		}
	}
	routes = eng.Group("/chat")
	{
		routes.Use(r.authMiddleware.Auth)
		// Stored history, chats, contacts and media are read from the database
		// and work for Cloud instances; the chat actions need WhatsApp Web.
		{
			routes.POST("/pin", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatPin)
			routes.POST("/unpin", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatUnpin)
			routes.POST("/archive", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatArchive)
			routes.POST("/unarchive", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatUnarchive)
			routes.POST("/markunread", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatMarkUnread)
			routes.POST("/mute", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatMute)
			routes.POST("/unmute", whatsAppWebOnly(), r.jidValidationMiddleware.ValidateNumberField(), r.chatHandler.ChatUnmute)
			routes.POST("/ephemeral", whatsAppWebOnly(), r.chatHandler.SetEphemeralExpiration)
			routes.POST("/history-sync", whatsAppWebOnly(), r.chatHandler.HistorySyncRequest)
			routes.POST("/history-sync/jobs", whatsAppWebOnly(), r.chatHandler.CreateHistorySyncJob)
			routes.GET("/history-sync/jobs", whatsAppWebOnly(), r.chatHandler.ListHistorySyncJobs)
			routes.GET("/history-sync/jobs/:jobId", whatsAppWebOnly(), r.chatHandler.GetHistorySyncJob)
			routes.DELETE("/history-sync/jobs/:jobId", whatsAppWebOnly(), r.chatHandler.CancelHistorySyncJob)
			routes.POST("/history-sync/jobs/:jobId/resume", whatsAppWebOnly(), r.chatHandler.ResumeHistorySyncJob)
			routes.POST("/lidMapping", whatsAppWebOnly(), r.chatHandler.LidMapping)
			// Read stored history back (requires DATABASE_SAVE_MESSAGES).
			routes.GET("/history", r.messageHandler.GetHistory)
			routes.GET("/history/search", r.messageHandler.SearchHistory)
			routes.GET("/history/context", whatsAppWebOnly(), r.messageHandler.GetHistoryContext)
			routes.GET("/media-gallery", r.messageHandler.GetMediaGallery)
			routes.GET("/history/capabilities", r.messageHandler.HistoryCapabilities)
			routes.GET("/chats", r.messageHandler.ListChats)
			routes.POST("/read", r.messageHandler.MarkChatRead)
			routes.GET("/contacts", r.messageHandler.Contacts)
			routes.GET("/senders", r.messageHandler.SenderNames)
			routes.GET("/contact-info", whatsAppWebOnly(), r.messageHandler.ContactInfo)
			routes.GET("/media/:messageId", r.messageHandler.ServeMedia)
			routes.POST("/media/recover", whatsAppWebOnly(), r.messageHandler.RecoverChatMedia)
			routes.GET("/media-recovery/jobs", whatsAppWebOnly(), r.messageHandler.ListMediaRecoveryJobs)
			routes.POST("/media-recovery/audit", whatsAppWebOnly(), r.messageHandler.StartMediaAudit)
			routes.GET("/media-recovery/audit", whatsAppWebOnly(), r.messageHandler.GetMediaAudit)
			routes.POST("/media-recovery/audit/cancel", whatsAppWebOnly(), r.messageHandler.CancelMediaAudit)
			routes.GET("/media-recovery/archive", whatsAppWebOnly(), r.messageHandler.ArchiveChatMedia)
			routes.POST("/media/:messageId/retry", whatsAppWebOnly(), r.messageHandler.RecoverMedia)
			routes.POST("/media/:messageId/link", r.messageHandler.MediaDownloadLink)
			routes.GET("/media/:messageId/preview", r.messageHandler.MediaPreview)
		}
	}
	routes = eng.Group("/group")
	{
		routes.Use(r.authMiddleware.Auth)
		routes.Use(whatsAppWebOnly())
		{
			routes.GET("/list", r.groupHandler.ListGroups)
			routes.POST("/info", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.GetGroupInfo)
			routes.POST("/invitelink", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.GetGroupInviteLink)
			routes.POST("/photo", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.SetGroupPhoto)
			routes.POST("/name", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.SetGroupName)
			routes.POST("/description", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.SetGroupDescription)
			routes.POST("/create", r.jidValidationMiddleware.ValidateMultipleNumbers("participants"), r.groupHandler.CreateGroup)
			routes.POST("/participant", r.jidValidationMiddleware.ValidateMultipleNumbers("participants"), r.groupHandler.UpdateParticipant)
			routes.GET("/myall", r.groupHandler.GetMyGroups)
			routes.POST("/join", r.groupHandler.JoinGroupLink)
			routes.POST("/leave", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.LeaveGroup)
			routes.POST("/settings", r.jidValidationMiddleware.ValidateNumberField(), r.groupHandler.UpdateGroupSettings)
			// Join-request management (requires join-approval mode + admin).
			routes.POST("/requestparticipants", r.jidValidationMiddleware.ValidateJIDFields("groupJid"), r.groupHandler.GetGroupRequestParticipants)
			routes.POST("/updaterequestparticipants", r.jidValidationMiddleware.ValidateJIDFields("groupJid"), r.jidValidationMiddleware.ValidateMultipleNumbers("participants"), r.groupHandler.UpdateGroupRequestParticipants)
			// Member tags (participants set their own tag; handled as protocol messages).
			routes.GET("/participants/tags", r.groupHandler.GetGroupParticipantTags)
			routes.PUT("/participants/tags/my", r.groupHandler.SetGroupMemberTag)
			// Group message-history sharing permission (WAHA member-share-history-mode).
			routes.GET("/settings/security/member-share-history-mode", r.groupHandler.GetMemberShareHistoryMode)
			routes.PUT("/settings/security/member-share-history-mode", r.groupHandler.SetMemberShareHistoryMode)
		}
	}
	routes = eng.Group("/call")
	{
		routes.Use(r.authMiddleware.Auth)
		routes.Use(whatsAppWebOnly())
		{
			routes.POST("/reject", r.jidValidationMiddleware.ValidateNumberField(), r.callHandler.RejectCall)
			routes.POST("/start", r.callHandler.StartCall)
			routes.POST("/accept", r.callHandler.AcceptCall)
			routes.POST("/end", r.callHandler.EndCall)
			routes.POST("/recording/start", r.callHandler.StartRecording)
			routes.POST("/recording/stop", r.callHandler.StopRecording)
			routes.GET("/recordings", r.callHandler.ListRecordings)
			routes.GET("/recordings/:id/download", r.callHandler.DownloadRecording)
			routes.POST("/group/start", r.callHandler.StartGroupCall)
			routes.POST("/group/add", r.callHandler.GroupCallAddParticipant)
			routes.POST("/group/ring", r.callHandler.GroupCallRingParticipant)
			routes.POST("/group/admit", r.callHandler.GroupCallAdmit)
			routes.POST("/group/deny", r.callHandler.GroupCallDeny)
			routes.POST("/group/hand", r.callHandler.GroupCallSetHand)
			routes.GET("/group/state", r.callHandler.GroupCallState)
			routes.GET("/active", r.callHandler.ActiveCalls)
			// Browser WS clients authenticate with ?ticket= instead of the
			// apikey header; Auth lets those through and the handler
			// resolves the ticket (see mediaInstanceID).
			routes.GET("/media/:callId", r.callHandler.MediaBridge)
		}
	}
	routes = eng.Group("/community")
	{
		routes.Use(r.authMiddleware.Auth)
		routes.Use(whatsAppWebOnly())
		{
			routes.POST("/create", r.communityHandler.CreateCommunity)
			routes.POST("/add", r.jidValidationMiddleware.ValidateJIDFields("number", "communityId"), r.communityHandler.CommunityAdd)
			routes.POST("/remove", r.jidValidationMiddleware.ValidateJIDFields("number", "communityId"), r.communityHandler.CommunityRemove)
		}
	}
	routes = eng.Group("/label")
	{
		routes.Use(r.authMiddleware.Auth)
		routes.Use(whatsAppWebOnly())
		{
			routes.POST("/chat", r.jidValidationMiddleware.ValidateNumberField(), r.labelHandler.ChatLabel)
			routes.POST("/message", r.labelHandler.MessageLabel)
			routes.POST("/edit", r.labelHandler.EditLabel)
			routes.GET("/list", r.labelHandler.GetLabels)
		}
	}
	routes = eng.Group("/unlabel")
	{
		routes.Use(r.authMiddleware.Auth)
		routes.Use(whatsAppWebOnly())
		{
			routes.POST("/chat", r.jidValidationMiddleware.ValidateNumberField(), r.labelHandler.ChatUnlabel)
			routes.POST("/message", r.labelHandler.MessageUnlabel)
		}
	}
	routes = eng.Group("/newsletter")
	{
		routes.Use(r.authMiddleware.Auth)
		routes.Use(whatsAppWebOnly())
		{
			routes.POST("/create", r.newsletterHandler.CreateNewsletter)
			routes.GET("/list", r.newsletterHandler.ListNewsletter)
			routes.POST("/info", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.GetNewsletter)
			routes.POST("/link", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.GetNewsletterInvite)
			routes.POST("/subscribe", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.SubscribeNewsletter)
			routes.POST("/follow", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.FollowNewsletter)
			routes.POST("/leave", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.LeaveNewsletter)
			routes.POST("/mute", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.MuteNewsletter)
			routes.POST("/unmute", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.UnmuteNewsletter)
			routes.POST("/messages", r.jidValidationMiddleware.ValidateJIDFields("newsletterId"), r.newsletterHandler.GetNewsletterMessages)
		}
	}

	// NOVO: Rotas de Enquetes (Polls)
	routes = eng.Group("/polls")
	{
		routes.Use(r.authMiddleware.Auth)
		{
			routes.GET("/:pollMessageId/results", r.pollHandler.GetPollResults)
		}
	}

	// Typebot. Auth by instance token: each instance only sees its own bots and
	// sessions.
	routes = eng.Group("/typebot")
	{
		routes.Use(r.authMiddleware.Auth)
		{
			routes.POST("", r.typebotHandler.CreateBot)
			routes.GET("", r.typebotHandler.ListBots)

			// Session routes come before /:id so Gin does not treat "sessions"
			// as a bot id.
			routes.GET("/sessions", r.typebotHandler.ListSessions)
			routes.POST("/changeStatus", r.typebotHandler.ChangeSessionStatus)
			routes.PUT("/sessions/:id/status", r.typebotHandler.UpdateSessionStatus)
			routes.DELETE("/sessions/:id", r.typebotHandler.DeleteSession)

			routes.PUT("/:id", r.typebotHandler.UpdateBot)
			routes.DELETE("/:id", r.typebotHandler.DeleteBot)
		}
	}

	// Chatwoot. Config/sessions by instance token; the webhook receiver is
	// unauthenticated (HMAC secret verified in the handler).
	routes = eng.Group("/chatwoot")
	{
		routes.POST("/webhook/:instanceId", r.chatwootHandler.HandleWebhook)
		routes.Use(r.authMiddleware.Auth)
		{
			routes.POST("", r.chatwootHandler.CreateConfig)
			routes.GET("", r.chatwootHandler.GetConfig)
			routes.GET("/sessions", r.chatwootHandler.ListSessions)
			routes.DELETE("/sessions/:id", r.chatwootHandler.DeleteSession)
			routes.PUT("/:id", r.chatwootHandler.UpdateConfig)
			routes.DELETE("/:id", r.chatwootHandler.DeleteConfig)
		}
	}

	// AI agent configuration/sessions by instance token.
	routes = eng.Group("/ai")
	{
		routes.Use(r.authMiddleware.Auth)
		{
			routes.POST("", r.aiHandler.CreateConfig)
			routes.GET("", r.aiHandler.GetConfig)
			routes.GET("/sessions", r.aiHandler.ListSessions)
			routes.DELETE("/sessions/:id", r.aiHandler.DeleteSession)
			routes.PUT("/:id", r.aiHandler.UpdateConfig)
			routes.DELETE("/:id", r.aiHandler.DeleteConfig)
		}
	}

	// Unknown routes return a NestJS-style JSON 404 instead of Gin's default
	// "404 page not found" text, which is wrong for both humans and API clients.
	eng.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"status": http.StatusNotFound,
			"error":  "Not Found",
			"response": gin.H{
				"message": []string{"Cannot " + c.Request.Method + " " + c.Request.URL.Path},
			},
		})
	})

	// Method mismatch on a known path: also 404, NestJS-style.
	eng.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{
			"status": http.StatusNotFound,
			"error":  "Not Found",
			"response": gin.H{
				"message": []string{"Cannot " + c.Request.Method + " " + c.Request.URL.Path},
			},
		})
	})

}

func NewRouter(
	config *config.Config,
	authMiddleware auth_middleware.Middleware,
	instanceHandler instance_handler.InstanceHandler,
	userHandler user_handler.UserHandler,
	sendHandler send_handler.SendHandler,
	messageHandler message_handler.MessageHandler,
	chatHandler chat_handler.ChatHandler,
	groupHandler group_handler.GroupHandler,
	callHandler call_handler.CallHandler,
	communityHandler community_handler.CommunityHandler,
	labelHandler label_handler.LabelHandler,
	newsletterHandler newsletter_handler.NewsletterHandler,
	pollHandler *poll_handler.PollHandler,
	serverHandler server_handler.ServerHandler,
	typebotHandler typebot_handler.TypebotHandler,
	cloudHandler *cloud_handler.Handler,
	chatwootHandler chatwoot_handler.ChatwootHandler,
	aiHandler aiagent_handler.AIHandler,
	rbacHandler rbac_handler.Handler,
) *Routes {
	return &Routes{
		config:                  config,
		authMiddleware:          authMiddleware,
		jidValidationMiddleware: auth_middleware.NewJIDValidationMiddleware(),
		instanceHandler:         instanceHandler,
		userHandler:             userHandler,
		sendHandler:             sendHandler,
		messageHandler:          messageHandler,
		chatHandler:             chatHandler,
		groupHandler:            groupHandler,
		callHandler:             callHandler,
		communityHandler:        communityHandler,
		labelHandler:            labelHandler,
		newsletterHandler:       newsletterHandler,
		pollHandler:             pollHandler,
		serverHandler:           serverHandler,
		typebotHandler:          typebotHandler,
		chatwootHandler:         chatwootHandler,
		aiHandler:               aiHandler,
		rbacHandler:             rbacHandler,
		cloudHandler:            cloudHandler,
		sendGuard:               httpguard.NewSendGuard(config.SendRateLimitPerMinute, config.SendMaxConcurrent),
	}
}
