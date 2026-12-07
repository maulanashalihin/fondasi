package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
)

// LoadUser: cookie valid -> user di context; expired -> dihapus + logout.
func TestLoadUser(t *testing.T) {
	sqldb, err := db.Open(t.TempDir() + "/app.db")
	if err != nil {
		t.Fatal(err)
	}
	defer sqldb.Close()
	if err := db.Migrate(sqldb, "../../migrations"); err != nil {
		t.Fatal(err)
	}
	q := gen.New(sqldb)
	row, err := q.CreateUser(t.Context(), gen.CreateUserParams{Email: "lu@t.id", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	raw, hash, _ := auth.NewToken(32)
	if err := q.CreateSession(t.Context(), gen.CreateSessionParams{
		TokenHash: hash, UserID: row.ID, ExpiresAt: time.Now().Add(time.Hour).UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r) == nil {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(200)
	})
	h := LoadUser(q, q)(next)

	// cookie valid
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: raw})
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("valid session: got %d", w.Code)
	}
	// tanpa cookie
	w2 := httptest.NewRecorder()
	LoadUser(q, q)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if UserFrom(r) != nil {
			t.Fatal("must be nil without cookie")
		}
		w.WriteHeader(200)
	})).ServeHTTP(w2, httptest.NewRequest("GET", "/", nil))
	if w2.Code != 200 {
		t.Fatalf("no cookie: got %d", w2.Code)
	}
	// cookie sampah
	w3 := httptest.NewRecorder()
	r3 := httptest.NewRequest("GET", "/", nil)
	r3.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "junk"})
	h.ServeHTTP(w3, r3)
	if w3.Code != 401 {
		t.Fatalf("bad cookie: got %d", w3.Code)
	}
}

func TestRequestID(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestIDFrom(r) == "" {
			t.Error("request id must be in context")
		}
	})
	h := RequestID(next)
	// hormati ID dari upstream
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Request-ID", "abc-123")
	h.ServeHTTP(w, r)
	if got := w.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("must echo, got %q", got)
	}
	// generate bila kosong
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, httptest.NewRequest("GET", "/", nil))
	if got := w2.Header().Get("X-Request-ID"); got == "" {
		t.Fatal("must generate an id")
	}
	// access log jalan tanpa panic
	aw := httptest.NewRecorder()
	AccessLog(RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))).ServeHTTP(aw, httptest.NewRequest("GET", "/x", nil))
	if aw.Code != 200 {
		t.Fatalf("got %d", aw.Code)
	}
	// handler yang set status eksplisit
	aw2 := httptest.NewRecorder()
	AccessLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
	})).ServeHTTP(aw2, httptest.NewRequest("POST", "/y", nil))
	if aw2.Code != 201 {
		t.Fatalf("got %d", aw2.Code)
	}
}
