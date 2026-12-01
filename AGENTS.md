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
internal/auth/            # argon2id hash/verify, session + reset tokens, csrf ctx
internal/flash/           # flash cookie sekali-baca antar redirect
internal/mail/            # drivers: log | smtp | resend | cloudflare
internal/assets/          # manifest hash prod (Path/File/Immutable), fallback plain di dev
internal/middleware/      # LoadUser, RequireAuth, Recoverer, Security, CacheStatic
internal/handler/         # satu file per domain: auth, todos, errors
migrations/               # goose, format: -- +goose Up / -- +goose Down
queries/                  # sqlc queries
schema.sql                # sumber schema untuk sqlc
web/templates/            # *.templ: layout, components, auth, todos, errors
web/assets/               # SOURCE: input.css, app.js, favicon.svg (yang di-commit)
web/static/               # OUTPUT build, jangan edit/commit (di-gitignore kecuali .gitkeep)
scripts/dev/              # lifecycle manager dev server Go (di bawah)
```

## Dev server

AI agents use the lifecycle manager (`scripts/dev`, Go murni — jalan di
Mac/Linux/Windows tanpa bash/make: `go run ./scripts/dev background`),
not raw `go run ./cmd/server`.
Human developers use `make dev` (foreground) — agents use `make dev-bg`
(atau `go run ./scripts/dev background` bila tanpa make).

- **Start:** `make dev-bg` — air jalan detached, lock `.fondasi/dev.json` (pid, port, url). Tunggu "Server ready" sebelum testing.
- **Check status:** `make dev-status`. **Logs:** `make dev-logs` (`LOGS_FOLLOW=1` = tail -f).
- **Stop:** `make dev-stop` — SIGTERM graceful, fallback kill, hapus lock. **Restart:** `make dev-restart`.
- **DO NOT restart manual setelah edit `*.go`/`*.templ`/`*.sql`/`*.css`/`*.js`/`*.svg` di `web/assets`** — air auto-rebuild + restart. Tunggu 2-3 detik, cek `make dev-status` untuk konfirmasi.
- **Manual restart HANYA saat:** (1) server crash/hang, (2) `.env`/env diubah (env dibaca saat start), (3) file di luar watch diubah (`sqlc.yaml`, `.air.toml`, `Dockerfile`).
- **DO NOT start dua-duanya** — `dev-bg` menolak kalau port sudah dipakai server manual. Kalau user sudah nyalakan server sendiri: jangan stop/restart/start yang kedua. Deteksi via `make dev-status` atau tanya port ke user.

## Auth flows (jangan dirusak)

- Register/login/logout: session cookie `fondasi_session`, renew tiap login.
- Forgot: selalu balas sukses (anti enumerasi), token SHA256 di DB, expiry 1 jam, single-use. Kirim via `internal/mail` sesuai `EMAIL_DRIVER`.
- Nav (`Layout`) render beda untuk login/belum — `Home` WAJIB pakai `middleware.UserFrom`, jangan `r.Context().Value("user")` mentah (pernah bug: selalu anon).

## Form, CSRF, flash (wajib diikuti tiap page baru)

- Setiap `<form method=POST>` WAJIB `@CSRFField()` (nosurf aktif di prod; tanpa ini 400). Tombol `hx-post` tanpa form dicover header `X-CSRF-Token` otomatis dari meta tag — jangan tambah manual.
- `Layout(title, desc, user, extraHead)`: page baru isi `desc` (meta description) + `middleware.UserFrom(r)`; `extraHead` = `nil` bila tak perlu.
- Pesan sekali-baca: `flash.Set(w, "success"|"error"|"info", msg)` SEBELUM redirect; render otomatis via `FlashBanner` di Layout. Jangan oper pesan via query param.

## Testing

- `go test ./...` harus hijau + `go vet ./...` bersih sebelum selesai.
- Auth E2E: `internal/handler/handler_test.go` (register→todos→logout→
  login→forgot→reset + revoke sesi + 404), CSRF prod `TestProdCSRF`,
  argon2id `internal/auth/password_test.go`.
- Test pakai DB file temp (`t.TempDir()`), bukan `:memory:` (tiap koneksi
  punya memory sendiri; file + WAL berperilaku seperti prod).

## Aturan split file

- `internal/handler/`: satu file per domain (`auth.go`, `todos.go`,
  `errors.go`). Pecah bila >±300 baris.
- `web/templates/`: satu file per domain + `components.templ` untuk shared
  (Field/Button/Flash/EmptyState/Pagination). Full page vs partial: suffix
  jelas (`Todos` vs `TodoList`), jangan nama generik.
- CSS/JS: source cuma di `web/assets/`; JANGAN edit `web/static/` (output).
  Air auto-build tiap ada perubahan (pre_cmd `generate`); `make gen`
  hanya untuk yang tidak pakai watcher.
- Production assets: `go run ./scripts/dev assets` (dipakai `make build` +
  Dockerfile) hash `app.css`/`app.js`/`favicon.svg` → `manifest.json`;
  template pakai `assets.Path()` sehingga otomatis plain (dev) atau hash
  (prod). `web/static/*` hasil build — jangan commit.
