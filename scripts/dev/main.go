// Dev server lifecycle manager for AI agents.
//
//	Mac/Linux/Windows (needs Go only, no bash/make):
//	  go run ./scripts/dev background  - start detached, lock .fondasi/dev.json
//	  go run ./scripts/dev status      - check liveness (PID, port, URL + log)
//	  go run ./scripts/dev stop        - SIGTERM graceful, fallback kill, hapus lock
//	  go run ./scripts/dev logs        - 50 baris terakhir (LOGS_FOLLOW=1 = tail -f)
//	  go run ./scripts/dev restart     - stop + background
//	  go run ./scripts/dev test        - smoke test register->nav->todos
//	  go run ./scripts/dev generate    - tailwind + templ + sqlc generate
//	                                     (used by air pre_cmd on every rebuild)
//
// Manusia: `make dev` (foreground). Lock: {pid, port, url, startedAt}.
// Use a `go build` binary, not `go run` (go run spawns a child process;
// killing the parent does not kill the child -> port stays bound + wrong PID recorded).
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/maulanashalihin/fondasi/internal/assets"
	"github.com/maulanashalihin/fondasi/internal/config"
	esbuild "github.com/evanw/esbuild/pkg/api"
)

const (
	airVersion      = "v1.67.4"
	tailwindVersion = "v4.3.5"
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
	port    = envOr("PORT", "8080")
	dbPath  = envOr("DB_PATH", filepath.Join(rootDir, "data", "app.db"))
	baseURL = "http://localhost:" + port
	client  = &http.Client{Timeout: 2 * time.Second}
)

