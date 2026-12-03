package validate

import (
	"strings"
	"testing"
)

func TestIsEmail(t *testing.T) {
	valid := []string{"a@t.id", "e2e@t.id", "user+tag@example.com"}
	for _, v := range valid {
		if !IsEmail(v) {
			t.Fatalf("%q must be valid", v)
		}
	}
	invalid := []string{"", "nope", "a@", "@t.id", "a@t", "a @t.id", "a@t .id"}
	for _, v := range invalid {
		if IsEmail(v) {
			t.Fatalf("%q must be invalid", v)
		}
	}
}

func TestRegister(t *testing.T) {
	if e := Register("e2e@t.id", "password123"); e.Has() {
		t.Fatalf("valid must pass, got %v", e)
	}
	if e := Register("", "short"); e.Get("email") == "" || !strings.Contains(e.Get("password"), "password min 8") {
		t.Fatalf("must flag both fields, got %v", e)
	}
	if e := Register("not-an-email", "password123"); !strings.Contains(e.Get("email"), "invalid") {
		t.Fatalf("bad email must be invalid, got %v", e)
	}
}

func TestLoginFormat(t *testing.T) {
	if e := LoginFormat("e2e@t.id", "x"); e.Has() {
		t.Fatalf("shape ok must pass, got %v", e)
	}
	if e := LoginFormat("bad", ""); e.Get("email") == "" || e.Get("password") == "" {
		t.Fatalf("must flag both, got %v", e)
	}
}

func TestTodoNote(t *testing.T) {
	if e := Todo(""); e.Get("title") == "" {
		t.Fatal("empty todo must fail")
	}
	if e := Todo(strings.Repeat("x", 201)); !strings.Contains(e.Get("title"), "too long") {
		t.Fatalf("long todo must fail, got %v", e)
	}
	if e := Note("", ""); e.Get("title") == "" {
		t.Fatal("empty note must fail")
	}
	if e := Note("ok", strings.Repeat("x", 5001)); e.Get("body") == "" {
		t.Fatal("long body must fail")
	}
	if e := Note(strings.Repeat("y", 201), "b"); e.Get("title") == "" {
		t.Fatal("long note title must fail")
	}
}

func TestValidateEdges(t *testing.T) {
	// Add/Get on nil and empty values are silent no-ops
	var nilErrs Errors
	nilErrs.Add("f", "msg")
	if nilErrs.Get("f") != "" {
		t.Fatal("nil map must stay nil")
	}
	e := Errors{}
	e.Add("f", "")
	if e.Has() {
		t.Fatal("empty msg must not add")
	}
	// Register edges
	if got := Register("e2e@t.id", ""); got.Get("password") == "" {
		t.Fatal("empty password must fail")
	}
	if got := Register("e2e@t.id", strings.Repeat("x", 201)); !strings.Contains(got.Get("password"), "too long") {
		t.Fatalf("long password must fail, got %v", got)
	}
	longLocal := strings.Repeat("a", 250) + "@t.id"
	if got := Register(longLocal, "password123"); !strings.Contains(got.Get("email"), "too long") {
		t.Fatalf("long email must fail, got %v", got)
	}
	// LoginFormat edges
	if got := LoginFormat("", "x"); got.Get("email") == "" {
		t.Fatal("empty email must fail")
	}
	// PasswordChange branches
	if got := PasswordChange("", ""); got.Get("token") == "" || got.Get("password") == "" {
		t.Fatalf("empty token+pass must fail both, got %v", got)
	}
	if got := PasswordChange("tok", "short"); !strings.Contains(got.Get("password"), "min 8") {
		t.Fatalf("short pass must fail, got %v", got)
	}
	if got := PasswordChange("tok", strings.Repeat("x", 201)); !strings.Contains(got.Get("password"), "too long") {
		t.Fatalf("long pass must fail, got %v", got)
	}
	if got := PasswordChange("tok", "password123"); got.Has() {
		t.Fatalf("valid must pass, got %v", got)
	}
}
