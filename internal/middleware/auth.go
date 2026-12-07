package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/justinas/nosurf"
	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

type ctxKey string

const userKey ctxKey = "user"

func LoadUser(rq, wq *gen.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// token is "" when nosurf is off (dev) — forms still render, not required.
			ctx := auth.SetCSRFToken(r.Context(), nosurf.Token(r))
			r = r.WithContext(ctx)
			c, err := r.Cookie(auth.SessionCookie)
			if err == nil && c.Value != "" {
				// Lookup stays on the reader pool; only a proven-expired
				// token pays for a writer round-trip (delete-on-sight).
				// Unknown/junk tokens cost zero writes.
				if u, err := auth.GetUserByToken(r.Context(), rq, c.Value); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), userKey, u))
				} else if errors.Is(err, auth.ErrExpired) {
					_ = wq.DeleteSession(r.Context(), auth.HashToken(c.Value))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func UserFrom(r *http.Request) *auth.User {
	u, _ := r.Context().Value(userKey).(*auth.User)
	return u
}

func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole gates admin-only pages. Usage:
//
//	gr.With(middleware.RequireRole("admin")).Get("/admin", app.AdminPage)
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := UserFrom(r)
			if u == nil {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			if role == "admin" && !u.IsAdmin() {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
