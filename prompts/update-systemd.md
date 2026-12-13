# Routine update — APP_NAME on systemd

No editing needed. The first deploy created deploy.env in your
project root (SSH address, server path, service, port, litestream mode).
Paste this to your AI agent each time you push new code.

APP_NAME in the commands below = your app name (last segment of
DEPLOY_PATH, same as DEPLOY_SERVICE).

Read deploy.env, then update the app: SSH in, verify the service is
currently active (`systemctl is-active DEPLOY_SERVICE`) and check
DEPLOY_LITESTREAM (none/file/s3) to know whether litestream should be
running too. All git checks below run LOCALLY in your repo root (no git
clone is kept on the server): verify `git status --short` is empty
(stop and report if not), record the active commit
(`git rev-parse --short HEAD`) for rollback, and `git fetch`. Then check
whether this deploy ships migrations and remember it for step 1:
`git diff --name-only HEAD FETCH_HEAD -- migrations/`
(non-empty = backup needed). DEPLOY_ARCH (deploy.env) tells the local
build which GOARCH to use.

Key facts (learned the hard way — do not improvise around these):
- The binary on the server is a LOCAL cross-compile product, NOT a
  server build. Never `go build` on the server (no toolchain there,
  no build cache bloat, no waiting on a small VPS). Pure-Go sqlite
  (modernc) means `GOOS=linux GOARCH=<arch> go build` just works —
  no C toolchain or wrappers needed.
- A running binary cannot be overwritten ("Text file busy"): STOP the
  service BEFORE `cp`, START after. `restart` is not enough.
- `/opt/APP_NAME` holds only runtime artifacts (binary + `web/` +
  `migrations/`), all synced from local. No git clone is kept on the
  server, so there is nothing to pull — but migrations/ must be synced
  too when they change.
- Hashed web assets travel as a SET: `manifest.json` + every
  `web/static/*.<hash>.*` file. Syncing the manifest without its files
  (or vice versa) produces 404s on hashed URLs — and a hashed-URL 404
  used to be cached by the edge for a year (poison-404; the app now
  sends no-store on misses, but the edge may still hold old entries).
  NEVER cherry-pick individual static files. Always sync the whole
  `web/static/` dir.
- Running the dev server (or generate) DELETES
  `web/static/manifest.json` + all hashed files (dev = plain names).
  So the assets step must be the LAST local step before upload. If you
  run dev/test/generate after it, re-run assets and re-verify the
  manifest exists before uploading.
- Templates and sqlc output are committed-generated (`*_templ.go`,
  `internal/db/gen/`): run `make gen` locally after editing
  `*.templ` / `queries/*.sql` and commit the results before pushing
  (CI fails on stale generated code). The assets step regenerates
  anyway, but a push with stale generated files is a broken tree,
  not a deploy shortcut.
- Litestream (if set up at deploy — see DEPLOY_LITESTREAM in deploy.env):
  it tails the WAL, so a brief app stop during update is harmless. Never
  stop, disable, or remove it during an update; just verify it is still
  active in step 4.
- Windows locals: `$env:GOOS="linux"; $env:GOARCH="<arch>"` instead of
  `GOOS=linux GOARCH=<arch>`, `Get-FileHash -Algorithm MD5` instead of
  `md5sum`, and `scp -r` instead of `rsync` (skip `file` on Windows).

1. Backup — ONLY if the check above shows `migrations/*.sql` changes;
   code-only deploys skip this entirely. If sqlite3 is missing on the
   server, say so and skip (backups then depend on filesystem snapshots):
   `DB=$(sudo grep ^DB_PATH= /etc/APP_NAME.env | cut -d= -f2)` (usually
   /var/lib/APP_NAME/app.db — sudo because the env file is mode 600),
   then `sudo mkdir -p /var/backups &&
   sudo sqlite3 "$DB" ".backup /var/backups/APP_NAME-pre-$(date +%F-%H%M).db"`.
   Rotate: keep max 3 dumps, delete the oldest in the same cycle:
   `ls -1t /var/backups/APP_NAME-pre-* | tail -n +4 | while IFS= read -r f; do rm -f "$f"; done`
   (newest 3 survive; names are date-stamped so no spaces to worry about).
   The app sets a 5s busy timeout, so a live backup is safe.
