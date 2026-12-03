package auth

import "testing"

func TestUserInitial(t *testing.T) {
	for in, want := range map[string]string{
		"maulana@x.id": "M",
		"9lives@x.id":  "9",
		"@x.id":        "X",
		"":             "?",
	} {
		if got := (&User{Email: in}).Initial(); got != want {
			t.Fatalf("Initial(%q) = %q, want %q", in, got, want)
		}
	}
}
