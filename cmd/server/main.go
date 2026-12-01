package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/justinas/nosurf"

	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/assets"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/flash"
	"github.com/maulanashalihin/fondasi/internal/handler"
	"github.com/maulanashalihin/fondasi/internal/mail"
	"github.com/maulanashalihin/fondasi/internal/middleware"
)

func main() {
	cfg := config.Load()
	sqldb, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Migrate(sqldb, "./migrations"); err != nil {
		log.Fatal(err)
	}

	app := &handler.App{DB: sqldb, Q: gen.New(sqldb), Cfg: cfg, Mail: mail.New(cfg)}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(chimw.Logger)
	r.Use(middleware.Security)
	r.Use(middleware.LoadUser(sqldb))
	r.Use(flash.Load)

	// static + favicon (with Cache-Control; hashed -> immutable)
	r.With(middleware.CacheStatic()).Handle("/static/*",
		http.StripPrefix("/static/", http.FileServer(http.Dir("./web/static"))))
	assets.Load("./web/static")
	r.With(middleware.CacheStatic()).Get("/favicon.ico", func(w http.ResponseWriter, req *http.Request) {
		// File content is always the hashed version (immutable), even though the URL stays fixed.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, req, "./web/static/"+assets.File("favicon.svg"))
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

	r.Group(func(gr chi.Router) {
		gr.Use(middleware.RequireAuth)
		gr.Get("/todos", app.TodosPage)
		gr.Post("/todos", app.TodosCreate)
		gr.Post("/todos/{id}/toggle", app.TodosToggle)
		gr.Post("/todos/{id}/delete", app.TodosDelete)
	})

	// CSRF: on in prod, off in dev so curl/HTMX stay easy
	var h http.Handler = r
	if cfg.Env == "prod" {
		csrf := nosurf.New(r)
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
		h = csrf
	}

	addr := ":" + cfg.Port
	log.Printf("fondasi listening %s env=%s db=%s", addr, cfg.Env, cfg.DBPath)

	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	log.Println("shutdown...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Fatal(err)
	}
	log.Println("bye")
}
