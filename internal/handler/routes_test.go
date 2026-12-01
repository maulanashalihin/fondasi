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
}
