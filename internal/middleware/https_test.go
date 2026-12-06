package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestForceHTTPSRedirectsPlainHTTP(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := ForceHTTPS(true)(next)

	r := httptest.NewRequest("POST", "/login?next=/todos", nil)
	r.Host = "demo-go.fondasi.dev"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("plain HTTP must be 307, got %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "https://demo-go.fondasi.dev/login?next=/todos" {
		t.Fatalf("must preserve host+path+query, got %q", loc)
	}
}

func TestForceHTTPSPassThroughOnTLS(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	h := ForceHTTPS(true)(next)

	// X-Forwarded-Proto from Cloudflare/Caddy counts as TLS.
	r := httptest.NewRequest("GET", "/login", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !called {
		t.Fatal("https requests must reach the handler")
	}
}

func TestForceHTTPSDisabledForHTTPBaseURL(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true })
	h := ForceHTTPS(false)(next)

	// Bare-IP installs (BASE_URL=http://...) keep working over plain HTTP.
	r := httptest.NewRequest("GET", "/login", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !called {
		t.Fatal("disabled redirect must pass through")
	}
}

func TestHSTSSentOnTLSOnly(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := Security(next)

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := w.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Fatalf("https responses must carry HSTS, got %q", got)
	}

	r2 := httptest.NewRequest("GET", "/", nil)
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if got := w2.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("plain HTTP must not carry HSTS, got %q", got)
	}
	if !strings.Contains(w2.Header().Get("Content-Security-Policy"), "script-src") {
		t.Fatal("CSP must still be present without HSTS")
	}
}
