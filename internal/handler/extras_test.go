package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/middleware"
)

func TestHealthJSON(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/healthz?format=json", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("health json: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body["status"] != "ok" {
		t.Fatalf("bad health body: %v", body)
	}
	if _, ok := body["queue_depth"]; !ok {
		t.Fatalf("health must include queue_depth, got %v", body)
	}
}

func TestJSONAPI(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.Cfg.EnableJSONAPI = true
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"json@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "json@t.id")
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"json-todo"}}, nil); s != 303 {
		t.Fatal("create")
	}
	req, _ := http.NewRequest("GET", srv.URL+"/todos", nil)
	req.Header.Set("Accept", "application/json")
	for _, ck := range c.Jar.Cookies(req.URL) {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	data, _ := out["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("want 1 todo, got %v", out)
	}
}

func TestRememberMe(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"rem@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "rem@t.id")
	// short session (no remember) vs long session (remember=1): compare
	// DB expiry directly (cookie jar hides Expires, DB doesn't lie).
	var shortExp, longExp string
	if s, _, h := postForm(t, newClient(true), srv.URL+"/login", url.Values{"email": {"rem@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("login")
	} else {
		_ = h
		if err := app.DB.QueryRow(`SELECT expires_at FROM sessions ORDER BY rowid DESC LIMIT 1`).Scan(&shortExp); err != nil {
			t.Fatal(err)
		}
	}
	if s, _, _ := postForm(t, newClient(true), srv.URL+"/login", url.Values{"email": {"rem@t.id"}, "password": {"password123"}, "remember": {"1"}}, nil); s != 303 {
		t.Fatal("login remember")
	} else {
		if err := app.DB.QueryRow(`SELECT expires_at FROM sessions ORDER BY rowid DESC LIMIT 1`).Scan(&longExp); err != nil {
			t.Fatal(err)
		}
	}
	if longExp <= shortExp {
		t.Fatalf("remember must extend expiry: short=%q long=%q", shortExp, longExp)
	}
}

func TestRequireRole(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"role@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "role@t.id")
	if got := adminCode(t, app, c, srv.URL); got != 403 {
		t.Fatalf("user must be forbidden, got %d", got)
	}
	if _, err := app.DB.Exec(`UPDATE users SET role='admin' WHERE email='role@t.id'`); err != nil {
		t.Fatal(err)
	}
	c2 := newClient(true)
	if s, _, _ := postForm(t, c2, srv.URL+"/login", url.Values{"email": {"role@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("re-login")
	}
	if got := adminCode(t, app, c2, srv.URL); got != 200 {
		t.Fatalf("admin must pass, got %d", got)
	}
}

func adminCode(t *testing.T, app *App, c *http.Client, srvURL string) int {
	t.Helper()
	u, _ := url.Parse(srvURL)
	var raw string
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == auth.SessionCookie {
			raw = ck.Value
		}
	}
	if raw == "" {
		t.Fatal("no session cookie")
	}
	req := httptest.NewRequest("GET", "/admin-test", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: raw})
	rec := httptest.NewRecorder()
	h := middleware.LoadUser(app.Q, app.WQ)(middleware.RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})))
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestFTS(t *testing.T) {
	if got := ftsQuery("Belanja Kopi!"); got == "" || !strings.Contains(got, `"belanja"*`) {
		t.Fatalf("bad fts query: %q", got)
	}
	if got := ftsQuery("%%%"); got != "" {
		t.Fatalf("symbols-only must fallback to instr, got %q", got)
	}
}

func TestAdminPage(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"adm@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "adm@t.id")
	if s, _ := get(t, c, srv.URL+"/admin"); s != 403 {
		t.Fatalf("non-admin must be 403, got %d", s)
	}
	if _, err := app.DB.Exec(`UPDATE users SET role='admin' WHERE email='adm@t.id'`); err != nil {
		t.Fatal(err)
	}
	c2 := newClient(true)
	if s, _, _ := postForm(t, c2, srv.URL+"/login", url.Values{"email": {"adm@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("re-login")
	}
	if s, body := get(t, c2, srv.URL+"/admin"); s != 200 || !strings.Contains(body, "queue depth") {
		t.Fatalf("admin must be 200 with stats, got %d", s)
	}
}

func TestEventsStream(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.StartedAt = time.Now().Add(-time.Hour)
	client := &http.Client{}
	req, _ := http.NewRequest("GET", srv.URL+"/events", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("want sse, got %q", ct)
	}
	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	if n == 0 || !strings.Contains(string(buf[:n]), "queue_depth") {
		t.Fatalf("first event must carry stats, got %q", string(buf[:n]))
	}
	if !strings.Contains(string(buf[:n]), `"uptime":`) || strings.Contains(string(buf[:n]), `"uptime":""`) {
		t.Fatalf("event with StartedAt set must carry uptime, got %q", string(buf[:n]))
	}
	// second tick proves the 5s poller loop stays alive
	time.Sleep(5100 * time.Millisecond)
	buf2 := make([]byte, 4096)
	n2, _ := resp.Body.Read(buf2)
	if n2 == 0 || !strings.Contains(string(buf2[:n2]), "queue_depth") {
		t.Fatalf("second tick must carry stats, got %q", string(buf2[:n2]))
	}
}

func TestEventsStreamNoFlusher(t *testing.T) {
	app, _ := newTestApp(t)
	w := &noFlusher{ResponseWriter: httptest.NewRecorder()}
	app.Events(w, httptest.NewRequest("GET", "/events", nil))
	if w.Code() != http.StatusInternalServerError {
		t.Fatalf("non-streaming writer must 500, got %d", w.Code())
	}
}

type noFlusher struct {
	http.ResponseWriter
}

func (n *noFlusher) Code() int {
	return n.ResponseWriter.(*httptest.ResponseRecorder).Code
}

func TestJSONMutations(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.Cfg.EnableJSONAPI = true
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"jm@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "jm@t.id")
	hdr := map[string]string{"Accept": "application/json"}
	if s, body, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"j1"}}, hdr); s != 201 || !strings.Contains(body, "j1") {
		t.Fatalf("json create: %d %s", s, body)
	}
	if s, body, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {""}}, hdr); s != 422 || !strings.Contains(body, "title required") {
		t.Fatalf("json validation: %d %s", s, body)
	}
	if s, body, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"n1"}, "body": {"b"}}, hdr); s != 201 || !strings.Contains(body, "n1") {
		t.Fatalf("json note create: %d %s", s, body)
	}
}

func TestThemeToggle(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	s, body := get(t, newClient(true), srv.URL+"/")
	if s != 200 {
		t.Fatalf("home: got %d", s)
	}
	for _, want := range []string{`theme.js`, `id="theme-toggle"`, `aria-label="toggle dark mode"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("home must contain %q", want)
		}
	}
}
