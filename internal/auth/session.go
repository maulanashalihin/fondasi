package auth

import (
	"context"
	"database/sql"
	"time"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

const SessionCookie = "fondasi_session"
const SessionTTL = 30 * 24 * time.Hour

type User struct {
	ID    int64
	Email string
}

// GetUserByToken resolves a session cookie to its user. Expired sessions
// are deleted on sight and reported as sql.ErrNoRows (logged out).
func GetUserByToken(ctx context.Context, q *gen.Queries, raw string) (*User, error) {
	hash := HashToken(raw)
	row, err := q.GetSessionUser(ctx, hash)
	if err != nil {
		return nil, err
	}
	if time.Now().After(row.ExpiresAt) {
		q.DeleteSession(ctx, hash)
		return nil, sql.ErrNoRows
	}
	return &User{ID: row.ID, Email: row.Email}, nil
}
