# First deploy — APP_NAME on systemd (bare VPS)

You don't need to understand servers. Just edit the six placeholders
below, paste this entire file to your AI agent, and answer its questions.
The agent does every step including verification.

Placeholders to replace:

- `APP_NAME` → your app name = repo folder name, lowercase, no spaces
  (e.g. `my-app`). The system user, service, directories, image, and
  container names all derive from this.
- `USER@SERVER_IP` → your SSH login (e.g. root@203.0.113.5)
- `YOUR_USER/YOUR_REPO` → your GitHub repo (e.g. you/my-app)
- `your-domain.com` → your domain (or "none" if no domain yet)
- `/opt/APP_NAME` → where to install on the server (default `/opt/APP_NAME`)
- `APP_PORT` → pick a port (e.g. 8080, 8084, 9090)

Deploy my APP_NAME app on my VPS using systemd (no Docker). Here are
the details:

- SSH: ssh USER@SERVER_IP
- App name: APP_NAME
- GitHub repo: https://github.com/YOUR_USER/YOUR_REPO.git
- Domain: your-domain.com (or "none" if no domain yet)
- Install path: /opt/APP_NAME
- App port: APP_PORT

Steps:
1. SSH into the server.
2. Install only the sqlite3 CLI (`sudo apt install -y sqlite3` —
   backup cron only). Nothing else: the server never builds anything
   (step 5 cross-compiles locally — pure-Go sqlite via modernc, so no
   C toolchain or zig wrappers needed). Also record the server arch
   for cross-compiles: `uname -m` → x86_64 means amd64, aarch64 means
   arm64 (step 14 saves it as DEPLOY_ARCH).
3. Create a system user + directories (SQLite needs a writable dir):
   `useradd -r -s /usr/sbin/nologin APP_NAME`,
   `mkdir -p /opt/APP_NAME/web /var/lib/APP_NAME`,
   `chown -R APP_NAME:APP_NAME /opt/APP_NAME /var/lib/APP_NAME`.
4. Check if the app port is already in use (ss -tlnp | grep APP_PORT).
   If it is, pick the next available port and use that instead.
5. Cross-compile LOCALLY (repo root — never on the server). Pick your OS:
   - macOS / Linux: `go run ./scripts/dev assets` first (regenerates +
     hashes web/static → manifest.json; needs network on first run for
     tailwind/esbuild downloads), then:
     `GOOS=linux GOARCH=<amd64|arm64 from step 2> go build -o /tmp/APP_NAME-server ./cmd/server`
   - Windows (PowerShell, repo root): same, no wrappers needed:
     `$env:GOOS="linux"; $env:GOARCH="<amd64|arm64>"; go run ./scripts/dev assets; go build -o $env:TEMP/APP_NAME-server ./cmd/server`
     (then use that $env:TEMP path as the upload source below).
   No C toolchain needed (modernc sqlite is pure Go). Verify
   `file /tmp/APP_NAME-server` says ELF x86-64 / ARM aarch64
   (macOS/Linux only — skip `file` on Windows), record the hash
   (`md5sum` on macOS/Linux, `Get-FileHash -Algorithm MD5` on Windows),
   AND verify the web set is complete: `web/static/manifest.json`
   exists and every file it maps to exists on disk. If the manifest
   is missing, a dev run wiped it after your assets step — re-run
   `go run ./scripts/dev assets` and check again.
