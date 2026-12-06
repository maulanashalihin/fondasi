package middleware

import (
	"net"
	"net/http"
	"strings"
)

// RealIP resolves the client IP for rate limiting (mirrors fondasi-rust
// src/middleware/ip.rs). Proxy headers are ONLY honored when trustProxy is
// set (TRUST_PROXY=true — deploy behind Cloudflare/Caddy and keep the origin
// unreachable except via those proxies, otherwise headers are spoofable
// on direct hits). CF-Connecting-IP wins (set-and-overwritten by
// Cloudflare), then the leftmost entry of X-Forwarded-For
// (client-first through chains like CF → router → app).
func RealIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			return cf
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			for _, part := range strings.Split(xff, ",") {
				if ip := strings.TrimSpace(part); ip != "" && !strings.EqualFold(ip, "unknown") {
					return ip
				}
			}
		}
	}
	if ip, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return ip
	}
	return r.RemoteAddr
}
