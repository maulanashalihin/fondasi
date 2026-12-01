// Dev server lifecycle manager untuk AI agent (pola dulak scripts/dev.ts).
//
//	Mac/Linux/Windows (butuh Go saja, tanpa bash/make):
//	  go run ./scripts/dev background  - start detached, lock .fondasi/dev.json
//	  go run ./scripts/dev status      - cek hidup/tidak (PID, port, URL + log)
//	  go run ./scripts/dev stop        - SIGTERM graceful, fallback kill, hapus lock
//	  go run ./scripts/dev logs        - 50 baris terakhir (LOGS_FOLLOW=1 = tail -f)
//	  go run ./scripts/dev restart     - stop + background
//	  go run ./scripts/dev test        - smoke test register->nav->todos
//
// Manusia: `make dev` (foreground). Lock: {pid, port, url, startedAt}.
// Pakai binary `go build`, bukan `go run` (go run spawn child process;
// kill parent tidak membunuh child -> port nyangkut + PID tercatat salah).
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type lockFile struct {
	PID       int    `json:"pid"`
	Port      string `json:"port"`
	URL       string `json:"url"`
	StartedAt string `json:"startedAt"`
}

var (
	rootDir = mustDir()
	runDir  = filepath.Join(rootDir, ".fondasi")
	lockP   = filepath.Join(runDir, "dev.json")
	logP    = filepath.Join(runDir, "dev.log")
	binP    = filepath.Join(runDir, "server.bin")
	port    = envOr("PORT", "8080")
	dbPath  = envOr("DB_PATH", filepath.Join(rootDir, "data", "app.db"))
	baseURL = "http://localhost:" + port
	client  = &http.Client{Timeout: 2 * time.Second}
)

func mustDir() string {
	// scripts/dev -> root repo = 2 level di atas file ini saat `go run ./scripts/dev`.
	// Lebih aman: pakai cwd (manager selalu dijalankan dari root repo).
	d, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	return d
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func readLock() *lockFile {
	b, err := os.ReadFile(lockP)
	if err != nil {
		return nil
	}
	var l lockFile
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	return &l
}

func writeLock(pid int) {
	l := lockFile{PID: pid, Port: port, URL: baseURL, StartedAt: time.Now().UTC().Format(time.RFC3339)}
	b, _ := json.MarshalIndent(l, "", "  ")
	os.WriteFile(lockP, append(b, '\n'), 0o644)
}

// alive: Signal(0) di unix; di Windows kill-by-pid best-effort + healthz.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if err := p.Signal(sigZero()); err != nil {
		// Windows / proses mati: pastikan via healthz hanya jika lock milik kita.
		return false
	}
	return true
}

func portBusy() bool {
	resp, err := client.Get(baseURL + "/healthz")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func managedUp() bool {
	l := readLock()
	if l == nil {
		return false
	}
	return alive(l.PID) || portBusy()
}

func runGo(args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = rootDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdBackground() int {
	if l := readLock(); l != nil && alive(l.PID) {
		fmt.Printf("Server already running at %s (pid %d)\n", l.URL, l.PID)
		fmt.Println("Run `go run ./scripts/dev stop` to stop it first.")
		return 0
	}
	os.Remove(lockP)
	if portBusy() {
		fmt.Printf("Port %s sudah dipakai (server MANUAL manusia / proses lain).\n", port)
		fmt.Println("Jangan start dua-duanya — pakai yang sudah nyala, atau matikan dulu.")
		return 1
	}
	os.MkdirAll(runDir, 0o755)
	fmt.Println("generating templ + building...")
	if err := runGo("run", "github.com/a-h/templ/cmd/templ@latest", "generate"); err != nil {
		return 1
	}
	if err := runGo("build", "-o", binP, "./cmd/server"); err != nil {
		return 1
	}
	logF, err := os.OpenFile(logP, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		fmt.Println("open log:", err)
		return 1
	}
	cmd := exec.Command(binP)
	cmd.Dir = rootDir
	cmd.Env = append(os.Environ(),
		"PORT="+port, "DB_PATH="+dbPath, "BASE_URL="+baseURL,
		"APP_ENV=dev", "EMAIL_DRIVER=log", "RUN_BY=agent")
	cmd.Stdin = nullFile()
	cmd.Stdout = logF
	cmd.Stderr = logF
	if err := cmd.Start(); err != nil {
		fmt.Println("start:", err)
		return 1
	}
	pid := cmd.Process.Pid
	logF.Close()
	// Lepas: parent boleh exit tanpa menunggu. Wait jalan di goroutine
	// hanya untuk deteksi exit dini (portabel unix/Windows).
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	// Lepas: parent boleh exit tanpa menunggu. (Tidak cmd.Wait di sini;
	// proses anak yatim dan tetap jalan di unix maupun Windows.)
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		select {
		case <-exited:
			fmt.Println("Server exited. Logs:")
			tailLog(20)
			return 1
		default:
		}
		if hasReadyLine() && portBusy() {
			writeLock(pid)
			fmt.Printf("Server ready at %s (pid %d)\n", baseURL, pid)
			fmt.Println("Logs:  go run ./scripts/dev logs")
			fmt.Println("Stop:  go run ./scripts/dev stop")
			return 0
		}
	}
	fmt.Println("Server tidak ready dalam 30s. Logs:")
	tailLog(20)
	return 1
}

func hasReadyLine() bool {
	b, err := os.ReadFile(logP)
	if err != nil {
		return false
	}
	return bytes.Contains(b, []byte("fondasi listening"))
}

func cmdStatus() int {
	l := readLock()
	if l == nil {
		fmt.Println("No dev server running.")
		return 0
	}
	if !alive(l.PID) && !portBusy() {
		fmt.Println("Dev server is not running (stale lock removed).")
		os.Remove(lockP)
		return 0
	}
	if alive(l.PID) {
		fmt.Printf("Running: %s (pid %d, started %s)\n", l.URL, l.PID, l.StartedAt)
	} else {
		// Windows: Signal(0) tak didukung, PID tak terverifikasi — port merespons.
		fmt.Printf("Running: %s (port merespons, pid %d tak terverifikasi di OS ini)\n", l.URL, l.PID)
	}
	lines := lastLines(logP, 3)
	for _, ln := range lines {
		fmt.Println("  " + ln)
	}
	return 0
}

func cmdStop() int {
	l := readLock()
	if l == nil {
		fmt.Println("No dev server running.")
		return 0
	}
	proc, _ := os.FindProcess(l.PID)
	_ = proc.Signal(sigTerm()) // best effort; gagal = sudah mati / tak didukung
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
		if readLock() == nil {
			break
		}
		if !alive(l.PID) && !portBusy() {
			break
		}
	}
	_ = proc.Kill() // best effort; gagal = sudah mati
	time.Sleep(300 * time.Millisecond)
	os.Remove(lockP)
	if portBusy() {
		fmt.Println("Agent MATI, tapi port masih dipakai pihak lain (server manual?).")
	} else {
		fmt.Println("Dev server stopped.")
	}
	return 0
}

