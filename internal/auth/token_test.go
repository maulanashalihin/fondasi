package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

func TestCSRFToken(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	if got := CSRFToken(r.Context()); got != "" {
		t.Fatalf("empty without set, got %q", got)
	}
	r2 := r.WithContext(SetCSRFToken(r.Context(), "tok-1"))
	if got := CSRFToken(r2.Context()); got != "tok-1" {
		t.Fatalf("got %q", got)
	}
}

func TestNewTokenUnique(t *testing.T) {
	raw1, hash1, err := NewToken(32)
	if err != nil || raw1 == "" || hash1 == "" {
		t.Fatalf("NewToken: %q %q %v", raw1, hash1, err)
	}
	raw2, _, _ := NewToken(32)
	if raw1 == raw2 {
		t.Fatal("tokens must differ")
	}
	if got := HashToken(raw1); got != hash1 {
		t.Fatal("HashToken must match NewToken hash")
	}
}

func testQueries(t *testing.T) (*gen.Queries, *sql.DB, func()) {
	t.Helper()
	sqldb, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(sqldb, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	return gen.New(sqldb), sqldb, func() { sqldb.Close() }
}

func TestGetUserByTokenOK(t *testing.T) {
	q, sqldb, done := testQueries(t)
	defer done()
	ctx := context.Background()
	row, err := q.CreateUser(ctx, gen.CreateUserParams{Email: "s@t.id", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, _ := NewToken(32)
	if err := q.CreateSession(ctx, gen.CreateSessionParams{
		TokenHash: hash, UserID: row.ID,
		ExpiresAt: time.Now().Add(time.Hour).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	u, err := GetUserByToken(ctx, q, raw)
	if err != nil || u.Email != "s@t.id" {
		t.Fatalf("got %+v %v", u, err)
	}
	// unknown token: no row, surfaces the query error
	if _, err := GetUserByToken(ctx, q, "nope-not-a-token"); err == nil {
		t.Fatal("unknown token must error")
	}
	// kedaluwarsa: dianggap logout (middleware menghapus via writer)
	if _, err := sqldb.ExecContext(ctx, `UPDATE sessions SET expires_at=datetime('now','-1 hour')`); err != nil {
		t.Fatal(err)
	}
	if _, err := GetUserByToken(ctx, q, raw); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired must be ErrExpired, got %v", err)
	}
}
