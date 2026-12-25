package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

func dsn(path string) string {
	// Pragmas MUST ride the DSN so they apply to EVERY pooled connection.
	// The old pooled Exec loop only hit random connections, leaving most
	// without busy_timeout: concurrent writes then failed with SQLITE_BUSY
	// while the handlers reported success (silent data loss).
	// Full recipe (measured ~12x over defaults on concurrent writes):
	// WAL (readers never block) + NORMAL (fsync per checkpoint, safe under
	// WAL) + 5s busy wait + 64MB cache + temp sorts/joins in RAM + 256MB
	// mmap reads + FK on. modernc.org/sqlite maps these _pragma keys to
	// the equivalent PRAGMA statements on every new connection.
	return "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)" +
		"&_pragma=cache_size(-64000)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)"
}

// / Read-pool size when nothing is configured: one connection per logical CPU.
// On a 2-vCPU prod box this is 2, not 25: each extra connection is another
// writer fighting over the single SQLite write lock, plus fd pressure.
func DefaultPoolSize() int {
	if n := runtime.NumCPU(); n >= 2 && n <= 32 {
		return n
	}
	if runtime.NumCPU() < 2 {
		return 2
	}
	return 32
}

// / Open the READ pool: concurrent readers via WAL, sized to the machine
// / (`DB_POOL_SIZE` overrides via OpenSized). Writes MUST NOT use this pool —
// / use OpenWriter + WQ instead, or N connections fight over one write lock
// / (measured ~9k writes/sec at pool=25 vs ~30k+ through one writer).
func Open(path string) (*sql.DB, error) {
	return OpenSized(path, DefaultPoolSize())
}

// / Open the read pool with an explicit size. Clamped 1..=64.
func OpenSized(path string, maxSize int) (*sql.DB, error) {
	if maxSize < 1 {
		maxSize = 1
	}
	if maxSize > 64 {
		maxSize = 64
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	sqldb, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(maxSize)
	sqldb.SetMaxIdleConns(maxSize)
	// Fail fast on corrupt/unreadable files (sql.Open alone is lazy).
	if err := sqldb.Ping(); err != nil {
		sqldb.Close()
		return nil, err
	}
	return sqldb, nil
}

// / Open the SINGLE writer: MaxOpenConns(1) serializes every write through one
// / connection, so the SQLite writer lock is never contended — no busy_timeout
// / retries, no latency spikes. database/sql queues excess direct writers
// / itself (backpressure): the pool of one IS the gate for them. Hot
// / single-row INSERTs additionally batch through GroupWriter
// / (groupwriter.go) on this same handle — one transaction per drain,
// / replies after COMMIT. Every write in the process (handlers, jobs,
// / purge, checkpoint) must go through the gen.Queries built on this
// / handle or the GroupWriter.
func OpenWriter(path string) (*sql.DB, error) {
	return OpenSized(path, 1)
}

func Migrate(sqldb *sql.DB, dir string) error {
	// dev: dir = ./migrations ; prod binary could embed in main instead
	// v1 uses the filesystem to keep it simple
	if err := goose.SetDialect("sqlite3"); err != nil {
		return err
	}
	return goose.Up(sqldb, dir)
}
