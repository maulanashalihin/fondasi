package handler

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/auth"
)

func TestTodosOps(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"ops@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	// verify + login (register alone grants no session)
	vtok, vhash, _ := auth.NewToken(32)
	var vuid int64
	if err := app.DB.QueryRow(`SELECT id FROM users WHERE email='ops@t.id'`).Scan(&vuid); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DB.Exec(`INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'))`, vhash, vuid); err != nil {
		t.Fatal(err)
	}
	if s, _ := get(t, c, srv.URL+"/verify?token="+vtok); s != 303 {
		t.Fatalf("verify: got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/login", url.Values{"email": {"ops@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatalf("login: got %d", s)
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
	// done rows show an undo button, not a check
	if s, body := get(t, c, srv.URL+"/todos"); s != 200 || !strings.Contains(body, `aria-pressed="true"`) {
		t.Fatal("done todo must show undo button")
	}
	// HTMX toggle returns the partial with flipped state (no full reload)
	if s, body, _ := postForm(t, c, srv.URL+fmt.Sprintf("/todos/%d/toggle", id), nil, map[string]string{"HX-Request": "true"}); s != 200 || !strings.Contains(body, "✓") || strings.Contains(body, "<html") {
		t.Fatal("hx toggle must return partial with flipped state")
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

func TestTodoBranches(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"branch@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "branch@t.id")

	// judul kosong -> 400
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {""}}, nil); s != 400 {
		t.Fatalf("empty title: got %d", s)
	}
	// hapus non-HTMX -> redirect
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"bye"}}, nil); s != 303 {
		t.Fatal("create")
	}
	var id int64
	if err := app.DB.QueryRow(`SELECT id FROM todos WHERE title='bye'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if s, _, h := postForm(t, c, srv.URL+fmt.Sprintf("/todos/%d/delete", id), nil, nil); s != 303 || h.Get("Location") != "/todos" {
		t.Fatalf("delete redirect: got %d loc=%q", s, h.Get("Location"))
	}
	// toggle id asing tetap 303
	if s, _, _ := postForm(t, c, srv.URL+"/todos/999999/toggle", nil, nil); s != 303 {
		t.Fatalf("toggle missing: got %d", s)
	}
}

func TestTodosCoverage(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"cov@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "cov@t.id")

	// HX validation error -> swappable fragment, not bare 4xx
	if s, body := postHx(t, c, srv.URL+"/todos", url.Values{"title": {""}}); s != 200 || !strings.Contains(body, "title required") {
		t.Fatalf("hx invalid must 200 + fragment, got %d %q", s, body)
	}

	// create one for toggle/delete paths
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"one"}}, nil); s != 303 {
		t.Fatal("create")
	}
	var id int64
	if err := app.DB.QueryRow(`SELECT id FROM todos WHERE user_id=(SELECT id FROM users WHERE email='cov@t.id')`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	toggle := fmt.Sprintf("/todos/%d/toggle", id)
	del := fmt.Sprintf("/todos/%d/delete", id)

	// JSON API: toggle + delete success
	app.Cfg.EnableJSONAPI = true
	if s, out := doJSON(t, c, "POST", srv.URL+toggle, nil); s != 200 || out["data"] == nil {
		t.Fatalf("json toggle must 200 + data, got %d %v", s, out)
	}
	if s, out := doJSON(t, c, "POST", srv.URL+del, nil); s != 200 {
		t.Fatalf("json delete must 200, got %d %v", s, out)
	}

	// error paths: table gone -> plain 500 and JSON 500
	mustExec(t, app, `DROP TABLE todos`)
	if s, _ := postHx(t, c, srv.URL+"/todos", url.Values{"title": {"x"}}); s != 500 {
		t.Fatalf("hx create on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"x"}}, nil); s != 500 {
		t.Fatalf("create on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/todos", url.Values{"title": {"x"}}, map[string]string{"Accept": "application/json"}); s != 500 {
		t.Fatalf("json create on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+toggle, nil, nil); s != 500 {
		t.Fatalf("toggle on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+toggle, nil, map[string]string{"Accept": "application/json"}); s != 500 {
		t.Fatalf("json toggle on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+del, nil, nil); s != 500 {
		t.Fatalf("delete on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+del, nil, map[string]string{"Accept": "application/json"}); s != 500 {
		t.Fatalf("json delete on dropped table must be 500, got %d", s)
	}
}
