package routes

import (
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagerAssetPathAllowsOnlyKnownFiles(t *testing.T) {
	allowed := map[string]string{
		"sw.js":                "./manager/dist/sw.js",
		"manifest.webmanifest": "./manager/dist/manifest.webmanifest",
		"icons/icon-192.png":   "./manager/dist/icons/icon-192.png",
		"icons/icon-512.png":   "./manager/dist/icons/icon-512.png",
	}
	for input, want := range allowed {
		got, ok := managerAssetPath(input)
		if !ok || got != want {
			t.Errorf("managerAssetPath(%q) = %q, %v; want %q, true", input, got, ok, want)
		}
	}

	for _, input := range []string{
		"",
		"../index.html",
		"icons/",
		"icons/../index.html",
		"icons/icon-192.png/../../secret",
		`icons\..\index.html`,
		"icons/other.png",
	} {
		if got, ok := managerAssetPath(input); ok || got != "" {
			t.Errorf("managerAssetPath(%q) = %q, true; want rejected", input, got)
		}
	}
}

func TestManagerCSPHashesInlineScripts(t *testing.T) {
	inline := "\n      (function () { document.documentElement.classList.add('dark'); })();\n    "
	html := "<html><head><script>" + inline + "</script>" +
		`<script type="module" crossorigin src="/assets/index.js"></script></head></html>`
	path := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(path, []byte(html), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(inline))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"

	csp := managerCSP(path)
	if !strings.Contains(csp, "script-src 'self' "+want) {
		t.Fatalf("inline script not allowed by hash: %s", csp)
	}
	for _, d := range []string{"object-src 'none'", "frame-ancestors 'none'", "base-uri 'self'"} {
		if !strings.Contains(csp, d) {
			t.Errorf("missing %q in %s", d, csp)
		}
	}
	if strings.Contains(csp, "'unsafe-inline' ") && strings.Contains(strings.SplitN(csp, "script-src", 2)[1], "unsafe-inline") {
		t.Errorf("script-src allows unsafe-inline: %s", csp)
	}
}

// The real build must keep its inline theme script allowed, or the manager
// flashes the wrong theme on every load.
func TestManagerCSPMatchesBuiltIndex(t *testing.T) {
	path := filepath.Join("..", "..", "manager", "dist", "index.html")
	html, err := os.ReadFile(path)
	if err != nil {
		t.Skip("manager/dist not built")
	}
	m := inlineScriptRe.FindSubmatch(html)
	if m == nil {
		t.Skip("built index has no inline script")
	}
	sum := sha256.Sum256(m[1])
	if !strings.Contains(managerCSP(path), base64.StdEncoding.EncodeToString(sum[:])) {
		t.Fatal("built inline script is not in the CSP")
	}
}
