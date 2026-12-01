package handler

import (
	"net/http"
	"strings"
	"testing"
)

// Guards the shared Router() composition: every response, including
// static files, must carry the security headers.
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
}
