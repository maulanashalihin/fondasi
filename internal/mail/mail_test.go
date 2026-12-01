package mail

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/maulanashalihin/fondasi/internal/config"
)

func TestNewDrivers(t *testing.T) {
	if _, ok := New(config.Config{EmailDriver: "smtp"}).(*smtpSender); !ok {
		t.Fatal("smtp driver")
	}
	if _, ok := New(config.Config{EmailDriver: "resend"}).(*resendSender); !ok {
		t.Fatal("resend driver")
	}
	if _, ok := New(config.Config{EmailDriver: "cloudflare"}).(*cloudflareSender); !ok {
		t.Fatal("cloudflare driver")
	}
	if _, ok := New(config.Config{EmailDriver: "bogus"}).(*logSender); !ok {
		t.Fatal("unknown driver must fall back to log")
	}
	if err := New(config.Config{}).Send("a@b.c", "s", "<b>h</b>", "t"); err != nil {
		t.Fatalf("log sender: %v", err)
	}
}

func TestSmtpBadURL(t *testing.T) {
	s := &smtpSender{cfg: config.Config{SMTPURL: "://bad url"}}
	if err := s.Send("a@b.c", "s", "<b>h</b>", "t"); err == nil {
		t.Fatal("bad SMTP URL must error")
	}
	s = &smtpSender{cfg: config.Config{SMTPURL: "smtp://127.0.0.1:1", From: "f@x.id"}}
	if err := s.Send("a@b.c", "s", "<b>h</b>", "t"); err == nil {
		t.Fatal("refused SMTP must error")
	}
}

// fakeSMTP speaks just enough SMTP for net/smtp.SendMail without auth.
func fakeSMTP(t *testing.T) (addr string, got *strings.Builder, done chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got = &strings.Builder{}
	done = make(chan struct{})
	go func() {
		defer close(done)
		defer ln.Close()
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var b [4096]byte
		write := func(s string) { _, _ = c.Write([]byte(s)) }
		read := func() string {
			n, _ := c.Read(b[:])
			return string(b[:n])
		}
		write("220 fake ESMTP\r\n")
		for {
			cmd := read()
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				write("250-fake\r\n250-AUTH PLAIN\r\n250 OK\r\n")
			case strings.HasPrefix(cmd, "AUTH"):
				write("235 OK\r\n")
			case strings.HasPrefix(cmd, "MAIL"), strings.HasPrefix(cmd, "RCPT"):
				write("250 OK\r\n")
			case strings.HasPrefix(cmd, "DATA"):
				write("354 end with .\r\n")
				var data strings.Builder
				for {
					chunk := read()
					data.WriteString(chunk)
					if strings.Contains(data.String(), "\r\n.\r\n") {
						break
					}
				}
				got.WriteString(data.String())
				write("250 OK\r\n")
			case strings.HasPrefix(cmd, "QUIT"):
				write("221 bye\r\n")
				return
			case cmd == "":
				return
			default:
				write("250 OK\r\n")
			}
		}
	}()
	return ln.Addr().String(), got, done
}

func TestSmtpSend(t *testing.T) {
	addr, got, done := fakeSMTP(t)
	s := &smtpSender{cfg: config.Config{SMTPURL: "smtp://u:p@" + addr, From: "f@x.id"}}
	if err := s.Send("to@y.id", "subj", "<b>hi</b>", "hi"); err != nil {
		t.Fatalf("send: %v", err)
	}
	<-done
	if body := got.String(); !strings.Contains(body, "Subject: subj") || !strings.Contains(body, "To: to@y.id") {
		t.Fatalf("unexpected message:\n%s", body)
	}
}

func TestSmtpTextFallback(t *testing.T) {
	addr, _, done := fakeSMTP(t)
	s := &smtpSender{cfg: config.Config{SMTPURL: "smtp://" + addr, From: "f@x.id"}}
	// empty html: body falls back to text
	if err := s.Send("to@y.id", "s", "", "plain"); err != nil {
		t.Fatalf("send: %v", err)
	}
	<-done
	// both empty: body stays empty, still sends
	addr2, _, done2 := fakeSMTP(t)
	s2 := &smtpSender{cfg: config.Config{SMTPURL: "smtp://" + addr2, From: "f@x.id"}}
	if err := s2.Send("to@y.id", "s", "", ""); err != nil {
		t.Fatalf("send: %v", err)
	}
	<-done2
}

func apiOK(status int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method", 405)
			return
		}
		w.WriteHeader(status)
	}))
}

func TestResend(t *testing.T) {
	srv := apiOK(202)
	defer srv.Close()
	s := &resendSender{cfg: config.Config{ResendKey: "k"}, client: srv.Client(), endpoint: srv.URL}
	if err := s.Send("a@b.c", "s", "<b>h</b>", "t"); err != nil {
		t.Fatalf("2xx: %v", err)
	}
}

func TestResendErrors(t *testing.T) {
	srv := apiOK(401)
	defer srv.Close()
	s := &resendSender{cfg: config.Config{ResendKey: "k"}, client: srv.Client(), endpoint: srv.URL}
	if err := s.Send("a@b.c", "s", "h", "t"); err == nil {
		t.Fatal("4xx must error")
	}
	broken := &resendSender{cfg: config.Config{}, client: srv.Client(), endpoint: "http://127.0.0.1:1/x"}
	if err := broken.Send("a@b.c", "s", "h", "t"); err == nil {
		t.Fatal("connection error must error")
	}
}

func TestCloudflare(t *testing.T) {
	srv := apiOK(200)
	defer srv.Close()
	s := &cloudflareSender{cfg: config.Config{CFToken: "t"}, client: srv.Client(), endpoint: srv.URL}
	if err := s.Send("a@b.c", "s", "<b>h</b>", "t"); err != nil {
		t.Fatalf("2xx: %v", err)
	}
	srv2 := apiOK(500)
	defer srv2.Close()
	s2 := &cloudflareSender{cfg: config.Config{CFToken: "t"}, client: srv2.Client(), endpoint: srv2.URL}
	if err := s2.Send("a@b.c", "s", "h", "t"); err == nil {
		t.Fatal("5xx must error")
	}
	s3 := &cloudflareSender{cfg: config.Config{}, client: srv2.Client(), endpoint: "http://127.0.0.1:1/x"}
	if err := s3.Send("a@b.c", "s", "h", "t"); err == nil {
		t.Fatal("connection error must error")
	}
}
