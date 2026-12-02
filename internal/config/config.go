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

	// email
	EmailDriver string // log | smtp | resend | cloudflare
	From        string
	SMTPURL     string // smtp://user:pass@host:port
	ResendKey   string
	CFToken     string
	CFAccountID string
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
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

		RequireEmailVerification: getBool("REQUIRE_EMAIL_VERIFICATION", true),

		AccessLog: getBool("ACCESS_LOG", true),
	}
}

func (c Config) IsDev() bool { return c.Env != "prod" }

// Validate refuses to boot in footgun configurations instead of
// failing silently in production (e.g. password resets going nowhere).
func (c Config) Validate() error {
	if c.Env == "prod" && c.EmailDriver == "log" {
		return fmt.Errorf("refusing to boot: APP_ENV=prod with EMAIL_DRIVER=log drops all outgoing mail (password resets go nowhere) — set EMAIL_DRIVER to smtp, resend, or cloudflare")
	}
	if c.Env == "prod" && (c.BaseURL == "" || c.BaseURL == "http://localhost:8080") {
		return fmt.Errorf("refusing to boot: APP_ENV=prod needs a real BASE_URL (https://your-domain), got %q", c.BaseURL)
	}
	return nil
}
