package db

import (
	"context"
	"testing"
	"time"
)

func TestProbePrepareVsReuse(t *testing.T) {
	sqldb, err := Open(t.TempDir() + "/probe.db")
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	ctx := context.Background()
	if _, err := sqldb.ExecContext(ctx, `CREATE TABLE p(id INTEGER PRIMARY KEY, v TEXT)`); err != nil {
		t.Fatal(err)
	}
	const N = 2000
	// A: fresh prepare every op (what gen.Queries does per call)
	t0 := time.Now()
	for i := 0; i < N; i++ {
		if _, err := sqldb.ExecContext(ctx, `INSERT INTO p(v) VALUES('x')`); err != nil {
			t.Fatal(err)
		}
	}
	a := time.Since(t0) / N
	// B: one prepared statement, reused, on a dedicated conn (research pattern)
	conn, err := sqldb.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stmt, err := conn.PrepareContext(ctx, `INSERT INTO p(v) VALUES('y')`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	t0 = time.Now()
	for i := 0; i < N; i++ {
		if _, err := stmt.ExecContext(ctx); err != nil {
			t.Fatal(err)
		}
	}
	b := time.Since(t0) / N
	t.Logf("fresh prepare+exec per op: %v | reused stmt: %v", a, b)
}
