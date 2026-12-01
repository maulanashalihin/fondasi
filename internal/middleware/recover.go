package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/maulanashalihin/fondasi/web/templates"
)

// Recoverer replacing chi Recoverer: renders a 500 page, not plaintext.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v\n%s", rec, debug.Stack())
				w.WriteHeader(http.StatusInternalServerError)
				templates.ServerError(UserFrom(r)).Render(r.Context(), w)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
