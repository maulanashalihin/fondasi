package db

import (
	"context"
	"database/sql"
	"sync"
)

// Prepared caches one *sql.Stmt per SQL text and routes Exec/Query/QueryRow
// through it. sqlc's generated code calls QueryContext/QueryRowContext per
// request, and database/sql re-prepares the statement on every call — the
// re-parse is pure overhead for the fixed query set sqlc emits. A cached
// *sql.Stmt is safe for concurrent use; database/sql prepares it lazily on
// each pooled connection internally.
//
// PrepareContext deliberately delegates uncached: callers that Prepare own
// (and Close) the returned statement, so sharing it would be a bug. The
// cache is keyed by SQL text; sqlc's query set is finite, so the map stays
// small. Prepared statements are prepared with context.Background() so a
// cancelled first request cannot poison the cache entry.
type Prepared struct {
	DB    DBTX
	mu    sync.Mutex
	stmts map[string]*sql.Stmt
}

// WithPrepared wraps db with a prepared-statement cache.
func WithPrepared(db DBTX) *Prepared {
	return &Prepared{DB: db, stmts: make(map[string]*sql.Stmt)}
}

func (p *Prepared) stmt(query string) (*sql.Stmt, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.stmts[query]; ok {
		return s, nil
	}
	s, err := p.DB.PrepareContext(context.Background(), query)
	if err != nil {
		return nil, err
	}
	p.stmts[query] = s
	return s, nil
}

func (p *Prepared) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	s, err := p.stmt(query)
	if err != nil {
		return nil, err
	}
	return s.ExecContext(ctx, args...)
}

func (p *Prepared) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.DB.PrepareContext(ctx, query)
}

func (p *Prepared) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	s, err := p.stmt(query)
	if err != nil {
		return nil, err
	}
	return s.QueryContext(ctx, args...)
}

func (p *Prepared) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	s, err := p.stmt(query)
	if err != nil {
		// *sql.Row carries the error to Scan; fall back to the raw path so
		// the failure surfaces identically to an uncached call.
		return p.DB.QueryRowContext(ctx, query, args...)
	}
	return s.QueryRowContext(ctx, args...)
}
