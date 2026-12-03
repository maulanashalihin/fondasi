package middleware

import (
	"net/http"

	"github.com/justinas/nosurf"
)

// CSRF wraps next with nosurf (double-submit cookie). secure must be true
// in prod (https): browsers drop Secure cookies set over plain HTTP, so dev
// keeps it false. The base cookie is explicit — nosurf's zero-value
// defaults carry no HttpOnly, Secure, Path or SameSite.
func CSRF(next http.Handler, secure bool) http.Handler {
	csrf := nosurf.New(next)
	csrf.SetBaseCookie(http.Cookie{
		HttpOnly: true,
		Secure:   secure,
		Path:     "/",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   nosurf.MaxAge,
	})
	// Detect the real scheme: direct TLS, or X-Forwarded-Proto
	// when behind a reverse proxy (Caddy/Nginx/Cloudflare).
	csrf.SetIsTLSFunc(func(r *http.Request) bool {
		if r.TLS != nil {
			return true
		}
		return r.Header.Get("X-Forwarded-Proto") == "https"
	})
	csrf.SetFailureHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "csrf fail", 400)
	}))
	return csrf
}
