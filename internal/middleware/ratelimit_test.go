package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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

func TestSweepExpired(t *testing.T) {
	now := time.Now()
	m := map[string]*rateBucket{
		"old": {count: 9, reset: now.Add(-time.Second)},
		"new": {count: 1, reset: now.Add(time.Minute)},
	}
	sweepExpired(m, now)
	if _, ok := m["old"]; ok {
		t.Fatal("expired bucket must go")
	}
	if _, ok := m["new"]; !ok {
		t.Fatal("live bucket must stay")
	}
}

func TestSweepTriggered(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := RateLimit(100000)(next)
	// 10001 IP berbeda: bucket ke-10001 memicu sweep, semua lolos
	for i := 0; i < 10001; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = fmt.Sprintf("10.9.%d.%d:1234", i/256, i%256)
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("ip %d: got %d", i, w.Code)
		}
	}
}

func TestRateLimitBareIPRemoteAddr(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := RateLimit(2)(next)
	// RemoteAddr without port (unix socket style): SplitHostPort fails,
	// whole string must be used as the key without crashing.
	req := httptest.NewRequest("GET", "/login", nil)
	req.RemoteAddr = "10.0.0.9"
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("req %d: got %d", i, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("3rd req must be 429, got %d", w.Code)
	}
}

func TestRateLimitTrustProxyCFSeparateBuckets(t *testing.T) {
	// Same edge peer, different clients: independent buckets (mirrors Rust).
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := RateLimitWithTrustProxy(1, true)(next)
	hit := func(cfIP string) int {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = "172.70.1.1:443"
		r.Header.Set("CF-Connecting-IP", cfIP)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if hit("203.0.113.7") != 200 {
		t.Fatal("first hit must pass")
	}
	if hit("203.0.113.7") != 429 {
		t.Fatal("second hit same CF IP must be 429")
	}
	if hit("198.51.100.9") != 200 {
		t.Fatal("different CF IP must get its own quota")
	}
}

func TestRateLimitTrustProxyOffIgnoresCFHeader(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := RateLimitWithTrustProxy(1, false)(next)
	hit := func(cfIP string) int {
		r := httptest.NewRequest("POST", "/login", nil)
		r.RemoteAddr = "172.70.1.1:443"
		r.Header.Set("CF-Connecting-IP", cfIP)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if hit("203.0.113.7") != 200 {
		t.Fatal("first hit must pass")
	}
	// Trust off: header ignored, same peer bucket → 429 even with new CF IP.
	if hit("198.51.100.9") != 429 {
		t.Fatal("trust off must ignore CF header and share peer bucket")
	}
}
