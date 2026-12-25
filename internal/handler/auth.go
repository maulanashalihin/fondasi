package handler

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/config"
	"github.com/maulanashalihin/fondasi/internal/db"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/flash"
	"github.com/maulanashalihin/fondasi/internal/jobs"
	"github.com/maulanashalihin/fondasi/internal/mail"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/internal/validate"
	"github.com/maulanashalihin/fondasi/web/templates"
)

type App struct {
	// DB is the READ pool (sized to CPU count): concurrent readers via WAL.
	DB *sql.DB
	// Q runs reads. NEVER write through Q — N pooled connections fight over
	// SQLite's single write lock (measured ~9k/sec at pool=25).
	Q *gen.Queries
	// WDB is the SINGLE writer (MaxOpenConns=1): every write in the process
	// serializes here with zero lock contention. database/sql queues excess
	// direct writers itself, so the pool of one IS the gate for them; hot
	// single-row INSERTs batch through GW below on this same handle.
	WDB *sql.DB
	// WQ runs every write (INSERT/UPDATE/DELETE + write transactions).
	WQ *gen.Queries
	// GW batches single-row INSERTs (notes/todos) through the group-commit
	// writer; replies arrive only after COMMIT. Nil in tests constructed
	// without one falls back to WQ per-row autocommit.
	GW   *db.GroupWriter
	Cfg  config.Config
	Mail mail.Sender
	// StaticDir root file statis (default "./web/static").
	// Di test diisi dir temp agar FileServer tidak 404 (test header butuh
	// file asli di belakang route).
	StaticDir string
	// PublicDir root gambar statis (default "./web/public"), diserve apa
	// adanya via /public/* dengan cache 1 hari (lihat CachePublic).
	// Commit ke repo (tidak seperti web/static yang generated).
	PublicDir string
	// StartedAt for /healthz uptime. Zero = unknown (tests).
	StartedAt time.Time
}

func staticDir(app *App) string {
	if app.StaticDir != "" {
		return app.StaticDir
	}
	return "./web/static"
}

func publicDir(app *App) string {
	if app.PublicDir != "" {
		return app.PublicDir
	}
	return "./web/public"
}

func setSession(w http.ResponseWriter, r *http.Request, raw string, cfg config.Config) {
	setSessionExpiry(w, r, raw, time.Now().Add(auth.SessionTTL), cfg)
}

func setSessionExpiry(w http.ResponseWriter, r *http.Request, raw string, expires time.Time, cfg config.Config) {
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
		Expires:  expires,
	}
	http.SetCookie(w, c)
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: auth.SessionCookie, Value: "", Path: "/", MaxAge: -1})
}

// sendMail enqueues async delivery; falls back to sync so dev/tests
// without a running worker still deliver (log driver is instant).
// Enqueue is an INSERT: it must go through WQ (single writer), never Q.
func (a *App) sendMail(ctx context.Context, to, subject, html, text string) {
	if err := jobs.EnqueueMail(ctx, a.WQ, to, subject, html, text); err != nil {
		_ = a.Mail.Send(to, subject, html, text)
	}
}

func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	var todoCount, noteCount int64
	if u != nil {
		todoCount, _ = a.Q.CountTodos(r.Context(), u.ID)
		noteCount, _ = a.Q.CountNotes(r.Context(), u.ID)
	}
	templates.Home(u, todoCount, noteCount).Render(r.Context(), w)
}

func (a *App) Health(w http.ResponseWriter, r *http.Request) {
	if err := a.DB.PingContext(r.Context()); err != nil {
		if wantsJSON(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, `{"status":"unhealthy","error":%q}`, "db ping failed")
			return
		}
		http.Error(w, "unhealthy", http.StatusServiceUnavailable)
		return
	}
	if wantsJSON(r) {
		uptime := ""
		if !a.StartedAt.IsZero() {
			uptime = time.Since(a.StartedAt).Truncate(time.Second).String()
		}
		jobs := int64(-1)
		if n, err := a.Q.CountJobs(r.Context()); err == nil {
			jobs = n
		}
		w.Header().Set("Content-Type", "application/json")
		if jobs >= 0 {
			fmt.Fprintf(w, `{"status":"ok","env":%q,"uptime":%q,"queue_depth":%d}`, a.Cfg.Env, uptime, jobs)
		} else {
			fmt.Fprintf(w, `{"status":"ok","env":%q,"uptime":%q}`, a.Cfg.Env, uptime)
		}
		return
	}
	w.Write([]byte("ok"))
}

