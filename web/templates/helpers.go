package templates

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/flash"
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

// isAuthTitle marks the guest auth pages (login/register/forgot/reset/
// verify), which use their own centered shell — never the guest marketing
// header. Presentation classes live in layout.templ conditionals, not here.
func isAuthTitle(title string) bool {
	switch title {
	case "login", "register", "forgot password", "reset password", "verify email", "resend verification":
		return true
	}
	return false
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// flashToastCall builds the Alpine pushToast(...) expression that seeds the
// toast stack from a server flash (Dulak mapping: success -> title "Done",
// error -> "Something went wrong", info -> message as title). Values are
// JSON-encoded so quotes/newlines in messages cannot break the expression.
func flashToastCall(f *flash.Flash) string {
	title, desc := f.Msg, ""
	switch f.Kind {
	case "success":
		title = "Done"
		desc = f.Msg
	case "error":
		title = "Something went wrong"
		desc = f.Msg
	}
	return "pushToast({kind:" + jsString(f.Kind) + ",title:" + jsString(title) + ",description:" + jsString(desc) + "})"
}
