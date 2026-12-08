package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"mime"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v3"
)

var (
	cspMu        sync.RWMutex
	scriptHashes []string
)

func currentCSP() string {
	cspMu.RLock()
	defer cspMu.RUnlock()
	src := "'self'"
	for _, h := range scriptHashes {
		src += " '" + h + "'"
	}
	return "default-src 'self'; script-src " + src + "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
}

var inlineScript = regexp.MustCompile(`(?s)<script(?:\s[^>]*)?>(.*?)</script>`)
var scriptWithSrc = regexp.MustCompile(`(?i)<script[^>]*\ssrc=`)

// allowInlineScripts reads the built index.html and allows exactly the inline scripts it contains (the theme and language
// bootstrap that must run before first paint), by hash. Nothing else inline is allowed.
func allowInlineScripts(index []byte) {
	var hs []string
	for _, m := range inlineScript.FindAllSubmatch(index, -1) {
		if scriptWithSrc.Match(m[0][:min(len(m[0]), 200)]) && len(bytes.TrimSpace(m[1])) == 0 {
			continue
		}
		sum := sha256.Sum256(m[1])
		hs = append(hs, "sha256-"+base64.StdEncoding.EncodeToString(sum[:]))
	}
	cspMu.Lock()
	scriptHashes = hs
	cspMu.Unlock()
}

// SecurityHeaders for every response. HSTS belongs to the TLS proxy.
func SecurityHeaders(c fiber.Ctx) error {
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	c.Set("X-Frame-Options", "DENY")
	c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if !strings.HasPrefix(c.Path(), "/docs") {
		c.Set("Content-Security-Policy", currentCSP())
	}
	return c.Next()
}

// MountDocs serves the static documentation site at /docs.
func MountDocs(app *fiber.App, dir string) {
	if dir == "" {
		return
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return
	}
	// Fiber's default routing treats /docs and /docs/ as one route, so a redirect between them loops forever.
	app.Get("/docs", func(c fiber.Ctx) error {
		c.Set("Cache-Control", "no-cache")
		return c.SendFile(filepath.Join(dir, "index.html"))
	})
	app.Get("/docs/*", func(c fiber.Ctx) error {
		rel := path.Clean("/" + c.Params("*"))
		full := filepath.Join(dir, filepath.FromSlash(rel))
		try := []string{full, full + ".html", filepath.Join(full, "index.html")}
		for _, f := range try {
			if st, err := os.Stat(f); err == nil && !st.IsDir() {
				c.Set("Cache-Control", cacheFor(rel))
				return c.SendFile(f)
			}
		}
		if f := filepath.Join(dir, "404.html"); fileExists(f) {
			c.Status(404)
			return c.SendFile(f)
		}
		return fiber.NewError(404, "Not found")
	})
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func cacheFor(p string) string {
	if strings.Contains(p, "/_astro/") || strings.Contains(p, "/assets/") {
		return "public, max-age=31536000, immutable"
	}
	return "public, max-age=300"
}

// MountSPA serves the embedded web app with history fallback. API and docs paths never fall back.
func MountSPA(app *fiber.App, dist fs.FS) {
	if dist == nil {
		app.Get("/", func(c fiber.Ctx) error {
			return c.Type("html").SendString("<!doctype html><title>Preflight</title><p>Preflight API is running. The web app is not embedded in this build.</p>")
		})
		return
	}
	if idx, err := fs.ReadFile(dist, "index.html"); err == nil {
		allowInlineScripts(idx)
	}
	serve := func(c fiber.Ctx) error {
		p := path.Clean("/" + c.Path())
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/scim/") || p == "/mcp" || strings.HasPrefix(p, "/docs") || strings.HasPrefix(p, "/.well-known/") {
			return fiber.NewError(404, "Not found")
		}
		name := strings.TrimPrefix(p, "/")
		if name == "" || strings.HasSuffix(name, ".go") {
			name = "index.html"
		}
		b, err := fs.ReadFile(dist, name)
		if err != nil {
			if path.Ext(name) != "" && !strings.HasSuffix(name, ".html") { // a missing asset is a 404, not the app shell
				return fiber.NewError(404, "Not found")
			}
			name = "index.html"
			b, err = fs.ReadFile(dist, name)
			if err != nil {
				return fiber.NewError(404, "Not found")
			}
		}
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			c.Set("Content-Type", ct)
		}
		if strings.HasPrefix(name, "assets/") {
			c.Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			c.Set("Cache-Control", "no-cache")
		}
		return c.Send(b)
	}
	app.Get("/*", serve)
}
