// Package assets: URL + file statis dengan content-hash untuk production.
//
// Dev (`generate`): web/static berisi nama plain (app.css, app.js).
// Prod (`assets`): file di-copy ke app.<hash>.css + manifest.json.
// Path()/File() baca manifest sekali saat startup; tanpa manifest (dev)
// fallback ke nama plain. Jadi template tidak perlu tahu mode apa pun.
package assets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
)

var manifest = map[string]string{}

var hashedRe = regexp.MustCompile(`\.[0-9a-f]{8,}\.(css|js|svg|png|woff2?|ico)$`)

// Load manifest.json dari dir statis. Gagal = mode dev, pakai nama plain.
func Load(dir string) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &manifest)
}

// Path URL publik: "/static/app.<hash>.css" bila ada di manifest.
func Path(name string) string {
	if h, ok := manifest[name]; ok {
		return "/static/" + h
	}
	return "/static/" + name
}

// File nama file di disk (untuk ServeFile): "app.<hash>.css" atau plain.
func File(name string) string {
	if h, ok := manifest[name]; ok {
		return h
	}
	return name
}

// Immutable menandai file hasil hash (cache 1 tahun aman).
func Immutable(urlPath string) bool {
	return hashedRe.MatchString(urlPath)
}
