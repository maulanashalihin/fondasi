package handler

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/flash"
	"github.com/maulanashalihin/fondasi/internal/mail"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/web/templates"
)

type App struct {
	DB   *sql.DB
	Q    *gen.Queries
	Cfg  config.Config
	Mail mail.Sender
	// StaticDir root file statis (default "./web/static").
	// Di test diisi dir temp agar FileServer tidak 404 (404 FileServer
	// Go 1.26 menghapus header Cache-Control via serveError).
	StaticDir string
}

func staticDir(app *App) string {
	if app.StaticDir != "" {
		return app.StaticDir
	}
	return "./web/static"
}

func setSession(w http.ResponseWriter, r *http.Request, raw string, cfg config.Config) {
	// Secure only when actually served over TLS (direct or behind a
	// proxy that sets X-Forwarded-Proto) — same rule as the CSRF check.
	// A Secure cookie on plain HTTP would never be sent back.
	secure := cfg.Env == "prod" && (r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
	c := &http.Cookie{
		Name:     auth.SessionCookie,
		Value:    raw,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(auth.SessionTTL),
	}
	http.SetCookie(w, c)
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: auth.SessionCookie, Value: "", Path: "/", MaxAge: -1})
}

func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	templates.Home(middleware.UserFrom(r)).Render(r.Context(), w)
}

func (a *App) Health(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.PingContext(r.Context()); err != nil {
		http.Error(w, "unhealthy", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}

// --- register ---
func (a *App) RegisterPage(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r) != nil {
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	templates.Register("", nil).Render(r.Context(), w)
}

func (a *App) RegisterPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	email := r.FormValue("email")
	pass := r.FormValue("password")
	if email == "" || len(pass) < 8 {
		templates.Register("email required + password min 8", u).Render(r.Context(), w)
		return
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		http.Error(w, "hash fail", 500)
		return
	}
	row, err := a.Q.CreateUser(r.Context(), gen.CreateUserParams{Email: email, PasswordHash: hash})
	if err != nil {
		templates.Register("email already taken", u).Render(r.Context(), w)
		return
	}
	if !a.Cfg.RequireEmailVerification {
		// verification off: classic instant access
		raw, hashTok, _ := auth.NewToken(32)
		if err := a.Q.CreateSession(r.Context(), gen.CreateSessionParams{
			TokenHash: hashTok, UserID: row.ID, ExpiresAt: time.Now().Add(auth.SessionTTL).UTC(),
		}); err != nil {
			http.Error(w, "registration failed", 500)
			return
		}
		setSession(w, r, raw, a.Cfg)
		flash.Set(w, "success", "Welcome, you are registered!")
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	raw, _, _ := auth.NewToken(32)
	if err := a.Q.CreateEmailVerification(r.Context(), gen.CreateEmailVerificationParams{
		TokenHash: auth.HashToken(raw), UserID: row.ID,
	}); err != nil {
		http.Error(w, "registration failed", 500)
		return
	}
	link := a.Cfg.BaseURL + "/verify?token=" + raw
	html := fmt.Sprintf(`<p>Click the link below to verify your email (valid for 24 hours):</p><p><a href="%s">%s</a></p>`, link, link)
	_ = a.Mail.Send(email, "Verify your fondasi account", html, link)
	flash.Set(w, "info", "Account created — check your email to verify it.")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// --- login ---
func (a *App) LoginPage(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r) != nil {
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	templates.Login("", nil).Render(r.Context(), w)
}

func (a *App) LoginPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	pass := r.FormValue("password")
	row, err := a.Q.GetUserByEmail(r.Context(), email)
	if err != nil || !auth.Verify(row.PasswordHash, pass) {
		templates.Login("wrong email or password", middleware.UserFrom(r)).Render(r.Context(), w)
		return
	}
	if a.Cfg.RequireEmailVerification && !row.EmailVerifiedAt.Valid {
		templates.Login("please verify your email first — check your inbox (dev: see server log)", middleware.UserFrom(r)).Render(r.Context(), w)
		return
	}
	raw, hashTok, _ := auth.NewToken(32)
	if err := a.Q.CreateSession(r.Context(), gen.CreateSessionParams{
		TokenHash: hashTok, UserID: row.ID, ExpiresAt: time.Now().Add(auth.SessionTTL).UTC(),
	}); err != nil {
		http.Error(w, "login failed", 500)
		return
	}
	setSession(w, r, raw, a.Cfg)
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookie); err == nil {
		_ = a.Q.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	clearSession(w)
	flash.Set(w, "info", "Logged out.")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// --- forgot / reset ---
func (a *App) ForgotPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	if u != nil {
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	templates.Forgot("", false, nil).Render(r.Context(), w)
}

func (a *App) ForgotPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	email := r.FormValue("email")
	if row, err := a.Q.GetUserByEmail(r.Context(), email); err == nil {
		raw, _, _ := auth.NewToken(32)
		if err := a.Q.CreateReset(r.Context(), gen.CreateResetParams{
			TokenHash: auth.HashToken(raw), UserID: row.ID,
		}); err != nil {
			http.Error(w, "request failed", 500)
			return
		}
		link := a.Cfg.BaseURL + "/reset?token=" + raw
		html := fmt.Sprintf(`<p>Click the link below to reset your password (valid for 1 hour):</p><p><a href="%s">%s</a></p>`, link, link)
		_ = a.Mail.Send(email, "Reset your fondasi password", html, link)
	}
	// always succeed to prevent enumeration
	templates.Forgot("", true, u).Render(r.Context(), w)
}

func (a *App) ResetPage(w http.ResponseWriter, r *http.Request) {
	templates.Reset(r.URL.Query().Get("token"), "", middleware.UserFrom(r)).Render(r.Context(), w)
}

func (a *App) ResetPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	raw := r.FormValue("token")
	pass := r.FormValue("password")
	if len(pass) < 8 || raw == "" {
		templates.Reset(raw, "invalid token/password", u).Render(r.Context(), w)
		return
	}
	row, err := a.Q.GetReset(r.Context(), auth.HashToken(raw))
	if err != nil || row.UsedAt.Valid || time.Now().After(row.ExpiresAt) {
		templates.Reset(raw, "token expired or already used", u).Render(r.Context(), w)
		return
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		http.Error(w, "hash fail", 500)
		return
	}
	// One transaction: a failure between statements must not leave a
	// half-applied reset (new password + reusable token, or vice versa).
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "reset failed", 500)
		return
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()
	qtx := a.Q.WithTx(tx)
	if err := qtx.UpdatePassword(r.Context(), gen.UpdatePasswordParams{PasswordHash: hash, ID: row.UserID}); err != nil {
		http.Error(w, "reset failed", 500)
		return
	}
	if err := qtx.MarkResetUsed(r.Context(), auth.HashToken(raw)); err != nil {
		http.Error(w, "reset failed", 500)
		return
	}
	if err := qtx.DeleteUserSessions(r.Context(), row.UserID); err != nil {
		http.Error(w, "reset failed", 500)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "reset failed", 500)
		return
	}
	committed = true
	flash.Set(w, "success", "Password updated, please log in.")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// --- email verification (skipped entirely when disabled) ---
