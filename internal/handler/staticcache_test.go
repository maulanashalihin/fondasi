package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Production mode (manifest.json present): hashed assets serve from memory,
// so a second request returns the bytes loaded at first serve even if the
// file on disk changed underneath. Dev mode (no manifest) keeps disk
// serving — covered by the existing static route tests.
func TestStaticCacheServesFromMemoryInProdMode(t *testing.T) {
	dir := t.TempDir()
	name := "app.0123abcd.js"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "favicon.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Empty manifest: presence is the prod-mode signal; contents stay out of
	// the global assets map so other tests are unaffected.
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := Router(&App{StaticDir: dir, PublicDir: t.TempDir()})

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/static/" + name)
	if rec.Code != http.StatusOK || rec.Body.String() != "v1" {
		t.Fatalf("first serve = %d %q, want 200 v1", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("cache-control = %q, want immutable for hashed asset", cc)
	}

	if err := os.WriteFile(filepath.Join(dir, name), []byte("v2-changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = get("/static/" + name)
	if rec.Body.String() != "v1" {
		t.Fatalf("second serve = %q, want cached v1", rec.Body.String())
	}

	rec = get("/favicon.ico")
	if rec.Code != http.StatusOK || rec.Body.String() != "<svg/>" {
		t.Fatalf("favicon = %d %q, want 200 <svg/>", rec.Code, rec.Body.String())
	}
}

func TestStaticCacheRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := newStaticCache(dir)
	rec := httptest.NewRecorder()
	c.serve(rec, httptest.NewRequest(http.MethodGet, "/static/../secret.txt", nil), "../secret.txt")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal serve = %d, want 404", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("traversal cache-control = %q, want no-store", cc)
	}
}
