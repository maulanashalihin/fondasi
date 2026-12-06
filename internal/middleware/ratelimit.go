package middleware

import (
	"net/http"
	"sync"
	"time"
)

// RateLimit fixed-window per IP untuk endpoint auth (anti brute-force
// login/register dan anti penyalahgunaan forgot-password).
// In-memory, cukup untuk single-instance SQLite app. Secara default hanya
// peer address yang dipakai — header proxy bisa di-spoof pada direct hits.
// Set trustProxy (TRUST_PROXY=true) saat di belakang Cloudflare/Caddy, maka
// CF-Connecting-IP menang, diikuti entri pertama X-Forwarded-For.
type rateBucket struct {
	count int
	reset time.Time
}

// sweepExpired membuang bucket kedaluwarsa agar map tidak tumbuh selamanya.
func sweepExpired(m map[string]*rateBucket, now time.Time) {
	for k, v := range m {
		if now.After(v.reset) {
			delete(m, k)
		}
	}
}

func RateLimit(maxPerMinute int) func(http.Handler) http.Handler {
	return RateLimitWithTrustProxy(maxPerMinute, false)
}

func RateLimitWithTrustProxy(maxPerMinute int, trustProxy bool) func(http.Handler) http.Handler {
	var (
		mu sync.Mutex
		m  = map[string]*rateBucket{}
	)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := RealIP(r, trustProxy)
			now := time.Now()
			mu.Lock()
			b, ok := m[ip]
			if !ok || now.After(b.reset) {
				b = &rateBucket{reset: now.Add(time.Minute)}
				m[ip] = b
				if len(m) > 10000 { // malas: sapu hanya saat map membesar
					sweepExpired(m, now)
				}
			}
			b.count++
			over := b.count > maxPerMinute
			mu.Unlock()
			if over {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
