package handler

import (
	"encoding/json"
	"net/http"
	"strings"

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

func splitComma(s string) []string { return strings.Split(s, ",") }
func trimSpace(s string) string    { return strings.TrimSpace(s) }
func startsWithJSON(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) < 16 {
		return false
	}
	return strings.HasPrefix(s, "application/json")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
