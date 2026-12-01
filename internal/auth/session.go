package auth

import (
	"database/sql"
	"time"
)

const SessionCookie = "fondasi_session"
const SessionTTL = 30 * 24 * time.Hour

type User struct {
	ID    int64
	Email string
}

func CreateSession(db *sql.DB, userID int64) (raw string, err error) {
	raw, hash, err := NewToken(32)
	if err != nil {
		return "", err
	}
	_, err = db.Exec(`INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?,?,?)`,
		hash, userID, time.Now().Add(SessionTTL).UTC())
	return raw, err
}

func GetUserByToken(db *sql.DB, raw string) (*User, error) {
	hash := HashToken(raw)
	var u User
	var exp time.Time
	err := db.QueryRow(`SELECT u.id, u.email, s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, hash).Scan(&u.ID, &u.Email, &exp)
	if err != nil {
		return nil, err
	}
	if time.Now().After(exp) {
		db.Exec(`DELETE FROM sessions WHERE token_hash=?`, hash)
		return nil, sql.ErrNoRows
	}
	return &u, nil
}

func DestroySession(db *sql.DB, raw string) {
	db.Exec(`DELETE FROM sessions WHERE token_hash=?`, HashToken(raw))
}

func DestroyAllUserSessions(db *sql.DB, userID int64) {
	db.Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
}
