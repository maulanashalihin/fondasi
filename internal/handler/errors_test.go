package handler

import (
	"net/http/httptest"
	"testing"
)

func TestStartsWithJSON(t *testing.T) {
	if startsWithJSON("text/html") {
		t.Fatal("short type must not match")
	}
	if startsWithJSON("application/xml-padded!!") {
		t.Fatal("non-json long type must not match")
	}
	if !startsWithJSON("application/json") {
		t.Fatal("exact json must match")
	}
	if !startsWithJSON("  application/json; charset=utf-8") {
		t.Fatal("json with params must match")
	}
	r := httptest.NewRequest("GET", "/todos?format=json", nil)
	if !wantsJSON(r) {
		t.Fatal("?format=json must force json")
	}
	r2 := httptest.NewRequest("GET", "/todos", nil)
	if wantsJSON(r2) {
		t.Fatal("no header must not be json")
	}
	r2.Header.Set("Accept", "application/json")
	if !wantsJSON(r2) {
		t.Fatal("json accept must match")
	}
	// non-empty non-JSON accept exhausts containsJSON -> false
	r3 := httptest.NewRequest("GET", "/todos", nil)
	r3.Header.Set("Accept", "text/html")
	if wantsJSON(r3) {
		t.Fatal("html accept must not be json")
	}
}
