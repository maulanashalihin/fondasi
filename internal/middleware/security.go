package middleware

import (
	"net/http"
	"strings"

	"github.com/maulanashalihin/fondasi/internal/assets"
)

// Security headers standar. Catatan CSP:
//   - 'unsafe-eval' is REQUIRED for hx-on:* (HTMX compiles expressions via Function)
//     and Alpine expressions. Without it form reset + delete break.
//   - No 'unsafe-inline': all our JS is external (/static/app.js, CDN).
//     Never add inline onclick="..." — use hx-on:click.
//
// Halaman HTML group merender konten per-user + form CSRF: Cache-Control
// private,no-store agar shared cache tidak menyimpan dan browser tidak
// menyajikan salinan basi (form basi = token CSRF mati).
func Security(next http.Handler) http.Handler {
	csp := strings.Join([]string{
		"default-src 'self'",
		"base-uri 'self'",
		"object-src 'none'",
		"frame-ancestors 'self'",
		"img-src 'self' data:",
		"font-src 'self' data:",
		"style-src 'self' 'unsafe-inline'",
		"script-src 'self' https://cdn.jsdelivr.net https://unpkg.com 'unsafe-eval'",
		"connect-src 'self'",
		"form-action 'self'",
	}, "; ")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "private, no-store")
		h.Set("Content-Security-Policy", csp)
		// Pin this host to HTTPS once the browser has seen it over TLS.
		// Exact host only: no includeSubDomains (subdomains under it are
		// not guaranteed HTTPS) and no preload (reversible via max-age).
		// Plain-HTTP responses never carry it (browsers would ignore it
		// anyway), so dev/localhost stays unaffected.
		if isTLS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// SecurityMinimal: transport-level headers for machine endpoints
// (/healthz, /static/*, /favicon.ico, /.well-known/*). No HTML is rendered
// there, so the document-oriented headers (CSP, referrer, permissions)
// would be dead bytes.
func SecurityMinimal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		next.ServeHTTP(w, r)
	})
}

// CachePublic: /public/* brand/feature images (favicons, og-image) use
// plain unhashed filenames, so immutable would risk stale-forever on
// rename-free updates. A bounded 1-day max-age still lets browsers and
// edge caches (HIT) work with at most a day of staleness. A handler-set
// Cache-Control always wins when already present (e.g. no-store on a
// 404 miss — same poison-404 guard as the static wrapper in routes.go).
func CachePublic() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if w.Header().Get("Cache-Control") == "" {
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CacheStatic: hashed files (app.<hash>.css) -> immutable 1 year.
// No manifest (dev, or forgot to run assets) -> no-store, so devs never
// need a hard refresh and stale prod assets are impossible.
func CacheStatic() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if assets.Immutable(r.URL.Path) {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-store")
			}
			next.ServeHTTP(w, r)
		})
	}
}
