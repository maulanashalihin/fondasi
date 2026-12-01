package flash

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

const cookieName = "fondasi_flash"

type ctxKey string

const flashKey ctxKey = "flash"

// Flash sekali-baca untuk pesan antar redirect (contoh: habis register).
// Cookie plain (bukan signed): hanya teks UI milik user itu sendiri.
type Flash struct {
	Kind string // success | error | info
	Msg  string
}

// Set menulis cookie flash pada response redirect.
func Set(w http.ResponseWriter, kind, msg string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    kind + "|" + url.QueryEscape(msg),
		Path:     "/",
		MaxAge:   60,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func FromCtx(ctx context.Context) *Flash {
	f, _ := ctx.Value(flashKey).(*Flash)
	return f
}

// Load baca + hapus cookie, taruh di context. Pasang sebagai middleware.
func Load(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
			if kind, msg, ok := strings.Cut(c.Value, "|"); ok {
				if m, err := url.QueryUnescape(msg); err == nil && m != "" {
					r = r.WithContext(context.WithValue(r.Context(), flashKey, &Flash{Kind: kind, Msg: m}))
				}
			}
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
		}
		next.ServeHTTP(w, r)
	})
}
