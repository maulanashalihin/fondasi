package mail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/maulanashalihin/fondasi/internal/config"
)

type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
}

type Sender interface {
	Send(to, subject, html, text string) error
}

func New(cfg config.Config) Sender {
	switch cfg.EmailDriver {
	case "smtp":
		return &smtpSender{cfg: cfg}
	case "resend":
		return &resendSender{cfg: cfg, client: &http.Client{Timeout: 10 * time.Second}}
	case "cloudflare":
		return &cloudflareSender{cfg: cfg, client: &http.Client{Timeout: 10 * time.Second}}
	default:
		return &logSender{}
	}
}

// --- log ---
type logSender struct{}

func (s *logSender) Send(to, subject, html, text string) error {
	log.Printf("[mail:log] to=%s subject=%s\n%s", to, subject, text)
	return nil
}

// --- smtp ---
// SMTP_URL format: smtp://user:pass@host:port (STARTTLS) or smtps:// for direct TLS
type smtpSender struct{ cfg config.Config }

func (s *smtpSender) Send(to, subject, html, text string) error {
	u, err := url.Parse(s.cfg.SMTPURL)
	if err != nil {
		return err
	}
	host := u.Hostname()
	port := u.Port()
	addr := host + ":" + port
	var auth smtp.Auth
	if u.User != nil {
		pw, _ := u.User.Password()
		auth = smtp.PlainAuth("", u.User.Username(), pw, host)
	}
	body := text
	if body == "" {
		body = html
	}
	msg := strings.Join([]string{
		"From: " + s.cfg.From,
		"To: " + to,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		`Content-Type: text/html; charset="UTF-8"`,
		"",
		html + "\n\n" + body,
	}, "\r\n")
	return smtp.SendMail(addr, auth, s.cfg.From, []string{to}, []byte(msg))
}

// --- resend ---
// POST https://api.resend.com/emails {from,to,subject,html,text}
type resendSender struct {
	cfg    config.Config
	client *http.Client
	// endpoint overrides the API URL in tests (httptest server).
	endpoint string
}

func (s *resendSender) Send(to, subject, html, text string) error {
	endpoint := s.endpoint
	if endpoint == "" {
		endpoint = "https://api.resend.com/emails"
	}
	payload, _ := json.Marshal(map[string]any{
		"from": s.cfg.From, "to": []string{to}, "subject": subject, "html": html, "text": text,
	})
	req, _ := http.NewRequest("POST", endpoint, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+s.cfg.ResendKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("resend: %s", resp.Status)
	}
	return nil
}

// --- cloudflare ---
// POST https://api.cloudflare.com/client/v4/accounts/{id}/email/sending/send
type cloudflareSender struct {
	cfg    config.Config
	client *http.Client
	// endpoint overrides the API URL in tests (httptest server).
	endpoint string
}

func (s *cloudflareSender) Send(to, subject, html, text string) error {
	endpoint := s.endpoint
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://api.cloudflare.com/client/v4/accounts/%s/email/sending/send", s.cfg.CFAccountID)
	}
	payload, _ := json.Marshal(map[string]any{
		"from": s.cfg.From, "to": to, "subject": subject, "html": html, "text": text,
	})
	req, _ := http.NewRequest("POST", endpoint, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+s.cfg.CFToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("cloudflare: %s", resp.Status)
	}
	return nil
}
