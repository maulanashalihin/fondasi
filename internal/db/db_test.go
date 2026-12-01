package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenBadPath(t *testing.T) {
	// file biasa dijadikan "direktori" -> MkdirAll gagal
	f := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(filepath.Join(f, "sub", "app.db")); err == nil {
		t.Fatal("must fail when parent is a file")
	}
}

func TestMigrateBadDir(t *testing.T) {
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	if err := Migrate(sqldb, filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("must fail on missing migrations dir")
	}
}

func TestOpenCorrupt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(p, []byte("bukan-sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(p); err == nil {
		t.Fatal("PRAGMA on corrupt db must fail")
	}
}

func TestMigrateClosedDB(t *testing.T) {
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqldb.Close()
	if err := Migrate(sqldb, "../../migrations"); err == nil {
		t.Fatal("migrate on closed db must fail")
	}
}

func TestMigrateOK(t *testing.T) {
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	if err := Migrate(sqldb, "../../migrations"); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

func TestPragmasPerConnection(t *testing.T) {
	// Regression: pragmas set via pooled Exec only landed on random
	// connections, so most of the pool ran with busy_timeout=0 and
	// concurrent writes died with SQLITE_BUSY (silent data loss).
	// DSN pragmas must hold on EVERY distinct connection.
	sqldb, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		c, err := sqldb.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var timeout int
		if err := c.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&timeout); err != nil {
			c.Close()
			t.Fatal(err)
		}
		var journal string
		if err := c.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journal); err != nil {
			c.Close()
			t.Fatal(err)
		}
		c.Close()
		if timeout != 5000 {
			t.Fatalf("conn %d: busy_timeout=%d, want 5000", i, timeout)
		}
		if journal != "wal" {
			t.Fatalf("conn %d: journal_mode=%q, want wal", i, journal)
		}
	}
}
