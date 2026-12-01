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
