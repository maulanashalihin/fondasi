package auth

import "context"

type ctxKey string

const csrfKey ctxKey = "csrf"

// SetCSRFToken menyimpan token nosurf (bisa "") ke context. Dipanggil
// middleware tiap request agar template bisa render hidden field.
func SetCSRFToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, csrfKey, token)
}

// CSRFToken dibaca template untuk value hidden field + meta tag HTMX.
func CSRFToken(ctx context.Context) string {
	t, _ := ctx.Value(csrfKey).(string)
	return t
}
