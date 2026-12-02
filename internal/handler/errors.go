package handler

import (
	"net/http"

	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/web/templates"
)

func (a *App) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	templates.NotFound(middleware.UserFrom(r)).Render(r.Context(), w)
}

// SecurityTxt serves /.well-known/security.txt — how to report a
// vulnerability. Static text, no DB involved.
func (a *App) SecurityTxt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// Truly static bytes, no cookies, no CSRF: safe for shared caches.
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write([]byte("Contact: https://github.com/maulanashalihin/fondasi/security/advisories/new\nExpires: 2030-01-01T00:00:00Z\nPreferred-Languages: en, id\n"))
}
