package templates

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/maulanashalihin/fondasi/internal/auth"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// val reads m[k] safely (nil map returns "").
func val(m map[string]string, k string) string {
	if m == nil {
		return ""
	}
	return m[k]
}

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

// shellContentClass indents authed pages beside the fixed sidebar (desktop
// only; the CSS in input.css owns the widths/collapsed state). Guest pages
// get no indent and keep the centered topnav layout.
func shellContentClass(u *auth.User) string {
	if u != nil {
		return "beui-sidebar-content"
	}
	return ""
}

// activeAttr renders the data-active flag the .beui-sidebar-link CSS keys on.
func activeAttr(active bool) string {
	if active {
		return "true"
	}
	return "false"
}