6. Upload + install (server). Upload the binary ALONE first and verify
   its hash server-side immediately (a multi-file scp can silently skip
   the binary while reporting success):
   ```
   scp /tmp/APP_NAME-server <ssh>:/tmp/APP_NAME-server
   ssh <ssh> 'md5sum /tmp/APP_NAME-server'   # must match step 5
   ```
   Then sync the whole dirs (never single files — hashed web assets
   travel as a set: manifest + every `web/static/*.<hash>.*` file;
   syncing one without the other produces 404s):
   - macOS / Linux:
     ```
     rsync -az web/static/ <ssh>:/tmp/APP_NAME-web-static/
     rsync -az web/public/ <ssh>:/tmp/APP_NAME-web-public/
     rsync -az migrations/ <ssh>:/tmp/APP_NAME-migrations/
     ```
   - Windows (PowerShell — no native rsync):
     ```
     scp -r web/static/ <ssh>:/tmp/APP_NAME-web-static/
     scp -r web/public/ <ssh>:/tmp/APP_NAME-web-public/
     scp -r migrations/ <ssh>:/tmp/APP_NAME-migrations/
     ```
   then on the server (stop first — a running binary cannot be
   overwritten — and keep the running binary for instant rollback;
   first deploy: no service/binary exists yet, so append `|| true`
   to the stop and cp-prev lines and continue):
   ```
   sudo systemctl stop APP_NAME
   sudo cp /opt/APP_NAME/server /opt/APP_NAME/server.prev
   sudo cp /tmp/APP_NAME-server /opt/APP_NAME/server
   sudo cp -r /tmp/APP_NAME-web-static/. /opt/APP_NAME/web/static/
   sudo cp -r /tmp/APP_NAME-web-public/. /opt/APP_NAME/web/public/
   sudo cp -r /tmp/APP_NAME-migrations/. /opt/APP_NAME/migrations/
   sudo chown -R APP_NAME:APP_NAME /opt/APP_NAME
   sudo chmod 755 /opt/APP_NAME/server
   sudo rm -rf /tmp/APP_NAME-server /tmp/APP_NAME-web-static /tmp/APP_NAME-web-public /tmp/APP_NAME-migrations
   sudo systemctl start APP_NAME
   ```
   No git clone is kept on the server and no rebuild happens there —
   /opt/APP_NAME holds only runtime artifacts (server binary + web/ +
   migrations/).
7. Write /etc/APP_NAME.env (owner APP_NAME:APP_NAME, mode 600) with:
   - PORT=<the port you chose>
   - DB_PATH=/var/lib/APP_NAME/app.db
   - BASE_URL=https://your-domain.com (or http://SERVER_IP:<port> if no domain)
   - APP_ENV=prod
   - EMAIL_DRIVER + credentials (resend recommended to start; see README).
      Behind Cloudflare/Caddy proxying: TRUST_PROXY=true.
   The app reads env from the environment (no .env autoload), so the
   systemd unit below passes this file in.
8. Create /etc/systemd/system/APP_NAME.service (service name is always
   `APP_NAME` regardless of install path):
   ```
   [Unit]
   Description=APP_NAME web app
   After=network.target
   
   [Service]
   Type=simple
   User=APP_NAME
   WorkingDirectory=/opt/APP_NAME
   EnvironmentFile=/etc/APP_NAME.env
   ExecStart=/opt/APP_NAME/server
   Restart=on-failure
   RestartSec=5
   LimitNOFILE=65536
   NoNewPrivileges=true
   ProtectSystem=strict
   ProtectHome=true
   PrivateTmp=true
   ReadWritePaths=/var/lib/APP_NAME
   
   [Install]
   WantedBy=multi-user.target
   ```
   (WorkingDirectory MUST be /opt/APP_NAME — the app reads ./migrations,
   ./web/static, and ./web/public relative to it. DB writes go to /var/lib/APP_NAME,
   hence ReadWritePaths.)
9. Enable and start: `systemctl daemon-reload && systemctl enable --now APP_NAME`.
10. If the port is not in UFW rules, allow it: sudo ufw allow <port>/tcp.
11. Verify: curl http://localhost:<port>/healthz should return 200, and
    the journal should show "listening" with no errors
    (`journalctl -u APP_NAME -e`).
