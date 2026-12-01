package handler

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/auth"
)

func loginTestUser(t *testing.T, app *App, srvURL string, c *http.Client, email string) {
	t.Helper()
	vtok, vhash, _ := auth.NewToken(32)
	var vuid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email=?`, email).Scan(&vuid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'))`, vhash, vuid); err != nil {
		t.Fatal(err)
	}
	if s, _ := get(t, c, srvURL+"/verify?token="+vtok); s != 303 {
		t.Fatalf("verify: got %d", s)
	}
	if s, _, _ := postForm(t, c, srvURL+"/login", url.Values{"email": {email}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
	}
}

func TestNotesOps(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"notes@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "notes@t.id")

	// create two notes (one with body keyword)
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"belanja"}, "body": {"beli kopi"}}, nil); s != 303 {
		t.Fatalf("create: got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"rapat"}, "body": {"bahas roadmap"}}, nil); s != 303 {
		t.Fatalf("create: got %d", s)
	}

	// search by title
	if s, body := get(t, c, srv.URL+"/notes?q=belanja"); s != 200 || !strings.Contains(body, "beli kopi") || strings.Contains(body, "roadmap") {
		t.Fatal("title search must filter")
	}
	// search by body
	if s, body := get(t, c, srv.URL+"/notes?q=roadmap"); s != 200 || !strings.Contains(body, "rapat") {
		t.Fatal("body search must match")
	}
	// wildcard input is literal, not a pattern
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"100%"}, "body": {"x"}}, nil); s != 303 {
		t.Fatal("create")
	}
	if s, body := get(t, c, srv.URL+"/notes?q=100%25"); s != 200 || !strings.Contains(body, "100%") {
		t.Fatal("literal % must match the 100% note")
	}

	// edit page + update
	var id int64
	if err := app.DB.QueryRow(`SELECT id FROM notes WHERE title='rapat'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if s, body := get(t, c, srv.URL+fmt.Sprintf("/notes/%d/edit", id)); s != 200 || !strings.Contains(body, "roadmap") {
		t.Fatal("edit page must show body")
	}
	if s, _, _ := postForm(t, c, srv.URL+fmt.Sprintf("/notes/%d", id), url.Values{"title": {"rapat besar"}, "body": {"bahas roadmap"}}, nil); s != 303 {
		t.Fatalf("update: got %d", s)
	}
	if s, body := get(t, c, srv.URL+"/notes?q=besar"); s != 200 || !strings.Contains(body, "rapat besar") {
		t.Fatal("updated title must be searchable")
	}

	// HTMX delete removes the row
	if s, _, _ := postForm(t, c, srv.URL+fmt.Sprintf("/notes/%d/delete", id), nil, map[string]string{"HX-Request": "true"}); s != 200 {
		t.Fatalf("delete: got %d", s)
	}
	var gone int64
	if err := app.DB.QueryRow(`SELECT id FROM notes WHERE id=?`, id).Scan(&gone); err == nil {
		t.Fatal("note must be gone")
	}
}
