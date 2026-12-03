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
	// display name wins over email for the avatar initial
	if got := (&User{Email: "a@x.id", Name: "ada lovelace"}).Initial(); got != "A" {
		t.Fatalf("named Initial = %q, want A", got)
	}
	if got := (&User{Email: "a@x.id", Name: "9lives"}).Initial(); got != "9" {
		t.Fatalf("named Initial = %q, want 9", got)
	}
}

func TestUserDisplay(t *testing.T) {
	var nilUser *User
	if got := nilUser.Display(); got != "" {
		t.Fatalf("nil Display = %q, want empty", got)
	}
	if nilUser.IsAdmin() {
		t.Fatal("nil must not be admin")
	}
	if got := (&User{Email: "a@x.id", Name: "Ada"}).Display(); got != "Ada" {
		t.Fatalf("named Display = %q, want Ada", got)
	}
	if got := (&User{Email: "a@x.id"}).Display(); got != "a@x.id" {
		t.Fatalf("unnamed Display = %q, want email fallback", got)
	}
}
