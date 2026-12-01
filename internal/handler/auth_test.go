package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/justinas/nosurf"

	"github.com/maulanashalihin/fondasi/internal/auth"
)

func TestAuthFlow(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	// register -> 303 /todos + flash on todos page
	s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil)
	if s != 303 || h.Get("Location") != "/todos" {
		t.Fatalf("register: got %d loc=%q", s, h.Get("Location"))
	}
	s, body := get(t, c, srv.URL+"/todos")
	if s != 200 || !strings.Contains(body, "e2e@t.id") {
		t.Fatal("todos page must show + nav email")
	}
	if !strings.Contains(body, "Welcome, you are registered!") {
		t.Fatal("register flash must show once")
	}
	if _, body2 := get(t, c, srv.URL+"/todos"); strings.Contains(body2, "Welcome, you are registered!") {
		t.Fatal("flash must disappear on second request")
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

	// wrong login -> 200 + error
	s, body, _ = postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"wrongpass"}}, nil)
	if s != 200 || !strings.Contains(body, "wrong email or password") {
		t.Fatal("wrong login returns 200 + message")
	}
	// correct login
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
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
	csrf := nosurf.New(newTestRouter(app))
	csrf.SetIsTLSFunc(func(r *http.Request) bool { return false })
	csrf.SetFailureHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "csrf fail", 400)
	}))
	srv := httptest.NewServer(csrf)
	defer srv.Close()
	c := newClient(true)

	// without token -> 400
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"x@t.id"}, "password": {"password123"}}, map[string]string{"Origin": srv.URL}); s != 400 {
		t.Fatalf("missing token must be 400, got %d", s)
	}
	// with token + origin -> 303
	_, body := get(t, c, srv.URL+"/register")
	tok := body
	start := strings.Index(tok, `name="csrf_token" value="`)
	if start < 0 {
		t.Fatal("token must be rendered")
	}
	tok = tok[start+len(`name="csrf_token" value="`):]
	tok = tok[:strings.Index(tok, `"`)]
	if s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"x@t.id"}, "password": {"password123"}, "csrf_token": {tok}}, map[string]string{"Origin": srv.URL}); s != 303 || h.Get("Location") != "/todos" {
		t.Fatalf("valid token must be 303, got %d", s)
	}
}