func tailLog(n int) {
	for _, ln := range lastLines(logP, n) {
		fmt.Println(ln)
	}
}

func lastLines(path string, n int) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

func cmdLogs() int {
	if os.Getenv("LOGS_FOLLOW") == "1" {
		f, err := os.Open(logP)
		if err != nil {
			fmt.Println("No log file found. Is the server running?")
			return 0
		}
		defer f.Close()
		io.Copy(os.Stdout, f)
		for {
			time.Sleep(500 * time.Millisecond)
			io.Copy(os.Stdout, f)
		}
	}
	lines := lastLines(logP, 50)
	if lines == nil {
		fmt.Println("No log file found. Is the server running?")
		return 0
	}
	for _, ln := range lines {
		fmt.Println(ln)
	}
	return 0
}

func cmdTest() int {
	if !managedUp() {
		fmt.Println("Server belum nyala. Jalankan: go run ./scripts/dev background")
		return 1
	}
	cookies := map[string]string{}
	do := func(method, url, form string) (int, http.Header, string) {
		var body io.Reader
		if form != "" {
			body = strings.NewReader(form)
		}
		req, _ := http.NewRequest(method, url, body)
		if form != "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for k, v := range cookies {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		noredir := *client
		noredir.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
		resp, err := noredir.Do(req)
		if err != nil {
			return 0, nil, ""
		}
		defer resp.Body.Close()
		for _, c := range resp.Cookies() {
			cookies[c.Name] = c.Value
		}
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, string(b)
	}
	s, _, _ := do("GET", baseURL+"/", "")
	fmt.Printf("1. anon home: %d\n", s)
	s, h, _ := do("POST", baseURL+"/register", "email=agent@test.id&password=password123")
	fmt.Printf("2. register: %d %s\n", s, h.Get("Location"))
	s, _, body := do("GET", baseURL+"/", "")
	fmt.Printf("3. nav login (%d): email tampil %dx\n", s, strings.Count(body, "agent@test.id"))
	s, h, _ = do("GET", baseURL+"/login", "")
	fmt.Printf("4. /login saat auth: %d %s\n", s, h.Get("Location"))
	s, _, _ = do("GET", baseURL+"/todos", "")
	fmt.Printf("5. todos: %d\n", s)
	return 0
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run ./scripts/dev {background|status|stop|logs|restart|test}")
		os.Exit(1)
	}
	var code int
	switch os.Args[1] {
	case "background":
		code = cmdBackground()
	case "status":
		code = cmdStatus()
	case "stop":
		code = cmdStop()
	case "logs":
		code = cmdLogs()
	case "restart":
		code = cmdStop()
		if code == 0 {
			code = cmdBackground()
		}
	case "test":
		code = cmdTest()
	default:
		fmt.Println("Usage: go run ./scripts/dev {background|status|stop|logs|restart|test}")
		code = 1
	}
	os.Exit(code)
}
