dev:
	go run github.com/a-h/templ/cmd/templ@latest generate
	PORT=8080 DB_PATH=./data/app.db go run ./cmd/server

# Lifecycle manager (scripts/dev, Go murni — jalan di Mac/Linux/Windows).
# Manusia: make dev. Agent: dev-bg/status/logs/stop/restart.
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

gen:
	go run github.com/a-h/templ/cmd/templ@latest generate
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate

migrate:
	go run ./cmd/server # migrasi jalan saat start (goose)

build:
	go run github.com/a-h/templ/cmd/templ@latest generate
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate
	go build -o bin/server ./cmd/server
