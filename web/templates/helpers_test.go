package templates

import "testing"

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
}
