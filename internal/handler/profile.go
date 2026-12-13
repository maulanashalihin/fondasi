package handler

import (
	"net/http"
	"strings"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/flash"
	"github.com/maulanashalihin/fondasi/internal/middleware"
	"github.com/maulanashalihin/fondasi/internal/validate"
	"github.com/maulanashalihin/fondasi/web/templates"
)

// ProfileView builds the profile page view model from the session user +
// the full user row (verified status / password presence are not on the
// session user). Falls back to session data when the row cannot be read.
func (a *App) profileView(r *http.Request, u *auth.User) templates.ProfileView {
	v := templates.ProfileView{Email: u.Email, Name: u.Name, Role: u.Role}
	row, err := a.Q.GetUserByEmail(r.Context(), u.Email)
	if err == nil {
		v.Name = row.Name
		v.Role = row.Role
		v.Verified = row.EmailVerifiedAt.Valid
		v.HasPassword = row.PasswordHash != ""
	}
	return v
}

func (a *App) ProfilePage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	v := a.profileView(r, u)
	values := map[string]string{"name": v.Name}
	templates.Profile(v, values, nil, nil, u).Render(r.Context(), w)
}

// ProfilePost updates the display name (blank clears it; Display() falls
// back to the email). Email itself is not editable here — changing it would
// need a re-verification flow, so it stays read-only on the page.
func (a *App) ProfilePost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	name := strings.TrimSpace(r.FormValue("name"))
	errs := validate.Errors{}
	if !validate.MaxLen(name, 60) {
		errs.Add("name", "name too long (max 60)")
	}
	if errs.Has() {
		v := a.profileView(r, u)
		values := map[string]string{"name": name}
		templates.Profile(v, values, errs, nil, u).Render(r.Context(), w)
		return
	}
	if err := a.WQ.UpdateUserName(r.Context(), gen.UpdateUserNameParams{Name: name, ID: u.ID}); err != nil {
		http.Error(w, "profile update failed", 500)
		return
	}
	flash.Set(w, "success", "Profile updated.")
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}

// ProfilePasswordPost changes the password after verifying the current one
// (skipped for Google-only accounts, which have no password hash yet —
// setting one enables password sign-in). Other sessions are revoked; the
// current session stays signed in (Dulak parity).
func (a *App) ProfilePasswordPost(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	current := r.FormValue("current_password")
	password := r.FormValue("password")
	confirm := r.FormValue("password_confirm")

	row, err := a.Q.GetUserByEmail(r.Context(), u.Email)
	if err != nil {
		http.Error(w, "profile load failed", 500)
		return
	}
	hasPassword := row.PasswordHash != ""

	errs := validate.Errors{}
	if hasPassword {
		if !validate.Required(current) {
			errs.Add("current_password", "current password required")
		} else if !auth.Verify(row.PasswordHash, current) {
			errs.Add("current_password", "current password wrong")
		}
	}
	// Reuse the reset-password shape rules (min 8 / max 200) verbatim.
	for field, msg := range validate.PasswordChange("setup", password) {
		if field == "password" {
			errs.Add(field, msg)
		}
	}
	if !validate.Required(confirm) {
		errs.Add("password_confirm", "password confirm required")
	} else if confirm != password {
		errs.Add("password_confirm", "passwords do not match")
	}
	if errs.Has() {
		v := a.profileView(r, u)
		values := map[string]string{"name": v.Name}
		templates.Profile(v, values, nil, errs, u).Render(r.Context(), w)
		return
	}

	hash, err := auth.Hash(password)
	if err != nil {
		http.Error(w, "hash fail", 500)
		return
	}
	if err := a.WQ.UpdatePassword(r.Context(), gen.UpdatePasswordParams{PasswordHash: hash, ID: u.ID}); err != nil {
		http.Error(w, "password update failed", 500)
		return
	}
	currentHash := ""
	if c, cerr := r.Cookie(auth.SessionCookie); cerr == nil {
		currentHash = auth.HashToken(c.Value)
	}
	if currentHash != "" {
		_ = a.WQ.DeleteOtherSessions(r.Context(), gen.DeleteOtherSessionsParams{UserID: u.ID, TokenHash: currentHash})
	} else {
		_ = a.WQ.DeleteUserSessions(r.Context(), u.ID)
	}
	flash.Set(w, "success", "Password updated.")
	http.Redirect(w, r, "/profile", http.StatusSeeOther)
}
