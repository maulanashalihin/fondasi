package auth

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

// DB mati -> error, bukan panic.
func TestGetUserByTokenDBError(t *testing.T) {
	sqldb, err := db.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqldb.Close()
	if _, err := GetUserByToken(context.Background(), gen.New(sqldb), "x"); err == nil {
		t.Fatal("closed db must error")
	}
}
