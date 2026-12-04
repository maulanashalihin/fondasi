package config

import (
	"os"
	"testing"
)

func withEnv(t *testing.T, k, v string) {
	t.Helper()
	old, ok := os.LookupEnv(k)
	t.Cleanup(func() {
		if ok {
			os.Setenv(k, old)
		} else {
			os.Unsetenv(k)
		}
	})
	os.Setenv(k, v)
}

func TestValidate(t *testing.T) {
	withEnv(t, "APP_ENV", "dev")
	withEnv(t, "EMAIL_DRIVER", "log")
	if err := Load().Validate(); err != nil {
		t.Fatalf("dev+log must boot, got: %v", err)
	}
	withEnv(t, "APP_ENV", "prod")
	withEnv(t, "BASE_URL", "https://example.com")
	withEnv(t, "EMAIL_DRIVER", "resend")
	withEnv(t, "RESEND_API_KEY", "re_test123")
	if err := Load().Validate(); err != nil {
		t.Fatalf("prod+resend must boot, got: %v", err)
	}
	withEnv(t, "EMAIL_DRIVER", "log")
	withEnv(t, "RESEND_API_KEY", "")
	if err := Load().Validate(); err == nil {
		t.Fatal("prod+log must refuse to boot")
	}
	withEnv(t, "EMAIL_DRIVER", "resend")
	withEnv(t, "RESEND_API_KEY", "")
	withEnv(t, "BASE_URL", "http://localhost:8080")
	if err := Load().Validate(); err == nil {
		t.Fatal("prod+localhost BASE_URL must refuse to boot")
	}
}

func TestRequireEmailVerificationDefault(t *testing.T) {
	os.Unsetenv("REQUIRE_EMAIL_VERIFICATION")
	if got := Load().RequireEmailVerification; !got {
		t.Fatal("verification must be ON by default")
	}
	for _, v := range []string{"0", "false", "no", "off"} {
		withEnv(t, "REQUIRE_EMAIL_VERIFICATION", v)
		if got := Load().RequireEmailVerification; got {
			t.Fatalf("value %q must disable verification", v)
		}
	}
	for _, v := range []string{"1", "true", "yes", "on", "TRUE"} {
		withEnv(t, "REQUIRE_EMAIL_VERIFICATION", v)
		if got := Load().RequireEmailVerification; !got {
			t.Fatalf("value %q must enable verification", v)
		}
	}
}

func TestGoogleConfig(t *testing.T) {
	withEnv(t, "GOOGLE_CLIENT_ID", "")
	withEnv(t, "GOOGLE_CLIENT_SECRET", "")
	if got := Load(); got.GoogleEnabled() {
		t.Fatal("empty google creds must be disabled")
	}
	withEnv(t, "GOOGLE_CLIENT_ID", "id")
	withEnv(t, "GOOGLE_CLIENT_SECRET", "secret")
	if got := Load(); !got.GoogleEnabled() {
		t.Fatal("both google creds must be enabled")
	}
	// half-configured is a boot problem (can never complete OAuth)
	for _, c := range []Config{
		{Env: "dev", Port: "8080", DBPath: "./data/app.db", BaseURL: "http://localhost:8080", EmailDriver: "log", From: "noreply@example.com", GoogleClientID: "only-id"},
		{Env: "dev", Port: "8080", DBPath: "./data/app.db", BaseURL: "http://localhost:8080", EmailDriver: "log", From: "noreply@example.com", GoogleClientSecret: "only-secret"},
	} {
		found := false
		for _, p := range c.Problems() {
			if p.Var == "GOOGLE_CLIENT_ID" {
				found = true
			}
		}
		if !found {
			t.Fatalf("half-configured google must be flagged, got %v", c.Problems())
		}
	}
}

func TestIsDev(t *testing.T) {
	if got := (Config{Env: "dev"}).IsDev(); !got {
		t.Fatal("dev must be dev")
	}
	if got := (Config{Env: "prod"}).IsDev(); got {
		t.Fatal("prod must not be dev")
	}
}

