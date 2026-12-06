package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/handler"
	"github.com/maulanashalihin/fondasi/internal/jobs"
	"github.com/maulanashalihin/fondasi/internal/mail"
	"github.com/maulanashalihin/fondasi/internal/middleware"
)

func main() {
	config.LoadDotEnv(".env")
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		// Plain stderr (no log timestamp) so the VAR/GOT/WANT/FIX table stays readable.
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprintln(os.Stderr, "see .env.example for all vars.")
		os.Exit(1)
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

	app := &handler.App{DB: sqldb, Q: gen.New(db.WithSlowLog(sqldb, cfg.SlowQueryMs)), Cfg: cfg, Mail: mail.New(cfg), StaticDir: "./web/static", PublicDir: "./web/public", StartedAt: time.Now()}
	sender := mail.New(cfg)
	// Background jobs (mail) share the process: no Redis needed.
	// Enqueue is in-request (fast INSERT); Start polls SQLite every second.
	jobCtx, jobStop := context.WithCancel(context.Background())
	defer jobStop()
	go jobs.Start(jobCtx, sqldb, gen.New(sqldb), sender)
	r := handler.Router(app)

	// CSRF: on by default (fail closed). Only APP_ENV=dev disables it for
	// local curl/HTMX convenience — any other value (prod, staging, typo)
	// gets protection. The Secure cookie flag stays prod-only so plain-HTTP
	// staging still works.
	var h http.Handler = r
	if cfg.Env != "dev" {
		h = middleware.CSRF(r, cfg.Env == "prod")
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
	jobStop()
	log.Println("shutdown...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Fatal(err)
	}
	log.Println("bye")
}
