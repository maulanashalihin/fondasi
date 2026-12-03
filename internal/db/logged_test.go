package db

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWithSlowLogPassthrough(t *testing.T) {
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	if got := WithSlowLog(sqldb, 0); got != DBTX(sqldb) {
		t.Fatal("threshold 0 must return the raw DB")
	}
	if got := WithSlowLog(sqldb, -5); got != DBTX(sqldb) {
		t.Fatal("negative threshold must return the raw DB")
	}
	l, ok := WithSlowLog(sqldb, 100).(Logged)
	if !ok {
		t.Fatal("positive threshold must return Logged")
	}
	if l.Threshold != 100*time.Millisecond {
		t.Fatalf("threshold = %v, want 100ms", l.Threshold)
	}
}

func TestFirstLine(t *testing.T) {
	if got := firstLine("SELECT 1\nFROM x"); got != "SELECT 1" {
		t.Fatalf("newline must cut, got %q", got)
	}
	if got := firstLine("short"); got != "short" {
		t.Fatalf("short query must pass through, got %q", got)
	}
	long := strings.Repeat("x", 200)
	if got := firstLine(long); len(got) != 120 {
		t.Fatalf("long query must truncate to 120, got %d", len(got))
	}
}

func TestLoggedQueries(t *testing.T) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	ctx := context.Background()

	// 1ns threshold forces the slow path on every call.
	slow := Logged{DB: sqldb, Threshold: time.Nanosecond}
	if _, err := slow.ExecContext(ctx, "CREATE TABLE t (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	rows, err := slow.QueryContext(ctx, "SELECT 1")
	if err != nil {
		t.Fatal(err)
	}
	var one int
	for rows.Next() {
		if err := rows.Scan(&one); err != nil {
			t.Fatal(err)
		}
	}
	rows.Close()
	if one != 1 {
		t.Fatalf("query through Logged: got %d", one)
	}
	var two int
	if err := slow.QueryRowContext(ctx, "SELECT 2").Scan(&two); err != nil || two != 2 {
		t.Fatalf("queryrow through Logged: %d, %v", two, err)
	}
	stmt, err := slow.PrepareContext(ctx, "SELECT 3")
	if err != nil {
		t.Fatal(err)
	}
	stmt.Close()

	// 1h threshold takes the fast (silent) path.
	fast := Logged{DB: sqldb, Threshold: time.Hour}
	if _, err := fast.ExecContext(ctx, "CREATE TABLE u (id INTEGER)"); err != nil {
		t.Fatal(err)
	}
	var _ sql.Result
}

func TestLoggedExecError(t *testing.T) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	slow := Logged{DB: sqldb, Threshold: time.Nanosecond}
	if _, err := slow.ExecContext(context.Background(), "CREATE TABLE nope ("); err == nil {
		t.Fatal("bad SQL must error even through Logged")
	}
}
