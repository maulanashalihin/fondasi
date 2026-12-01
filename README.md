# fondasi

Go starter: `chi + SQLite (modernc, no CGO) + templ + HTMX/Alpine + argon2id + sqlc`.

- Auth: register / login / logout / forgot / reset (SHA256 token, 1h expiry, single-use)
- Example CRUD: per-user todos (HTMX partial + pagination)
- Session: DB + HttpOnly SameSite cookie; read-once flash messages
- Automatic CSRF on all forms (`nosurf`, active when `APP_ENV=prod`) + HTMX header
- Type-safe `templ` templates + shared components (Field/Button/Flash/EmptyState/Pagination), 404/500 pages
- Tailwind CSS via CLI, hashed `manifest.json` assets + immutable cache for prod, plain names in dev
- Security headers (CSP, nosniff, framing, referrer) + graceful shutdown
- Tested: `go test ./...` (auth E2E + prod CSRF + argon2id)
- Dev manager: auto-reload via air, lock file `.fondasi/dev.json`

## email

`EMAIL_DRIVER=log|smtp|resend|cloudflare` in `.env`:

- `log`: print to stdout (dev default)
- `smtp`: `SMTP_URL=smtp://user:pass@host:587`, `FROM_EMAIL=...`
- `resend`: `RESEND_API_KEY=re_...` → POST `https://api.resend.com/emails`
- `cloudflare`: `CF_API_TOKEN` + `CF_ACCOUNT_ID` → POST `https://api.cloudflare.com/client/v4/accounts/{id}/email/sending/send`

Forgot-password always replies success (prevents user enumeration).

## configuration

| var | default | notes |
|---|---|---|
| `PORT` | `8080` | listen port |
| `DB_PATH` | `./data/app.db` | SQLite file (WAL) |
| `BASE_URL` | `http://localhost:8080` | used in email links |
| `APP_ENV` | `dev` | `prod` enables CSRF + Secure cookies |
| `EMAIL_DRIVER` | `log` | `log` \| `smtp` \| `resend` \| `cloudflare` |
| `FROM_EMAIL` | `noreply@example.com` | sender address |
| `SMTP_URL` | — | `smtp://user:pass@host:587` |
| `RESEND_API_KEY` | — | `re_...` |
| `CF_API_TOKEN` / `CF_ACCOUNT_ID` | — | Cloudflare Email Service |

## structure

```
cmd/server        # entry: chi routes + middleware order
internal/config   # validated env config
internal/db       # open + migrate; gen/ = sqlc output (never edit)
internal/auth|flash|mail|assets
internal/middleware|handler
migrations|queries|schema.sql
web/templates     # *.templ pages + components
web/assets        # source: input.css, app.js, favicon.svg
web/static        # build output (gitignored)
scripts/dev       # Go dev lifecycle manager (air wrapper)
```

## run

```sh
cp .env.example .env
make gen
make dev
# open http://localhost:8080 — reset links appear in the log (log driver)
```

## dev server: human vs agent (auto-reload via air)

- Human: `make dev` (foreground + auto-reload, Ctrl+C to stop).
- AI agent: `make dev-bg` (detached, lock `.fondasi/dev.json`), check `make dev-status`, logs `make dev-logs`, stop `make dev-stop`, restart `make dev-restart`.
  Without make/Windows: `go run ./scripts/dev background|status|logs|stop|restart|test|generate|assets` from the repo root.
- Editing `*.go`/`*.templ`/`*.sql`/`*.css`/`*.js`/`*.svg` in `web/assets` rebuilds automatically, no manual restart. Never run both at once: `dev-bg` refuses when the port is taken.

## sqlc

- schema: `schema.sql`, queries: `queries/*.sql` → `internal/db/gen`
- edit queries then `make gen`, use via `app.Q.CreateUser(ctx, ...)` etc.

## deploy

Pick a target, fill the placeholders in the prompt file, paste the whole
file to any coding agent — it deploys over SSH:

| target | first deploy | routine update |
|---|---|---|
| bare VPS (systemd) | `prompts/deploy-systemd.txt` | `prompts/update-systemd.txt` |
| single container | `prompts/deploy-docker.txt` | `prompts/update-docker.txt` |
| HTTPS afterwards | `prompts/setup-caddy.txt` or `prompts/setup-cloudflare.txt` | — |

You need: a VPS with SSH access, this repo pushed to GitHub, and
optionally a domain (write `none` in the prompt if you don't have one —
the app will run on `http://SERVER_IP:PORT`).

The first deploy writes `deploy.env` in your project root (SSH address,
paths, port — gitignored, never commit it). Update prompts read it back,
so routine updates need no editing — just paste.

Manual alternative (no agent): `make build` produces `bin/server` with
hashed assets; ship `server` + `migrations/` + `web/static/` to the
server, set the env vars from `.env.example`, and run it behind TLS
(`APP_ENV=prod` requires HTTPS for Secure cookies + CSRF).
