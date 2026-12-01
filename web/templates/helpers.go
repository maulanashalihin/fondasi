package templates

import (
	"net/url"
	"strconv"
	"strings"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// notesBase keeps the search query across pagination links.
func notesBase(q string) string {
	if q == "" {
		return "/notes"
	}
	return "/notes?q=" + url.QueryEscape(q)
}

// pageURL appends ?page= or &page= depending on what's already there.
func pageURL(base string, p int) string {
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "page=" + strconv.Itoa(p)
}
