package handler

import (
	"crypto/tls"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/middleware"
)

func TestAuthFlow(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	// register -> 303 /login + flash, NO auto-login before verification
	s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil)
	if s != 303 || h.Get("Location") != "/login" {
		t.Fatalf("register: got %d loc=%q", s, h.Get("Location"))
	}
	if s, body := get(t, c, srv.URL+"/login"); s != 200 || !strings.Contains(body, "Account created") {
		t.Fatal("register flash must show on login page")
	}
	// login before verification is rejected
	if s, body, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil); s != 200 || !strings.Contains(body, "verify your email") {
		t.Fatal("unverified login must be rejected with message")
	}

	// verify via a self-made token (raw tokens are never stored in DB)
	vtok, vhash, _ := auth.NewToken(32)
	var vuid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='e2e@t.id'`).Scan(&vuid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'))`, vhash, vuid); err != nil {
		t.Fatal(err)
	}
	if s, _ := get(t, c, srv.URL+"/verify?token="+vtok); s != 303 {
		t.Fatalf("verify: got %d", s)
	}
	if s, body := get(t, c, srv.URL+"/login"); s != 200 || !strings.Contains(body, "Email verified") {
		t.Fatal("verify flash must show on login page")
	}
	// bad token -> 200 + error, stays unverified path
	if s, body := get(t, c, srv.URL+"/verify?token=nope"); s != 200 || !strings.Contains(body, "expired or already used") {
		t.Fatal("invalid verify token must be rejected with message")
	}

	// wrong password -> 200 + error (works pre-login too)
	s, body, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"wrongpass"}}, nil)
	if s != 200 || !strings.Contains(body, "wrong email or password") {
		t.Fatal("wrong login returns 200 + message")
	}
	// correct login, now that the email is verified
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
	}

	s, body = get(t, c, srv.URL+"/todos")
	if s != 200 || !strings.Contains(body, "e2e@t.id") {
		t.Fatal("todos page must show + nav email")
	}

	// todos CRUD
	s, body, _ = postForm(t, c, srv.URL+"/todos", url.Values{"title": {"buy milk"}}, map[string]string{"HX-Request": "true"})
	if s != 200 || !strings.Contains(body, "buy milk") {
		t.Fatal("HTMX create must return partial")
	}

	// logout -> anon
	if s, _, _ := postForm(t, c, srv.URL+"/logout", nil, nil); s != 303 {
		t.Fatalf("logout: got %d", s)
	}
	if s, _ := get(t, c, srv.URL+"/todos"); s != 303 {
		t.Fatalf("anon todos must be 303, got %d", s)
	}

	// forgot + reset
	if s, body, _ := postForm(t, c, srv.URL+"/forgot", url.Values{"email": {"e2e@t.id"}}, nil); s != 200 || !strings.Contains(body, "reset link") {
		t.Fatal("forgot must return 200 confirmation")
	}
	// reset with a self-made token (raw tokens are never stored in DB)
	tok, hash, _ := auth.NewToken(32)
	var uid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='e2e@t.id'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`INSERT INTO password_resets(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+1 hour'))`, hash, uid); err != nil {
		t.Fatal(err)
	}
	s, _, h = postForm(t, c, srv.URL+"/reset", url.Values{"token": {tok}, "password": {"barupass123"}}, nil)
	if s != 303 || h.Get("Location") != "/login" {
		t.Fatalf("reset: got %d loc=%q", s, h.Get("Location"))
	}
	// old sessions revoked by reset
	if s, _ := get(t, c, srv.URL+"/todos"); s != 303 {
		t.Fatalf("old session must be dead, got %d", s)
	}
	// login with new password works
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"barupass123"}}, nil); s != 303 {
		t.Fatalf("new login: got %d", s)
	}
	// validation errors
	if s, body, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"bad@t.id"}, "password": {"short"}}, nil); s != 200 || !strings.Contains(body, "password min 8") {
		t.Fatal("short password must be rejected with message")
	}
	if s, body, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil); s != 200 || !strings.Contains(body, "already taken") {
		t.Fatal("duplicate email must be rejected with message")
	}

	// 404 template
	if s, body := get(t, c, srv.URL+"/nope"); s != 404 || !strings.Contains(body, "404") {
		t.Fatal("404 must render template")
	}
}

