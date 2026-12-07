package handler

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/maulanashalihin/fondasi/internal/auth"
	"github.com/maulanashalihin/fondasi/internal/db/gen"
	"github.com/maulanashalihin/fondasi/internal/flash"
)

// Google OAuth (register-or-login). Zero-dependency: plain net/http against
// Google's endpoints, short-lived state cookie for CSRF. Disabled when
// GOOGLE_CLIENT_ID/SECRET are unset (login button hidden, routes 400).
//
// Mirrors ../laju/laju-go (OAuth flow) and ../dulak
// (google-oauth.routes.ts), adapted to fondasi: chi + sqlc + flash.

const oauthStateCookie = "oauth_state"

// Overridable in tests with an httptest server (no network in unit tests).
var (
	googleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL    = "https://oauth2.googleapis.com/token"
	googleUserInfoURL = "https://www.googleapis.com/oauth2/v2/userinfo"
)

type googleProfile struct {
	ID    string
	Email string
	Name  string
}

func googleRedirectURI(a *App) string {
	return strings.TrimRight(a.Cfg.BaseURL, "/") + "/auth/google/callback"
}

func setStateCookie(w http.ResponseWriter, r *http.Request, state string, prod bool) {
	secure := prod && (r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https")
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookie,
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600, // 10 minutes (dulak parity)
	})
}

func clearStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: oauthStateCookie, Value: "", Path: "/", MaxAge: -1})
}

// GoogleLogin starts the OAuth dance: state cookie + redirect to Google.
func (a *App) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	if !a.Cfg.GoogleEnabled() {
		http.Error(w, "Google OAuth is not configured", http.StatusBadRequest)
		return
	}
	state, _, err := auth.NewToken(16)
	if err != nil {
		http.Error(w, "failed to initiate OAuth", http.StatusInternalServerError)
		return
	}
	setStateCookie(w, r, state, a.Cfg.Env == "prod")
	q := url.Values{
		"client_id":     {a.Cfg.GoogleClientID},
		"redirect_uri":  {googleRedirectURI(a)},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"prompt":        {"select_account"},
	}.Encode()
	http.Redirect(w, r, googleAuthURL+"?"+q, http.StatusFound)
}

// GoogleCallback validates state, exchanges the code, and signs the user in
// (find by google_id, link by email, or create verified).
func (a *App) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	stored := ""
	if c, err := r.Cookie(oauthStateCookie); err == nil {
		stored = c.Value
	}
	clearStateCookie(w)

	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	fail := func() {
		flash.Set(w, "error", "Google sign-in failed. Please try again or use email.")
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
	if r.URL.Query().Get("error") != "" || code == "" || state == "" || stored == "" {
		fail()
		return
	}
	if subtle.ConstantTimeCompare([]byte(state), []byte(stored)) != 1 {
		fail()
		return
	}
	profile, err := a.exchangeGoogle(r.Context(), code)
	if err != nil {
		fail()
		return
	}
	userID, err := a.findOrCreateGoogleUser(r.Context(), profile)
	if err != nil {
		fail()
		return
	}
	raw, hashTok, err := auth.NewToken(32)
	if err != nil {
		http.Error(w, "login failed", http.StatusInternalServerError)
		return
	}
	if err := a.WQ.CreateSession(r.Context(), gen.CreateSessionParams{
		TokenHash: hashTok, UserID: userID, ExpiresAt: time.Now().Add(auth.SessionTTL).UTC(),
	}); err != nil {
		http.Error(w, "login failed", http.StatusInternalServerError)
		return
	}
	setSession(w, r, raw, a.Cfg)
	http.Redirect(w, r, "/todos", http.StatusSeeOther)
}

func (a *App) exchangeGoogle(ctx context.Context, code string) (googleProfile, error) {
	var empty googleProfile
	token, err := exchangeCode(ctx, code, a.Cfg.GoogleClientID, a.Cfg.GoogleClientSecret, googleRedirectURI(a))
	if err != nil {
		return empty, err
	}
	return fetchGoogleProfile(ctx, token)
}

func exchangeCode(ctx context.Context, code, clientID, secret, redirectURI string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	form := url.Values{
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {secret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenURL, strings.NewReader(form))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("google oauth: token exchange failed")
	}
	var data struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return "", err
	}
	if data.AccessToken == "" {
		return "", errors.New("google oauth: token exchange returned no access token")
	}
	return data.AccessToken, nil
}

func fetchGoogleProfile(ctx context.Context, accessToken string) (googleProfile, error) {
	var empty googleProfile
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoURL, nil)
	if err != nil {
		return empty, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return empty, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return empty, errors.New("google oauth: profile fetch failed")
	}
	var data struct {
		ID            string `json:"id"`
		Email         string `json:"email"`
		Name          string `json:"name"`
		VerifiedEmail bool   `json:"verified_email"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return empty, err
	}
	if data.ID == "" || data.Email == "" {
		return empty, errors.New("google oauth: profile is missing id/email")
	}
	// Never link or create an account from an unverified Google email:
	// without this, a Google account holding someone else's address
	// could take over their fondasi account via findOrCreateGoogleUser.
	if !data.VerifiedEmail {
		return empty, errors.New("google oauth: email is not verified")
	}
	email := strings.ToLower(strings.TrimSpace(data.Email))
	name := strings.TrimSpace(data.Name)
	if name == "" {
		name = strings.SplitN(email, "@", 2)[0]
	}
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	return googleProfile{ID: data.ID, Email: email, Name: name}, nil
}

// findOrCreateGoogleUser links by google_id, then by email, else creates a
// verified user (empty password_hash: OAuth-only until forgot-password sets one).
func (a *App) findOrCreateGoogleUser(ctx context.Context, p googleProfile) (int64, error) {
	if row, err := a.Q.GetUserByGoogleID(ctx, sql.NullString{String: p.ID, Valid: true}); err == nil {
		return row.ID, nil
	}
	if row, err := a.Q.GetUserByEmail(ctx, p.Email); err == nil {
		if row.GoogleID.Valid && row.GoogleID.String != p.ID {
			return 0, errors.New("google oauth: email is already linked to a different Google account")
		}
		if !row.GoogleID.Valid {
			if err := a.WQ.LinkGoogleAccount(ctx, gen.LinkGoogleAccountParams{
				GoogleID: sql.NullString{String: p.ID, Valid: true}, ID: row.ID,
			}); err != nil {
				return 0, err
			}
		}
		return row.ID, nil
	}
	created, err := a.WQ.CreateGoogleUser(ctx, gen.CreateGoogleUserParams{
		Email: p.Email, Name: p.Name, GoogleID: sql.NullString{String: p.ID, Valid: true},
	})
	if err != nil {
		return 0, err
	}
	return created.ID, nil
}
