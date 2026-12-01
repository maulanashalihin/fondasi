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
