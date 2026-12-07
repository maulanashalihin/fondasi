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
	// case-insensitive: uppercase query finds mixed-case content
	if s, body := get(t, c, srv.URL+"/notes?q=BELANJA"); s != 200 || !strings.Contains(body, "beli kopi") {
		t.Fatal("search must be case-insensitive")
	}
	// htmx live search returns the partial only (no layout chrome)
	if s, body := getHx(t, c, srv.URL+"/notes?q=belanja"); s != 200 || !strings.Contains(body, "beli kopi") || strings.Contains(body, "<html") {
		t.Fatal("hx search must return partial")
	}
	if s, body := getHx(t, c, srv.URL+"/notes?q=zzz-no-such-note"); s != 200 || !strings.Contains(body, "No notes match your search") {
		t.Fatal("hx search must render the no-match message")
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

func TestNoteBranches(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"nbr@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "nbr@t.id")

	// judul kosong -> 400 (create + update)
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {""}}, nil); s != 400 {
		t.Fatalf("empty create: got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"satu"}, "body": {"isi"}}, nil); s != 303 {
		t.Fatal("create")
	}
	var id int64
	if err := app.DB.QueryRow(`SELECT id FROM notes WHERE title='satu'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := postForm(t, c, srv.URL+fmt.Sprintf("/notes/%d", id), url.Values{"title": {""}}, nil); s != 400 {
		t.Fatalf("empty update: got %d", s)
	}
	// edit milik orang lain / tidak ada -> 404
	if s, _ := get(t, c, srv.URL+"/notes/999999/edit"); s != 404 {
		t.Fatalf("edit missing: got %d", s)
	}
	// hapus non-HTMX dari hasil search -> balik ke query yang sama
	if s, _, h := postForm(t, c, srv.URL+fmt.Sprintf("/notes/%d/delete?q=satu", id), nil, nil); s != 303 || h.Get("Location") != "/notes?q=satu" {
		t.Fatalf("delete redirect: got %d loc=%q", s, h.Get("Location"))
	}
	// pagination search: 11 catatan -> halaman 2 ada pager q
	for i := 0; i < 11; i++ {
		if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {fmt.Sprintf("pageme-%02d", i)}}, nil); s != 303 {
			t.Fatal("create")
		}
	}
	if s, body := get(t, c, srv.URL+"/notes?q=pageme&page=2"); s != 200 || !strings.Contains(body, "q=pageme") {
		t.Fatal("page 2 must keep the query")
	}
	// daftar polos tanpa q (halaman 1 = 10 terbaru)
	if s, body := get(t, c, srv.URL+"/notes"); s != 200 || !strings.Contains(body, "pageme-10") {
		t.Fatal("plain list must show notes")
	}
	// HTMX create mengembalikan partial list
	if s, body, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"hx-note"}}, map[string]string{"HX-Request": "true"}); s != 200 || !strings.Contains(body, "hx-note") {
		t.Fatalf("htmx create: got %d", s)
	}
}

func TestNotesNewPageAndModal(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"nnew@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "nnew@t.id")

	// fallback page: full render with a plain-POST form (no-JS path)
	if s, body := get(t, c, srv.URL+"/notes/new"); s != 200 || !strings.Contains(body, "new note") || !strings.Contains(body, `action="/notes"`) {
		t.Fatal("new page must render the plain form")
	}
	// notes page carries the modal trigger + dialog (progressive enhancement)
	if s, body := get(t, c, srv.URL+"/notes"); s != 200 || !strings.Contains(body, "/notes/new") || !strings.Contains(body, `role="dialog"`) {
		t.Fatal("notes page must carry the modal trigger")
	}
	// anon is bounced to login
	if s, _ := get(t, newClient(true), srv.URL+"/notes/new"); s != 303 {
		t.Fatalf("anon new page: got %d", s)
	}
}

func TestFtsQuery(t *testing.T) {
	if got := ftsQuery(""); got != "" {
		t.Fatalf("empty must be empty, got %q", got)
	}
	if got := ftsQuery("!!!"); got != "" {
		t.Fatalf("no-alnum must be empty, got %q", got)
	}
	if got := ftsQuery("kopi susu"); got != `"kopi"* AND "susu"*` {
		t.Fatalf("basic join wrong: %q", got)
	}
	long := strings.Repeat("a", 150)
	if got := ftsQuery(long); len(got) > 0 && strings.Contains(got, strings.Repeat("a", 101)) {
		t.Fatalf("query must truncate past 100 chars: %q", got)
	}
	many := "w1 w2 w3 w4 w5 w6 w7 w8 w9 w10 w11 w12"
	if got := ftsQuery(many); strings.Count(got, " AND ") != 9 {
		t.Fatalf("must cap at 10 tokens, got %q", got)
	}
	if got := ftsQuery("Road-Map 2024!"); got != `"road"* AND "map"* AND "2024"*` {
		t.Fatalf("punct must split + lowercase: %q", got)
	}
}

func TestNotesCoverage(t *testing.T) {
	app, srv := newTestApp(t)
	defer srv.Close()
	c := newClient(true)
	if s, _, _ := postForm(t, c, srv.URL+"/register", url.Values{"email": {"ncov@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app, srv.URL, c, "ncov@t.id")

	// fallback path: punctuation-only query forces instr() (no FTS tokens)
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"wow!!!"}, "body": {"x"}}, nil); s != 303 {
		t.Fatal("create")
	}
	if s, body := get(t, c, srv.URL+"/notes?q=%21%21%21"); s != 200 || !strings.Contains(body, "wow!!!") {
		t.Fatalf("fallback search must match, got %d", s)
	}

	// body-too-long selects the body message (title valid)
	if s, body, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"ok"}, "body": {strings.Repeat("b", 6000)}}, nil); s != 400 || !strings.Contains(body, "body too long") {
		t.Fatalf("long body must 400, got %d", s)
	}
	// HX validation error -> fragment
	if s, body := postHx(t, c, srv.URL+"/notes", url.Values{"title": {""}}); s != 200 || !strings.Contains(body, "title required") {
		t.Fatalf("hx invalid must 200 + fragment, got %d %q", s, body)
	}

	app.Cfg.EnableJSONAPI = true
	// JSON page
	if s, out := doJSON(t, c, "GET", srv.URL+"/notes", nil); s != 200 || out["data"] == nil {
		t.Fatalf("json list must 200 + data, got %d %v", s, out)
	}
	// JSON 422 on create
	if s, out := doJSON(t, c, "POST", srv.URL+"/notes", url.Values{"title": {""}}); s != 422 || out["error"] == nil {
		t.Fatalf("json invalid create must 422, got %d %v", s, out)
	}
	// JSON create/update/delete success
	if s, out := doJSON(t, c, "POST", srv.URL+"/notes", url.Values{"title": {"j"}, "body": {"b"}}); s != 201 || out["data"] == nil {
		t.Fatalf("json create must 201, got %d %v", s, out)
	}
	var nid int64
	if err := app.DB.QueryRow(`SELECT id FROM notes WHERE user_id=(SELECT id FROM users WHERE email='ncov@t.id') AND title='j'`).Scan(&nid); err != nil {
		t.Fatal(err)
	}
	up := fmt.Sprintf("/notes/%d", nid)
	if s, out := doJSON(t, c, "POST", srv.URL+up, url.Values{"title": {"j2"}, "body": {"b2"}}); s != 200 {
		t.Fatalf("json update must 200, got %d %v", s, out)
	}
	// JSON 422 on update
	if s, _ := doJSON(t, c, "POST", srv.URL+up, url.Values{"title": {""}}); s != 422 {
		t.Fatalf("json invalid update must 422, got %d", s)
	}
	if s, _ := doJSON(t, c, "POST", srv.URL+up+"/delete", nil); s != 200 {
		t.Fatalf("json delete must 200, got %d", s)
	}
	// JSON 500s on broken table
	mustExec(t, app, `DROP TABLE notes`)
	if s, _ := doJSON(t, c, "POST", srv.URL+"/notes", url.Values{"title": {"x"}}); s != 500 {
		t.Fatalf("json create on dropped table must be 500, got %d", s)
	}
	if s, _ := doJSON(t, c, "POST", srv.URL+up, url.Values{"title": {"x"}}); s != 500 {
		t.Fatalf("json update on dropped table must be 500, got %d", s)
	}
	if s, _ := doJSON(t, c, "POST", srv.URL+up+"/delete", nil); s != 500 {
		t.Fatalf("json delete on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+"/notes", url.Values{"title": {"x"}}, nil); s != 500 {
		t.Fatalf("create on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+up, url.Values{"title": {"x"}}, nil); s != 500 {
		t.Fatalf("plain update on dropped table must be 500, got %d", s)
	}
	if s, _, _ := postForm(t, c, srv.URL+up+"/delete", nil, nil); s != 500 {
		t.Fatalf("plain delete on dropped table must be 500, got %d", s)
	}

	// HX delete -> empty 200; plain delete keeps ?q= context; edit 404
	app2, srv2 := newTestApp(t)
	defer srv2.Close()
	c2 := newClient(true)
	if s, _, _ := postForm(t, c2, srv2.URL+"/register", url.Values{"email": {"ndel@t.id"}, "password": {"password123"}}, nil); s != 303 {
		t.Fatal("register")
	}
	loginTestUser(t, app2, srv2.URL, c2, "ndel@t.id")
	if s, _, _ := postForm(t, c2, srv2.URL+"/notes", url.Values{"title": {"kopi"}, "body": {"tubruk"}}, nil); s != 303 {
		t.Fatal("create")
	}
	var nid2 int64
	if err := app2.DB.QueryRow(`SELECT id FROM notes WHERE user_id=(SELECT id FROM users WHERE email='ndel@t.id')`).Scan(&nid2); err != nil {
		t.Fatal(err)
	}
	del2 := fmt.Sprintf("/notes/%d/delete", nid2)
	if s, body := postHx(t, c2, srv2.URL+del2, nil); s != 200 || body != "" {
		t.Fatalf("hx delete must be empty 200, got %d %q", s, body)
	}
	if s, _, _ := postForm(t, c2, srv2.URL+"/notes", url.Values{"title": {"teh"}, "body": {"manis"}}, nil); s != 303 {
		t.Fatal("create")
	}
	var nid3 int64
	if err := app2.DB.QueryRow(`SELECT id FROM notes WHERE user_id=(SELECT id FROM users WHERE email='ndel@t.id') AND title='teh'`).Scan(&nid3); err != nil {
		t.Fatal(err)
	}
	if s, _, h := postForm(t, c2, srv2.URL+fmt.Sprintf("/notes/%d/delete?q=kopi", nid3), nil, nil); s != 303 || h.Get("Location") != "/notes?q=kopi" {
		t.Fatalf("delete must keep search context, got %d loc=%q", s, h.Get("Location"))
	}
	if s, _ := get(t, c2, srv2.URL+"/notes/999999/edit"); s != 404 {
		t.Fatalf("missing note edit must be 404, got %d", s)
	}
	// validation error on update (plain) -> 400
	if s, _, _ := postForm(t, c2, srv2.URL+"/notes", url.Values{"title": {"zz"}, "body": {"b"}}, nil); s != 303 {
		t.Fatal("create")
	}
	var nid4 int64
	if err := app2.DB.QueryRow(`SELECT id FROM notes WHERE user_id=(SELECT id FROM users WHERE email='ndel@t.id') AND title='zz'`).Scan(&nid4); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := postForm(t, c2, srv2.URL+fmt.Sprintf("/notes/%d", nid4), url.Values{"title": {""}}, nil); s != 400 {
		t.Fatalf("invalid update must be 400, got %d", s)
	}
	if s, body, _ := postForm(t, c2, srv2.URL+fmt.Sprintf("/notes/%d", nid4), url.Values{"title": {"ok"}, "body": {strings.Repeat("b", 6000)}}, nil); s != 400 || !strings.Contains(body, "body too long") {
		t.Fatalf("long-body update must 400, got %d", s)
	}
}
