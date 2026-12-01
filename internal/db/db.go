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
	// Pragmas MUST ride the DSN so they apply to EVERY pooled connection.
	// The old pooled Exec loop only hit random connections, leaving most
	// without busy_timeout: concurrent writes then failed with SQLITE_BUSY
	// while the handlers reported success (silent data loss).
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"
	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(25)
	sqldb.SetMaxIdleConns(25)
	// Fail fast on corrupt/unreadable files (sql.Open alone is lazy).
	if err := sqldb.Ping(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return sqldb, nil
}

func Migrate(sqldb *sql.DB, dir string) error {
	// dev: dir = ./migrations ; prod binary could embed in main instead
	// v1 uses the filesystem to keep it simple
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	return goose.Up(sqldb, dir)
}
