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
	if err := Load().Validate(); err != nil {
		t.Fatalf("prod+resend must boot, got: %v", err)
	}
	withEnv(t, "EMAIL_DRIVER", "log")
	if err := Load().Validate(); err == nil {
		t.Fatal("prod+log must refuse to boot")
	}
	withEnv(t, "EMAIL_DRIVER", "resend")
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

func TestIsDev(t *testing.T) {
	if got := (Config{Env: "dev"}).IsDev(); !got {
		t.Fatal("dev must be dev")
	}
	if got := (Config{Env: "prod"}).IsDev(); got {
		t.Fatal("prod must not be dev")
	}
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
