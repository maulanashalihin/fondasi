# fondasi

Starter Go: `chi + SQLite (modernc, no CGO) + templ + HTMX/Alpine + argon2id + sqlc`.

- Auth: register / login / logout / forgot / reset (token SHA256, 1 jam, single-use)
- Contoh CRUD: todos per-user (HTMX partial)
- Session: DB + cookie HttpOnly SameSite
- CSRF (`nosurf`) aktif saat `APP_ENV=prod`
- Admin Inertia: opsional, gate `ADMIN_ENABLED` (TODO v2 via gonertia)

## email

`EMAIL_DRIVER=log|smtp|resend|cloudflare` di `.env`:

- `log`: print ke stdout (default dev)
- `smtp`: `SMTP_URL=smtp://user:pass@host:587`, `FROM_EMAIL=...`
- `resend`: `RESEND_API_KEY=re_...` → POST `https://api.resend.com/emails`
- `cloudflare`: `CF_API_TOKEN` + `CF_ACCOUNT_ID` → POST `https://api.cloudflare.com/client/v4/accounts/{id}/email/sending/send`

Forgot-password selalu balas sukses (cegah enumerasi user).

## run

cp .env.example .env
make gen
go run ./cmd/server
# buka http://localhost:8080 — reset link via driver email (log → stdout)

## sqlc

- schema: `schema.sql`, query: `queries/*.sql` → `internal/db/gen`
- edit query lalu `make gen`, pakai via `app.Q.CreateUser(ctx, ...)` dll.
