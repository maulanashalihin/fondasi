package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	body := "# comment\n\nPORT=9090\nQUOTED=\"hello world\"\nSINGLE='a b'\nEXPORT=1\nEMPTY=\nBAD LINE WITHOUT EQUALS\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"PORT", "QUOTED", "SINGLE", "EXPORT", "EMPTY"} {
		os.Unsetenv(k)
	}
	LoadDotEnv(p)
	if got := os.Getenv("PORT"); got != "9090" {
		t.Fatalf("PORT=%q, want 9090", got)
	}
	if got := os.Getenv("QUOTED"); got != "hello world" {
		t.Fatalf("QUOTED=%q", got)
	}
	if got := os.Getenv("SINGLE"); got != "a b" {
		t.Fatalf("SINGLE=%q", got)
	}
}

func TestLoadDotEnvRealEnvWins(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".env")
	if err := os.WriteFile(p, []byte("PORT=9090\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	withEnv(t, "PORT", "8080")
	LoadDotEnv(p)
	if got := os.Getenv("PORT"); got != "8080" {
		t.Fatalf("real env must win, got PORT=%q", got)
	}
	os.Unsetenv("PORT")
	LoadDotEnv(p)
	if got := os.Getenv("PORT"); got != "9090" {
		t.Fatalf(".env must apply when env unset, got PORT=%q", got)
	}
	os.Unsetenv("PORT")
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	LoadDotEnv(filepath.Join(t.TempDir(), ".env.nonexistent"))
}