func TestProblemsTable(t *testing.T) {
	c := Config{Env: "prod", Port: "8080", DBPath: "./data/app.db", BaseURL: "http://localhost:8080", EmailDriver: "log"}
	ps := c.Problems()
	if len(ps) < 2 {
		t.Fatalf("prod+log+localhost must report 2+ problems, got %v", ps)
	}
	out := FormatProblems(ps)
	for _, want := range []string{"EMAIL_DRIVER", "BASE_URL", ".env.example"} {
		if !contains(out, want) {
			t.Fatalf("table must contain %q, got:\n%s", want, out)
		}
	}
	// per-driver missing keys are reported, not silently ignored
	c2 := Config{Env: "prod", Port: "8080", DBPath: "./data/app.db", BaseURL: "https://example.com", EmailDriver: "resend"}
	if err := c2.Validate(); err == nil {
		t.Fatal("prod+resend without key must refuse to boot")
	}
	c3 := Config{Env: "prod", Port: "8080", DBPath: "./data/app.db", BaseURL: "https://example.com", EmailDriver: "bogus"}
	if err := c3.Validate(); err == nil {
		t.Fatal("unknown driver must refuse to boot")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestAccessLogDefault(t *testing.T) {
	os.Unsetenv("ACCESS_LOG")
	if got := Load().AccessLog; !got {
		t.Fatal("access log must be ON by default")
	}
	for _, v := range []string{"0", "false", "no", "off"} {
		withEnv(t, "ACCESS_LOG", v)
		if got := Load().AccessLog; got {
			t.Fatalf("value %q must disable access log", v)
		}
	}
}

func TestProblemsBranches(t *testing.T) {
	base := Config{Env: "dev", Port: "8080", DBPath: "./data/app.db", BaseURL: "http://localhost:8081", EmailDriver: "log", From: "noreply@example.com"}
	if ps := base.Problems(); len(ps) != 0 {
		t.Fatalf("clean dev config must have no problems, got %v", ps)
	}
	// each driver without its keys
	for _, c := range []Config{
		{EmailDriver: "smtp"},
		{EmailDriver: "resend"},
		{EmailDriver: "cloudflare"},
		{EmailDriver: "bogus"},
	} {
		c.Env, c.Port, c.DBPath, c.BaseURL, c.From = "dev", "8080", "./data/app.db", "http://localhost:8080", "noreply@example.com"
		if ps := c.Problems(); len(ps) == 0 {
			t.Fatalf("driver %q without keys must report problems", c.EmailDriver)
		}
	}
	// smtp with URL is fine
	ok := base
	ok.EmailDriver, ok.SMTPURL = "smtp", "smtp://u:p@h:587"
	if ps := ok.Problems(); len(ps) != 0 {
		t.Fatalf("smtp with URL must be clean, got %v", ps)
	}
	// empty port/dbpath, bad from, prod localhost base, slow query parse
	bad := base
	bad.Port, bad.DBPath, bad.From = "  ", "", "not-an-email"
	vars := map[string]bool{}
	for _, p := range bad.Problems() {
		vars[p.Var] = true
	}
	for _, want := range []string{"PORT", "DB_PATH", "FROM_EMAIL"} {
		if !vars[want] {
			t.Fatalf("must flag %s, got %v", want, vars)
		}
	}
	prod := base
	prod.Env, prod.BaseURL = "prod", "http://localhost:8080"
	if ps := prod.Problems(); len(ps) == 0 {
		t.Fatal("prod localhost base must be flagged")
	}
	prod.BaseURL = ""
	if ps := prod.Problems(); len(ps) == 0 {
		t.Fatal("prod empty base must be flagged")
	}
	withEnv(t, "SLOW_QUERY_MS", "100")
	if got := Load().SlowQueryMs; got != 100 {
		t.Fatalf("SLOW_QUERY_MS=100 must parse, got %d", got)
	}
	withEnv(t, "SLOW_QUERY_MS", "bogus")
	if got := Load().SlowQueryMs; got != 0 {
		t.Fatalf("bogus SLOW_QUERY_MS must default 0, got %d", got)
	}
	os.Unsetenv("SLOW_QUERY_MS")
}
