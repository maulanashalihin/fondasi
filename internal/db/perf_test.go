package db

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestPreparedCachesStatements(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prepared.db")
	sqldb, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	if _, err := sqldb.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	p := WithPrepared(sqldb)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := p.ExecContext(ctx, `INSERT INTO t(name) VALUES(?)`, fmt.Sprintf("n%d", i)); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}
	var n int
	if err := p.QueryRowContext(ctx, `SELECT COUNT(*) FROM t`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 5 {
		t.Fatalf("count = %d, want 5", n)
	}
	// Concurrent reuse of the cached statements must stay correct.
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var c int
			if err := p.QueryRowContext(ctx, `SELECT COUNT(*) FROM t`).Scan(&c); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.stmts) != 2 {
		t.Fatalf("cached statements = %d, want 2 (insert + count)", len(p.stmts))
	}
}

func TestGroupWriterBatchCommitAndIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "groupwriter.db")
	wdb, err := OpenWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wdb.Close()
	rdb, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()

	ctx := context.Background()
	if _, err := wdb.Exec(`CREATE TABLE parent (id INTEGER PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if _, err := wdb.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY AUTOINCREMENT, parent_id INTEGER NOT NULL REFERENCES parent(id), name TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := wdb.Exec(`INSERT INTO parent(id) VALUES(1)`); err != nil {
		t.Fatal(err)
	}

	gwCtx, gwStop := context.WithCancel(ctx)
	defer gwStop()
	gw := NewGroupWriter(gwCtx, wdb)

	// Bad FK job queued right before good ones: its savepoint must roll back
	// alone while the batch's other jobs commit.
	type res struct {
		id  int64
		err error
	}
	badCh := make(chan res, 1)
	go func() {
		id, err := gw.Insert(ctx, `INSERT INTO items(parent_id, name) VALUES(?,?)`, 9999, "bad")
		badCh <- res{id, err}
	}()

	const N = 100
	var wg sync.WaitGroup
	ids := make(chan int64, N)
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id, err := gw.Insert(ctx, `INSERT INTO items(parent_id, name) VALUES(?,?)`, 1, fmt.Sprintf("ok-%d", i))
			if err != nil {
				t.Errorf("insert %d: %v", i, err)
				return
			}
			ids <- id
		}(i)
	}
	wg.Wait()
	close(ids)

	bad := <-badCh
	if bad.err == nil {
		t.Fatalf("bad FK insert = id %d, want error", bad.id)
	}
	seen := map[int64]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id %d", id)
		}
		seen[id] = true
	}
	if len(seen) != N {
		t.Fatalf("committed ids = %d, want %d", len(seen), N)
	}
	// Replies arrive only after COMMIT: every good row is already readable
	// on the read pool, and the bad row is absent.
	var n int
	if err := rdb.QueryRow(`SELECT COUNT(*) FROM items WHERE parent_id=1`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != N {
		t.Fatalf("visible rows = %d, want %d", n, N)
	}

	// Regression: the loop must not pin the pool's single connection while
	// idle — a direct write on the same handle (the WQ path) must complete
	// promptly instead of starving behind the idle loop.
	done := make(chan error, 1)
	go func() {
		_, err := wdb.Exec(`INSERT INTO items(parent_id, name) VALUES(1, 'direct')`)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("direct writer-pool write: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("direct writer-pool write starved behind idle group writer (connection pinned?)")
	}
}
