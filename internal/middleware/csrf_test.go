package middleware

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/justinas/nosurf"
)

func TestCSRFGetPassesAndSetsCookie(t *testing.T) {
	srv := httptest.NewServer(CSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("token:" + nosurf.Token(r)))
	}), false))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET must pass CSRF, got %d", resp.StatusCode)
	}
	sc := resp.Header.Get("Set-Cookie")
	for _, want := range []string{"csrf_token=", "HttpOnly", "Path=/", "SameSite=Lax"} {
		if !strings.Contains(sc, want) {
			t.Fatalf("base cookie must contain %q, got %q", want, sc)
		}
	}
	if strings.Contains(sc, "Secure") {
		t.Fatalf("dev (secure=false) cookie must not be Secure, got %q", sc)
	}
}

func TestCSRFSecureCookieInProd(t *testing.T) {
	srv := httptest.NewTLSServer(CSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("token:" + nosurf.Token(r)))
	}), true))
	defer srv.Close()
	c := srv.Client()
	resp, err := c.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if sc := resp.Header.Get("Set-Cookie"); !strings.Contains(sc, "Secure") {
		t.Fatalf("prod (secure=true) cookie must be Secure, got %q", sc)
	}
	// POST over real TLS exercises the r.TLS branch of the scheme check
	jar, _ := cookiejar.New(nil)
	tlsClient := srv.Client()
	tlsClient.Jar = jar
	gresp, err := tlsClient.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(gresp.Body)
	gresp.Body.Close()
	tok := strings.TrimPrefix(string(raw), "token:")
	req, _ := http.NewRequest("POST", srv.URL+"/", strings.NewReader(url.Values{"csrf_token": {tok}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	u, _ := url.Parse(srv.URL)
	req.Header.Set("Origin", u.Scheme+"://"+u.Host)
	presp, err := tlsClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	presp.Body.Close()
	if presp.StatusCode != 200 {
		t.Fatalf("TLS POST with token must pass, got %d", presp.StatusCode)
	}
}

func postFormValues(t *testing.T, c *http.Client, rawURL string, v url.Values) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", rawURL, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// nosurf enforces same-origin before checking the token
	u, _ := url.Parse(rawURL)
	req.Header.Set("Origin", u.Scheme+"://"+u.Host)
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestCSRFPostRoundtrip(t *testing.T) {
	srv := httptest.NewServer(CSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("token:" + nosurf.Token(r)))
	}), false))
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}

	// GET establishes the cookie and echoes the matching token
	resp, err := c.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	tok := strings.TrimPrefix(string(raw), "token:")
	if tok == "" {
		t.Fatal("echo must return a token")
	}
	if s, _ := postFormValues(t, c, srv.URL+"/", url.Values{"csrf_token": {tok}}); s != 200 {
		t.Fatalf("POST with token must pass, got %d", s)
	}

	// no token -> 400 via the failure handler
	if s, body := postFormValues(t, c, srv.URL+"/", url.Values{"a": {"1"}}); s != 400 || body != "csrf fail\n" {
		t.Fatalf("POST without token must be 400 csrf fail, got %d %q", s, body)
	}
}
