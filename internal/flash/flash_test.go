package flash

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRoundtrip(t *testing.T) {
	w := httptest.NewRecorder()
	Set(w, "success", "hi there")
	resp := w.Result()
	var fc string
	for _, c := range resp.Cookies() {
		if c.Name == "fondasi_flash" {
			fc = c.Value
		}
	}
	if fc == "" {
		t.Fatal("flash cookie must be set")
	}
	// request membawa cookie -> FromCtx ada, dan cookie dihapus
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "fondasi_flash", Value: fc})
	var got *Flash
	rr := httptest.NewRecorder()
	Load(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = FromCtx(r.Context())
	})).ServeHTTP(rr, r)
	if got == nil || got.Kind != "success" || got.Msg != "hi there" {
		t.Fatalf("flash roundtrip failed: %+v", got)
	}
	cleared := false
	for _, c := range rr.Result().Cookies() {
		if c.Name == "fondasi_flash" && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("flash cookie must be cleared after read")
	}
	// tanpa cookie -> nil
	r2 := httptest.NewRequest("GET", "/", nil)
	var got2 *Flash = &Flash{}
	Load(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got2 = FromCtx(r.Context())
	})).ServeHTTP(httptest.NewRecorder(), r2)
	if got2 != nil {
		t.Fatal("no cookie must mean no flash")
	}
}
