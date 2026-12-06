package handler

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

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
	// duplicate email -> same response as success (anti-enumeration):
	// 303 to /login with the "check your email" flash, no second user.
	// NOTE: rh (not h) — h already holds the reset-step headers above.
	s, _, rh := postForm(t, c, srv.URL+"/register", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil)
	if s != 303 || rh.Get("Location") != "/login" {
		t.Fatalf("duplicate email must redirect to /login like success, got %d", s)
	}
	var n int
	if err := app.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE email='e2e@t.id'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("duplicate register must not create a second user, n=%d err=%v", n, err)
	}
	// flash identical to the success path (same Set-Cookie text).
	cookies := strings.Join(rh.Values("Set-Cookie"), ";")
	if !strings.Contains(cookies, "fondasi_flash=") || !strings.Contains(cookies, "check+your+email") {
		t.Fatal("duplicate register flash must match the success message")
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

func mustExec(t *testing.T, app *App, q string) {
	t.Helper()
	if _, err := app.DB.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func registerAndVerify(t *testing.T, app *App, srvURL string, c *http.Client, email string) {
	t.Helper()
	if s, _, _ := postForm(t, c, srvURL+"/register", url.Values{"email": {email}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("register %s: got %d", email, s)
	}
	loginTestUser(t, app, srvURL, c, email)
}

func TestRegisterDisplayName(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	// >60 runes truncates to 60
	long := strings.Repeat("n", 70)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"named@t.id"}, "password": {"password123"}, "name": {long}}, nil); s != 303 {
		t.Fatalf("register with name: got %d", s)
	}
	var got string
	if err := app.DB.QueryRow(`SELECT name FROM users WHERE email='named@t.id'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if len([]rune(got)) != 60 {
		t.Fatalf("name must truncate to 60 runes, got %d", len([]rune(got)))
	}
	// duplicate email -> same 303 to /login as success (anti-enumeration),
	// not a 200 with the taken address echoed back.
	if s, _, rh := postForm(t, c, srv.URL+"/register", url.Values{"email": {"named@t.id"}, "password": {"password123"}, "name": {"KeepMe"}}, nil); s != 303 || rh.Get("Location") != "/login" {
		t.Fatalf("duplicate must 303 to /login, got %d", s)
	}
	// validation error also preserves the name value
	if s, body, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"bad"}, "password": {"password123"}, "name": {"KeepMeToo"}}, nil); s != 200 || !strings.Contains(body, "KeepMeToo") {
		t.Fatalf("invalid email must 200 + keep name, got %d", s)
	}
}

func TestHandlerErrorPaths(t *testing.T) {
	// sendMail falls back to sync send when enqueue fails
	app, srv := newTestApp(t)
	defer srv.Close()
	app.DB.Close()
	app.sendMail(context.Background(), "a@t.id", "s", "<p>h</p>", "t")
	if s, _ := get(t, newClient(true), srv.URL+"/healthz"); s != 503 {
		t.Fatalf("closed db healthz must be 503, got %d", s)
	}
	req, _ := http.NewRequest("GET", srv.URL+"/healthz", nil)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 503 || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("closed db json healthz must be 503 json, got %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// plain /healthz without Accept -> "ok", no JSON
	app2, srv2 := newTestApp(t)
	defer srv2.Close()
	if s, body := get(t, newClient(true), srv2.URL+"/healthz"); s != 200 || body != "ok" {
		t.Fatalf("plain healthz must be 200 ok, got %d %q", s, body)
	}

	// StartedAt set + jobs table gone -> uptime present, no queue_depth
	app2.StartedAt = time.Now().Add(-time.Hour)
	mustExec(t, app2, `DROP TABLE jobs`)
	if s, body := get(t, newClient(true), srv2.URL+"/healthz?format=json"); s != 200 || !strings.Contains(body, `"uptime"`) || strings.Contains(body, "queue_depth") {
		t.Fatalf("jobs-down json health must have uptime sans depth, got %d %q", s, body)
	}

	// login shape error -> per-field message, no auth attempt
	if s, body, _ := postForm(t, newClient(true), srv2.URL+"/login", url.Values{"email": {"not-an-email"}, "password": {"x"}}, nil); s != 200 || !strings.Contains(body, "email invalid") {
		t.Fatalf("bad login shape must 200 + field error, got %d", s)
	}

	// forgot shape error
	if s, body, _ := postForm(t, newClient(true), srv2.URL+"/forgot", url.Values{"email": {"not-an-email"}}, nil); s != 200 || !strings.Contains(body, "email invalid") {
		t.Fatalf("bad forgot shape must 200 + field error, got %d", s)
	}

	// register insert-verification failure -> 500
	app3, srv3 := newTestApp(t)
	defer srv3.Close()
	mustExec(t, app3, `DROP TABLE email_verifications`)
	if s, _, _ := postForm(t, newClient(true), srv3.URL+"/register", url.Values{"email": {"v@t.id"}, "password": {"password123"}}, nil); s != 500 {
		t.Fatalf("verification insert fail must be 500, got %d", s)
	}

	// register session-insert failure in no-verify mode -> 500
	app4, srv4 := newTestApp(t)
	defer srv4.Close()
	app4.Cfg.RequireEmailVerification = false
	mustExec(t, app4, `DROP TABLE sessions`)
	if s, _, _ := postForm(t, newClient(true), srv4.URL+"/register", url.Values{"email": {"nv@t.id"}, "password": {"password123"}}, nil); s != 500 {
		t.Fatalf("session insert fail must be 500, got %d", s)
	}

	// login session-insert failure -> 500
	app5, srv5 := newTestApp(t)
	defer srv5.Close()
	c5 := newClient(true)
	registerAndVerify(t, app5, srv5.URL, c5, "sessfail@t.id")
	mustExec(t, app5, `DROP TABLE sessions`)
	if s, _, _ := postForm(t, newClient(true), srv5.URL+"/login", url.Values{"email": {"sessfail@t.id"}, "password": {"password123"}}, nil); s != 500 {
		t.Fatalf("login session insert fail must be 500, got %d", s)
	}

	// forgot create-reset failure -> 500
	app6, srv6 := newTestApp(t)
	defer srv6.Close()
	c6 := newClient(true)
	registerAndVerify(t, app6, srv6.URL, c6, "rstfail@t.id")
	mustExec(t, app6, `DROP TABLE password_resets`)
	if s, _, _ := postForm(t, newClient(true), srv6.URL+"/forgot", url.Values{"email": {"rstfail@t.id"}}, nil); s != 500 {
		t.Fatalf("reset insert fail must be 500, got %d", s)
	}

	// reset update-password failure (trigger aborts the UPDATE) -> 500 + rollback
	app7, srv7 := newTestApp(t)
	defer srv7.Close()
	c7 := newClient(true)
	if s, _, _ := postForm(t, c7, srv7.URL+"/register", url.Values{"email": {"rst@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	vtok, vhash, _ := auth.NewToken(32)
	var vuid int64
	if err := app7.DB.QueryRow(`SELECT id FROM users WHERE email='rst@t.id'`).Scan(&vuid); err != nil {
		t.Fatal(err)
	}
	if _, err := app7.DB.Exec(`INSERT INTO password_resets(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+1 hour'))`, vhash, vuid); err != nil {
		t.Fatal(err)
	}
	mustExec(t, app7, `CREATE TRIGGER no_upd BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'nope'); END`)
	if s, _, _ := postForm(t, newClient(true), srv7.URL+"/reset", url.Values{"token": {vtok}, "password": {"newpassword123"}}, nil); s != 500 {
		t.Fatalf("update-password fail must be 500, got %d", s)
	}

	// reset delete-sessions failure -> 500
	app8, srv8 := newTestApp(t)
	defer srv8.Close()
	c8 := newClient(true)
	registerAndVerify(t, app8, srv8.URL, c8, "rst2@t.id")
	vtok2, vhash2, _ := auth.NewToken(32)
	var vuid2 int64
	if err := app8.DB.QueryRow(`SELECT id FROM users WHERE email='rst2@t.id'`).Scan(&vuid2); err != nil {
		t.Fatal(err)
	}
	if _, err := app8.DB.Exec(`INSERT INTO password_resets(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+1 hour'))`, vhash2, vuid2); err != nil {
		t.Fatal(err)
	}
	mustExec(t, app8, `CREATE TRIGGER no_del BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT, 'nope'); END`)
	if s, _, _ := postForm(t, newClient(true), srv8.URL+"/reset", url.Values{"token": {vtok2}, "password": {"newpassword123"}}, nil); s != 500 {
		t.Fatalf("delete-sessions fail must be 500, got %d", s)
	}

	// resend create-verification failure -> 500
	app9, srv9 := newTestApp(t)
	defer srv9.Close()
	if s, _, _ := postForm(t, newClient(true), srv9.URL+"/register", url.Values{"email": {"rs@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	mustExec(t, app9, `DROP TABLE email_verifications`)
	if s, _, _ := postForm(t, newClient(true), srv9.URL+"/verify-resend", url.Values{"email": {"rs@t.id"}}, nil); s != 500 {
		t.Fatalf("resend insert fail must be 500, got %d", s)
	}
	// resend with bad shape never reaches the DB
	if s, body, _ := postForm(t, newClient(true), srv9.URL+"/verify-resend", url.Values{"email": {"not-an-email"}}, nil); s != 200 || !strings.Contains(body, "email invalid") {
		t.Fatalf("bad resend shape must 200 + field error, got %d", s)
	}

	// verify mark-verified failure (users gone) -> 500
	app10, srv10 := newTestApp(t)
	defer srv10.Close()
	if s, _, _ := postForm(t, newClient(true), srv10.URL+"/register", url.Values{"email": {"vf@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	vtok3, vhash3, _ := auth.NewToken(32)
	var vuid3 int64
	if err := app10.DB.QueryRow(`SELECT id FROM users WHERE email='vf@t.id'`).Scan(&vuid3); err != nil {
		t.Fatal(err)
	}
	if _, err := app10.DB.Exec(`INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'))`, vhash3, vuid3); err != nil {
		t.Fatal(err)
	}
	mustExec(t, app10, `CREATE TRIGGER no_vupd BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'nope'); END`)
	if s, _ := get(t, newClient(true), srv10.URL+"/verify?token="+vtok3); s != 500 {
		t.Fatalf("mark-verified fail must be 500, got %d", s)
	}
}

func TestHandlerTxTriggerFailures(t *testing.T) {
	// reset MarkResetUsed failure -> 500 + rollback
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"mru@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	vtok, vhash, _ := auth.NewToken(32)
	var vuid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='mru@t.id'`).Scan(&vuid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`INSERT INTO password_resets(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+1 hour'))`, vhash, vuid); err != nil {
		t.Fatal(err)
	}
	mustExec(t, app, `CREATE TRIGGER no_used BEFORE UPDATE ON password_resets BEGIN SELECT RAISE(ABORT, 'nope'); END`)
	if s, _, _ := postForm(t, newClient(true), srv.URL+"/reset", url.Values{"token": {vtok}, "password": {"newpassword123"}}, nil); s != 500 {
		t.Fatalf("mark-reset-used fail must be 500, got %d", s)
	}

	// verify MarkEmailVerificationUsed failure -> 500 + rollback
	app2, srv2 := newTestApp(t)
	defer srv2.Close()
	if s, _, _ := postForm(t, newClient(true), srv2.URL+"/register", url.Values{"email": {"meu@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	vtok2, vhash2, _ := auth.NewToken(32)
	var vuid2 int64
	if err := app2.DB.QueryRow(`SELECT id FROM users WHERE email='meu@t.id'`).Scan(&vuid2); err != nil {
		t.Fatal(err)
	}
	if _, err := app2.DB.Exec(`INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'))`, vhash2, vuid2); err != nil {
		t.Fatal(err)
	}
	mustExec(t, app2, `CREATE TRIGGER no_vused BEFORE UPDATE ON email_verifications BEGIN SELECT RAISE(ABORT, 'nope'); END`)
	if s, _ := get(t, newClient(true), srv2.URL+"/verify?token="+vtok2); s != 500 {
		t.Fatalf("mark-verification-used fail must be 500, got %d", s)
	}
}
