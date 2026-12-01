# AGENTS.md

Guidelines for AI coding agents working on this repository.

## Stack

- **Go >= 1.23** — `chi` router (stdlib-compatible), `modernc.org/sqlite` (pure Go, no CGO).
- **templ + HTMX + Alpine.js** — type-safe server templates, hypermedia partials, tiny client interactivity.
- **sqlc + goose** — schema di `schema.sql`, query di `queries/*.sql` → `internal/db/gen`; migrasi di `migrations/`.
- **argon2id** (`x/crypto/argon2`) untuk password; session DB + cookie HttpOnly.

## Layout

```
cmd/server/main.go        # entry: chi, middleware order, routes
internal/config/          # env config (PORT, DB_PATH, BASE_URL, EMAIL_*)
internal/db/              # open + migrate; gen/ = output sqlc (jangan edit manual)
internal/auth/            # argon2id hash/verify, session + reset tokens
internal/mail/            # drivers: log | smtp | resend | cloudflare
internal/middleware/      # LoadUser, RequireAuth
internal/handler/         # Home, auth (register/login/logout/forgot/reset), todos
migrations/               # goose, format: -- +goose Up / -- +goose Down
queries/                  # sqlc queries
schema.sql                # sumber schema untuk sqlc
web/templates/            # *.templ (Layout, auth, todos)
web/static/               # css/js statis
scripts/dev.sh            # lifecycle manager dev server (di bawah)
```

## Dev server

AI agents use the lifecycle manager (`scripts/dev`, Go murni — jalan di
Mac/Linux/Windows tanpa bash/make: `go run ./scripts/dev background`),
not raw `go run ./cmd/server`.
Human developers use `make dev` (foreground) — agents use `make dev-bg`
(atau `go run ./scripts/dev background` bila tanpa make).

- **Start:** `make dev-bg` — build binary + jalan detached, lock file `.fondasi/dev.json` (pid, port, url). Tunggu output "Server ready" sebelum testing.
- **Check status:** `make dev-status` — PID, port, URL + 3 log terakhir.
- **Check logs:** `make dev-logs` (`FOLLOW=1 make dev-logs` untuk tail -f).
- **Stop:** `make dev-stop` — SIGTERM graceful, fallback SIGKILL, hapus lock.
- **Manual restart:** `make dev-restart` (stop + background). HANYA saat: (1) server crash/hang, (2) `.env` diubah, (3) edit kode lalu mau test ulang (tidak ada watcher — tiap edit `*.go`/`*.templ` WAJIB restart agar kepakai).
- **DO NOT start dua-duanya** — `dev-bg` menolak kalau port sudah dipakai server manual. Kalau user sudah nyalakan server sendiri: jangan stop/restart/start yang kedua. Deteksi via `make dev-status` atau tanya port ke user.

## Auth flows (jangan dirusak)

- Register/login/logout: session cookie `fondasi_session`, renew tiap login.
- Forgot: selalu balas sukses (anti enumerasi), token SHA256 di DB, expiry 1 jam, single-use. Kirim via `internal/mail` sesuai `EMAIL_DRIVER`.
- Nav (`Layout`) render beda untuk login/belum — `Home` WAJIB pakai `middleware.UserFrom`, jangan `r.Context().Value("user")` mentah (pernah bug: selalu anon).

## Testing

- `go vet ./...` harus bersih sebelum selesai.
- Flow E2E minimal (curl + cookie jar): register → nav tampil email → `/login` saat auth 303 ke `/todos` → `/todos` 200. Lihat `scripts/dev.sh test` di dulak sebagai referensi pola bila perlu.
