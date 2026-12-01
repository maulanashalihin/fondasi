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

## production build

```sh
make build              # hashed assets + bin/server
# or
docker build -t fondasi .
docker run -p 8080:8080 \
  -e APP_ENV=prod -e BASE_URL=https://example.com \
  -e EMAIL_DRIVER=resend -e RESEND_API_KEY=re_... \
  -v fondasi-data:/data -e DB_PATH=/data/app.db \
  fondasi
```

## deploy with an AI agent

`prompts/` holds ready-to-paste prompts — fill the placeholders, paste
the whole file to any coding agent, and it performs the deploy over SSH:

- `deploy-systemd.txt` — first deploy to a bare VPS (Go toolchain,
  systemd unit, UFW, `deploy.env`)
- `update-systemd.txt` — routine update: pull, rebuild, restart, verify
- `deploy-docker.txt` / `update-docker.txt` — same, single container
- `setup-caddy.txt` — Caddy reverse proxy + automatic TLS
- `setup-cloudflare.txt` — Cloudflare DNS + TLS + edge cache for `/static/*`

The first deploy writes `deploy.env` (SSH, path, service, port, gitignored);
the update prompts read it back — no re-typing.

`make build` / Dockerfile run `scripts/dev assets`: `app.css`/`app.js`/
`favicon.svg` get hashed → `manifest.json`; templates reference hashed names
automatically + `immutable` headers. Dev (`make dev`) always uses plain names.

## systemd deploy (bare-metal Linux)

Ship the binary + `migrations/` + `web/static/` (paths are relative to
the working directory). SQLite lives in `/var/lib/fondasi`.

```sh
# on your machine
make build

# on the server (as root): only the binary + what it reads at runtime
useradd -r -s /usr/sbin/nologin fondasi
mkdir -p /opt/fondasi/web /var/lib/fondasi
cp bin/server /opt/fondasi/
cp -r migrations /opt/fondasi/
cp -r web/static /opt/fondasi/web/
chown -R fondasi:fondasi /opt/fondasi /var/lib/fondasi
cat > /etc/fondasi.env <<'EOF'
PORT=8080
DB_PATH=/var/lib/fondasi/app.db
BASE_URL=https://example.com
APP_ENV=prod
EMAIL_DRIVER=resend
RESEND_API_KEY=re_...
FROM_EMAIL=noreply@example.com
EOF
chown fondasi:fondasi /etc/fondasi.env
chmod 600 /etc/fondasi.env
```

`/etc/systemd/system/fondasi.service`:

```ini
[Unit]
Description=fondasi web app
After=network.target

[Service]
Type=simple
User=fondasi
WorkingDirectory=/opt/fondasi
EnvironmentFile=/etc/fondasi.env
ExecStart=/opt/fondasi/server
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/lib/fondasi

[Install]
WantedBy=multi-user.target
```

```sh
systemctl daemon-reload
systemctl enable --now fondasi
journalctl -u fondasi -f
```

Update = rebuild, copy `server` + `web/static` over, `systemctl restart fondasi`
(migrations run automatically on boot). Put Caddy/Nginx in front for TLS —
required for Secure cookies and CSRF origin check:

```
example.com {
	reverse_proxy 127.0.0.1:8080
}
```
