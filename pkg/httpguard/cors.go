package httpguard

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// CORSMiddleware applies an origin allowlist.
//
// The old handler always sent `Access-Control-Allow-Origin: *` together with
// `Access-Control-Allow-Credentials: true`. That pair is invalid per the CORS
// spec — browsers reject a wildcard origin when credentials are allowed — so it
// was simultaneously unsafe and non-functional. Here the origin is echoed back
// only when it is explicitly allowed, which is what credentialed requests need.
//
// allowed may contain:
//   - "*"          → reflect any origin (no credentials). Convenient for local
//     development, but it is opt-in, never the default.
//   - exact origins ("https://app.example.com")
//   - a host suffix wildcard ("https://*.example.com")
//
// An empty allowlist disables cross-origin access entirely (same-origin only),
// which is the safe default for a self-hosted API.
func CORSMiddleware(allowed []string) gin.HandlerFunc {
	exact := make(map[string]struct{}, len(allowed))
	var suffixes []wildcard
	reflectAny := false

	for _, origin := range allowed {
		origin = strings.TrimSpace(strings.ToLower(origin))
		if origin == "" {
			continue
		}
		switch {
		case origin == "*":
			reflectAny = true
		case strings.Contains(origin, "*."):
			// "https://*.example.com" -> match host suffix ".example.com".
			idx := strings.Index(origin, "*.")
			// Keep the scheme: "https://*.example.com" must not also admit
			// http:// origins (a network attacker can serve those).
			suffixes = append(suffixes, wildcard{scheme: origin[:idx], suffix: origin[idx+1:]}) // keep the leading dot
		default:
			exact[origin] = struct{}{}
		}
	}

	return func(c *gin.Context) {
		origin := strings.ToLower(c.GetHeader("Origin"))

		allowedOrigin, withCredentials := matchOrigin(origin, exact, suffixes, reflectAny)
		if allowedOrigin == "" {
			// Not an allowed origin: no CORS headers. Same-origin requests are
			// unaffected (the browser does not need the headers for them).
			if c.Request.Method == "OPTIONS" {
				c.AbortWithStatus(204)
				return
			}
			c.Next()
			return
		}

		c.Header("Access-Control-Allow-Origin", allowedOrigin)
		c.Header("Vary", "Origin")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, Accept, Cache-Control, X-Requested-With, apikey, ApiKey")
		c.Header("Access-Control-Expose-Headers", "Content-Length")
		if withCredentials {
			c.Header("Access-Control-Allow-Credentials", "true")
		}

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

// matchOrigin returns the value to echo in Access-Control-Allow-Origin and
// whether credentials may be allowed. A reflected wildcard never allows
// credentials (the spec forbids the combination).
// wildcard is one "scheme://*.domain" entry. An empty scheme (a bare
// "*.domain" entry) matches any scheme.
type wildcard struct {
	scheme string
	suffix string
}

func (w wildcard) matches(origin string) bool {
	if !strings.HasPrefix(origin, w.scheme) || !strings.HasSuffix(origin, w.suffix) {
		return false
	}
	// The part the * stands for: at least one character, and never a scheme
	// or path separator (an origin has neither between scheme and host).
	middle := origin[len(w.scheme) : len(origin)-len(w.suffix)]
	if w.scheme == "" {
		if i := strings.Index(middle, "://"); i >= 0 {
			middle = middle[i+3:]
		}
	}
	return middle != "" && !strings.ContainsAny(middle, "/")
}

func matchOrigin(origin string, exact map[string]struct{}, suffixes []wildcard, reflectAny bool) (string, bool) {
	if origin == "" {
		return "", false
	}
	if _, ok := exact[origin]; ok {
		return origin, true
	}
	for _, suf := range suffixes {
		// origin is "scheme://host": match on the host part's suffix.
		if suf.matches(origin) {
			return origin, true
		}
	}
	if reflectAny {
		return "*", false
	}
	return "", false
}
