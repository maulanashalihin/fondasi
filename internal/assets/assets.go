// Package assets: static file URLs with content hashes for production.
//
// Dev (`generate`): web/static berisi nama plain (app.css, app.js).
// Prod (`assets`): file di-copy ke app.<hash>.css + manifest.json.
// Path()/File() read the manifest once at startup; without manifest (dev)
// they fall back to plain names, so templates don't care which mode.
package assets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
)

var manifest = map[string]string{}

var hashedRe = regexp.MustCompile(`\.[0-9a-f]{8,}\.(css|js|svg|png|woff2?|ico)$`)

// Load manifest.json from a static dir. Missing = dev mode, use plain names.
func Load(dir string) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return
	}
	_ = json.Unmarshal(b, &manifest)
}

// Path is the public URL: "/static/app.<hash>.css" when in the manifest.
func Path(name string) string {
	if h, ok := manifest[name]; ok {
		return "/static/" + h
	}
	return "/static/" + name
}

// File is the on-disk name (for ServeFile): "app.<hash>.css" or plain.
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
