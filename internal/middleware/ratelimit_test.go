package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimit(t *testing.T) {
	var calls int
	h := RateLimit(3)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(200)
	}))
	req := func() *http.Response {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = "10.0.0.1:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
	for i := 0; i < 3; i++ {
		if resp := req(); resp.StatusCode != 200 {
			t.Fatalf("within limit must be 200, got %d", resp.StatusCode)
		}
	}
	if resp := req(); resp.StatusCode != 429 {
		t.Fatalf("over limit must be 429, got %d", resp.StatusCode)
	}
	if resp := req(); resp.StatusCode != 429 || calls != 3 {
		t.Fatal("excess requests must not reach the handler")
	}
	// IP lain punya kuota sendiri
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "10.0.0.2:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("different IP must get its own quota")
	}
}

func TestRateLimitEnglish(t *testing.T) {
	// public error message (English-first repo)
	h := RateLimit(1)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "10.0.0.9:1"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	r2 := httptest.NewRequest("POST", "/login", nil)
	r2.RemoteAddr = "10.0.0.9:1"
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if w2.Code != 429 {
		t.Fatal("expected 429")
	}
}
