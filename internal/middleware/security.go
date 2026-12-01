package middleware

import (
	"net/http"
	"strings"

	"fondasi/internal/assets"
)

// Security headers standar. Catatan CSP:
// - 'unsafe-eval' WAJIB untuk hx-on:* (HTMX compile expression via Function)
//   dan ekspresi Alpine. Tanpa ini form reset + delete tidak jalan.
// - Tanpa 'unsafe-inline': semua JS kita eksternal (/static/app.js, CDN).
//   Jangan tambah onclick="..." inline — pakai hx-on:click.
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
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// CacheStatic: file hasil hash (app.<hash>.css) -> immutable 1 tahun;
// file plain (dev) -> max-age pendek agar aman tanpa hash.
func CacheStatic() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if assets.Immutable(r.URL.Path) {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			next.ServeHTTP(w, r)
		})
	}
}
