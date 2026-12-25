package handler

// Shared test harness. New features follow the same pattern:
//   1. new file internal/handler/<domain>_test.go
//   2. Test<Domain>... functions using newTestApp + postForm/get below
//   3. register -> act -> assert DB/response
//
// Routes + middleware under test always come from Router() (routes.go),
// the same function main() uses, so tests can never drift from prod.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/mail"
)

func newTestRouter(app *App) http.Handler {
	// Single source of truth lives in routes.go — tests can never drift.
	return Router(app)
}

func newTestApp(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	sqldb, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqldb.Close() })
	// Mirror prod: reads on the pool, writes on the single-writer handle.
	wdb, err := db.OpenWriter(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wdb.Close() })
	if err := db.Migrate(sqldb, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	// Temp static dir (also served as /public/*) with real files behind
	// the routes, so header tests never depend on 404 behavior.
	staticDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(staticDir, "app.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "theme.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "favicon.svg"), []byte("<svg></svg>"), 0o644); err != nil {
		t.Fatal(err)
	}
	publicDir := t.TempDir()
	cfg := config.Config{Env: "dev", DBPath: dbPath, BaseURL: "http://test", EmailDriver: "log", From: "test@ex.id", RequireEmailVerification: true}
	gwCtx, gwStop := context.WithCancel(context.Background())
	t.Cleanup(gwStop)
	app := &App{DB: sqldb, Q: gen.New(sqldb), WDB: wdb, WQ: gen.New(wdb), GW: db.NewGroupWriter(gwCtx, wdb), Cfg: cfg, Mail: mail.New(cfg), StaticDir: staticDir, PublicDir: publicDir}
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

func getHx(t *testing.T, c *http.Client, url string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("HX-Request", "true")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func postHx(t *testing.T, c *http.Client, url string, v url.Values) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func doJSON(t *testing.T, c *http.Client, method, url string, v url.Values) (int, map[string]any) {
	t.Helper()
	var body io.Reader
	if v != nil {
		body = strings.NewReader(v.Encode())
	}
	req, _ := http.NewRequest(method, url, body)
	if v != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("bad json from %s %s: %v", method, url, err)
	}
	return resp.StatusCode, out
}
