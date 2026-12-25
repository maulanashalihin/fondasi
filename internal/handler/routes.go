package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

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
	if app.Cfg.AccessLog {
		r.Use(middleware.AccessLog)
	}

	// Machine endpoints: health checks, static assets, well-known files.
	// No HTML rendered, no forms, no session — skip LoadUser/flash and the
	// document-oriented security headers (dead bytes here).
	//
	// Static assets serve from memory when manifest.json exists
	// (production hashed names are immutable); dev keeps the disk path.
	sDir := staticDir(app)
	var staticCache *staticCache
	staticHandler := http.Handler(staticFiles(sDir))
	if _, err := os.Stat(filepath.Join(sDir, "manifest.json")); err == nil {
		staticCache = newStaticCache(sDir)
		sc := staticCache
		staticHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sc.serve(w, r, r.URL.Path)
		})
	}
	r.Group(func(m chi.Router) {
		m.Use(middleware.SecurityMinimal)
		m.With(middleware.CacheStatic()).Handle("/static/*",
			http.StripPrefix("/static/", staticHandler))
		m.With(middleware.CachePublic()).Handle("/public/*",
			http.StripPrefix("/public/", staticFiles(publicDir(app))))
		m.With(middleware.CacheStatic()).Get("/favicon.ico", func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			if staticCache != nil {
				staticCache.serve(w, req, assets.File("favicon.svg"))
				return
			}
			http.ServeFile(w, req, sDir+"/"+assets.File("favicon.svg"))
		})
		m.Get("/healthz", app.Health)
		m.Get("/events", app.Events)
		if app.Cfg.EnableBench {
			m.Get("/bench/notes", app.BenchNotesPage)
			m.Post("/bench/notes", app.BenchNotesCreate)
		}
		m.Get("/.well-known/security.txt", app.SecurityTxt)
	})
	assets.Load(staticDir(app))

	// HTML pages + APIs with forms: full stack.
	r.Group(func(h chi.Router) {
		// Redirect first: plain-HTTP public traffic goes to https://
		// (only when BASE_URL says the public URL is HTTPS) before any
		// session/flash DB work runs. Machine endpoints above stay HTTP.
		h.Use(middleware.ForceHTTPS(strings.HasPrefix(app.Cfg.BaseURL, "https://")))
		h.Use(middleware.Security)
		h.Use(middleware.LoadUser(app.Q, app.WQ))
		h.Use(flash.Load)
		h.Get("/", app.Home)

		h.Get("/register", app.RegisterPage)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Post("/register", app.RegisterPost)
		h.Get("/login", app.LoginPage)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Post("/login", app.LoginPost)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Get("/auth/google", app.GoogleLogin)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Get("/auth/google/callback", app.GoogleCallback)
		h.Post("/logout", app.Logout)
		h.Get("/forgot", app.ForgotPage)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Post("/forgot", app.ForgotPost)
		h.Get("/reset", app.ResetPage)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Post("/reset", app.ResetPost)
		h.Get("/verify", app.Verify)
		h.Get("/verify-resend", app.VerifyResendPage)
		h.With(middleware.RateLimitWithTrustProxy(20, app.Cfg.TrustProxy)).Post("/verify-resend", app.VerifyResendPost)

		h.Group(func(gr chi.Router) {
			gr.Use(middleware.RequireAuth)
			gr.Get("/todos", app.TodosPage)
			gr.Post("/todos", app.TodosCreate)
			gr.Post("/todos/{id}/toggle", app.TodosToggle)
			gr.Post("/todos/{id}/delete", app.TodosDelete)
			gr.Get("/notes", app.NotesPage)
			gr.Post("/notes", app.NotesCreate)
			gr.Get("/notes/new", app.NotesNewPage)
			gr.Get("/notes/{id}/edit", app.NotesEditPage)
			gr.Post("/notes/{id}", app.NotesUpdate)
			gr.Post("/notes/{id}/delete", app.NotesDelete)
			gr.Get("/profile", app.ProfilePage)
			gr.Post("/profile", app.ProfilePost)
			gr.Post("/profile/password", app.ProfilePasswordPost)
			gr.With(middleware.RequireRole("admin")).Get("/admin", app.AdminPage)
		})
	})

	// 404 page is HTML: keep the full page stack so it renders exactly as
	// before the split (chi runs NotFound through the global middlewares
	// only, so the group layers are wrapped explicitly here).
	notFound := middleware.Security(middleware.LoadUser(app.Q, app.WQ)(flash.Load(http.HandlerFunc(app.NotFound))))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) { notFound.ServeHTTP(w, req) })
	return r
}

// staticFiles serves dir like http.FileServer but answers a missing (or
// traversal) file with an explicit no-store 404, so the CacheStatic and
// CachePublic layers never cache a miss (a hashed-URL 404 cached as
// immutable would poison edge caches for a year).
func staticFiles(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, seg := range strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/") {
			if seg == ".." {
				w.Header().Set("Cache-Control", "no-store")
				http.NotFound(w, r)
				return
			}
		}
		full := filepath.Join(dir, filepath.Clean("/"+strings.TrimPrefix(r.URL.Path, "/")))
		if st, err := os.Stat(full); err != nil || st.IsDir() {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		fs.ServeHTTP(w, r)
	})
}
