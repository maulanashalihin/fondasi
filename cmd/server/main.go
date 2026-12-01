package main

import (
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/justinas/nosurf"

	"fondasi/internal/config"
	"fondasi/internal/db"
	"fondasi/internal/db/gen"
	"fondasi/internal/handler"
	"fondasi/internal/mail"
	"fondasi/internal/middleware"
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
	r.Use(chimw.Logger, chimw.Recoverer)
	r.Use(middleware.LoadUser(sqldb))

	// static
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("./web/static"))))

	r.Get("/healthz", app.Health)
	r.Get("/", app.Home)

	r.Get("/register", app.RegisterPage)
	r.Post("/register", app.RegisterPost)
	r.Get("/login", app.LoginPage)
	r.Post("/login", app.LoginPost)
	r.Post("/logout", app.Logout)
	r.Get("/forgot", app.ForgotPage)
	r.Post("/forgot", app.ForgotPost)
	r.Get("/reset", app.ResetPage)
	r.Post("/reset", app.ResetPost)

	r.Group(func(gr chi.Router) {
		gr.Use(middleware.RequireAuth)
		gr.Get("/todos", app.TodosPage)
		gr.Post("/todos", app.TodosCreate)
		gr.Post("/todos/{id}/toggle", app.TodosToggle)
		gr.Post("/todos/{id}/delete", app.TodosDelete)
	})

	// CSRF: aktif di prod, skip di dev agar curl/HTMX mudah
	var h http.Handler = r
	if cfg.Env == "prod" {
		csrf := nosurf.New(r)
		csrf.SetFailureHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "csrf fail", 400)
		}))
		h = csrf
	}

	addr := ":" + cfg.Port
	log.Printf("fondasi listening %s env=%s db=%s", addr, cfg.Env, cfg.DBPath)
	if _, ok := os.LookupEnv("ADMIN_ENABLED"); ok {
		log.Println("admin inertia: TODO (disabled v1)")
	}
	log.Fatal(http.ListenAndServe(addr, h))
}
