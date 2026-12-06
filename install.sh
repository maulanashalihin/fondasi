#!/bin/sh
# fondasi installer (Go version).
#
#   curl -fsSL https://fondasi.dev/go/install.sh | sh
#
# Sets up, in order (skips anything you already have):
#   1. Go toolchain, minimum 1.26 (only if `go` is missing or too old)
#   2. Checks for git and make, with guidance if absent
# The app scaffolder itself needs no install: it runs via
# `go run github.com/maulanashalihin/fondasi/scripts/new@latest`.
#
# Environment / flags:
#   FONDASI_GO_VERSION  Go version to install, e.g. 1.26.1 (default: latest stable)
#   --dry-run           print what would happen, change nothing
#   --help              usage
#
# Native Windows is not supported: use WSL2 (same command inside it).
set -eu

GO_MIN="1.26"
GO_VERSION="${FONDASI_GO_VERSION:-latest}"
DRY_RUN=0
JUST_INSTALLED=0

say() { printf 'fondasi: %s\n' "$*" >&2; }
ok() { printf 'fondasi:   [ok] %s\n' "$*" >&2; }
busy() { printf 'fondasi:   [..] %s\n' "$*" >&2; }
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

# Numeric compare on major.minor: ver_num "1.26" -> 1026.
ver_num() {
  _major=$(echo "$1" | cut -d. -f1)
  _minor=$(echo "$1" | cut -d. -f2)
  echo $((_major * 1000 + _minor))
}

go_ver() {
  # "go version go1.27.4 darwin/arm64" -> "1.27"
  go version 2>/dev/null | cut -d' ' -f3 | sed 's/^go//' | cut -d. -f1,2
}

install_go() {
  _ver=$1 _goos=$2 _goarch=$3
  _tarball="go$_ver.$_goos-$_goarch.tar.gz"
  run sh -c "curl -fsSL --retry 3 -o /tmp/$_tarball https://go.dev/dl/$_tarball && rm -rf \$HOME/go && tar -C \$HOME -xzf /tmp/$_tarball && rm -f /tmp/$_tarball"
  if [ "$DRY_RUN" = 0 ]; then export PATH="$HOME/go/bin:$PATH"; JUST_INSTALLED=1; fi
}

OS="$(uname -s)"
case "$OS" in
  MINGW*|MSYS*|CYGWIN*)
    die "native Windows is not supported — use WSL2 instead (one-time setup in PowerShell): wsl --install -d Ubuntu // then: wsl -e sh -c \"curl -fsSL https://fondasi.dev/go/install.sh | sh\""
    ;;
  Darwin) GOOS=darwin ;;
  Linux) GOOS=linux ;;
  *) die "no prebuilt Go for $OS: install from https://go.dev/dl" ;;
esac
case "$(uname -m)" in
  arm64|aarch64) GOARCH=arm64 ;;
  x86_64|amd64) GOARCH=amd64 ;;
  *) die "no prebuilt Go for $(uname -m): install from https://go.dev/dl" ;;
esac

command -v curl >/dev/null 2>&1 || die "curl is required"
command -v git >/dev/null 2>&1 || die "git is required (https://git-scm.com/downloads)"
command -v tar >/dev/null 2>&1 || die "tar is required"

say "setting up: Go toolchain (>= $GO_MIN), checking git and make"
if [ "$DRY_RUN" = 1 ]; then
  say "dry run — nothing will be installed"
fi

# 1. Go toolchain into $HOME/go (no sudo, no system paths touched).
if command -v go >/dev/null 2>&1; then
  HAVE_GO=$(go version 2>/dev/null | cut -d' ' -f3 | sed 's/^go//' | cut -d. -f1,2)
  [ -n "$HAVE_GO" ] || die "go is on PATH but not runnable — reinstall it (https://go.dev/dl), then re-run"
  if [ "$(ver_num "$HAVE_GO")" -ge "$(ver_num "$GO_MIN")" ]; then
    ok "Go $HAVE_GO (needs >= $GO_MIN)"
  else
    case "$(command -v go)" in
      "$HOME"/go/bin/*)
        busy "Go $HAVE_GO is older than $GO_MIN — upgrading in \$HOME/go"
        install_go "$GO_VERSION" "$GOOS" "$GOARCH"
        ;;
      *)
        die "Go $HAVE_GO is older than $GO_MIN — upgrade it (https://go.dev/dl), then re-run"
        ;;
    esac
  fi
else
  if [ "$GO_VERSION" = "latest" ]; then
    if [ "$DRY_RUN" = 1 ]; then
      GO_VERSION="<latest-stable>"
    else
      busy "resolving latest stable Go"
      GO_VERSION="$(curl -fsSL https://go.dev/VERSION?text | sed 's/^go//')"
      [ -n "$GO_VERSION" ] || die "could not resolve latest Go version"
    fi
  fi
  busy "installing Go $GO_VERSION for $GOOS/$GOARCH into \$HOME/go"
  install_go "$GO_VERSION" "$GOOS" "$GOARCH"
fi
if [ "$JUST_INSTALLED" = 1 ]; then
  ok "Go $(go_ver) ($(command -v go))"
fi

# 2. git and make.
ok "git $(git --version | cut -d' ' -f3)"
if command -v make >/dev/null 2>&1 || command -v gmake >/dev/null 2>&1; then
  ok "make (optional, present)"
else
  say "note: make not found (optional) — inside your app run 'go run ./scripts/dev <cmd>' instead"
fi

if [ "$JUST_INSTALLED" = 1 ] || [ "$DRY_RUN" = 1 ]; then
  say "one PATH tweak for future shells (e.g. in ~/.zshrc):"
  say '  export PATH="$HOME/go/bin:$PATH"'
fi

say ""
say "You're all set! Create your first app:"
say "  1. go run github.com/maulanashalihin/fondasi/scripts/new@latest my-app"
say "  2. cd my-app && make dev   # -> http://localhost:8080"
