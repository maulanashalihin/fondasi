package handler

import (
	"fmt"
	"net/http"
	"time"

	"fondasi/internal/auth"
	"fondasi/internal/config"
	"fondasi/internal/db/gen"
	"fondasi/internal/mail"
	"fondasi/web/templates"

	"database/sql"
)

type App struct {
	DB   *sql.DB
	Q    *gen.Queries
	Cfg  config.Config
	Mail mail.Sender
}

func setSession(w http.ResponseWriter, raw string, cfg config.Config) {
	c := &http.Cookie{
		Name:     auth.SessionCookie,
		Value:    raw,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(auth.SessionTTL),
	}
	if cfg.Env == "prod" {
		c.Secure = true
	}
	http.SetCookie(w, c)
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: auth.SessionCookie, Value: "", Path: "/", MaxAge: -1})
}

func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	u, _ := r.Context().Value("user").(*auth.User)
	templates.Home(u).Render(r.Context(), w)
}

func (a *App) Health(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("ok"))
}

// --- register ---
func (a *App) RegisterPage(w http.ResponseWriter, r *http.Request) {
	templates.Register("").Render(r.Context(), w)
}

func (a *App) RegisterPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	pass := r.FormValue("password")
	if email == "" || len(pass) < 8 {
		templates.Register("email wajib + password min 8").Render(r.Context(), w)
		return
	}
	hash, err := auth.Hash(pass)
	if err != nil {
		http.Error(w, "hash fail", 500)
		return
	}
	row, err := a.Q.CreateUser(r.Context(), gen.CreateUserParams{Email: email, PasswordHash: hash})
	if err != nil {
		templates.Register("email sudah dipakai").Render(r.Context(), w)
		return
	}
	raw, hashTok, _ := auth.NewToken(32)
	_ = a.Q.CreateSession(r.Context(), gen.CreateSessionParams{
		TokenHash: hashTok, UserID: row.ID, ExpiresAt: time.Now().Add(auth.SessionTTL).UTC(),
	})
	setSession(w, raw, a.Cfg)
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

// --- login ---
func (a *App) LoginPage(w http.ResponseWriter, r *http.Request) {
	templates.Login("").Render(r.Context(), w)
}

func (a *App) LoginPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	pass := r.FormValue("password")
	row, err := a.Q.GetUserByEmail(r.Context(), email)
	if err != nil || !auth.Verify(row.PasswordHash, pass) {
		templates.Login("email atau password salah").Render(r.Context(), w)
		return
	}
	raw, hashTok, _ := auth.NewToken(32)
	_ = a.Q.CreateSession(r.Context(), gen.CreateSessionParams{
		TokenHash: hashTok, UserID: row.ID, ExpiresAt: time.Now().Add(auth.SessionTTL).UTC(),
	})
	setSession(w, raw, a.Cfg)
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.SessionCookie); err == nil {
		auth.DestroySession(a.DB, c.Value)
	}
	clearSession(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// --- forgot / reset ---
func (a *App) ForgotPage(w http.ResponseWriter, r *http.Request) {
	templates.Forgot("", false).Render(r.Context(), w)
}

func (a *App) ForgotPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	if row, err := a.Q.GetUserByEmail(r.Context(), email); err == nil {
		raw, _, _ := auth.NewToken(32)
		_ = a.Q.CreateReset(r.Context(), gen.CreateResetParams{
			TokenHash: auth.HashToken(raw), UserID: row.ID,
		})
		link := a.Cfg.BaseURL + "/reset?token=" + raw
		html := fmt.Sprintf(`<p>Klik link berikut untuk reset password (berlaku 1 jam):</p><p><a href="%s">%s</a></p>`, link, link)
		_ = a.Mail.Send(email, "Reset password fondasi", html, link)
	}
	// selalu sukses untuk cegah enumerasi
	templates.Forgot("", true).Render(r.Context(), w)
}

func (a *App) ResetPage(w http.ResponseWriter, r *http.Request) {
	templates.Reset(r.URL.Query().Get("token"), "").Render(r.Context(), w)
}

func (a *App) ResetPost(w http.ResponseWriter, r *http.Request) {
	raw := r.FormValue("token")
	pass := r.FormValue("password")
	if len(pass) < 8 || raw == "" {
		templates.Reset(raw, "token/password tidak valid").Render(r.Context(), w)
		return
	}
	row, err := a.Q.GetReset(r.Context(), auth.HashToken(raw))
	if err != nil || row.UsedAt.Valid || time.Now().After(row.ExpiresAt) {
		templates.Reset(raw, "token expired / sudah dipakai").Render(r.Context(), w)
		return
	}
	hash, _ := auth.Hash(pass)
	_ = a.Q.UpdatePassword(r.Context(), gen.UpdatePasswordParams{PasswordHash: hash, ID: row.UserID})
	_ = a.Q.MarkResetUsed(r.Context(), auth.HashToken(raw))
	_ = a.Q.DeleteUserSessions(r.Context(), row.UserID)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
