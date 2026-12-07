package config

import (
	"fmt"
	"os"
	"strings"
)

func getBool(k string, def bool) bool {
	v, ok := os.LookupEnv(k)
	if !ok || v == "" {
		return def
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

type Config struct {
	Port    string
	DBPath  string
	BaseURL string
	Env     string

	// RequireEmailVerification gates login on verified email.
	// Off = register auto-logs-in (handy for local throwaway apps).
	RequireEmailVerification bool

	// AccessLog writes one line per request (method/path/status/latency).
	// Default on (Rails/Laravel behavior); ACCESS_LOG=false silences it.
	AccessLog bool

	// SlowQueryMs logs DB queries slower than this (ms). 0 = off.
	// SLOW_QUERY_MS=100 is a sane prod default; dev stays quiet.
	SlowQueryMs int64

	// DBPoolSize caps the READ pool. 0 = automatic: one connection per
	// logical CPU (a 2-vCPU prod box gets 2, not 25 idle connections
	// fighting over one write lock). Set explicitly only to overrule.
	// Writes always go through 1 connection regardless (see db.OpenWriter).
	DBPoolSize int64

	// EnableJSONAPI serves JSON when Accept: application/json
	// on list pages (todos/notes). Same handlers, no extra routes.
	// ENABLE_JSON_API=true opts in (default off: HTML-first starter).
	EnableJSONAPI bool

	// EnableBench registers the benchmark harness (GET/POST /bench/notes):
	// unauthenticated JSON over a fixed user, mirroring the laravel-go-app
	// bench endpoints. Machine group only (no session/flash/CSRF).
	// ENABLE_BENCH=true opts in (default off).
	EnableBench bool

	// TrustProxy honors CF-Connecting-IP / X-Forwarded-For for IP
	// detection (rate limit). Set TRUST_PROXY=true when behind Cloudflare
	// or Caddy and keep the origin unreachable except via those proxies,
	// otherwise headers are spoofable on direct hits. Default false.
	TrustProxy bool

	// email
	EmailDriver string // log | smtp | resend | cloudflare
	From        string
	SMTPURL     string // smtp://user:pass@host:port
	ResendKey   string
	CFToken     string
	CFAccountID string

	// Google OAuth (optional — login button hidden when unset).
	// Both or none: half-configured OAuth can never complete.
	GoogleClientID     string
	GoogleClientSecret string
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getInt(k string, def int64) int64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	var n int64
	_, err := fmt.Sscanf(v, "%d", &n)
	if err != nil {
		return def
	}
	return n
}

func Load() Config {
	return Config{
		Port:    get("PORT", "8080"),
		DBPath:  get("DB_PATH", "./data/app.db"),
		BaseURL: get("BASE_URL", "http://localhost:8080"),
		Env:     get("APP_ENV", "dev"),

		EmailDriver: get("EMAIL_DRIVER", "log"),
		From:        get("FROM_EMAIL", "noreply@example.com"),
		SMTPURL:     get("SMTP_URL", ""),
		ResendKey:   get("RESEND_API_KEY", ""),
		CFToken:     get("CF_API_TOKEN", ""),
		CFAccountID: get("CF_ACCOUNT_ID", ""),

		GoogleClientID:     get("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: get("GOOGLE_CLIENT_SECRET", ""),

		RequireEmailVerification: getBool("REQUIRE_EMAIL_VERIFICATION", true),

		AccessLog: getBool("ACCESS_LOG", true),

		SlowQueryMs:   getInt("SLOW_QUERY_MS", 0),
		DBPoolSize:    getInt("DB_POOL_SIZE", 0),
		EnableJSONAPI: getBool("ENABLE_JSON_API", false),
		EnableBench:   getBool("ENABLE_BENCH", false),
		TrustProxy:    getBool("TRUST_PROXY", false),
	}
}

func (c Config) IsDev() bool { return c.Env != "prod" }

// GoogleEnabled reports whether Google OAuth is configured.
// Disabled when both are empty; half-configured (exactly one set)
// is a boot problem, see Problems().
func (c Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != ""
}

// Problem is one misconfigured env var with its fix.
type Problem struct {
	Var  string
	Got  string
	Want string
	Fix  string
}

// Problems collects every boot-blocking misconfiguration so Validate
// can print them all at once instead of fail-one-fix-one.
func (c Config) Problems() []Problem {
	var out []Problem
	add := func(p Problem) { out = append(out, p) }

	switch c.EmailDriver {
	case "log", "smtp", "resend", "cloudflare":
	default:
		add(Problem{
			Var: "EMAIL_DRIVER", Got: c.EmailDriver,
			Want: "log|smtp|resend|cloudflare",
			Fix:  "EMAIL_DRIVER=log (dev) or smtp|resend|cloudflare (prod) — see .env.example",
		})
	}
	switch c.EmailDriver {
	case "smtp":
		if c.SMTPURL == "" {
			add(Problem{Var: "SMTP_URL", Got: "(empty)", Want: "smtp://user:pass@host:587", Fix: "SMTP_URL=smtp://user:pass@host:587 — see .env.example"})
		}
	case "resend":
		if c.ResendKey == "" {
			add(Problem{Var: "RESEND_API_KEY", Got: "(empty)", Want: "re_...", Fix: "RESEND_API_KEY=re_... from resend.com — see .env.example"})
		}
	case "cloudflare":
		if c.CFToken == "" {
			add(Problem{Var: "CF_API_TOKEN", Got: "(empty)", Want: "non-empty token", Fix: "CF_API_TOKEN=... + CF_ACCOUNT_ID=... — see .env.example"})
		}
		if c.CFAccountID == "" {
			add(Problem{Var: "CF_ACCOUNT_ID", Got: "(empty)", Want: "non-empty account id", Fix: "CF_ACCOUNT_ID=... — see .env.example"})
		}
	}
	if c.Env == "prod" && c.EmailDriver == "log" {
		add(Problem{
			Var: "EMAIL_DRIVER", Got: "log",
			Want: "smtp|resend|cloudflare",
			Fix:  "EMAIL_DRIVER=smtp|resend|cloudflare (prod drops mail with log; password resets go nowhere) — see .env.example",
		})
	}
	if c.Env == "prod" && (c.BaseURL == "" || c.BaseURL == "http://localhost:8080") {
		got := c.BaseURL
		if got == "" {
			got = "(empty)"
		}
		add(Problem{
			Var: "BASE_URL", Got: got,
			Want: "https://your-domain",
			Fix:  "BASE_URL=https://example.com (used in email links) — see .env.example",
		})
	}
	if strings.TrimSpace(c.Port) == "" {
		add(Problem{Var: "PORT", Got: "(empty)", Want: "8080", Fix: "PORT=8080 — see .env.example"})
	}
	if (c.GoogleClientID == "") != (c.GoogleClientSecret == "") {
		add(Problem{
			Var: "GOOGLE_CLIENT_ID", Got: "half-configured",
			Want: "both or none",
			Fix:  "GOOGLE_CLIENT_ID + GOOGLE_CLIENT_SECRET must be set together (Google OAuth stays disabled otherwise) — see .env.example",
		})
	}
	if strings.TrimSpace(c.DBPath) == "" {
		add(Problem{Var: "DB_PATH", Got: "(empty)", Want: "./data/app.db", Fix: "DB_PATH=./data/app.db — see .env.example"})
	}
	if c.From != "" && !strings.Contains(c.From, "@") {
		add(Problem{Var: "FROM_EMAIL", Got: c.From, Want: "you@example.com", Fix: "FROM_EMAIL=noreply@example.com — see .env.example"})
	}
	return out
}

// FormatProblems renders a copy-pasteable table for boot logs.
func FormatProblems(ps []Problem) string {
	var b strings.Builder
	b.WriteString("refusing to boot: fix env then restart (see .env.example):\n")
	b.WriteString("  VAR              GOT                  WANT                         FIX\n")
	for _, p := range ps {
		got := p.Got
		if len(got) > 20 {
			got = got[:20]
		}
		fmt.Fprintf(&b, "  %-16s %-20s %-28s %s\n", p.Var, got, p.Want, p.Fix)
	}
	return strings.TrimRight(b.String(), "\n")
}

// Validate refuses to boot in footgun configurations instead of
// failing silently in production (e.g. password resets going nowhere).
func (c Config) Validate() error {
	if ps := c.Problems(); len(ps) > 0 {
		return fmt.Errorf("%s", FormatProblems(ps))
	}
	return nil
}