2. Cross-compile LOCALLY (repo root). `go run ./scripts/dev assets`
   first (regenerates + hashes web/static → manifest.json), then:
   `GOOS=linux GOARCH=<DEPLOY_ARCH from deploy.env> go build -o /tmp/APP_NAME-server ./cmd/server`
   (Windows PowerShell: `$env:GOOS="linux"; $env:GOARCH="<arch>"`, output
   to $env:TEMP). Verify `file /tmp/APP_NAME-server` says ELF
   (skip on Windows), record the hash (`md5sum` /
   `Get-FileHash -Algorithm MD5`), AND verify the web set is complete:
   `web/static/manifest.json` exists and every file it maps to exists
   on disk. If the manifest is missing, a dev run wiped it after your
   assets step — re-run assets and check again.
   From here on: NO more dev/test/generate until after the upload.
3. Upload + install (server). Upload the binary ALONE first and verify
   its hash server-side immediately:
   ```
   scp /tmp/APP_NAME-server <ssh>:/tmp/APP_NAME-server
   ssh <ssh> 'md5sum /tmp/APP_NAME-server'   # must match step 2
   ```
   Then sync the whole dirs (never single files):
   - macOS / Linux:
     ```
     rsync -az web/static/ <ssh>:/tmp/APP_NAME-web-static/
     rsync -az web/public/ <ssh>:/tmp/APP_NAME-web-public/
     rsync -az migrations/ <ssh>:/tmp/APP_NAME-migrations/
     ```
   - Windows (PowerShell): same three with `scp -r` instead of rsync.
   then on the server (stop first, and keep the running binary for
   instant rollback BEFORE overwriting it):
   ```
   sudo systemctl stop DEPLOY_SERVICE
   sudo cp /opt/APP_NAME/server /opt/APP_NAME/server.prev
   sudo cp /tmp/APP_NAME-server /opt/APP_NAME/server
   sudo cp -r /tmp/APP_NAME-web-static/. /opt/APP_NAME/web/static/
   sudo cp -r /tmp/APP_NAME-web-public/. /opt/APP_NAME/web/public/
   sudo cp -r /tmp/APP_NAME-migrations/. /opt/APP_NAME/migrations/
   sudo chown -R APP_NAME:APP_NAME /opt/APP_NAME
   sudo chmod 755 /opt/APP_NAME/server
   sudo rm -rf /tmp/APP_NAME-server /tmp/APP_NAME-web-static /tmp/APP_NAME-web-public /tmp/APP_NAME-migrations
   sudo systemctl start DEPLOY_SERVICE
   ```
   No rebuild on the server, no toolchain needed there. (Litestream, if
   any, keeps running throughout: it only tails the WAL, so a brief app
   stop is harmless — never stop, disable, or remove it during an update.)
4. Wait 5s, verify:
   - `systemctl is-active DEPLOY_SERVICE` → active
   - hash of `/opt/APP_NAME/server` matches the local hash from
     step 2 (`md5sum` / `Get-FileHash`)
   - if litestream was set up at deploy: `systemctl is-active litestream`
     → active
   - Poll http://localhost:$DEPLOY_PORT/healthz until 200 (not a single
     shot), then spot-check `/` (200) and one logged-in page if you have
     credentials (e.g. `/todos`, `/profile`) — at minimum confirm the
      login page renders with the app logo and no broken assets.
   - HASHED-ASSET CHECK (catches an incomplete web sync — do not skip):
     fetch the homepage HTML through Cloudflare, extract every
     `/static/*.<hash>.*` URL, and curl each one: all must be 200.
     Any 404 here means the web sync missed files — re-sync step 3
     (rsync / scp -r), then check whether the edge cached the 404 (origin
     `curl http://127.0.0.1/<url>` → 200 but public still 404 =
     stale edge entry → purge those URLs in Cloudflare dashboard →
     Caching → Purge Cache → Custom Purge).
5. Rollback (if 4 fails): instant first —
   `sudo cp /opt/APP_NAME/server.prev /opt/APP_NAME/server &&
   sudo systemctl start DEPLOY_SERVICE`, re-verify. If that is not enough
   (DB suspect): stop, restore the newest pre-update backup over the DB
   path, start. Slowest fallback: check out the recorded commit in a
   clean local worktree, cross-build + re-upload + start as in steps
   2–3 (there is no git on the server to check out). If the backup is also bad AND
   litestream exists, restore from the replica instead (`litestream restore`
   to the DB path while the app is stopped — see
   `litestream restore --help`). Report which restore source was used.
6. Tell me the local commit hash, the matching hashes, health check
   results, hashed-asset check results, and backup kept.
