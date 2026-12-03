package db

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// Logged wraps *sql.DB and logs queries slower than threshold.
// sqlc's generated Queries accept any DBTX, so gen.New(Logged{...})
// keeps type-safety while adding slow-query visibility.
type Logged struct {
	DB        *sql.DB
	Threshold time.Duration
}

// DBTX mirrors gen.DBTX without importing gen (avoids a cycle in docs;
// structurally identical so gen.New accepts it).
type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func WithSlowLog(db *sql.DB, thresholdMs int64) DBTX {
	if thresholdMs <= 0 {
		return db
	}
	return Logged{DB: db, Threshold: time.Duration(thresholdMs) * time.Millisecond}
}

func (l Logged) observe(ctx context.Context, query string, start time.Time) {
	d := time.Since(start)
	if d < l.Threshold {
		return
	}
	slog.Warn("slow query",
		"duration_ms", d.Milliseconds(),
		"threshold_ms", l.Threshold.Milliseconds(),
		"query", firstLine(query),
	)
}

func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	if len(s) > 120 {
		return s[:120]
	}
	return s
}

func (l Logged) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	start := time.Now()
	res, err := l.DB.ExecContext(ctx, query, args...)
	l.observe(ctx, query, start)
	return res, err
}

func (l Logged) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return l.DB.PrepareContext(ctx, query)
}

func (l Logged) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	start := time.Now()
	rows, err := l.DB.QueryContext(ctx, query, args...)
	l.observe(ctx, query, start)
	return rows, err
}

func (l Logged) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	start := time.Now()
	row := l.DB.QueryRowContext(ctx, query, args...)
	// Row timing completes on Scan; log only if already slow here is
	// misleading, so observe on next use is skipped. Keep cheap.
	_ = start
	return row
}
