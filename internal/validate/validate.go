package validate

import (
	"strings"
)

// Errors maps field name -> message. Nil map is valid (no errors).
type Errors map[string]string

func (e Errors) Add(field, msg string) {
	if msg == "" {
		return
	}
	if e == nil {
		return
	}
	if _, ok := e[field]; !ok {
		e[field] = msg
	}
}

func (e Errors) Get(field string) string {
	if e == nil {
		return ""
	}
	return e[field]
}

func (e Errors) Has() bool { return len(e) > 0 }

// Required reports whether v is non-blank.
func Required(v string) bool { return strings.TrimSpace(v) != "" }

// IsEmail is a pragmatic format check, not RFC-complete.
// Handlers still look up the DB; this only catches typos early.
func IsEmail(v string) bool {
	v = strings.TrimSpace(v)
	if len(v) < 3 || len(v) > 254 || strings.Contains(v, " ") {
		return false
	}
	at := strings.LastIndex(v, "@")
	if at < 1 || at == len(v)-1 {
		return false
	}
	dot := strings.LastIndex(v[at+1:], ".")
	return dot > 0 && dot < len(v[at+1:])-1
}

func MinLen(v string, n int) bool { return len([]rune(strings.TrimSpace(v))) >= n }
func MaxLen(v string, n int) bool { return len([]rune(v)) <= n }

// Register validates register form. Messages keep legacy substrings
// ("email required", "password min 8", "email invalid") so existing
// tests and UX copy keep matching.
func Register(email, password string) Errors {
	e := Errors{}
	if !Required(email) {
		e.Add("email", "email required")
	} else if !MaxLen(email, 254) {
		e.Add("email", "email too long (max 254)")
	} else if !IsEmail(email) {
		e.Add("email", "email invalid")
	}
	if !Required(password) {
		e.Add("password", "password required")
	} else if !MinLen(password, 8) {
		e.Add("password", "password min 8")
	} else if !MaxLen(password, 200) {
		e.Add("password", "password too long (max 200)")
	}
	return e
}

// LoginFormat validates shape only. Wrong credentials stay a top-level
// "wrong email or password" to avoid leaking which field failed.
func LoginFormat(email, password string) Errors {
	e := Errors{}
	if !Required(email) {
		e.Add("email", "email required")
	} else if !IsEmail(email) {
		e.Add("email", "email invalid")
	}
	if !Required(password) {
		e.Add("password", "password required")
	}
	return e
}

// PasswordChange validates reset/new password + token presence.
func PasswordChange(token, password string) Errors {
	e := Errors{}
	if !Required(token) {
		e.Add("token", "invalid token/password")
	}
	if !Required(password) {
		e.Add("password", "password required")
	} else if !MinLen(password, 8) {
		e.Add("password", "password min 8")
	} else if !MaxLen(password, 200) {
		e.Add("password", "password too long (max 200)")
	}
	return e
}

// Todo validates todo title.
func Todo(title string) Errors {
	e := Errors{}
	if !Required(title) {
		e.Add("title", "title required")
	} else if !MaxLen(title, 200) {
		e.Add("title", "title too long (max 200)")
	}
	return e
}

// Note validates note title + optional body.
func Note(title, body string) Errors {
	e := Errors{}
	if !Required(title) {
		e.Add("title", "title required")
	} else if !MaxLen(title, 200) {
		e.Add("title", "title too long (max 200)")
	}
	if !MaxLen(body, 5000) {
		e.Add("body", "body too long (max 5000)")
	}
	return e
}
