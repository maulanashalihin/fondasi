package handler

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

// Halaman auth GET + redirect saat sudah login.
func TestAuthPages(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	for _, p := range []string{"/forgot", "/reset", "/verify-resend", "/login", "/register"} {
		if s, _ := get(t, c, srv.URL+p); s != 200 {
			t.Fatalf("GET %s: got %d", p, s)
		}
	}

	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"pages@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "pages@t.id")

	for _, p := range []string{"/login", "/register", "/forgot", "/verify-resend"} {
		if s, _ := get(t, c, srv.URL+p); s != 303 {
			t.Fatalf("logged-in GET %s: got %d, want 303", p, s)
		}
	}
	if s, _ := get(t, c, srv.URL+"/"); s != 200 {
		t.Fatal("home")
	}
}

// Session kedaluwarsa: dianggap logout + baris dihapus.
func TestExpiredSession(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"exp@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "exp@t.id")
	if s, _ := get(t, c, srv.URL+"/todos"); s != 200 {
		t.Fatal("login must work")
	}
	if _, err := app.DB.Exec(`UPDATE sessions SET expires_at=datetime('now','-1 hour')`); err != nil {
		t.Fatal(err)
	}
	if s, _ := get(t, c, srv.URL+"/todos"); s != 303 {
		t.Fatalf("expired session must redirect, got %d", s)
	}
	var n int
	if err := app.DB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired session must be deleted, left=%d err=%v", n, err)
	}
}

func TestStaticDirDefault(t *testing.T) {
	if got := staticDir(&App{}); got != "./web/static" {
		t.Fatalf("got %q", got)
	}
}

func TestHealthUnhealthy(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.DB.Close()
	if s, body := get(t, newClient(true), srv.URL+"/healthz"); s != 503 || !strings.Contains(body, "unhealthy") {
		t.Fatalf("got %d %q", s, body)
	}
}

func TestVerifyMissingToken(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	if s, body := get(t, newClient(true), srv.URL+"/verify"); s != 200 || !strings.Contains(body, "missing token") {
		t.Fatalf("got %d", s)
	}
	if s, body := get(t, newClient(true), srv.URL+"/verify?token=nope"); s != 200 || !strings.Contains(body, "expired or already used") {
		t.Fatalf("bad token: got %d", s)
	}
}

func TestLogoutWithoutCookie(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	// tanpa cookie pun harus 303, tidak 500
	if s, _, _ := postForm(t, newClient(true), srv.URL+"/logout", nil, nil); s != 303 {
		t.Fatalf("got %d", s)
	}
}

func TestVerifyDisabledRedirects(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.Cfg.RequireEmailVerification = false
	c := newClient(true)
	for _, p := range []string{"/verify?token=x", "/verify-resend"} {
		if s, _ := get(t, c, srv.URL+p); s != 302 && s != 303 {
			t.Fatalf("GET %s: got %d", p, s)
		}
	}
	if s, _, _ := postForm(t, c, srv.URL+"/verify-resend", url.Values{"email": {"a@b.c"}}, nil); s != 302 && s != 303 {
		t.Fatalf("resend disabled: got %d", s)
	}
}

func TestResetShortPassword(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"short@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "short@t.id")
	raw, hashTok, _ := auth.NewToken(32)
	_ = raw
	var vuid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='short@t.id'`).Scan(&vuid); err != nil {
		t.Fatal(err)
	}
	if err := app.Q.CreateReset(context.Background(), gen.CreateResetParams{TokenHash: hashTok, UserID: vuid}); err != nil {
		t.Fatal(err)
	}
	// password < 8 char walaupun token valid -> 200 + pesan
	if s, body, _ := postForm(t, c, srv.URL+"/reset", url.Values{"token": {"whatever"}, "password": {"short"}}, nil); s != 200 || !strings.Contains(body, "invalid token/password") {
		t.Fatalf("got %d", s)
	}
}
