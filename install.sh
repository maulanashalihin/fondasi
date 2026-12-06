#!/bin/sh
# fondasi installer (Go version).
#
#   curl -fsSL https://fondasi.dev/go/install.sh | sh
#
# What it does, in order (skips anything already present):
#   1. Go toolchain (only if `go` is missing) into $HOME/go
#   2. Prints the one command that scaffolds a new app
#      (the scaffolder runs via `go run ...@latest`, nothing to install)
#
# Environment / flags:
#   FONDASI_GO_VERSION  Go version to install, e.g. 1.26.1 (default: latest stable)
#   --dry-run           print what would happen, change nothing
#   --help              usage
#
# Native Windows is not supported: use WSL2 (same command inside it).
set -eu

GO_VERSION="${FONDASI_GO_VERSION:-latest}"
DRY_RUN=0
JUST_INSTALLED=0

say() { printf 'fondasi: %s\n' "$*" >&2; }
die() { say "error: $*"; exit 1; }

usage() {
  cat <<'USAGE'
usage: install.sh [--dry-run] [--help]
  --dry-run     print the plan without changing anything
environment: FONDASI_GO_VERSION (default: latest stable)
USAGE
}

while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "unknown argument: $1" ;;
  esac
done

run() {
  if [ "$DRY_RUN" = 1 ]; then
    printf '+ %s\n' "$*" >&2
  else
    "$@"
  fi
}

OS="$(uname -s)"
case "$OS" in
  MINGW*|MSYS*|CYGWIN*)
    die "native Windows is not supported — run this inside WSL2 instead"
    ;;
esac

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v git >/dev/null 2>&1 || die "git is required (https://git-scm.com/downloads)"
command -v tar >/dev/null 2>&1 || die "tar is required"

if [ "$DRY_RUN" = 1 ]; then
  say "dry run — Go: $GO_VERSION (nothing will be installed)"
fi

# 1. Go toolchain into $HOME/go (no sudo, no system paths touched).
if command -v go >/dev/null 2>&1; then
  say "go present: $(go version)"
else
  case "$OS" in
    Darwin) GOOS=darwin ;;
    Linux) GOOS=linux ;;
    *) die "no prebuilt Go for $OS: install from https://go.dev/dl" ;;
  esac
  case "$(uname -m)" in
    arm64|aarch64) GOARCH=arm64 ;;
    x86_64|amd64) GOARCH=amd64 ;;
    *) die "no prebuilt Go for $(uname -m): install from https://go.dev/dl" ;;
  esac
  if [ "$GO_VERSION" = "latest" ]; then
    say "resolving latest stable Go"
    if [ "$DRY_RUN" = 1 ]; then
      GO_VERSION="<latest>"
    else
      GO_VERSION="$(curl -fsSL https://go.dev/VERSION?text | sed 's/^go//')"
      [ -n "$GO_VERSION" ] || die "could not resolve latest Go version"
    fi
  fi
  say "installing Go $GO_VERSION for $GOOS/$GOARCH into \$HOME/go"
  TARBALL="go$GO_VERSION.$GOOS-$GOARCH.tar.gz"
  run sh -c "curl -fsSL --retry 3 -o /tmp/$TARBALL https://go.dev/dl/$TARBALL && rm -rf \$HOME/go && tar -C \$HOME -xzf /tmp/$TARBALL && rm -f /tmp/$TARBALL"
  if [ "$DRY_RUN" = 0 ]; then export PATH="$HOME/go/bin:$PATH"; JUST_INSTALLED=1; fi
  say "installed: $(go version)"
fi

# make is optional (scaffolded apps can run `go run ./scripts/dev` instead).
if command -v make >/dev/null 2>&1 || command -v gmake >/dev/null 2>&1; then
  say "make present"
else
  say "note: make not found (optional) — without it run 'go run ./scripts/dev <cmd>' inside your app"
fi

if [ "$JUST_INSTALLED" = 1 ] || [ "$DRY_RUN" = 1 ]; then
  say "make sure \$HOME/go/bin is on your PATH for future shells (e.g. in ~/.zshrc):"
  say '  export PATH="$HOME/go/bin:$PATH"'
fi

say "done. Start a new app with:"
say "  go run github.com/maulanashalihin/fondasi/scripts/new@latest my-app"
say "  cd my-app && make dev   # -> http://localhost:8080"