func wantsJSON(r *http.Request) bool {
	if r.URL.Query().Get("format") == "json" {
		return true
	}
	accept := r.Header.Get("Accept")
	return accept != "" && containsJSON(accept)
}

func containsJSON(s string) bool {
	for _, part := range splitComma(s) {
		if trimSpace(part) == "application/json" || startsWithJSON(part) {
			return true
		}
	}
	return false
}

// --- register ---
func (a *App) RegisterPage(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r) != nil {
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	templates.Register(nil, nil, "", nil, a.Cfg.GoogleEnabled()).Render(r.Context(), w)
}

func (a *App) RegisterPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	email := r.FormValue("email")
	pass := r.FormValue("password")
	name := strings.TrimSpace(r.FormValue("name"))
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	values := map[string]string{"email": email, "name": name}
	if errs := validate.Register(email, pass); errs.Has() {
		templates.Register(values, errs, "", u, a.Cfg.GoogleEnabled()).Render(r.Context(), w)
		return
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		http.Error(w, "hash fail", 500)
		return
	}
	row, err := a.WQ.CreateUser(r.Context(), gen.CreateUserParams{Email: email, Name: name, PasswordHash: hash})
	if err != nil {
		// Anti-enumeration (same as forgot/verify-resend): identical
		// response to the verification-on success path below, so taken
		// emails can't be probed. No session is created, no mail is sent.
		flash.Set(w, "info", "Account created — check your email to verify it.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !a.Cfg.RequireEmailVerification {
		// verification off: classic instant access
		raw, hashTok, _ := auth.NewToken(32)
		if err := a.WQ.CreateSession(r.Context(), gen.CreateSessionParams{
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
	if err := a.WQ.CreateEmailVerification(r.Context(), gen.CreateEmailVerificationParams{
		TokenHash: auth.HashToken(raw), UserID: row.ID,
	}); err != nil {
		http.Error(w, "registration failed", 500)
		return
	}
	link := a.Cfg.BaseURL + "/verify?token=" + raw
	html := fmt.Sprintf(`<p>Click the link below to verify your email (valid for 24 hours):</p><p><a href="%s">%s</a></p>`, link, link)
	a.sendMail(r.Context(), email, "Verify your fondasi account", html, link)
	flash.Set(w, "info", "Account created — check your email to verify it.")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// --- login ---
func (a *App) LoginPage(w http.ResponseWriter, r *http.Request) {
	if middleware.UserFrom(r) != nil {
		http.Redirect(w, r, "/todos", http.StatusSeeOther)
		return
	}
	templates.Login(nil, nil, "", nil, a.Cfg.GoogleEnabled()).Render(r.Context(), w)
}

func (a *App) LoginPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	pass := r.FormValue("password")
	values := map[string]string{"email": email}
	if errs := validate.LoginFormat(email, pass); errs.Has() {
		templates.Login(values, errs, "", middleware.UserFrom(r), a.Cfg.GoogleEnabled()).Render(r.Context(), w)
		return
	}
	row, err := a.Q.GetUserByEmail(r.Context(), email)
	if err != nil || !auth.Verify(row.PasswordHash, pass) {
		templates.Login(values, nil, "wrong email or password", middleware.UserFrom(r), a.Cfg.GoogleEnabled()).Render(r.Context(), w)
		return
	}
	if a.Cfg.RequireEmailVerification && !row.EmailVerifiedAt.Valid {
		templates.Login(values, nil, "please verify your email first — check your inbox (dev: see server log)", middleware.UserFrom(r), a.Cfg.GoogleEnabled()).Render(r.Context(), w)
		return
	}
	// remember me: 90 days vs 24h session. Cookie expiry follows DB expiry.
	ttl := 24 * time.Hour
	if r.FormValue("remember") == "1" {
		ttl = 90 * 24 * time.Hour
	}
	raw, hashTok, _ := auth.NewToken(32)
	expires := time.Now().Add(ttl).UTC()
	if err := a.WQ.CreateSession(r.Context(), gen.CreateSessionParams{
		TokenHash: hashTok, UserID: row.ID, ExpiresAt: expires,
	}); err != nil {
		http.Error(w, "login failed", 500)
		return
	}
	setSessionExpiry(w, r, raw, expires, a.Cfg)
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookie); err == nil {
		_ = a.WQ.DeleteSession(r.Context(), auth.HashToken(c.Value))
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
	templates.Forgot(nil, nil, "", false, u).Render(r.Context(), w)
}

func (a *App) ForgotPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	email := r.FormValue("email")
	if !validate.Required(email) || !validate.IsEmail(email) {
		templates.Forgot(
			map[string]string{"email": email},
			validate.Errors{"email": "email invalid"},
			"", false, u,
		).Render(r.Context(), w)
		return
	}
	if row, err := a.Q.GetUserByEmail(r.Context(), email); err == nil {
		raw, _, _ := auth.NewToken(32)
		if err := a.WQ.CreateReset(r.Context(), gen.CreateResetParams{
			TokenHash: auth.HashToken(raw), UserID: row.ID,
		}); err != nil {
			http.Error(w, "request failed", 500)
			return
		}
		link := a.Cfg.BaseURL + "/reset?token=" + raw
		html := fmt.Sprintf(`<p>Click the link below to reset your password (valid for 1 hour):</p><p><a href="%s">%s</a></p>`, link, link)
		a.sendMail(r.Context(), email, "Reset your fondasi password", html, link)
	}
	// always succeed to prevent enumeration
	templates.Forgot(nil, nil, "", true, u).Render(r.Context(), w)
}

func (a *App) ResetPage(w http.ResponseWriter, r *http.Request) {
	templates.Reset(r.URL.Query().Get("token"), nil, "", middleware.UserFrom(r)).Render(r.Context(), w)
}

func (a *App) ResetPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	raw := r.FormValue("token")
	pass := r.FormValue("password")
	if errs := validate.PasswordChange(raw, pass); errs.Has() {
		templates.Reset(raw, errs, "invalid token/password", u).Render(r.Context(), w)
		return
	}
	row, err := a.Q.GetReset(r.Context(), auth.HashToken(raw))
	if err != nil || row.UsedAt.Valid || time.Now().After(row.ExpiresAt) {
		templates.Reset(raw, nil, "token expired or already used", u).Render(r.Context(), w)
		return
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		http.Error(w, "hash fail", 500)
		return
	}
	// One transaction: a failure between statements must not leave a
	// half-applied reset (new password + reusable token, or vice versa).
	tx, err := a.WDB.BeginTx(r.Context(), nil)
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
	qtx := a.WQ.WithTx(tx)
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
	tx, err := a.WDB.BeginTx(r.Context(), nil)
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
	qtx := a.WQ.WithTx(tx)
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
	templates.VerifyResend(nil, nil, "", false, nil).Render(r.Context(), w)
}

func (a *App) VerifyResendPost(w http.ResponseWriter, r *http.Request) {
	if !a.Cfg.RequireEmailVerification {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	u := middleware.UserFrom(r)
	email := r.FormValue("email")
	if !validate.Required(email) || !validate.IsEmail(email) {
		templates.VerifyResend(
			map[string]string{"email": email},
			validate.Errors{"email": "email invalid"},
			"", false, u,
		).Render(r.Context(), w)
		return
	}
	if row, err := a.Q.GetUserByEmail(r.Context(), email); err == nil && !row.EmailVerifiedAt.Valid {
		raw, _, _ := auth.NewToken(32)
		if err := a.WQ.CreateEmailVerification(r.Context(), gen.CreateEmailVerificationParams{
			TokenHash: auth.HashToken(raw), UserID: row.ID,
		}); err != nil {
			http.Error(w, "request failed", 500)
			return
		}
		link := a.Cfg.BaseURL + "/verify?token=" + raw
		html := fmt.Sprintf(`<p>Click the link below to verify your email (valid for 24 hours):</p><p><a href="%s">%s</a></p>`, link, link)
		a.sendMail(r.Context(), email, "Verify your fondasi account", html, link)
	}
	// always succeed to prevent enumeration
	templates.VerifyResend(nil, nil, "", true, u).Render(r.Context(), w)
}