func TestProdCSRF(t *testing.T) {
	app, _ := newTestApp(t)
	// Same construction as main() in prod: TLS server so the Secure
	// cookie is stored and sent back by the client.
	srv := httptest.NewTLSServer(middleware.CSRF(newTestRouter(app), true))
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := srv.Client()
	c.Jar = jar
	c.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	origin := map[string]string{"Origin": srv.URL}

	// base cookie flags: HttpOnly + Secure + Path=/ + SameSite=Lax
	req, _ := http.NewRequest("GET", srv.URL+"/register", nil)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	sc := resp.Header.Get("Set-Cookie")
	for _, want := range []string{"csrf_token=", "HttpOnly", "Secure", "Path=/", "SameSite=Lax"} {
		if !strings.Contains(sc, want) {
			t.Fatalf("csrf cookie must contain %q, got %q", want, sc)
		}
	}

	// every POST form without a token -> 400 (CSRF runs before auth,
	// so authed routes need no session for this assertion)
	for _, p := range []string{
		"/register", "/login", "/logout", "/forgot", "/reset",
		"/verify-resend", "/todos", "/todos/1/toggle", "/todos/1/delete",
		"/notes", "/notes/1", "/notes/1/delete",
	} {
		if s, _, _ := postForm(t, c, srv.URL+p, url.Values{"email": {"x@t.id"}, "password": {"password123"}}, origin); s != 400 {
			t.Fatalf("POST %s without token must be 400, got %d", p, s)
		}
	}

	// with token + origin -> 303 (proves the Secure cookie round-trips over TLS)
	_, body := get(t, c, srv.URL+"/register")
	tok := body
	start := strings.Index(tok, `name="csrf_token" value="`)
	if start < 0 {
		t.Fatal("token must be rendered")
	}
	tok = tok[start+len(`name="csrf_token" value="`):]
	tok = tok[:strings.Index(tok, `"`)]
	if s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"x@t.id"}, "password": {"password123"}, "csrf_token": {tok}}, origin); s != 303 || h.Get("Location") != "/login" {
		t.Fatalf("valid token must be 303, got %d", s)
	}
}

func TestVerifyResend(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	countTokens := func() int {
		var n int
		if err := app.DB.QueryRow(`SELECT COUNT(*) FROM email_verifications`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// unknown email: still success, no token created (no enumeration)
	if s, body, _ := postForm(t, c, srv.URL+"/verify-resend", url.Values{"email": {"ghost@t.id"}}, nil); s != 200 || !strings.Contains(body, "new link has been created") {
		t.Fatal("unknown-email resend must still say success")
	}
	if n := countTokens(); n != 0 {
		t.Fatal("no token may be created for unknown emails")
	}

	// unverified user gets a token
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"fresh@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	if s, _, _ := postForm(t, c, srv.URL+"/verify-resend", url.Values{"email": {"fresh@t.id"}}, nil); s != 200 {
		t.Fatalf("resend: got %d", s)
	}
	if n := countTokens(); n != 2 {
		t.Fatalf("expected register token + resend token, got %d", n)
	}

	// verified user: success message but no new token
	var uid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='fresh@t.id'`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`UPDATE users SET email_verified_at=CURRENT_TIMESTAMP WHERE id=?`, uid); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/verify-resend", url.Values{"email": {"fresh@t.id"}}, nil); s != 200 {
		t.Fatalf("resend: got %d", s)
	}
	if n := countTokens(); n != 2 {
		t.Fatalf("verified users must not get new tokens, got %d", n)
	}
}

func TestVerifyDisabled(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.Cfg.RequireEmailVerification = false
	c := newClient(true)

	// register auto-logs-in, no verification email involved
	if s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"plain@t.id"}, "password": {"password123"}}, nil); s != 303 || h.Get("Location") != "/todos" {
		t.Fatalf("register: got %d loc=%q", s, h.Get("Location"))
	}
	if s, _ := get(t, c, srv.URL+"/todos"); s != 200 {
		t.Fatalf("todos: got %d", s)
	}
	// verify endpoints are inert when disabled
	if s, _ := get(t, c, srv.URL+"/verify?token=x"); s != 302 && s != 303 {
		t.Fatalf("verify must redirect when disabled, got %d", s)
	}
	// fresh login works without verification
	c2 := newClient(true)
	if s, _, _ := postForm(t, c2, srv.URL+"/login", url.Values{"email": {"plain@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
	}
}

func TestSecureCookieFollowsScheme(t *testing.T) {
	cases := []struct {
		name       string
		tls        bool
		xfp        string
		env        string
		wantSecure bool
	}{
		{"dev http", false, "", "dev", false},
		{"prod plain http", false, "", "prod", false},
		{"prod direct tls", true, "", "prod", true},
		{"prod behind tls proxy", false, "https", "prod", true},
	}
	for _, tc := range cases {
		req := httptest.NewRequest("POST", "/login", nil)
		if tc.tls {
			req.TLS = &tls.ConnectionState{}
		}
		if tc.xfp != "" {
			req.Header.Set("X-Forwarded-Proto", tc.xfp)
		}
		w := httptest.NewRecorder()
		setSession(w, req, "raw-token", config.Config{Env: tc.env})
		got := false
		for _, c := range w.Result().Cookies() {
			if c.Name == auth.SessionCookie {
				got = c.Secure
			}
		}
		if got != tc.wantSecure {
			t.Fatalf("%s: secure=%v, want %v", tc.name, got, tc.wantSecure)
		}
	}
}
