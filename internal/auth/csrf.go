package auth

import "context"

type ctxKey string

const csrfKey ctxKey = "csrf"

// SetCSRFToken stores the nosurf token (may be "") in the context. Called
// by middleware on every request so templates can render the hidden field.
func SetCSRFToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, csrfKey, token)
}

// CSRFToken is read by templates for the hidden field value + HTMX meta tag.
func CSRFToken(ctx context.Context) string {
	t, _ := ctx.Value(csrfKey).(string)
	return t
}
