package handler

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/justinas/nosurf"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/flash"
	"github.com/maulanashalihin/fondasi/internal/mail"
	"github.com/maulanashalihin/fondasi/internal/middleware"
)

func newTestRouter(app *App) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.LoadUser(app.DB))
	r.Use(flash.Load)
	r.Get("/healthz", app.Health)
	r.Get("/", app.Home)
	r.Get("/register", app.RegisterPage)
	r.With(middleware.RateLimit(20)).Post("/register", app.RegisterPost)
	r.Get("/login", app.LoginPage)
	r.With(middleware.RateLimit(20)).Post("/login", app.LoginPost)
	r.Post("/logout", app.Logout)
	r.Get("/forgot", app.ForgotPage)
	r.With(middleware.RateLimit(20)).Post("/forgot", app.ForgotPost)
	r.Get("/reset", app.ResetPage)
	r.With(middleware.RateLimit(20)).Post("/reset", app.ResetPost)
	r.Group(func(gr chi.Router) {
		gr.Use(middleware.RequireAuth)
		gr.Get("/todos", app.TodosPage)
		gr.Post("/todos", app.TodosCreate)
		gr.Post("/todos/{id}/toggle", app.TodosToggle)
		gr.Post("/todos/{id}/delete", app.TodosDelete)
	})
	r.NotFound(app.NotFound)
	return r
}

func newTestApp(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	sqldb, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqldb.Close() })
	if err := db.Migrate(sqldb, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Env: "dev", DBPath: dbPath, BaseURL: "http://test", EmailDriver: "log", From: "test@ex.id"}
	app := &App{DB: sqldb, Q: gen.New(sqldb), Cfg: cfg, Mail: mail.New(cfg)}
	return app, httptest.NewServer(newTestRouter(app))
}

func newClient(nofollow bool) *http.Client {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if nofollow {
		c.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	}
	return c
}

func postForm(t *testing.T, c *http.Client, url string, v url.Values, hdr map[string]string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, val := range hdr {
		req.Header.Set(k, val)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header
}

func get(t *testing.T, c *http.Client, url string) (int, string) {
	t.Helper()
	resp, err := c.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestAuthFlow(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)

	// register -> 303 /todos + flash di home todos
	s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil)
	if s != 303 || h.Get("Location") != "/todos" {
		t.Fatalf("register: got %d loc=%q", s, h.Get("Location"))
	}
	s, body := get(t, c, srv.URL+"/todos")
	if s != 200 || !strings.Contains(body, "e2e@t.id") {
		t.Fatal("todos harus tampil + nav email")
	}
	if !strings.Contains(body, "Welcome, you are registered!") {
		t.Fatal("flash register harus tampil sekali")
	}
	if _, body2 := get(t, c, srv.URL+"/todos"); strings.Contains(body2, "Welcome, you are registered!") {
		t.Fatal("flash harus hilang di request kedua")
	}

	// todos CRUD
	s, body, _ = postForm(t, c, srv.URL+"/todos", url.Values{"title": {"beli susu"}}, map[string]string{"HX-Request": "true"})
	if s != 200 || !strings.Contains(body, "beli susu") {
		t.Fatal("create todo HTMX harus return partial")
	}

	// logout -> anon
	if s, _, _ := postForm(t, c, srv.URL+"/logout", nil, nil); s != 303 {
		t.Fatalf("logout: got %d", s)
	}
	if s, _ := get(t, c, srv.URL+"/todos"); s != 303 {
		t.Fatalf("todos anon harus 303, got %d", s)
	}

	// wrong login -> 200 + error
	s, body, _ = postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"wrongpass"}}, nil)
	if s != 200 || !strings.Contains(body, "wrong email or password") {
		t.Fatal("wrong login returns 200 + message")
	}
	// login benar
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
	}

	// forgot + reset via token langsung dari DB
	if s, body, _ := postForm(t, c, srv.URL+"/forgot", url.Values{"email": {"e2e@t.id"}}, nil); s != 200 || !strings.Contains(body, "reset link") {
		t.Fatal("forgot harus 200 konfirmasi")
	}
	// reset pakai token buatan sendiri (token mentah tak tersimpan di DB)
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
	// session lama hangus (reset revoke semua)
	if s, _ := get(t, c, srv.URL+"/todos"); s != 303 {
		t.Fatalf("sesi lama harus hangus, got %d", s)
	}
	// login password baru ok
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"e2e@t.id"}, "password": {"barupass123"}}, nil); s != 303 {
		t.Fatalf("login baru: got %d", s)
	}
	// 404 template
	if s, body := get(t, c, srv.URL+"/ngawur"); s != 404 || !strings.Contains(body, "404") {
		t.Fatal("404 harus render template")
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

	// tanpa token -> 400
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"x@t.id"}, "password": {"password123"}}, map[string]string{"Origin": srv.URL}); s != 400 {
		t.Fatalf("tanpa token harus 400, got %d", s)
	}
	// dengan token + origin -> 303
	_, body := get(t, c, srv.URL+"/register")
	tok := body
	start := strings.Index(tok, `name="csrf_token" value="`)
	if start < 0 {
		t.Fatal("token tidak ke-render")
	}
	tok = tok[start+len(`name="csrf_token" value="`):]
	tok = tok[:strings.Index(tok, `"`)]
	if s, _, h := postForm(t, c, srv.URL+"/register", url.Values{"email": {"x@t.id"}, "password": {"password123"}, "csrf_token": {tok}}, map[string]string{"Origin": srv.URL}); s != 303 || h.Get("Location") != "/todos" {
		t.Fatalf("dengan token harus 303, got %d", s)
	}
}
