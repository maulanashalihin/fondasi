# Routine update — APP_NAME on systemd

No editing needed. The first deploy created deploy.env in your
project root (SSH address, server path, service, port, litestream mode).
Paste this to your AI agent each time you push new code.

APP_NAME in the commands below = your app name (last segment of
DEPLOY_PATH, same as DEPLOY_SERVICE).

Read deploy.env, then update the app: SSH in, verify the service is
currently active (`systemctl is-active DEPLOY_SERVICE`) and check
DEPLOY_LITESTREAM (none/file/s3) to know whether litestream should be
running too. Then verify `git status --short`
in DEPLOY_PATH is empty (stop and report if not), record the active
commit (`git rev-parse --short HEAD`) for rollback, and `git fetch`.
Then check whether this deploy ships migrations and remember it for
step 1: `git diff --name-only HEAD FETCH_HEAD -- migrations/`
(non-empty = backup needed).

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
2. `git pull`. Then STOP the service first — a running binary cannot be
   overwritten ("text file busy") — and keep the running binary for
   instant rollback BEFORE rebuilding over it:
   `sudo systemctl stop DEPLOY_SERVICE && sudo cp /opt/APP_NAME/server /opt/APP_NAME/server.prev`.
   Then rebuild binary + assets (same user as first deploy):
   `go run ./scripts/dev assets && go build -o /opt/APP_NAME/server ./cmd/server`,
   then `cp -r web/static/. /opt/APP_NAME/web/static/ && cp -r web/public/. /opt/APP_NAME/web/public/` and
   `chown -R APP_NAME:APP_NAME /opt/APP_NAME`.
3. Start the service: `sudo systemctl start DEPLOY_SERVICE` (start, not
   restart — it is already stopped from step 2; litestream, if any, keeps
   running throughout: it only tails the WAL, so a brief app stop is
   harmless — never stop, disable, or remove it during an update).
4. Poll http://localhost:$DEPLOY_PORT/healthz until 200 (not a single
   shot), then spot-check `/` (200) and one logged-in page if you have
   credentials — at minimum confirm the login page renders. If
   DEPLOY_LITESTREAM (deploy.env) is file/s3: `systemctl is-active litestream`
   must be active too.
5. Rollback (if 4 fails): instant first —
   `sudo cp /opt/APP_NAME/server.prev /opt/APP_NAME/server &&
   sudo systemctl start DEPLOY_SERVICE`, re-verify. If that is not enough
   (DB suspect): stop, restore the newest pre-update backup over the DB
   path, start. Slowest fallback: `git checkout <commit from pre-flight>`,
   rebuild + copy + start as in steps 2–3. If the backup is also bad AND
   litestream exists, restore from the replica instead (`litestream restore`
   to the DB path while the app is stopped — see
   `litestream restore --help`). Report which restore source was used.
