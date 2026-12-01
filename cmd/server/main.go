package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/justinas/nosurf"

	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/handler"
	"github.com/maulanashalihin/fondasi/internal/mail"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	// Structured JSON logs in prod (request log carries request_id);
	// human-readable text in dev.
	if cfg.Env == "prod" {
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	}
	sqldb, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Migrate(sqldb, "./migrations"); err != nil {
		log.Fatal(err)
	}
	// Purge expired/used tokens on every boot (deploys + restarts).
	// Long-running servers are covered by the daily cron in
	// prompts/deploy-*.txt which runs the same DELETEs before .backup.
	{
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		q := gen.New(sqldb)
		n1, err1 := q.PurgeExpiredSessions(ctx)
		n2, err2 := q.PurgeExpiredResets(ctx)
		n3, err3 := q.PurgeExpiredVerifications(ctx)
		cancel()
		if err1 != nil || err2 != nil || err3 != nil {
			log.Printf("purge: sessions=%d(%v) resets=%d(%v) verifications=%d(%v)", n1, err1, n2, err2, n3, err3)
		} else if n1+n2+n3 > 0 {
			log.Printf("purge: removed sessions=%d resets=%d verifications=%d", n1, n2, n3)
		}
	}

	app := &handler.App{DB: sqldb, Q: gen.New(sqldb), Cfg: cfg, Mail: mail.New(cfg), StaticDir: "./web/static"}
	r := handler.Router(app)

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