12. Backups: a daily cron (ALWAYS back *something* up) + one replica
    decision (ask first). Token purge needs NO cron — the app purges
    expired sessions/tokens hourly in-app (boot + every hour).
    a. Ask the user (stop and wait). Litestream replicates SQLite
       continuously: point-in-time recovery with seconds of data loss
       instead of a day. The repo ships the config template
       (`litestream.example.yml`). Options:
       - `none` — dumps only (default for demo, no signup; but the
         backups live and die together with the VPS).
       - `file` — replica on the same server (`file:///var/backups/litestream`).
         No signup, instant local point-in-time recovery, survives DB
         corruption — but NOT disk/VPS loss.
       - `s3` — true offsite (survives VPS loss). Needs endpoint + bucket +
         keys. Cheap options: **R2 (recommended** — free ~10 GB, zero egress
         fees so restores cost nothing, `region: auto`) / **B2** (cheap, small
         free tier) / other S3-compatible (needs its endpoint URL). Wrong fit:
         Wasabi for WAL (90-day minimum-retention billing vs a ~72h retention
         window — you pay for already-deleted segments; it suits static dumps,
         not litestream).
    b. If the answer is `none`: set up the daily cron (this is the ONLY
       safety net). Pick one option and say which in your report.
       Option A (recommended): the repo's snapshot script (VACUUM INTO + gzip
       + prune, S3/R2 hint). No Go on the server — cross-build the tool
       once locally and upload it next to the server binary (step 6):
       `GOOS=linux GOARCH=<arch from step 2> go build -o /tmp/APP_NAME-backup ./scripts/backup`
       (+ upload + `sudo cp` to /opt/APP_NAME/backup + `chown`, exactly like
       the server binary), then:
       ```
       (crontab -l 2>/dev/null; echo '0 3 * * * DB_PATH=/var/lib/APP_NAME/app.db BACKUP_DIR=/var/backups S3_ENDPOINT=${S3_ENDPOINT:-} S3_BUCKET=${S3_BUCKET:-} /opt/APP_NAME/backup >>/var/log/APP_NAME-backup.log 2>&1') | crontab -
       ```
       Keeps BACKUP_KEEP snapshots (default 7). For offsite, set S3_*
       (S3_ENDPOINT/S3_BUCKET, e.g. R2) so the script prints the upload command.
       Option B (no binary): raw sqlite3 `.backup` as before
       (`apt install -y sqlite3` if missing — already done in step 2).
    c. If the answer is `file` or `s3`: NO local daily dumps — litestream
       (step 13) is the safety net. Remember the choice for step 14:
       DEPLOY_LITESTREAM=none/file/s3.
13. Litestream setup — ONLY if step 12 answer was `file` or `s3`
    (skip entirely if `none`).
    a. Install: download the pinned release tarball (linux-amd64 or
       linux-arm64 per `uname -m`) from github.com/benbjohnson/litestream
       releases (check litestream.io for the latest stable; record the
       version in your report). Extract the `litestream` binary to
       /usr/local/bin, `chmod +x`, verify `litestream version`.
    b. Config: follow the repo's `litestream.example.yml` into
       /etc/litestream.yml (owner APP_NAME:APP_NAME, mode 600 — it holds
       secrets):
       - path: /var/lib/APP_NAME/app.db, sync-interval 10s, retention 72h.
       - `file`: one replica `url: file:///var/backups/litestream`
         (`mkdir -p`, chown APP_NAME:APP_NAME).
       - `s3`: one replica `url: s3://<bucket>/app.db` with the endpoint +
         keys from the user's answers (R2:
         https://<account>.r2.cloudflarestorage.com with `region: auto`).
    c. Service /etc/systemd/system/litestream.service:
       ```
       [Unit]
       Description=litestream SQLite replication
       After=network.target APP_NAME.service

       [Service]
       Type=simple
       User=APP_NAME
       ExecStart=/usr/local/bin/litestream replicate -config /etc/litestream.yml
       Restart=on-failure
       RestartSec=5

       [Install]
       WantedBy=multi-user.target
       ```
       Then `systemctl daemon-reload && systemctl enable --now litestream`.
    d. Verify (do not skip): `systemctl is-active litestream` → active;
       `litestream snapshots -config /etc/litestream.yml` must list snapshots
       (if flags differ by version, consult `litestream --help`);
       restore drill: restore to /tmp/litestream-restore-test.db (see
       `litestream restore --help`), confirm
       `sqlite3 /tmp/litestream-restore-test.db 'PRAGMA integrity_check'`
       → ok, then delete the test file. If ANY of this fails, fall back to
       `none` (install the daily cron from step 12b) and say so in the
       report — never leave a half-working replicator behind.
14. Save these five lines to a file called `deploy.env` in my local
    project root (NOT on the server) and add it to .gitignore.
    Use the actual values from above (not the placeholders):
    ```
    DEPLOY_SSH=<the USER@SERVER_IP from above>
    DEPLOY_PATH=<the install path from above>
    DEPLOY_SERVICE=APP_NAME
    DEPLOY_PORT=<the port you chose in step 4>
    DEPLOY_LITESTREAM=<none|file|s3 from step 12>
    DEPLOY_ARCH=<amd64|arm64 from step 2 — updates reuse it for GOARCH>
    ```
15. Tell me the status, the port used, the backup setup (none + daily dumps,
    or litestream file/s3 + snapshots verified), and any issues.

> After the agent finishes, your app is live on the chosen port.
> For HTTPS, paste the setup-caddy.md prompt.
