package jobs

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

type fakeMail struct {
	sent int
	fail bool
}

func (f *fakeMail) Send(to, subject, html, text string) error {
	if f.fail {
		return errFake
	}
	f.sent++
	return nil
}

type fakeErr string

func (e fakeErr) Error() string { return string(e) }

const errFake = fakeErr("fail")

func newTestQ(t *testing.T) (*gen.Queries, *sql.DB, func()) {
	t.Helper()
	sqldb, err := db.Open(filepath.Join(t.TempDir(), "jobs.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(sqldb, "../../migrations"); err != nil {
		sqldb.Close()
		t.Fatal(err)
	}
	return gen.New(sqldb), sqldb, func() { sqldb.Close() }
}

func TestEnqueueAndRun(t *testing.T) {
	q, sqldb, cleanup := newTestQ(t)
	defer cleanup()
	ctx := context.Background()
	if err := EnqueueMail(ctx, q, "a@t.id", "hi", "<p>hi</p>", "hi"); err != nil {
		t.Fatal(err)
	}
	if n, _ := q.CountJobs(ctx); n != 1 {
		t.Fatalf("want 1 job, got %d", n)
	}
	m := &fakeMail{}
	if !RunOnce(ctx, sqldb, q, m) {
		t.Fatal("RunOnce must claim the job")
	}
	if m.sent != 1 {
		t.Fatalf("want 1 sent, got %d", m.sent)
	}
	if n, _ := q.CountJobs(ctx); n != 0 {
		t.Fatalf("want 0 jobs, got %d", n)
	}
	if RunOnce(ctx, sqldb, q, m) {
		t.Fatal("empty queue must return false")
	}
}

func TestRunOnceFailRetriesThenDrops(t *testing.T) {
	q, sqldb, cleanup := newTestQ(t)
	defer cleanup()
	ctx := context.Background()
	if err := EnqueueMail(ctx, q, "a@t.id", "hi", "<p>hi</p>", "hi"); err != nil {
		t.Fatal(err)
	}
	m := &fakeMail{fail: true}
	for i := 0; i < 4; i++ {
		// Backoff pushes run_at +60s/+5m; force due for test determinism.
		_, _ = sqldb.Exec(`UPDATE jobs SET run_at = datetime('now', '-1 minute')`)
		if !RunOnce(ctx, sqldb, q, m) {
			t.Fatalf("iter %d: must run", i)
		}
	}
	_, _ = sqldb.Exec(`UPDATE jobs SET run_at = datetime('now', '-1 minute')`)
	if !RunOnce(ctx, sqldb, q, m) {
		t.Fatal("final attempt must run")
	}
	if n, _ := q.CountJobs(ctx); n != 0 {
		t.Fatalf("poison job must be dropped after 5 attempts, left %d", n)
	}
}
