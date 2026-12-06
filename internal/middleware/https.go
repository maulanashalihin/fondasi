package middleware

import (
	"net/http"
	"strings"
)

// isTLS reports whether the request arrived over HTTPS, directly or
// behind a reverse proxy (Cloudflare/Caddy) forwarding the scheme in
// X-Forwarded-Proto. Same rule the Secure cookie and CSRF checks use.
func isTLS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// ForceHTTPS redirects plain-HTTP requests to the https:// equivalent,
// preserving path and query. Pass true when the public URL is HTTPS
// (BASE_URL=https://...): with an http:// BASE_URL (bare-IP installs
// without a domain) it stays off so direct-IP deploys keep working.
// Mount it on the HTML group only — machine endpoints (/healthz,
// /static, /favicon.ico, /.well-known/*) stay plain HTTP so local
// health polls and edge fetches never break. 307 keeps the method and
// body intact (a 301 would downgrade POSTs to GET and drop form data).
func ForceHTTPS(enabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if enabled && !isTLS(r) {
				u := *r.URL
				u.Scheme = "https"
				u.Host = r.Host
				http.Redirect(w, r, u.String(), http.StatusTemporaryRedirect)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
