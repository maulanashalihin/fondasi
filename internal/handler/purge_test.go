package handler

import (
	"context"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

// Expired/used tokens must be removable; live ones must survive.
func TestPurgeExpired(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	ctx := context.Background()

	row, err := app.Q.CreateUser(ctx, gen.CreateUserParams{Email: "purge@t.id", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	uid := row.ID

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := app.DB.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// sessions: 1 expired, 1 live
	exec(`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES('s-exp',?,datetime('now','-1 day'))`, uid)
	exec(`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES('s-live',?,datetime('now','+1 day'))`, uid)
	// resets: 1 expired, 1 used, 1 live
	exec(`INSERT INTO password_resets(token_hash,user_id,expires_at) VALUES('r-exp',?,datetime('now','-1 hour'))`, uid)
	exec(`INSERT INTO password_resets(token_hash,user_id,expires_at,used_at) VALUES('r-used',?,datetime('now','+1 hour'),CURRENT_TIMESTAMP)`, uid)
	exec(`INSERT INTO password_resets(token_hash,user_id,expires_at) VALUES('r-live',?,datetime('now','+1 hour'))`, uid)
	// verifications: 1 expired, 1 used, 1 live
	exec(`INSERT INTO email_verifications(token_hash,user_id,expires_at) VALUES('v-exp',?,datetime('now','-1 hour'))`, uid)
	exec(`INSERT INTO email_verifications(token_hash,user_id,expires_at,used_at) VALUES('v-used',?,datetime('now','+24 hour'),CURRENT_TIMESTAMP)`, uid)
	exec(`INSERT INTO email_verifications(token_hash,user_id,expires_at) VALUES('v-live',?,datetime('now','+24 hour'))`, uid)

	if n, err := app.Q.PurgeExpiredSessions(ctx); err != nil || n != 1 {
		t.Fatalf("sessions: purged=%d err=%v, want 1", n, err)
	}
	if n, err := app.Q.PurgeExpiredResets(ctx); err != nil || n != 2 {
		t.Fatalf("resets: purged=%d err=%v, want 2", n, err)
	}
	if n, err := app.Q.PurgeExpiredVerifications(ctx); err != nil || n != 2 {
		t.Fatalf("verifications: purged=%d err=%v, want 2", n, err)
	}

	count := func(table string) int {
		t.Helper()
		var n int
		if err := app.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count("sessions"); got != 1 {
		t.Fatalf("sessions left=%d, want 1 (live)", got)
	}
	if got := count("password_resets"); got != 1 {
		t.Fatalf("resets left=%d, want 1 (live)", got)
	}
	if got := count("email_verifications"); got != 1 {
		t.Fatalf("verifications left=%d, want 1 (live)", got)
	}
	// login with the live session still works (purge didn't nuke it)
}
