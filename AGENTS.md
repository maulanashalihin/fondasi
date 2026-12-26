# AGENTS.md

Guidelines for AI coding agents working on this repository.

## Stack

- **Go >= 1.23** — `chi` router (stdlib-compatible), `modernc.org/sqlite` (pure Go, no CGO).
- **templ + HTMX + Alpine.js** — type-safe server templates, hypermedia partials, tiny client interactivity. Generated `*_templ.go` is committed (CI fails if stale — always regenerate via `make gen` after editing `.templ`); tool versions pinned in `scripts/dev` (templ v0.3.1118, sqlc v1.31.1).
- **sqlc + goose** — schema in `schema.sql`, queries in `queries/*.sql` → `internal/db/gen` (generated; CI fails if it's stale or hand-edited — always regenerate via `make gen`); migrations in `migrations/`.
- **argon2id** (`x/crypto/argon2`) for passwords; DB sessions + HttpOnly cookies.

## Layout

```
cmd/server/main.go        # entry: chi, middleware order, routes + jobs.Start worker
internal/config/          # env config + Problems()/FormatProblems() table on boot fail
internal/db/              # open (read pool, auto-sized) + OpenWriter (single writer) + migrate + Logged slow-query wrapper + Prepared statement cache + GroupWriter (batched INSERTs); gen/ = sqlc output (never edit by hand)
internal/auth/            # argon2id hash/verify, sessions + reset tokens, csrf ctx, User{Role,IsAdmin}
internal/flash/           # read-once flash cookie across redirects
internal/mail/            # drivers: log | smtp | resend | cloudflare
internal/validate/        # form shape: Errors, Required/IsEmail/MinLen, Register/Login/Todo/Note
internal/jobs/            # async mail queue (SQLite jobs table, Start poller, RunOnce)
internal/assets/          # prod hash manifest (Path/File/Immutable), plain fallback in dev
internal/middleware/      # LoadUser, RequireAuth, RequireRole(admin), Recoverer, Security, CacheStatic, CachePublic, RateLimit (+TrustProxy via RealIP: CF-Connecting-IP > XFF, only when TRUST_PROXY=true), RequestID+AccessLog
internal/handler/         # one file per domain: auth, todos, errors + extras_test (health JSON, JSON API, remember, role, FTS)
migrations/               # goose, format: -- +goose Up / -- +goose Down (triggers need StatementBegin/End)
queries/                  # sqlc queries (FTS uses raw SQL: sqlc can't parse MATCH)
schema.sql                # sqlc source schema
web/templates/            # *.templ: layout (guest bare chrome + authed Dulak-style sidebar shell), components (Field/FieldVal/TopError/ErrorFragment), auth, profile, todos, errors
web/assets/               # SOURCE: input.css (beUI token layer + app CSS, see .agents/skills/beui-fondasi), app.js (esbuild-Go entry, ESM ok), favicon.svg, package.json (npm deps, optional) + vendor/ (single-file libs)
web/static/               # build OUTPUT (gitignored except .gitkeep): hashed JS/CSS + manifest.json; served as /static (immutable; from memory in prod, disk in dev) — never place hand files here
web/public/               # hand-placed images (og-image, thumbnails — committed, served as-is, no build step); reference via `/public/<name>` for 1-day shared cache
scripts/dev/              # Go dev lifecycle manager (below)
scripts/backup/           # VACUUM INTO snapshot + prune + S3 hint; litestream.example.yml for replication
```

## Dev server

AI agents use the lifecycle manager (`scripts/dev`, pure Go — runs on
Mac/Linux/Windows without bash/make: `go run ./scripts/dev background`),
not raw `go run ./cmd/server`.
Human developers use `make dev` (foreground) — agents use `make dev-bg`
(or `go run ./scripts/dev background` without make).

- **Start:** `make dev-bg` — air runs detached, lock `.fondasi/dev.json` (pid, port, url). Wait for "Server ready" before testing. First start may take a while (one-time air install) — do not interrupt.
- **Status:** `make dev-status`. **Logs:** `make dev-logs` (`LOGS_FOLLOW=1` = tail).
- **Stop:** `make dev-stop` — graceful SIGTERM, fallback kill, lock removed. **Restart:** `make dev-restart`. **Fresh DB:** `make dev-reset` (stop, delete local SQLite files, start — migrations re-run).
- **DO NOT restart manually after editing `*.go`/`*.templ`/`*.sql`/`*.css`/`*.js`/`*.svg`** — air auto-rebuilds + restarts. Wait 2-3 seconds, then `make dev-status` to confirm.
- **Smoke test:** `make dev-test` — 5-step live check (anon home → register → nav → login → todos) against the running server.
- **Manual restart ONLY when:** (1) server crash/hang, (2) `.env`/env changed (env is read at startup), (3) files outside watch scope changed (`sqlc.yaml`, `.air.toml`, `Dockerfile`).
- **DO NOT run both at once** — `dev-bg` refuses when the port is taken by a human server, and `make dev` refuses when the agent server is up (same guard, reversed). If the user already started a server: don't stop/restart/start a second one. Detect via `make dev-status` or ask the user for the port.

## Auth flows (do not break)

- Register/login/logout: `fondasi_session` cookie, renewed on every login.
  Set `Secure` only when actually served over TLS (direct or behind a
  proxy sending `X-Forwarded-Proto: https`) — same rule as the CSRF
  origin check. Never force `Secure: true` blindly in prod.
- Email verification (on by default, `REQUIRE_EMAIL_VERIFICATION=false` to skip): register creates an unverified user + emailed token link (`/verify?token=`, 24h, single-use); login is blocked until verified. Resend via `/verify-resend` (always succeeds — anti-enumeration).
- Forgot: always replies success (anti-enumeration), SHA256 token in DB, 1h expiry, single-use. Sent via `internal/mail` per `EMAIL_DRIVER`.
- Nav (`Layout`) renders differently for logged-in users — `Home` MUST use `middleware.UserFrom`, never raw `r.Context().Value("user")` (had a bug once: always anon).

## Forms, CSRF, flash (required for every new page)

- Every `method=POST` `<form>` MUST include `@CSRFField()` (nosurf is on except `APP_ENV=dev`; without it → 400). Header-based `hx-post` buttons without a form are covered by the `X-CSRF-Token` meta+script — don't add anything manually.
- Validation lives in `internal/validate/` (`Errors map[string]string`, `Required/IsEmail/MinLen/MaxLen`, `Register/LoginFormat/PasswordChange/Todo/Note`). Handlers validate shape first, then DB. Auth pages use `values map[string]string + errs map[string]string + top string` so input is preserved and errors show per-field via `@FieldVal` + `@TopError` (see `web/templates/auth.templ`). HTMX failures return `200 + @ErrorFragment(msg)`, never a bare 4xx (htmx ignores 4xx silently).
- `Layout(title, desc, user, extraHead)`: new pages fill in `desc` (meta description) + `middleware.UserFrom(r)`; `extraHead` is `nil` unless the page needs extra head content.
- Read-once messages: `flash.Set(w, "success"|"error"|"info", msg)` BEFORE redirect; rendered automatically via `FlashBanner` in Layout. Never pass messages via query params.

## HTMX vs Alpine (decision rule)

- **HTMX (default):** anything needing the server — form submits,
  DB search/filter, pagination (`?page=N`), toggles/deletes, partial
  loads (`TodoList`), polling. Rule of thumb: *touches the database
  or needs fresh HTML from the server → HTMX.*
- **Alpine.js (sprinkles only):** purely local UI state with no
  round-trip — dropdowns, modals, tabs, show/hide, dismissible alerts,
  confirm dialogs, character counters. Rule: *no server data + nothing
  to persist → Alpine.*
- **Never:** render lists from client-side JSON fetch (duplicates templ —
  use HTMX partials), client-side routing, or business logic /
  security-relevant validation in Alpine (validate server-side; Alpine
  is progressive enhancement only).

## Rendering rule (full page vs partial)

- **GET navigation always full-renders** (layout + body): search,
  pagination, edit pages, and every direct URL visit. URLs must work
  standalone — shareable, refresh-safe, no-JS.
- **Live updates swap partials:** `hx-get` / `hx-post` + server checks
  the `HX-Request` header → renders the `*List` template only, else the
  full page. Same handler serves both — never a separate JSON endpoint.
- **State in the URL stays in the URL:** interactive filters use
  `hx-push-url="true"` so back-button/bookmark keep working.
- **Forms keep `method` + `action`** (plain-POST fallback). htmx is an
  enhancement, not the only path.
- **Empty states live in the partial** (`NoteList`), not the page shell —
  otherwise an hx swap wipes the message and shows a blank list.

## Design judgment (follow the template)

The initial shell layout (`web/templates/layout.templ`) defines the language.
New work must speak it:

- The visual language is beUI's token layer in `web/assets/input.css`
  (semantic tokens — `bg-background`, `text-foreground`, `border-border`,
  `bg-card`, `bg-primary`, `text-muted-foreground`, `text-destructive`,
  `bg-success`…). Use tokens only: never `gray-*`/`red-*`/`green-*` palette
  classes or `dark:` variants for themed surfaces (tokens flip under
  `.dark`; sole exception is the `dark:hidden`/`dark:block` theme-icon swap).
  Read `.agents/skills/beui-fondasi/SKILL.md` before building or editing UI
  or porting a be-ui component — and stay server-rendered HTML
  (templ + Alpine/HTMX), never a client component framework.

- If the current default is already consistent with it, keep it. Don't
  redesign for its own sake.
- Only exception: the user brings a new layout template — then follow
  that template instead.
- Whatever you make must look like it belongs to the existing shell:
  light, clean, subtle borders, black primary buttons, no foreign objects.
- Prove it in the browser (light + dark + 360px) before calling it done.

## UX bar (must feel like a React app)

SSR + htmx/Alpine is an implementation choice, not a UX excuse. Every
page the agent generates MUST meet this bar:

- **In-place response.** Mutations and filters (create/toggle/delete/live
  search) swap only the affected region — never a full reload.
  Navigational state (pagination `?page=`, edit pages) may full-render
  since the URL itself changes.
- **Focus never stolen.** Live regions re-render around the focused input,
  never the input itself. Test by typing in search while results update.
- **Loading is visible.** Any action that can take >~300ms gets an
  `hx-indicator` element; the `.htmx-indicator` CSS hook already exists in
  `web/assets/input.css`. No silent dead clicks.
- **Errors surface.** htmx swaps only 2xx — a 4xx/5xx leaves the UI
  unchanged and silent. Validate early (HTML `required`), and for server
  failures return a swappable error fragment, never a bare status.
- **Every control has hover, focus-visible, active, and disabled states.**
- **No emojis in UI.** No 🎉 ✅ ⚠️ in pages, buttons, flash messages, or
  empty states — it reads as AI slop. Geometric glyphs (✓ ↩ × →) are fine
  when they function as icons.

## UI definition of done (no "asal jadi")

- Every interactive element MUST be clicked/toggled in a real browser
  (mobile 360px + desktop) before the work is called done — dropdowns,
  toggles, deletes, pagination, validation messages. Snapshots don't count.
- Console MUST be zero-error — check it in a real browser per the
  global browser ladder. A blocked CDN (wrong SRI, CSP) silently kills
  all JS behavior.
- Every control needs visible verified states: default, hover, focus,
  active, disabled, and empty. Screenshot the states, don't assume.
- Core flows (register/login/logout) MUST work with JS disabled.
  Enhanced flows fail safe: no dead buttons, no invisible content when
  JS/CDN fails (`x-cloak` for Alpine-gated UI).

## Testing
- `go test ./...` must be green + `go vet ./...` clean before finishing.
- Auth E2E `TestAuthFlow` (register→unverified-block→verify→login→
  todos CRUD→logout→wrong-password→forgot→reset + session revoke +
  validation errors + 404), prod CSRF `TestProdCSRF`, verify resend
  `TestVerifyResend` (incl. disabled mode), token purge
  `TestPurgeExpired`, notes CRUD+search `TestNotesOps` (FTS5 + instr fallback),
  `TestFTS` (query builder), `TestHealthJSON` (status+queue_depth), `TestJSONAPI` +
  `TestJSONMutations` (ENABLE_JSON_API list + create/validation),
  `TestRememberMe` (24h vs 90d expiry), `TestRequireRole` + `TestAdminPage`
  (user 403/admin 200 + stats), `TestEventsStream` (SSE headers + first event),
  jobs `TestEnqueueAndRun` + poison-drop, `TestVacuumIntoAndGzip` (backup),
  security headers +
  request-ID echo + `security.txt` in `routes_test.go`,
  flash roundtrip, asset manifest, rate limit, config validation,
  argon2id.
- Tests use a temp-file DB (`t.TempDir()`), not `:memory:` (each connection
  gets its own memory; file + WAL behaves like prod). Static dir is also
  temp via `App.StaticDir` (Go's FileServer 404 strips Cache-Control, so
  header tests need a real file).
- `Router()` in `internal/handler/routes.go` is shared by main and tests —
  new routes/middleware are automatically covered, no drift possible.
  Router has two groups: `machine` (`/healthz`, `/static`, `/favicon.ico`,
  `/.well-known/*` — no HTML, minimal security headers, NO LoadUser/flash)
  vs `html` (everything else, full stack). New HTML pages go in `html` (and
  the 404 fallback keeps the full stack via explicit wrapping); only add to
  `machine` what renders no HTML and needs no session.
- New features MUST add tests following the `newTestApp` pattern (see
  `TestTodosOps`): register → act → assert DB/response. Performance-path
  components (`db.Prepared`, `db.GroupWriter`, static cache) have pinning
  tests (`internal/db/perf_test.go`, `handler/staticcache_test.go`) —
  extend those when changing their semantics.

## Adding a feature (example: Posts)

Same 6 steps every time. Example: CRUD posts.

1. **DB**: `migrations/NNNNN_posts.sql` (Up + Down), add table to
   `schema.sql`, queries in `queries/posts.sql`, then `make gen`.
2. **Handlers**: `internal/handler/posts.go` — handler funcs ONLY,
   no route registration. Reads use `app.Q`, writes (INSERT/UPDATE/DELETE,
   incl. transactions via `app.WDB.BeginTx`) use `app.WQ` (single writer —
   never the read pool, or N connections fight over one SQLite write lock).
   Follow the Performance patterns section below rather than inventing
   per-feature DB plumbing (prepared cache is automatic; hot single-row
   INSERTs go through the group writer).
   Expired sessions: `GetUserByToken` is read-only; delete via `WQ`.
3. **Routes**: add ~5 lines inline in `internal/handler/routes.go`
   (the single registry — never create per-file Register funcs, never
   register elsewhere). One URL namespace per file.
4. **Templates**: `web/templates/posts.templ`. New pages use
   `Layout(title, desc, middleware.UserFrom(r), nil)`; every POST form
   gets `@CSRFField()`.
5. **Tests**: `internal/handler/posts_test.go` using the harness in
   `handler_test.go` (`newTestApp` + `postForm`/`get`), pattern:
   register → act → assert DB + response (see `TestTodosOps`).
6. **Verify**: `go vet ./...`, `go test ./...`, manual check on dev
   server (air auto-reloads — just wait 2-3s and refresh). Performance
   changes get A/B benched first: boot release with `ENABLE_BENCH=true`,
   seed user id 1, `wrk` read + write on `/bench/notes` — numbers
   before/after, no guessing.

## Performance patterns (follow when extending features)

Integrated Dec 2026 (research write-up:
https://fondasi.dev/guides/en/fondasi-go-performance-rewrite). Same stack
(chi/modernc/templ/sqlc, no new deps) — the wins are patterns, not
framework swaps. Measured same-day before→after on the real binary:
writes 5.6k→49.0k inserts/s (count-verified), bench-read 77k→88k rps,
static 81k→106k rps; healthz/home/login unchanged (their paths were
not touched).

- **Reads via `app.Q` are performance-ready.** `main` wires
  `db.WithPrepared` (one cached `*sql.Stmt` per SQL text) under the
  slow-log wrapper for Q/WQ/jobs/purges — new sqlc queries get statement
  caching for free. Don't create parallel `*sql.DB` handles or prepare
  per request by hand. The cache assumes the static per-binary schema
  (prepared lazily, after boot migrations).
- **Writes via `app.WQ` by default** (single-writer pool): updates,
  deletes, multi-statement transactions. **Hot single-row INSERTs**
  (create-style endpoints) go through the group-commit writer instead —
  follow `createNote`/`createTodo` (`handler/groupwrite.go`, with the
  nil-GW fallback to `WQ` that tests rely on; SQL consts in
  `db/groupwriter.go` mirror the sqlc query minus RETURNING, id from
  LastInsertId). Replies arrive only after COMMIT, so read-your-writes
  holds on the read pool. Never pin the writer connection idle (it
  starves direct `WQ` writes — the loop acquires per batch).
- **Static assets:** pipeline unchanged (`make assets` → hashed +
  manifest). Prod serves bytes from memory (`staticcache.go`, 64MiB
  cap); dev serves disk. Don't add per-request Stat/ServeFile handlers
  for hashed assets; `/public` intentionally stays on disk.
- **Don't re-litigate measured non-issues.** modernc vs CGO sqlite is a
  wash after prepared+group (prototype: 114k vs 109k writes/s) — keep
  modernc's no-CGO deploy. slog access log + RequestID rand cost only
  ~5–10% with stdout discarded. Switching driver/router for speed
  needs new measurements (step-6 `wrk` protocol), not vibes.
- **HTML pages are templ-bound** (home 20.2KB ≈49k rps; 100-row todos
  ≈22k): keep per-request DB work in page handlers minimal (counts
  only when logged in, as `Home` does) — every extra query in a page
  handler is page cost. Pooled-buffer templ rendering is NOT yet the
  standard; measure before adopting.
- Touching read/write/static paths → A/B with the step-6 `wrk`
  protocol (before/after, count-verified writes) and update the
  benchmarks page if the shipped binary's numbers move.

## File splitting rules

- `internal/handler/`: one file per domain (`auth.go`, `todos.go`,
  `errors.go`). Split past ±300 lines.
- `web/templates/`: one file per domain + `components.templ` for shared
  pieces (Field/Button/Flash/EmptyState/Pagination). Full page vs partial:
  distinct suffixes (`Todos` vs `TodoList`), never generic `List`.
- CSS/JS: source lives only in `web/assets/`; `web/static/` is build
  output — never edit by hand. `app.js` is the esbuild-Go entry (Go API,
  no Node needed at runtime): relative `import` resolves + minifies to
  `web/static/app.js`. npm is opt-in: one-time `npm install` in
  `web/assets/` (`package.json` + lockfile committed, `node_modules/`
  gitignored). Bare npm imports fail without it — `scripts/dev` then
  prints the hint and falls back to copy so dev never blocks. Rule of
  thumb: single-file lib → drop it under `web/assets/vendor/` and import
  relatively; dependency graph (editor, charts, …) → `npm install` it.
  No Node on the server, no Dockerfile change (static outputs are
  generated at build time). `theme.js` is copied plain (sync pre-paint, no defer) and
  drives the `#theme-toggle` button (`localStorage fondasi-theme`, else OS).
  air rebuilds automatically (pre_cmd
  `generate`); `make gen` is only for non-watcher flows.
- Production assets: `go run ./scripts/dev assets` (used by `make build` +
  Dockerfile) hashes `app.css`/`app.js`/`theme.js`/`favicon.svg` → `manifest.json`;
  templates use `assets.Path()` so output is plain (dev) or hashed (prod).
  `web/static/*` is build output — don't commit it. Cache: hashed files
  immutable 1yr; `/public` images 1-day shared cache (browser + edge HIT);
  misses are always no-store (a hashed-URL 404 must never be cached).
  Prod serving is from the in-memory cache (`staticcache.go`); dev falls
  back to disk — keep both paths working (see Performance patterns).
- Scaffolder `scripts/new` mirrors this layout: if you add a new
  gitignored build-output dir or repo-only file (docs site, local data),
  add it to the strip list in `scripts/new/main.go` so scaffolds stay clean.