func mustDir() string {
	// scripts/dev -> repo root = 2 levels above this file when run via `go run ./scripts/dev`.
	// Safer: use cwd (the manager always runs from the repo root).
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
		// Windows / dead process: confirm via healthz only when we own the lock.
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

// ensureAir installs the pinned air binary into runDir/bin (no PATH needed).
func ensureAir() (string, error) {
	bin := filepath.Join(runDir, "bin", "air"+exeSuffix())
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	fmt.Println("install air", airVersion, "...")
	cmd := exec.Command("go", "install", "github.com/air-verse/air@"+airVersion)
	cmd.Dir = rootDir
	cmd.Env = append(os.Environ(), "GOBIN="+filepath.Join(runDir, "bin"))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return bin, nil
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// ensureTailwind downloads the standalone binary if missing. No node needed.
func ensureTailwind() (string, error) {
	var asset string
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		asset = "tailwindcss-macos-arm64"
	case "darwin/amd64":
		asset = "tailwindcss-macos-x64"
	case "linux/arm64":
		asset = "tailwindcss-linux-arm64"
	case "linux/amd64":
		asset = "tailwindcss-linux-x64"
	case "windows/amd64":
		asset = "tailwindcss-windows-x64.exe"
	case "windows/arm64":
		asset = "tailwindcss-windows-arm64.exe"
	default:
		return "", fmt.Errorf("tailwind: OS/arch tak didukung: %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(rootDir, "bin", "tailwindcss"+exeSuffix())
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	fmt.Println("downloading tailwind", tailwindVersion, asset, "...")
	url := "https://github.com/tailwindlabs/tailwindcss/releases/download/" + tailwindVersion + "/" + asset
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("tailwind: download failed: %s", resp.Status)
	}
	os.MkdirAll(filepath.Join(rootDir, "bin"), 0o755)
	out, err := os.OpenFile(bin, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		return "", err
	}
	out.Close()
	return bin, nil
}

// cmdGenerate: tailwind build + esbuild-Go bundle + templ + sqlc generate.
// Used by air pre_cmd on every rebuild and manually via `go run ./scripts/dev generate`.
// JS entry is web/assets/app.js (ESM allowed, vendor via relative import).
// Bundled with esbuild's Go API: no Node, no npm, no second dev server.
func cmdGenerate() int {
	tw, err := ensureTailwind()
	if err != nil {
		fmt.Println(err)
		return 1
	}
	build := exec.Command(tw, "-i", "web/assets/input.css", "-o", "web/static/app.css", "--minify")
	build.Dir = rootDir
	build.Stdout = os.Stdout
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Println("tailwind:", err)
		return 1
	}
	if err := bundleJS(); err != nil {
		fmt.Println("esbuild:", err)
		return 1
	}
	for _, f := range []string{"favicon.svg", "theme.js"} {
		b, err := os.ReadFile(filepath.Join(rootDir, "web", "assets", f))
		if err != nil {
			fmt.Println("assets:", err)
			return 1
		}
		if err := os.WriteFile(filepath.Join(rootDir, "web", "static", f), b, 0o644); err != nil {
			fmt.Println("assets:", err)
			return 1
		}
	}
	// Dev = plain names: make sure no stale prod manifest is lying around.
	_ = os.Remove(filepath.Join(rootDir, "web", "static", "manifest.json"))
	if err := runGo("run", "github.com/a-h/templ/cmd/templ@v0.3.1118", "generate"); err != nil {
		return 1
	}
	if err := runGo("run", "github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1", "generate"); err != nil {
		return 1
	}
	return 0
}

// bundleJS bundles web/assets/app.js -> web/static/app.js via esbuild Go API.
// Falls back to a plain copy when the entry has no imports (keeps generate
// working even if esbuild semantics change under us).
func bundleJS() error {
	entry := filepath.Join(rootDir, "web", "assets", "app.js")
	out := filepath.Join(rootDir, "web", "static", "app.js")
	res := esbuild.Build(esbuild.BuildOptions{
		EntryPoints:       []string{entry},
		Outfile:           out,
		Write:             true,
		Bundle:            true,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		Platform:          esbuild.PlatformBrowser,
		Target:            esbuild.ES2017,
		LogLevel:          esbuild.LogLevelWarning,
	})
	if len(res.Errors) > 0 {
		// Bare npm imports need web/assets/node_modules (one-time
		// `npm install` in web/assets) — esbuild resolves them
		// in-process, no Node needed. Say so explicitly instead of
		// failing cryptically.
		if !nodeModulesPresent() && hasResolveError(res.Errors) {
			fmt.Println("js: bundling web/assets/app.js failed and web/assets/node_modules is missing — if it imports npm packages, run `npm install` in web/assets first (see web/assets/package.json)")
		}
		// Fallback: plain copy so a bundling edge never blocks dev.
		b, err := os.ReadFile(entry)
		if err != nil {
			return err
		}
		var msgs string
		for _, e := range res.Errors {
			msgs += e.Text + "; "
		}
		fmt.Println("esbuild fallback to copy:", msgs)
		return os.WriteFile(out, b, 0o644)
	}
	return nil
}

// nodeModulesPresent reports whether web/assets/node_modules exists
// (one-time `npm install` in web/assets). Only needed when app.js has
// bare npm imports; plain relative imports bundle without it.
func nodeModulesPresent() bool {
	st, err := os.Stat(filepath.Join(rootDir, "web", "assets", "node_modules"))
	return err == nil && st.IsDir()
}

// hasResolveError reports whether esbuild failed on an unresolvable
// bare import (as opposed to a syntax error or bundler edge).
func hasResolveError(errs []esbuild.Message) bool {
	for _, e := range errs {
		if strings.Contains(e.Text, "Could not resolve") {
			return true
		}
	}
	return false
}

// cmdAssets: generate + hash app.css/app.js/theme.js/favicon.svg -> manifest.json.
// ONLY for production builds (make build / Dockerfile). Dev uses plain names.
func cmdAssets() int {
	// drop stale hashed outputs from previous builds (unreferenced files
	// would otherwise pile up; plain names are regenerated below anyway)
	if entries, err := os.ReadDir(filepath.Join(rootDir, "web", "static")); err == nil {
		for _, e := range entries {
			if !e.IsDir() && assets.Immutable("/"+e.Name()) {
				_ = os.Remove(filepath.Join(rootDir, "web", "static", e.Name()))
			}
		}
	}
	if code := cmdGenerate(); code != 0 {
		return code
	}
	staticDir := filepath.Join(rootDir, "web", "static")
	manifest := map[string]string{}
	for _, f := range []string{"app.css", "app.js", "theme.js", "favicon.svg"} {
		b, err := os.ReadFile(filepath.Join(staticDir, f))
		if err != nil {
			fmt.Println("assets:", err)
			return 1
		}
		sum := sha256.Sum256(b)
		hash := hex.EncodeToString(sum[:])[:10]
		ext := filepath.Ext(f)
		hashed := strings.TrimSuffix(f, ext) + "." + hash + ext
		if err := os.WriteFile(filepath.Join(staticDir, hashed), b, 0o644); err != nil {
			fmt.Println("assets:", err)
			return 1
		}
		manifest[f] = hashed
		fmt.Printf("assets: %s -> %s\n", f, hashed)
	}
	out, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(filepath.Join(staticDir, "manifest.json"), append(out, '\n'), 0o644); err != nil {
		fmt.Println("assets:", err)
		return 1
	}
	return 0
}

func cmdBackground() int {
	if l := readLock(); l != nil && alive(l.PID) {
		fmt.Printf("Server already running at %s (pid %d)\n", l.URL, l.PID)
		fmt.Println("Run `go run ./scripts/dev stop` to stop it first.")
		return 0
	}
	os.Remove(lockP)
	if portBusy() {
		fmt.Printf("Port %s is already in use (MANUAL human server / other process).\n", port)
		fmt.Println("Do not run both — use the running one, or stop it first.")
		return 1
	}
	os.MkdirAll(runDir, 0o755)
	airBin, err := ensureAir()
	if err != nil {
		fmt.Println("air:", err)
		return 1
	}
	if code := cmdGenerate(); code != 0 {
		return code
	}
	logF, err := os.OpenFile(logP, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		fmt.Println("open log:", err)
		return 1
	}
	// air is the watcher (like `bun --watch`): automatic rebuild + restart
	// tiap *.go/*.templ/*.sql/*.css berubah. Tanpa watcher = restart manual.
	cmd := exec.Command(airBin, "-c", ".air.toml")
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
	// Detach: parent may exit without waiting. Wait runs in a goroutine
	// only for early-exit detection (portable unix/Windows).
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	deadline := time.Now().Add(60 * time.Second)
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
	fmt.Println("Server not ready within 60s. Logs:")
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

// cmdGuard is the mirror of background's refusal: it fails when starting
// another server would collide — an agent-managed server is up, or the
// port is otherwise busy. Used by `make dev`. Silent on success.
func cmdGuard() int {
	if l := readLock(); l != nil && alive(l.PID) {
		fmt.Printf("Agent dev server is already running at %s (pid %d).\n", l.URL, l.PID)
		fmt.Println("Use that one, or stop it first: make dev-stop.")
		return 1
	}
	if portBusy() {
		fmt.Printf("Port %s is already in use (another server?).\n", port)
		fmt.Println("Stop it first, or use the running one.")
		return 1
	}
	return 0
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
		fmt.Printf("Running: %s (port responds, pid %d not verifiable on this OS)\n", l.URL, l.PID)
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
	_ = proc.Signal(sigTerm()) // best effort; failure = already dead / unsupported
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
	_ = proc.Kill() // best effort; failure = already dead
	time.Sleep(300 * time.Millisecond)
	os.Remove(lockP)
	if portBusy() {
		fmt.Println("Agent STOPPED, but the port is still used by someone else (manual server?).")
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
		fmt.Println("Server is not running. Run: go run ./scripts/dev background")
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
	fmt.Printf("4. /login while authed: %d %s\n", s, h.Get("Location"))
	s, _, _ = do("GET", baseURL+"/todos", "")
	fmt.Printf("5. todos: %d\n", s)
	return 0
}

func main() {
	// .env first (real env wins): the manager resolves PORT/DB_PATH from
	// it, and the child server inherits the rest (e.g.
	// REQUIRE_EMAIL_VERIFICATION). Dev guards (APP_ENV/EMAIL_DRIVER)
	// are still forced in cmdBackground.
	config.LoadDotEnv(filepath.Join(mustDir(), ".env"))
	port = envOr("PORT", "8080")
	dbPath = envOr("DB_PATH", filepath.Join(rootDir, "data", "app.db"))
	baseURL = "http://localhost:" + port
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run ./scripts/dev {background|status|stop|logs|restart|test|generate|assets|guard}")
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
	case "generate":
		code = cmdGenerate()
	case "assets":
		code = cmdAssets()
	case "guard":
		code = cmdGuard()
	default:
		fmt.Println("Usage: go run ./scripts/dev {background|status|stop|logs|restart|test|generate|assets|guard}")
		code = 1
	}
	os.Exit(code)
}
