package auth

import (
	"context"
	"database/sql"
	"time"
	"unicode"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

const SessionCookie = "fondasi_session"
const SessionTTL = 30 * 24 * time.Hour

type User struct {
	ID    int64
	Email string
	Name  string
	Role  string
}

func (u *User) IsAdmin() bool { return u != nil && u.Role == "admin" }

// Display returns the user's name, or the email when unnamed.
func (u *User) Display() string {
	if u == nil {
		return ""
	}
	if u.Name != "" {
		return u.Name
	}
	return u.Email
}

// Initial returns the first alphanumeric rune of the display name,
// uppercased, for the avatar circle ("?" fallback). Mirrors fondasi-rust DisplayUser.
func (u *User) Initial() string {
	s := u.Email
	if u != nil && u.Name != "" {
		s = u.Name
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return string(unicode.ToUpper(r))
		}
	}
	return "?"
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
	return &User{ID: row.ID, Email: row.Email, Name: row.Name, Role: row.Role}, nil
}
