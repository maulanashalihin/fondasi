dev: css
	go run github.com/a-h/templ/cmd/templ@latest generate
	PORT=8080 DB_PATH=./data/app.db go run ./cmd/server

# --- Tailwind CLI (standalone binary, tanpa node) ---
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

# --- lifecycle: manusia vs agent (lihat AGENTS.md) ---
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

dev-test:
	go run ./scripts/dev test

gen: css
	go run github.com/a-h/templ/cmd/templ@latest generate
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate

migrate:
	go run ./cmd/server # migrasi jalan saat start (goose)

build: gen
	go build -o bin/server ./cmd/server
