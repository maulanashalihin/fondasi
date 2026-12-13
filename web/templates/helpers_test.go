package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpers(t *testing.T) {
	if got := itoa(42); got != "42" {
		t.Fatalf("itoa: got %q", got)
	}
	if got := notesBase(""); got != "/notes" {
		t.Fatalf("notesBase empty: got %q", got)
	}
	if got := notesBase("a b"); got != "/notes?q=a+b" {
		t.Fatalf("notesBase query: got %q", got)
	}
	if got := pageURL("/notes", 2); got != "/notes?page=2" {
		t.Fatalf("pageURL plain: got %q", got)
	}
	if got := pageURL("/notes?q=x", 3); got != "/notes?q=x&page=3" {
		t.Fatalf("pageURL with query: got %q", got)
	}
	if got := val(nil, "k"); got != "" {
		t.Fatalf("val nil map: got %q", got)
	}
	if got := val(map[string]string{"a": "b"}, "k"); got != "" {
		t.Fatalf("val missing key: got %q", got)
	}
	if got := val(map[string]string{"k": "v"}, "k"); got != "v" {
		t.Fatalf("val present key: got %q", got)
	}
}

// Tailwind here scans only web/templates/**/*.templ, so a utility class
// string living in Go code silently never generates (shipped once as a
// footer flush against its cards). Guard: no class attributes and no
// utility-class strings in hand-written Go sources. Needles are assembled
// from runes so this test file itself stays clean; generated *_templ.go
// is exempt (it legitimately contains the templated markup).
func TestNoTailwindClassesInGoSources(t *testing.T) {
	root := "../.." // web/templates -> repo root (test cwd is the package dir)
	needle := func(rs ...rune) string { return string(rs) }
	needles := []string{
		needle('c', 'l', 'a', 's', 's', '=', '"'),
		needle('"', 'm', 'x', '-'),
		needle('"', 'w', '-', 'f', 'u', 'l', 'l'),
		needle('"', 'm', 'a', 'x', '-', 'w', '-'),
		needle('"', 'm', 'i', 'n', '-', 'h', '-'),
		needle('"', 'r', 'o', 'u', 'n', 'd', 'e', 'd', '-'),
		needle('"', 'b', 'o', 'r', 'd', 'e', 'r', '-'),
		needle('"', 'b', 'g', '-'),
		needle('"', 'p', 'x', '-'),
		needle('"', 'p', 'y', '-'),
		needle('"', 'p', 't', '-'),
		needle('"', 'p', 'b', '-'),
		needle('"', 'f', 'o', 'n', 't', '-', 'b', 'o', 'l', 'd'),
		needle('"', 'f', 'o', 'n', 't', '-', 's', 'e', 'm', 'i', 'b', 'o', 'l', 'd'),
		needle('"', 't', 'e', 'x', 't', '-', 's', 'm'),
		needle('"', 't', 'e', 'x', 't', '-', 'b', 'a', 's', 'e'),
		needle('"', 'f', 'l', 'e', 'x', ' '),
		needle('"', 'g', 'r', 'i', 'd', ' '),
		needle('"', 'h', 'i', 'd', 'd', 'e', 'n'),
		needle('"', 'b', 'l', 'o', 'c', 'k'),
	}
	dirs := []string{"internal", "cmd", "scripts", "web/templates"}
	for _, d := range dirs {
		err := filepath.WalkDir(filepath.Join(root, d), func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			name := e.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_templ.go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			text := string(b)
			for _, n := range needles {
				if strings.Contains(text, n) {
					t.Errorf("Tailwind class string %q in %s — classes belong in templates", n, path)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
