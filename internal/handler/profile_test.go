package handler

import (
	"net/url"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/auth"
)

func TestProfileOps(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()

	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"prof@t.id"}, "password": {"password123"}, "name": {"Old Name"}}, nil); s != 303 {
		t.Fatal("register")
	}
	vtok, vhash, _ := auth.NewToken(32)
	var uid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='prof@t.id'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'))`, vhash, uid); err != nil {
		t.Fatal(err)
	}
	if s, _ := get(t, c, srv.URL+"/verify?token="+vtok); s != 303 {
		t.Fatalf("verify: got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"prof@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
	}

	// profile page renders account summary + forms
	if s, body := get(t, c, srv.URL+"/profile"); s != 200 || !strings.Contains(body, "prof@t.id") || !strings.Contains(body, "Old Name") || !strings.Contains(body, "/profile/password") {
		t.Fatalf("profile page: got %d", s)
	}
	// anon is redirected by RequireAuth
	anon := newClient(true)
	if s, _ := get(t, anon, srv.URL+"/profile"); s != 303 {
		t.Fatalf("anon profile must redirect, got %d", s)
	}

	// name update persists + flashes
	if s, _, hdr := postForm(t, c, srv.URL+"/profile", url.Values{"name": {"New Name"}}, nil); s != 303 || !strings.Contains(hdr.Get("Location"), "/profile") {
		t.Fatalf("name update: got %d loc=%q", s, hdr.Get("Location"))
	}
	var name string
	if err := app.DB.QueryRow(`SELECT name FROM users WHERE id=?`, uid).Scan(&name); err != nil || name != "New Name" {
		t.Fatalf("name in db: %q err=%v", name, err)
	}
	if s, body := get(t, c, srv.URL+"/profile"); s != 200 || !strings.Contains(body, "New Name") || !strings.Contains(body, "Profile updated.") {
		t.Fatal("profile page must show new name + flash toast seed")
	}

	// second session (must be revoked by the password change)
	c2 := newClient(true)
	if s, _, _ := postForm(t, c2, srv.URL+"/login", url.Values{"email": {"prof@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("second login: got %d", s)
	}

	// wrong current password: field error, password unchanged
	var hashBefore string
	if err := app.DB.QueryRow(`SELECT password_hash FROM users WHERE id=?`, uid).Scan(&hashBefore); err != nil {
		t.Fatal(err)
	}
	if s, body, _ := postForm(t, c, srv.URL+"/profile/password", url.Values{
		"current_password": {"wrong-pass"}, "password": {"newpassword456"}, "password_confirm": {"newpassword456"},
	}, nil); s != 200 || !strings.Contains(body, "current password wrong") {
		t.Fatalf("wrong current: got %d", s)
	}
	// mismatched confirm
	if s, body, _ := postForm(t, c, srv.URL+"/profile/password", url.Values{
		"current_password": {"password123"}, "password": {"newpassword456"}, "password_confirm": {"nope-nope-nope"},
	}, nil); s != 200 || !strings.Contains(body, "passwords do not match") {
		t.Fatalf("confirm mismatch: got %d", s)
	}
	var hashMid string
	if err := app.DB.QueryRow(`SELECT password_hash FROM users WHERE id=?`, uid).Scan(&hashMid); err != nil || hashMid != hashBefore {
		t.Fatal("password must be unchanged after failed attempts")
	}

	// correct change: hash rotates, current session survives, other dies
	if s, _, _ := postForm(t, c, srv.URL+"/profile/password", url.Values{
		"current_password": {"password123"}, "password": {"newpassword456"}, "password_confirm": {"newpassword456"},
	}, nil); s != 303 {
		t.Fatalf("password change: got %d", s)
	}
	var hashAfter string
	if err := app.DB.QueryRow(`SELECT password_hash FROM users WHERE id=?`, uid).Scan(&hashAfter); err != nil || hashAfter == hashBefore || hashAfter == "" {
		t.Fatal("password hash must rotate")
	}
	if s, _ := get(t, c, srv.URL+"/profile"); s != 200 {
		t.Fatalf("current session must survive password change, got %d", s)
	}
	if s, _ := get(t, c2, srv.URL+"/todos"); s != 303 {
		t.Fatalf("other session must be revoked, got %d", s)
	}
	// old password no longer logs in; new one does
	c3 := newClient(true)
	if s, body, _ := postForm(t, c3, srv.URL+"/login", url.Values{"email": {"prof@t.id"}, "password": {"password123"}}, nil); s != 200 || !strings.Contains(body, "wrong email or password") {
		t.Fatalf("old password login must fail, got %d", s)
	}
	if s, _, _ := postForm(t, c3, srv.URL+"/login", url.Values{"email": {"prof@t.id"}, "password": {"newpassword456"}}, nil); s != 303 {
		t.Fatalf("new password login: got %d", s)
	}
}
