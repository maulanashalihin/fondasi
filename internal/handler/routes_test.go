package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Guards the shared Router() composition: HTML pages must carry the full
// security headers; machine endpoints (/healthz, /static, well-known) carry
// only the transport-level ones (no CSP/referrer/permissions).
func TestSecurityHeaders(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); csp == "" || !strings.Contains(csp, "script-src") {
		t.Fatal("CSP header must be present")
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("HTML pages must be private,no-store, got %q", cc)
	}
	for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Fatalf("missing %s", h)
		}
	}
	resp2, err := http.Get(srv.URL + "/static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if cc := resp2.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("dev static must be no-store, got %q", cc)
	}
	resp3, err := http.Get(srv.URL + "/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != 200 {
		t.Fatalf("favicon must be 200, got %d", resp3.StatusCode)
	}
	if cc := resp3.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("favicon must be immutable, got %q", cc)
	}
}

func TestMachineEndpointsMinimalHeaders(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	for _, path := range []string{"/healthz", "/static/app.js", "/.well-known/security.txt", "/favicon.ico"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s must be 200, got %d", path, resp.StatusCode)
		}
		if csp := resp.Header.Get("Content-Security-Policy"); csp != "" {
			t.Fatalf("%s must not carry CSP, got %q", path, csp)
		}
		for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options"} {
			if resp.Header.Get(h) == "" {
				t.Fatalf("%s missing %s", path, h)
			}
		}
		if len(resp.Cookies()) != 0 {
			t.Fatalf("%s must not set cookies, got %v", path, resp.Cookies())
		}
	}
}

func TestHealth(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("healthz must be 200, got %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Request-ID") == "" {
		t.Fatal("responses must carry X-Request-ID")
	}
	req, _ := http.NewRequest("GET", srv.URL+"/healthz", nil)
	req.Header.Set("X-Request-ID", "trace-123")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.Header.Get("X-Request-ID") != "trace-123" {
		t.Fatal("incoming X-Request-ID must be echoed back")
	}
}

func TestSecurityTxt(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/.well-known/security.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("security.txt must be 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Fatalf("unexpected content type %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Fatalf("security.txt must be publicly cacheable, got %q", cc)
	}
}

func TestStaticTraversalBlocked(t *testing.T) {
	// FileServer must contain .. inside the static dir (lexical clean).
	// canary.txt exists ONLY in the parent of the static dir: any 200
	// containing CANARY would mean an actual filesystem escape.
	app, srv := newTestApp(t)
	defer srv.Close()
	if err := os.WriteFile(filepath.Join(app.StaticDir, "..", "canary.txt"), []byte("CANARY"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		"/static/%2e%2e/canary.txt",
		"/static/%2E%2E/canary.txt",
		"/static/%2e%2e/%2e%2e/canary.txt",
		"/static/..%2fcanary.txt",
	} {
		resp, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(b), "CANARY") {
			t.Fatalf("GET %s escaped the static dir", p)
		}
	}
	// Control: the legit file still serves.
	resp, err := http.Get(srv.URL + "/static/favicon.svg")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("control file must be 200, got %d", resp.StatusCode)
	}
}

func TestPublicBrandAssetsCached(t *testing.T) {
	// /public/* serves the same static dir for plain unhashed feature
	// images (og-image, thumbnails): bounded 1-day shared cache (browser
	// + edge HIT) instead of immutable; misses stay no-store so a
	// missing file never poisons the edge (poison-404 regression).
	app, srv := newTestApp(t)
	defer srv.Close()
	if err := os.WriteFile(filepath.Join(app.PublicDir, "og-image.webp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(srv.URL + "/public/og-image.webp")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("public image must be 200, got %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Fatalf("public must be 1-day shared cache, got %q", cc)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); csp != "" {
		t.Fatalf("public must not carry CSP, got %q", csp)
	}
	if len(resp.Cookies()) != 0 {
		t.Fatalf("public must not set cookies, got %v", resp.Cookies())
	}
	resp2, err := http.Get(srv.URL + "/public/does-not-exist.png")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("public miss must be 404, got %d", resp2.StatusCode)
	}
	if cc := resp2.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("public miss must be no-store, got %q", cc)
	}
}

func TestAccessLogMiddlewareWired(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	app.Cfg.AccessLog = true
	// rebuild router with the flag on: Router must include AccessLog
	r := newTestRouter(app)
	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("healthz with access log must be 200, got %d", w.Code)
	}
}

// ForceHTTPS is BASE_URL-gated: with an https:// BASE_URL, HTML pages
// redirect plain HTTP to https:// (307, method-preserving) while machine
// endpoints (/healthz, /static) stay 200 for local polls and edge fetches.
// With the default http:// BASE_URL nothing redirects.
func TestForceHTTPSRedirect(t *testing.T) {
	app, _ := newTestApp(t)
	app.Cfg.BaseURL = "https://example.com"
	r := newTestRouter(app)

	req := httptest.NewRequest("GET", "/login", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("HTML over plain HTTP must be 307, got %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "https://example.com/login" {
		t.Fatalf("must redirect to the https equivalent, got %q", loc)
	}
	for _, p := range []string{"/healthz", "/static/app.js"} {
		req := httptest.NewRequest("GET", p, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s must stay 200 (no redirect), got %d", p, w.Code)
		}
	}
}

func TestForceHTTPSOffForHTTPBaseURL(t *testing.T) {
	_, srv := newTestApp(t)
	defer srv.Close()
	// Default test config uses BASE_URL=http://test: no redirect anywhere.
	if s, _ := get(t, newClient(true), srv.URL+"/login"); s != 200 {
		t.Fatalf("http BASE_URL must not redirect, got %d", s)
	}
}
