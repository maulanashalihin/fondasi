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
	poolSize := db.DefaultPoolSize()
	if cfg.DBPoolSize > 0 {
		poolSize = int(cfg.DBPoolSize)
	}
	log.Printf("sqlite pool: %d read connections + 1 writer", poolSize)
	sqldb, err := db.OpenSized(cfg.DBPath, poolSize)
	if err != nil {
		log.Fatal(err)
	}
	// Single writer: every INSERT/UPDATE/DELETE in the process serializes
	// here. Reads stay on the pool above.
	wdb, err := db.OpenWriter(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Migrate(sqldb, "./migrations"); err != nil {
		log.Fatal(err)
	}
	// Purge expired/used tokens on every boot + hourly (no scheduled purge
	// job by decision Dec 2026 — in-app is the only cleanup; dead rows
	// between ticks just sit, all reads filter by expiry, harmless).
	{
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		wq := gen.New(db.WithPrepared(wdb))
		n1, err1 := wq.PurgeExpiredSessions(ctx)
		n2, err2 := wq.PurgeExpiredResets(ctx)
		n3, err3 := wq.PurgeExpiredVerifications(ctx)
		cancel()
		if err1 != nil || err2 != nil || err3 != nil {
			log.Printf("purge: sessions=%d(%v) resets=%d(%v) verifications=%d(%v)", n1, err1, n2, err2, n3, err3)
		} else if n1+n2+n3 > 0 {
			log.Printf("purge: removed sessions=%d resets=%d verifications=%d", n1, n2, n3)
		}
	}

	gwCtx, gwStop := context.WithCancel(context.Background())
	defer gwStop()
	app := &handler.App{DB: sqldb, Q: gen.New(db.WithSlowLog(db.WithPrepared(sqldb), cfg.SlowQueryMs)), WDB: wdb, WQ: gen.New(db.WithSlowLog(db.WithPrepared(wdb), cfg.SlowQueryMs)), GW: db.NewGroupWriter(gwCtx, wdb), Cfg: cfg, Mail: mail.New(cfg), StaticDir: "./web/static", PublicDir: "./web/public", StartedAt: time.Now()}
	sender := mail.New(cfg)
	// Background jobs (mail) share the process: no Redis needed.
	// Enqueue is in-request (fast INSERT); Start polls SQLite every second.
	// Claims and deletes are writes: they run on the writer handle.
	jobCtx, jobStop := context.WithCancel(context.Background())
	defer jobStop()
	go jobs.Start(jobCtx, wdb, gen.New(db.WithSlowLog(db.WithPrepared(wdb), cfg.SlowQueryMs)), sender)
	// Hourly hygiene: purge expired tokens + best-effort WAL checkpoint
	// (PASSIVE). Purge keeps the auth tables small between deploys without
	// any cron; checkpoint keeps the -wal small without ever stalling the
	// writer (backup/replication stays secondary to serving traffic).
	// Runs on the writer handle (MaxOpenConns=1 serializes it behind
	// writes); PASSIVE skips whatever litestream's tail snapshot pins.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-jobCtx.Done():
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				wq := gen.New(db.WithPrepared(wdb))
				n1, err1 := wq.PurgeExpiredSessions(ctx)
				n2, err2 := wq.PurgeExpiredResets(ctx)
				n3, err3 := wq.PurgeExpiredVerifications(ctx)
				if err1 != nil || err2 != nil || err3 != nil {
					log.Printf("purge: sessions=%d(%v) resets=%d(%v) verifications=%d(%v)", n1, err1, n2, err2, n3, err3)
				} else if n1+n2+n3 > 0 {
					log.Printf("purge: removed sessions=%d resets=%d verifications=%d", n1, n2, n3)
				}
				var busy, logFrames, ckptFrames int
				err := wdb.QueryRowContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &logFrames, &ckptFrames)
				cancel()
				switch {
				case err != nil:
					log.Printf("wal checkpoint: %v", err)
				case busy != 0:
					// PASSIVE skips whatever is pinned — no waiting, no
					// stall. Next tick retries.
					log.Printf("wal checkpoint busy (frames=%d)", logFrames)
				case ckptFrames > 0:
					log.Printf("wal checkpoint: %d frames", ckptFrames)
				}
			}
		}
	}()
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

	srv := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		// Dec 2026: idle keep-alive hoarders (~2% of clients/edge never say
		// goodbye) piled up to the fd limit on the Rust port — Go's default
		// (IdleTimeout=0) never closes them either. IdleTimeout only reaps
		// idle keep-alive between requests, never an active SSE stream.
		IdleTimeout: 120 * time.Second,
	}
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
