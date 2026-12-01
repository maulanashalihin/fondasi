package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/maulanashalihin/fondasi/internal/assets"
	"github.com/maulanashalihin/fondasi/internal/flash"
	"github.com/maulanashalihin/fondasi/internal/middleware"
)

// Router is the single source of truth for middleware order + routes.
// Used by cmd/server and by tests, so they can never drift apart.
func Router(app *App) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.AccessLog)
	r.Use(middleware.Security)
	r.Use(middleware.LoadUser(app.Q))
	r.Use(flash.Load)

	r.With(middleware.CacheStatic()).Handle("/static/*",
		http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir(app)))))
	assets.Load(staticDir(app))
	r.With(middleware.CacheStatic()).Get("/favicon.ico", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, req, staticDir(app)+"/"+assets.File("favicon.svg"))
	})
	r.NotFound(app.NotFound)

	r.Get("/healthz", app.Health)
	r.Get("/", app.Home)

	r.Get("/register", app.RegisterPage)
	r.With(middleware.RateLimit(20)).Post("/register", app.RegisterPost)
	r.Get("/login", app.LoginPage)
	r.With(middleware.RateLimit(20)).Post("/login", app.LoginPost)
	r.Post("/logout", app.Logout)
	r.Get("/forgot", app.ForgotPage)
	r.With(middleware.RateLimit(20)).Post("/forgot", app.ForgotPost)
	r.Get("/reset", app.ResetPage)
	r.With(middleware.RateLimit(20)).Post("/reset", app.ResetPost)
	r.Get("/verify", app.Verify)
	r.Get("/verify-resend", app.VerifyResendPage)
	r.With(middleware.RateLimit(20)).Post("/verify-resend", app.VerifyResendPost)
	r.Get("/.well-known/security.txt", app.SecurityTxt)

	r.Group(func(gr chi.Router) {
		gr.Use(middleware.RequireAuth)
		gr.Get("/todos", app.TodosPage)
		gr.Post("/todos", app.TodosCreate)
		gr.Post("/todos/{id}/toggle", app.TodosToggle)
		gr.Post("/todos/{id}/delete", app.TodosDelete)
		gr.Get("/notes", app.NotesPage)
		gr.Post("/notes", app.NotesCreate)
		gr.Get("/notes/{id}/edit", app.NotesEditPage)
		gr.Post("/notes/{id}", app.NotesUpdate)
		gr.Post("/notes/{id}/delete", app.NotesDelete)
	})
	return r
}
