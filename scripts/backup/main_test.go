package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestVacuumIntoAndGzip(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")
	sqldb, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqldb.Exec(`CREATE TABLE t(id INTEGER PRIMARY KEY, v TEXT); INSERT INTO t(v) VALUES('hello');`); err != nil {
		sqldb.Close()
		t.Fatal(err)
	}
	sqldb.Close()

	snapDir := filepath.Join(dir, "snaps")
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sqldb2, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb2.Close()
	tmp := filepath.Join(snapDir, "tmp.db")
	if _, err := sqldb2.Exec(`VACUUM INTO '` + tmp + `'`); err != nil {
		t.Fatalf("vacuum: %v", err)
	}
	dst := filepath.Join(snapDir, "app-test.db.gz")
	if err := gzipFile(tmp, dst); err != nil {
		t.Fatal(err)
	}
	os.Remove(tmp)
	st, err := os.Stat(dst)
	if err != nil || st.Size() == 0 {
		t.Fatalf("snapshot missing: %v", err)
	}
}
