package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/auth"
)

// Panic di handler harus jadi halaman 500, bukan plaintext.
func TestRecoverer(t *testing.T) {
	h := Recoverer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 500 {
		t.Fatalf("got %d, want 500", w.Code)
	}
	// tanpa panic: lolos apa adanya
	h2 := Recoverer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	}))
	w2 := httptest.NewRecorder()
	h2.ServeHTTP(w2, httptest.NewRequest("GET", "/", nil))
	if w2.Code != 204 {
		t.Fatalf("got %d, want 204", w2.Code)
	}
}

func TestRequireAuth(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := RequireAuth(next)
	// anon ditolak
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/todos", nil))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("anon: got %d", w.Code)
	}
	// user lolos
	w2 := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/todos", nil)
	r = r.WithContext(context.WithValue(r.Context(), userKey, &auth.User{ID: 1, Email: "u@t.id"}))
	h.ServeHTTP(w2, r)
	if w2.Code != 200 {
		t.Fatalf("user: got %d", w2.Code)
	}
}

func TestRequireRole(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := RequireRole("admin")(next)
	// anon -> login
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin", nil))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("anon: got %d", w.Code)
	}
	withUser := func(u *auth.User) *http.Request {
		r := httptest.NewRequest("GET", "/admin", nil)
		return r.WithContext(context.WithValue(r.Context(), userKey, u))
	}
	// non-admin -> 403
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, withUser(&auth.User{ID: 1, Email: "u@t.id", Role: "user"}))
	if w2.Code != http.StatusForbidden {
		t.Fatalf("user: got %d", w2.Code)
	}
	// admin passes
	w3 := httptest.NewRecorder()
	h.ServeHTTP(w3, withUser(&auth.User{ID: 1, Email: "a@t.id", Role: "admin"}))
	if w3.Code != 200 {
		t.Fatalf("admin: got %d", w3.Code)
	}
}

func TestSecurityMinimal(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	w := httptest.NewRecorder()
	SecurityMinimal(next).ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("minimal headers missing: %v", w.Header())
	}
	if w.Header().Get("Content-Security-Policy") != "" {
		t.Fatal("machine group must not carry CSP")
	}
	if w.Body.String() != "ok" {
		t.Fatalf("must passthrough, got %q", w.Body.String())
	}
}

func TestSecurityHeaders(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	w := httptest.NewRecorder()
	Security(next).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Permissions-Policy"} {
		if w.Header().Get(h) == "" {
			t.Fatalf("missing %s", h)
		}
	}
}

func TestCachePublic(t *testing.T) {
	// /public/* filenames carry no content hash, so they get a bounded
	// 1-day max-age (browser + edge HIT) instead of immutable.
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := CachePublic()(next)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/public/icon.png", nil))
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=86400" {
		t.Fatalf("public must be 1-day shared cache, got %q", got)
	}
}

func TestCacheStatic(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := CacheStatic()(next)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/static/app.abc12345.css", nil))
	if got := w.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("hashed must be immutable, got %q", got)
	}
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, httptest.NewRequest("GET", "/static/app.css", nil))
	if got := w2.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("plain must be no-store, got %q", got)
	}
}
