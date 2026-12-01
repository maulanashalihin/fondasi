package assets

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlainFallback(t *testing.T) {
	manifest = map[string]string{} // no manifest (dev)
	if got := Path("app.css"); got != "/static/app.css" {
		t.Fatalf("dev fallback must be plain, got %q", got)
	}
	if got := File("app.css"); got != "app.css" {
		t.Fatalf("dev file fallback must be plain, got %q", got)
	}
	if Immutable("/static/app.css") {
		t.Fatal("plain files must not be treated as immutable")
	}
}

func TestHashed(t *testing.T) {
	manifest = map[string]string{"app.css": "app.abc12345.css"}
	defer func() { manifest = map[string]string{} }()
	if got := Path("app.css"); got != "/static/app.abc12345.css" {
		t.Fatalf("got %q", got)
	}
	if got := File("app.css"); got != "app.abc12345.css" {
		t.Fatalf("got %q", got)
	}
	if !Immutable("/static/app.abc12345.css") {
		t.Fatal("hashed files must be immutable")
	}
	if !Immutable("/static/favicon.84b78b4c04.svg") {
		t.Fatal("hashed svg must be immutable")
	}
}

func TestLoad(t *testing.T) {
	// missing manifest: dev fallback (map stays empty)
	manifest = map[string]string{}
	Load(t.TempDir())
	if got := Path("app.css"); got != "/static/app.css" {
		t.Fatalf("missing manifest must be plain, got %q", got)
	}
	// valid manifest
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"app.css":"app.deadbeef.css"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	Load(dir)
	defer func() { manifest = map[string]string{} }()
	if got := Path("app.css"); got != "/static/app.deadbeef.css" {
		t.Fatalf("got %q", got)
	}
	// corrupt manifest: ignored, keeps previous (no crash)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{oops`), 0o644); err != nil {
		t.Fatal(err)
	}
	Load(dir)
}
