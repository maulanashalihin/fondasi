dev:
	go run github.com/a-h/templ/cmd/templ@latest generate
	PORT=8080 DB_PATH=./data/app.db go run ./cmd/server

gen:
	go run github.com/a-h/templ/cmd/templ@latest generate
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate

migrate:
	go run ./cmd/server # migrasi jalan saat start (goose)

build:
	go run github.com/a-h/templ/cmd/templ@latest generate
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate
	go build -o bin/server ./cmd/server
