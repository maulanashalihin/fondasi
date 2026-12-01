package db

import (
	"database/sql"
	"os"
	"path/filepath"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	sqldb, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(25)
	sqldb.SetMaxIdleConns(25)
	for _, q := range []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA busy_timeout=5000;`,
		`PRAGMA synchronous=NORMAL;`,
		`PRAGMA foreign_keys=ON;`,
	} {
		if _, err := sqldb.Exec(q); err != nil {
			return nil, err
		}
	}
	return sqldb, nil
}

func Migrate(sqldb *sql.DB, dir string) error {
	// dev: dir = ./migrations ; prod binary: embed di main lalu tulis ke dir sementara
	// v1 pakai filesystem agar simple
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	return goose.Up(sqldb, dir)
}
