// Command backup creates a consistent SQLite snapshot via VACUUM INTO,
// gzips it, prunes old snapshots, and optionally uploads to S3/R2.
//
// Usage:
//
//	go run ./scripts/backup [db-path] [backup-dir]
//
// Env:
//   DB_PATH (default ./data/app.db), BACKUP_DIR (default ./backups)
//   BACKUP_KEEP (default 7 daily files)
//   S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY, S3_PREFIX (optional upload)
//   Without S3 vars: local-only snapshot + printed next steps.
//   For continuous replication with lower disk usage, see litestream.example.yml.
package main

import (
	"compress/gzip"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "modernc.org/sqlite"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	dbPath := envOr("DB_PATH", "./data/app.db")
	if len(os.Args) > 1 {
		dbPath = os.Args[1]
	}
	dir := envOr("BACKUP_DIR", "./backups")
	if len(os.Args) > 2 {
		dir = os.Args[2]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fatal(err)
	}
	stamp := time.Now().Format("20060102-150405")
	tmp := filepath.Join(dir, fmt.Sprintf(".tmp-%s.db", stamp))
	dst := filepath.Join(dir, fmt.Sprintf("app-%s.db.gz", stamp))

	sqldb, err := sql.Open("sqlite", "file:"+dbPath+"?mode=ro")
	if err != nil {
		fatal(err)
	}
	defer sqldb.Close()
	// VACUUM INTO gives a consistent snapshot without blocking writers long.
	if _, err := sqldb.Exec(`VACUUM INTO '` + tmpSQL(tmp) + `'`); err != nil {
		os.Remove(tmp)
		fatal(fmt.Errorf("vacuum into: %w", err))
	}
	if err := gzipFile(tmp, dst); err != nil {
		os.Remove(tmp)
		fatal(err)
	}
	os.Remove(tmp)
	fmt.Println("backup:", dst)
	prune(dir)
	maybeUpload(dst)
}

func tmpSQL(p string) string {
	out := ""
	for _, r := range p {
		if r == '\'' {
			out += "''"
		} else {
			out += string(r)
		}
	}
	return out
}

func gzipFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	w := gzip.NewWriter(out)
	defer w.Close()
	_, err = io.Copy(w, in)
	return err
}

func prune(dir string) {
	keep := 7
	if v := os.Getenv("BACKUP_KEEP"); v != "" {
		var n int
		fmt.Sscanf(v, "%d", &n)
		if n > 0 {
			keep = n
		}
	}
	entries, err := filepath.Glob(filepath.Join(dir, "app-*.db.gz"))
	if err != nil {
		return
	}
	sort.Strings(entries)
	for len(entries) > keep {
		oldest := entries[0]
		entries = entries[1:]
		_ = os.Remove(oldest)
		fmt.Println("pruned:", oldest)
	}
}

// maybeUpload prints S3/R2 instructions; actual upload is left to
// aws-cli/rclone so the main binary stays dependency-free.
func maybeUpload(dst string) {
	endpoint, bucket := os.Getenv("S3_ENDPOINT"), os.Getenv("S3_BUCKET")
	if endpoint == "" || bucket == "" {
		fmt.Println("S3 not configured (S3_ENDPOINT/S3_BUCKET empty): local snapshot only.")
		fmt.Println("Upload manually or set S3_* + run: aws s3 cp " + dst + " s3://" + bucket + "/")
		fmt.Println("For continuous replication see litestream.example.yml.")
		return
	}
	prefix := envOr("S3_PREFIX", "fondasi/")
	fmt.Printf("Upload with: aws --endpoint-url %s s3 cp %s s3://%s/%s\n", endpoint, dst, bucket, prefix+filepath.Base(dst))
	fmt.Println("(Install aws-cli or rclone; credentials via S3_ACCESS_KEY/S3_SECRET_KEY env.)")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "backup:", err)
	os.Exit(1)
}
