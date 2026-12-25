package db

import (
	"context"
	"database/sql"
	"log/slog"
)

// Single-row INSERT statements the GroupWriter batches. Keep in sync with
// the sqlc queries CreateNote / CreateTodo (internal/db/gen): same tables
// and columns, minus RETURNING — the id comes from LastInsertId instead.
const (
	NoteInsertSQL = `INSERT INTO notes(user_id, title, body) VALUES(?,?,?)`
	TodoInsertSQL = `INSERT INTO todos(user_id, title) VALUES(?,?)`
)

type groupJob struct {
	sql   string
	args  []any
	reply chan groupResult
}

type groupResult struct {
	id  int64
	err error
}

// GroupWriter batches single-row INSERTs from every handler goroutine into
// one transaction per drain: BEGIN IMMEDIATE, a prepared INSERT per distinct
// statement, one exec per job, COMMIT, and only then are replies sent — so
// an awaiting handler always observes its row (and every row queued ahead
// of it) committed before it continues, on any connection. If any job in a
// batch fails, the batch rolls back and jobs are retried individually
// (autocommit) so one bad row cannot sink its neighbours.
//
// This is the write-side shape SQLite wants: one writer, grouped commits.
// Measured on the bench endpoint: ~5.6k inserts/s autocommit-per-row through
// the single-writer pool vs ~114k/s grouped (research prototype, Dec 2026).
//
// Only plain INSERT jobs belong here. Multi-statement flows and other
// writes (updates, deletes, session churn) keep using the writer pool
// handle directly.
type GroupWriter struct {
	ctx  context.Context
	jobs chan groupJob
}

// NewGroupWriter starts the writer loop on the single-writer handle. The
// loop exits when ctx is cancelled while idle; a batch already collected
// always finishes and replies first. The loop only holds the pool's single
// connection during a batch and releases it while idle — other writers
// share this handle (WQ direct writes) and would starve forever if the
// loop pinned the connection while waiting for jobs.
func NewGroupWriter(ctx context.Context, wdb *sql.DB) *GroupWriter {
	gw := &GroupWriter{ctx: ctx, jobs: make(chan groupJob, 4096)}
	go gw.loop(wdb)
	return gw
}

// Insert queues one INSERT and waits for its id. The row is committed before
// Insert returns. If ctx is cancelled while waiting, Insert returns the
// context error but the job may still land — the reply channel is buffered
// so the loop never blocks on an abandoned job.
func (gw *GroupWriter) Insert(ctx context.Context, query string, args ...any) (int64, error) {
	reply := make(chan groupResult, 1)
	job := groupJob{sql: query, args: args, reply: reply}
	select {
	case gw.jobs <- job:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case r := <-reply:
		return r.id, r.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (gw *GroupWriter) loop(wdb *sql.DB) {
	for {
		var first groupJob
		select {
		case <-gw.ctx.Done():
			return
		case first = <-gw.jobs:
		}
		batch := []groupJob{first}
	drain:
		for len(batch) < 1024 {
			select {
			case j := <-gw.jobs:
				batch = append(batch, j)
			default:
				break drain
			}
		}
		// Acquire only for the batch, with a background context: a batch
		// already collected must be answered even if gw.ctx is cancelled
		// while another writer holds the connection. Release right after
		// so direct WQ writes sharing this pool are never starved while
		// the loop sits idle waiting for jobs.
		conn, err := wdb.Conn(context.Background())
		if err != nil {
			slog.Error("group writer: acquiring connection", "err", err)
			for _, j := range batch {
				j.reply <- groupResult{err: err}
			}
			continue
		}
		runBatch(conn, batch)
		conn.Close()
	}
}

func runBatch(conn *sql.Conn, batch []groupJob) {
	ctx := context.Background()
	replyAll := func(err error) {
		for _, j := range batch {
			j.reply <- groupResult{err: err}
		}
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		replyAll(err)
		return
	}
	// Fast path: plain batched transaction, prepared statement per distinct
	// SQL. (Per-job SAVEPOINTs were tried first: two extra statement execs
	// per row cost ~12µs/row here — 47k/s vs 114k/s for the plain batch in
	// the research prototype.)
	stmts := make(map[string]*sql.Stmt)
	ids := make([]int64, len(batch))
	failed := false
	for i, job := range batch {
		stmt, ok := stmts[job.sql]
		if !ok {
			stmt, err = tx.PrepareContext(ctx, job.sql)
			if err != nil {
				failed = true
				break
			}
			stmts[job.sql] = stmt
		}
		res, err := stmt.ExecContext(ctx, job.args...)
		if err != nil {
			failed = true
			break
		}
		ids[i], _ = res.LastInsertId()
	}
	for _, s := range stmts {
		s.Close()
	}
	if !failed {
		if err := tx.Commit(); err != nil {
			failed = true
		} else {
			for i, j := range batch {
				j.reply <- groupResult{id: ids[i]}
			}
			return
		}
	} else {
		tx.Rollback()
	}
	retryIndividually(conn, batch)
}

// retryIndividually is the slow path after a batch failure: the transaction
// was rolled back, so each job is re-executed alone (autocommit) on the
// connection. Good jobs still land, bad jobs report their own error, and
// each reply is sent only after its statement committed.
func retryIndividually(conn *sql.Conn, batch []groupJob) {
	ctx := context.Background()
	stmts := make(map[string]*sql.Stmt)
	defer func() {
		for _, s := range stmts {
			s.Close()
		}
	}()
	for _, job := range batch {
		stmt, ok := stmts[job.sql]
		if !ok {
			var err error
			stmt, err = conn.PrepareContext(ctx, job.sql)
			if err != nil {
				job.reply <- groupResult{err: err}
				continue
			}
			stmts[job.sql] = stmt
		}
		res, err := stmt.ExecContext(ctx, job.args...)
		if err != nil {
			job.reply <- groupResult{err: err}
			continue
		}
		id, _ := res.LastInsertId()
		job.reply <- groupResult{id: id}
	}
}
