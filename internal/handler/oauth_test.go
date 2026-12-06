package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Mock Google token + userinfo endpoints. Restores the globals on cleanup.
func mockGoogle(t *testing.T, profile string) {
	t.Helper()
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"access_token":"mock-token"}`))
	}))
	t.Cleanup(tokenSrv.Close)
	userSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(profile))
	}))
	t.Cleanup(userSrv.Close)
	oldTok, oldInfo := googleTokenURL, googleUserInfoURL
	googleTokenURL, googleUserInfoURL = tokenSrv.URL, userSrv.URL
	t.Cleanup(func() { googleTokenURL, googleUserInfoURL = oldTok, oldInfo })
}

func enableGoogle(app *App) {
	app.Cfg.GoogleClientID = "test-client-id"
	app.Cfg.GoogleClientSecret = "test-client-secret"
}

// startOAuth performs GET /auth/google and returns the state + cookies client.
func startOAuth(t *testing.T, c *http.Client, srvURL string) string {
	t.Helper()
	resp, err := c.Get(srvURL + "/auth/google")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 302 {
		t.Fatalf("google start: got %d", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	u, err := url.Parse(loc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.Host, "accounts.google.com") {
		t.Fatalf("must redirect to Google, got %q", loc)
	}
	q := u.Query()
	if q.Get("client_id") != "test-client-id" || q.Get("state") == "" {
		t.Fatalf("redirect missing client_id/state: %q", loc)
	}
	return q.Get("state")
}

func TestGoogleDisabled(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	if s, body := get(t, c, srv.URL+"/auth/google"); s != 400 || !strings.Contains(body, "not configured") {
		t.Fatalf("disabled oauth must be 400, got %d %q", s, body)
	}
	// button hidden on both auth pages when unconfigured
	for _, p := range []string{"/login", "/register"} {
		if s, body := get(t, c, srv.URL+p); s != 200 || strings.Contains(body, "/auth/google") {
			t.Fatalf("%s must hide the Google button, got %d", p, s)
		}
	}
}

func TestGoogleLoginRedirect(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	enableGoogle(app)
	c := newClient(true)

	if s, body := get(t, c, srv.URL+"/login"); s != 200 || !strings.Contains(body, "/auth/google") {
		t.Fatal("login must show the Google button when configured")
	}
	if s, body := get(t, c, srv.URL+"/register"); s != 200 || !strings.Contains(body, "/auth/google") {
		t.Fatal("register must show the Google button when configured")
	}
	state := startOAuth(t, c, srv.URL)
	if state == "" {
		t.Fatal("state must not be empty")
	}
	// state cookie is HttpOnly + short-lived
	found := false
	for _, ck := range c.Jar.Cookies(mustURL(t, srv.URL)) {
		if ck.Name == "oauth_state" && ck.Value != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("oauth_state cookie must be set")
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestGoogleCallbackStateMismatch(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	enableGoogle(app)
	c := newClient(true)

	state := startOAuth(t, c, srv.URL)
	_ = state
	// wrong state -> back to login with a flash, no session
	resp, err := c.Get(srv.URL + "/auth/google/callback?code=x&state=tampered")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login" {
		t.Fatalf("mismatch: got %d loc=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if s, body := get(t, c, srv.URL+"/login"); s != 200 || !strings.Contains(body, "Google sign-in failed") {
		t.Fatal("mismatch flash must show on login page")
	}
	// missing code likewise fails
	if s, _ := get(t, c, srv.URL+"/auth/google/callback?state=only"); s != 303 {
		t.Fatalf("missing code must redirect, got %d", s)
	}
}

func TestGoogleCallbackSuccess(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	enableGoogle(app)
	mockGoogle(t, `{"id":"g123","email":"GUser@Example.com","name":"G User","verified_email":true}`)
	c := newClient(true)

	// new Google user -> created verified (email lowercased), logged in
	state := startOAuth(t, c, srv.URL)
	resp, err := c.Get(srv.URL + "/auth/google/callback?code=authcode&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/todos" {
		t.Fatalf("callback: got %d loc=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if s, body := get(t, c, srv.URL+"/todos"); s != 200 || !strings.Contains(body, "guser@example.com") {
		t.Fatalf("must be logged in as the Google user, got %d %q", s, body)
	}
	var verified string
	var googleID string
	if err := app.DB.QueryRow(`SELECT COALESCE(email_verified_at,''), COALESCE(google_id,'') FROM users WHERE email='guser@example.com'`).Scan(&verified, &googleID); err != nil {
		t.Fatal(err)
	}
	if verified == "" || googleID != "g123" {
		t.Fatalf("google user must be verified + linked, verified=%q google=%q", verified, googleID)
	}

	// OAuth-only users have no password: email/password login stays rejected
	c2 := newClient(true)
	if s, body, _ := postForm(t, c2, srv.URL+"/login", url.Values{"email": {"guser@example.com"}, "password": {"password123"}}, nil); s != 200 || !strings.Contains(body, "wrong email or password") {
		t.Fatalf("oauth-only password login must fail, got %d", s)
	}

	// repeat login with the same Google account -> same user, no duplicate
	c3 := newClient(true)
	state = startOAuth(t, c3, srv.URL)
	if _, err := c3.Get(srv.URL + "/auth/google/callback?code=authcode&state=" + url.QueryEscape(state)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := app.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE email='guser@example.com'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("repeat google login must not duplicate users, got %d", n)
	}
}

func TestGoogleLinksByEmail(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	enableGoogle(app)
	mockGoogle(t, `{"id":"g999","email":"link@t.id","name":"Link User","verified_email":true}`)

	// existing password user with the same email -> linked on first Google login
	c := newClient(true)
	registerAndVerify(t, app, srv.URL, c, "link@t.id")

	c2 := newClient(true)
	state := startOAuth(t, c2, srv.URL)
	if _, err := c2.Get(srv.URL + "/auth/google/callback?code=authcode&state=" + url.QueryEscape(state)); err != nil {
		t.Fatal(err)
	}
	var googleID string
	if err := app.DB.QueryRow(`SELECT COALESCE(google_id,'') FROM users WHERE email='link@t.id'`).Scan(&googleID); err != nil {
		t.Fatal(err)
	}
	if googleID != "g999" {
		t.Fatalf("existing user must be linked, got %q", googleID)
	}
	var n int
	if err := app.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("linking must not create a second user, got %d", n)
	}
}

func TestGoogleRejectsUnverifiedEmail(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	enableGoogle(app)
	// Google says the address is not verified -> no account, no session.
	mockGoogle(t, `{"id":"g-unv","email":"unverified@t.id","name":"Unv","verified_email":false}`)

	c := newClient(true)
	state := startOAuth(t, c, srv.URL)
	resp, err := c.Get(srv.URL + "/auth/google/callback?code=authcode&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login" {
		t.Fatalf("unverified: got %d loc=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if s, body := get(t, c, srv.URL+"/login"); s != 200 || !strings.Contains(body, "Google sign-in failed") {
		t.Fatal("unverified flash must show on login page")
	}
	var n int
	if err := app.DB.QueryRow(`SELECT COUNT(*) FROM users WHERE email='unverified@t.id'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("unverified google login must not create a user, n=%d err=%v", n, err)
	}
	if s, _ := get(t, c, srv.URL+"/todos"); s != 303 {
		t.Fatalf("unverified google login must not start a session, got %d", s)
	}
}

func TestGoogleRejectsConflictingLink(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	enableGoogle(app)
	mockGoogle(t, `{"id":"g-new","email":"clash@t.id","name":"Clash","verified_email":true}`)

	// email already linked to a DIFFERENT Google account -> fail, no takeover
	if _, err := app.DB.Exec(`INSERT INTO users(email, name, password_hash, google_id, email_verified_at) VALUES('clash@t.id','Clash','x','g-other',CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	c := newClient(true)
	state := startOAuth(t, c, srv.URL)
	resp, err := c.Get(srv.URL + "/auth/google/callback?code=authcode&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login" {
		t.Fatalf("conflict: got %d loc=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	var googleID string
	if err := app.DB.QueryRow(`SELECT COALESCE(google_id,'') FROM users WHERE email='clash@t.id'`).Scan(&googleID); err != nil {
		t.Fatal(err)
	}
	if googleID != "g-other" {
		t.Fatalf("conflicting login must not relink, got %q", googleID)
	}
}
