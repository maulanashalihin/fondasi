package middleware

import (
	"net/http/httptest"
	"testing"
)

func TestRealIPTrustProxyOff(t *testing.T) {
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "172.70.1.1:443"
	r.Header.Set("CF-Connecting-IP", "203.0.113.7")
	if got := RealIP(r, false); got != "172.70.1.1" {
		t.Fatalf("trust off must use peer, got %q", got)
	}
}

func TestRealIPTrustProxyCFWins(t *testing.T) {
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "172.70.1.1:443"
	r.Header.Set("CF-Connecting-IP", "203.0.113.7")
	if got := RealIP(r, true); got != "203.0.113.7" {
		t.Fatalf("CF header must win, got %q", got)
	}
}

func TestRealIPTrustProxyXFF(t *testing.T) {
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "127.0.0.1:8080"
	r.Header.Set("X-Forwarded-For", "198.51.100.9, 127.0.0.1")
	if got := RealIP(r, true); got != "198.51.100.9" {
		t.Fatalf("XFF first must win, got %q", got)
	}
}

func TestRealIPEmptyAndUnknownFallThrough(t *testing.T) {
	r := httptest.NewRequest("POST", "/login", nil)
	r.RemoteAddr = "127.0.0.1:8080"
	r.Header.Set("CF-Connecting-IP", "   ")
	r.Header.Set("X-Forwarded-For", "unknown, ,unknown")
	if got := RealIP(r, true); got != "127.0.0.1" {
		t.Fatalf("blank/unknown must fall through to peer, got %q", got)
	}
}
