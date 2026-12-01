package handler

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestTodosOps(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"ops@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}

	// toggle flips done in DB
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"toggle-me"}}, map[string]string{"HX-Request": "true"}); s != 200 {
		t.Fatalf("create: got %d", s)
	}
	var id int64
	var done int
	if err := app.DB.QueryRow(`SELECT id, done FROM todos WHERE title='toggle-me'`).Scan(&id, &done); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := postForm(t, c, srv.URL+fmt.Sprintf("/todos/%d/toggle", id), nil, nil); s != 303 {
		t.Fatalf("toggle: got %d", s)
	}
	if err := app.DB.QueryRow(`SELECT done FROM todos WHERE id=?`, id).Scan(&done); err != nil || done != 1 {
		t.Fatal("toggle must set done=1")
	}

	// HTMX delete removes the row
	if s, _, _ := postForm(t, c, srv.URL+fmt.Sprintf("/todos/%d/delete", id), nil, map[string]string{"HX-Request": "true"}); s != 200 {
		t.Fatalf("delete: got %d", s)
	}
	if err := app.DB.QueryRow(`SELECT id FROM todos WHERE id=?`, id).Scan(&id); err != sql.ErrNoRows {
		t.Fatal("todo must be gone")
	}

	// pagination: 12 items -> 2 pages, oldest on page 2
	for i := 0; i < 12; i++ {
		if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {fmt.Sprintf("item-%02d", i)}}, nil); s != 303 {
			t.Fatal("create")
		}
	}
	if s, body := get(t, c, srv.URL+"/todos"); s != 200 || !strings.Contains(body, "page 1 / 2") {
		t.Fatal("page 1 must show pager")
	}
	if s, body := get(t, c, srv.URL+"/todos?page=2"); s != 200 || !strings.Contains(body, "item-00") {
		t.Fatal("page 2 must contain oldest items")
	}

	// invalid reset token + unknown-email forgot (enumeration-safe)
	if s, body, _ := postForm(t, c, srv.URL+"/reset", url.Values{"token": {"nope"}, "password": {"barupass123"}}, nil); s != 200 || !strings.Contains(body, "expired or already used") {
		t.Fatal("invalid reset token must be rejected")
	}
	if s, body, _ := postForm(t, c, srv.URL+"/forgot", url.Values{"email": {"ghost@t.id"}}, nil); s != 200 || !strings.Contains(body, "reset link") {
		t.Fatal("unknown-email forgot must still say success")
	}
}
