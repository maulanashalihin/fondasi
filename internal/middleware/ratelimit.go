package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// RateLimit fixed-window per IP untuk endpoint auth (anti brute-force
// login/register dan anti penyalahgunaan forgot-password).
// In-memory, cukup untuk single-instance SQLite app. Di balik proxy,
// set X-Forwarded-For? Tidak — pakai RemoteAddr apa adanya agar tidak
// bisa di-spoof via header.
func RateLimit(maxPerMinute int) func(http.Handler) http.Handler {
	type bucket struct {
		count int
		reset time.Time
	}
	var (
		mu sync.Mutex
		m  = map[string]*bucket{}
	)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			now := time.Now()
			mu.Lock()
			b, ok := m[ip]
			if !ok || now.After(b.reset) {
				b = &bucket{reset: now.Add(time.Minute)}
				m[ip] = b
				if len(m) > 10000 { // sweep malas biar map tidak tumbuh selamanya
					for k, v := range m {
						if now.After(v.reset) {
							delete(m, k)
						}
					}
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
