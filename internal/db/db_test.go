package db

import (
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
