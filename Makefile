AIR := .fondasi/bin/air

.fondasi/bin/air:
	GOBIN=$(PWD)/.fondasi/bin go install github.com/air-verse/air@v1.67.4

# Human: foreground + auto-reload (like bun --watch).
dev: $(AIR)
	go run ./scripts/dev guard
	PORT=8080 DB_PATH=./data/app.db $(AIR) -c .air.toml

# Agent: background + lock file. See AGENTS.md.
dev-bg:
	go run ./scripts/dev background

dev-status:
	go run ./scripts/dev status

dev-logs:
	go run ./scripts/dev logs

dev-stop:
	go run ./scripts/dev stop

dev-restart:
	go run ./scripts/dev restart

dev-reset:
	go run ./scripts/dev stop
	rm -f data/app.db data/app.db-wal data/app.db-shm
	go run ./scripts/dev background

dev-test:
	go run ./scripts/dev test

# Tanpa make/Windows: go run ./scripts/dev generate (dev, nama plain)
gen:
	go run ./scripts/dev generate

# Production: generate + hash app.css/app.js/favicon.svg -> manifest.json.
# Server auto-uses hashed names + immutable headers. Dev stays plain.
assets:
	go run ./scripts/dev assets

# --- Standalone Tailwind CLI (no node). For manual use; generate uses Go. ---
TAILWIND_VER := v4.3.5
TAILWIND_BIN := bin/tailwindcss
UNAME_S := $(shell uname -s)
UNAME_M := $(shell uname -m)
ifeq ($(UNAME_S),Darwin)
	ifeq ($(UNAME_M),arm64)
		TAILWIND_ASSET := tailwindcss-macos-arm64
	else
		TAILWIND_ASSET := tailwindcss-macos-x64
	endif
endif
ifeq ($(UNAME_S),Linux)
	ifeq ($(UNAME_M),aarch64)
		TAILWIND_ASSET := tailwindcss-linux-arm64
	else
		TAILWIND_ASSET := tailwindcss-linux-x64
	endif
endif
ifneq (,$(findstring MINGW,$(UNAME_S)))
	TAILWIND_ASSET := tailwindcss-windows-x64.exe
endif
ifneq (,$(findstring MSYS,$(UNAME_S)))
	TAILWIND_ASSET := tailwindcss-windows-x64.exe
endif

$(TAILWIND_BIN):
	mkdir -p bin
	curl -sL -o $(TAILWIND_BIN) https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VER)/$(TAILWIND_ASSET)
	chmod +x $(TAILWIND_BIN)

css: $(TAILWIND_BIN)
	$(TAILWIND_BIN) -i web/assets/input.css -o web/static/app.css --minify

migrate:
	go run ./cmd/server # migrations run at startup (goose)

# One-shot SQLite snapshot: VACUUM INTO + gzip + prune (BACKUP_DIR/BACKUP_KEEP).
# S3/R2 upload hint printed when S3_ENDPOINT/S3_BUCKET are set.
backup:
	go run ./scripts/backup

build: assets
	go build -o bin/server ./cmd/server
