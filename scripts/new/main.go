// Command new scaffolds a fresh app from the fondasi starter:
//
//	go run github.com/maulanashalihin/fondasi/scripts/new@latest my-app
//	go run github.com/maulanashalihin/fondasi/scripts/new@latest my-app --module example.com/my-app
//
// Needs Go + git. No other tools, works on Mac/Linux/Windows.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const templateRepo = "https://github.com/maulanashalihin/fondasi.git"
const templateModule = "github.com/maulanashalihin/fondasi"

func run(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "new: "+format+"\n", a...)
	os.Exit(1)
}

func sanitizeModule(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	if s == "" || strings.ContainsAny(s, "\\:*?\"<>| \t\n") {
		return "", fmt.Errorf("bad module path %q", s)
	}
	return s, nil
}

func main() {
	var name, module string
	for i := 1; i < len(os.Args); i++ {
		if os.Args[i] == "--module" && i+1 < len(os.Args) {
			module = os.Args[i+1]
			i++
		} else if strings.HasPrefix(os.Args[i], "--") {
			fail("unknown flag %q\nusage: new <name> [--module <module-path>]", os.Args[i])
		} else if name == "" {
			name = os.Args[i]
		} else {
			fail("unexpected argument %q\nusage: new <name> [--module <module-path>]", os.Args[i])
		}
	}
	if name == "" {
		fail("usage: new <name> [--module <module-path>]")
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		fail("name must be a plain directory name, got %q", name)
	}
	if module == "" {
		module = "example.com/" + strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	}
	var err error
	module, err = sanitizeModule(module)
	if err != nil {
		fail("%v", err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		fail("git not found in PATH — install git first (https://git-scm.com/downloads)")
	}
	if st, err := os.Stat(name); err == nil && st.IsDir() {
		entries, _ := os.ReadDir(name)
		if len(entries) > 0 {
			fail("directory %q already exists and is not empty", name)
		}
	}

	fmt.Println("cloning template...")
	if err := run("", "git", "clone", "--depth", "1", templateRepo, name); err != nil {
		fail("git clone failed: %v", err)
	}
	rmAll := func(p string) { os.RemoveAll(filepath.Join(name, p)) }
	rmAll(".git")      // fresh history, no upstream remote
	rmAll(".fondasi")  // agent dev state never ships
	rmAll("data")      // local sqlite files never ship
	rmAll("bin")       // local build cache never ships
	if err := os.RemoveAll(filepath.Join(name, "web", "static", "manifest.json")); err != nil {
		fail("%v", err)
	}

	fmt.Println("renaming module to", module+"...")
	rewrite := func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(b), templateModule) {
			return nil
		}
		return os.WriteFile(path, []byte(strings.ReplaceAll(string(b), templateModule, module)), 0o644)
	}
	if err := rewrite(filepath.Join(name, "go.mod")); err != nil {
		fail("%v", err)
	}
	err = filepath.WalkDir(name, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".templ") {
			return rewrite(path)
		}
		return nil
	})
	if err != nil {
		fail("%v", err)
	}

	readme := "# " + name + "\n\nBuilt with [fondasi](https://github.com/maulanashalihin/fondasi).\n\n```sh\ncp .env.example .env\nmake gen\nmake dev\n```\n\nSee `prompts/` in a fondasi checkout for AI-assisted deploy prompts.\n"
	if err := os.WriteFile(filepath.Join(name, "README.md"), []byte(readme), 0o644); err != nil {
		fail("%v", err)
	}

	// Best-effort codegen so the app builds out of the box
	// (*_templ.go and app.css are gitignored build output).
	// If this fails (offline?), `make dev` retries it automatically.
	fmt.Println("generating templates + queries...")
	if err := run(name, "go", "run", "./scripts/dev", "generate"); err != nil {
		fmt.Println("warning: codegen failed — run `make gen` once you're online.")
	}

	fmt.Println("initialising git...")
	if err := run(name, "git", "init", "-q"); err != nil {
		fail("git init failed: %v", err)
	}
	if err := run(name, "git", "add", "-A"); err != nil {
		fail("git add failed: %v", err)
	}
	if err := run(name, "git", "commit", "-qm", "init from fondasi"); err != nil {
		fmt.Println("note: could not create the initial commit (missing git identity?).")
		fmt.Println("run this inside " + name + ":")
		fmt.Println(`  git config user.email "you@example.com" && git config user.name "Your Name" && git commit -m "init from fondasi"`)
	}

	fmt.Printf(`
Done. Your app is in ./%s (module %s).

  cd %s
  cp .env.example .env
  make dev        # open http://localhost:8080

Docs live in AGENTS.md (for your AI agent). Happy building.
`, name, module, name)
}
