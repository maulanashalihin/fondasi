package handler

import (
	"bytes"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// staticCache serves build assets from memory. It is only enabled when
// manifest.json exists (production): hashed filenames are immutable by
// construction, so caching by name for the life of the process is correct.
// Dev (plain names, no manifest) keeps the disk path so edits are picked up
// without a restart. Measured: os.Stat + http.ServeFile per request tops
// out ~81-88k rps here; serving the same bytes from memory reaches ~144k.
const staticCacheMaxBytes = 64 << 20

type staticCache struct {
	dir   string
	mu    sync.Mutex
	files map[string][]byte
	total int64
}

func newStaticCache(dir string) *staticCache {
	return &staticCache{dir: dir, files: make(map[string][]byte)}
}

// serve writes the cached (or freshly read) bytes for name, a slash-relative
// path inside the static dir. Misses keep staticFiles' contract: an
// explicit no-store 404 so the immutable-cache layers never cache a miss.
func (c *staticCache) serve(w http.ResponseWriter, r *http.Request, name string) {
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
	}
	clean := strings.TrimPrefix(path.Clean("/"+name), "/")
	if clean == "" || clean == "." {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}

	c.mu.Lock()
	data, ok := c.files[clean]
	c.mu.Unlock()
	if !ok {
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.Clean("/"+clean)))
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		data = b
		c.mu.Lock()
		if c.total+int64(len(data)) <= staticCacheMaxBytes {
			c.files[clean] = data
			c.total += int64(len(data))
		}
		c.mu.Unlock()
	}
	http.ServeContent(w, r, path.Base(clean), time.Time{}, bytes.NewReader(data))
}