func (a *App) Verify(w http.ResponseWriter, r *http.Request) {
	if !a.Cfg.RequireEmailVerification {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	raw := r.URL.Query().Get("token")
	u := middleware.UserFrom(r)
	if raw == "" {
		templates.Verify("missing token", u).Render(r.Context(), w)
		return
	}
	row, err := a.Q.GetEmailVerification(r.Context(), auth.HashToken(raw))
	if err != nil || row.UsedAt.Valid || time.Now().After(row.ExpiresAt) {
		templates.Verify("link expired or already used — request a new one below", u).Render(r.Context(), w)
		return
	}
	tx, err := a.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "verification failed", 500)
		return
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()
	qtx := a.Q.WithTx(tx)
	if err := qtx.MarkUserVerified(r.Context(), row.UserID); err != nil {
		http.Error(w, "verification failed", 500)
		return
	}
	if err := qtx.MarkEmailVerificationUsed(r.Context(), auth.HashToken(raw)); err != nil {
		http.Error(w, "verification failed", 500)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "verification failed", 500)
		return
	}
	committed = true
	flash.Set(w, "success", "Email verified, please log in.")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) VerifyResendPage(w http.ResponseWriter, r *http.Request) {
	if !a.Cfg.RequireEmailVerification {
		http.Redirect(w, r, "/register", http.StatusSeeOther)
		return
	}
	u := middleware.UserFrom(r)
	if u != nil {
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	templates.VerifyResend("", false, nil).Render(r.Context(), w)
}

func (a *App) VerifyResendPost(w http.ResponseWriter, r *http.Request) {
	if !a.Cfg.RequireEmailVerification {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	u := middleware.UserFrom(r)
	email := r.FormValue("email")
	if row, err := a.Q.GetUserByEmail(r.Context(), email); err == nil && !row.EmailVerifiedAt.Valid {
		raw, _, _ := auth.NewToken(32)
		if err := a.Q.CreateEmailVerification(r.Context(), gen.CreateEmailVerificationParams{
			TokenHash: auth.HashToken(raw), UserID: row.ID,
		}); err != nil {
			http.Error(w, "request failed", 500)
			return
		}
		link := a.Cfg.BaseURL + "/verify?token=" + raw
		html := fmt.Sprintf(`<p>Click the link below to verify your email (valid for 24 hours):</p><p><a href="%s">%s</a></p>`, link, link)
		_ = a.Mail.Send(email, "Verify your fondasi account", html, link)
	}
	// always succeed to prevent enumeration
	templates.VerifyResend("", true, u).Render(r.Context(), w)
}
