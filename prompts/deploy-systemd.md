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
2. Install the Go toolchain from the official tarball (match the `go`
   directive in the repo's go.mod; pick linux-amd64 or linux-arm64 per
   `uname -m`). Distro packages (`apt install golang-go`) usually lag —
   prefer the tarball in /usr/local/go.
3. Create a system user + directories (SQLite needs a writable dir):
   `useradd -r -s /usr/sbin/nologin APP_NAME`,
   `mkdir -p /opt/APP_NAME/web /var/lib/APP_NAME`,
   `chown -R APP_NAME:APP_NAME /opt/APP_NAME /var/lib/APP_NAME`.
4. Check if the app port is already in use (ss -tlnp | grep APP_PORT).
   If it is, pick the next available port and use that instead.
5. Clone the repo to the install path, then build the binary AND the
   hashed frontend assets (one command does templ + sqlc + tailwind +
   hashed manifest; needs network on first run for tool downloads):
   `go run ./scripts/dev assets && go build -o /opt/APP_NAME/server ./cmd/server`
   (run the build as your own user or root — NOT as the APP_NAME user).
6. Copy runtime files into place:
   `cp -r migrations /opt/APP_NAME/` and
   `cp -r web/static /opt/APP_NAME/web/ && cp -r web/public /opt/APP_NAME/web/`, then
   `chown -R APP_NAME:APP_NAME /opt/APP_NAME`.
7. Write /etc/APP_NAME.env (owner APP_NAME:APP_NAME, mode 600) with:
   - PORT=<the port you chose>
   - DB_PATH=/var/lib/APP_NAME/app.db
   - BASE_URL=https://your-domain.com (or http://SERVER_IP:<port> if no domain)
   - APP_ENV=prod
   - EMAIL_DRIVER + credentials (resend recommended to start; see README).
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
    decision (ask first).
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
       + prune, S3/R2 hint). Needs Go on the server (already there from build):
       ```
       (crontab -l 2>/dev/null; echo '0 3 * * * cd <the install path from above> && DB_PATH=/var/lib/APP_NAME/app.db BACKUP_DIR=/var/backups S3_ENDPOINT=${S3_ENDPOINT:-} S3_BUCKET=${S3_BUCKET:-} go run ./scripts/backup >>/var/log/APP_NAME-backup.log 2>&1') | crontab -
       ```
       Keeps BACKUP_KEEP snapshots (default 7). For offsite, set S3_*
       (S3_ENDPOINT/S3_BUCKET, e.g. R2) so the script prints the upload command.
       Option B (no Go): raw sqlite3 `.backup` as before
       (`apt install -y sqlite3` if missing).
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
    ```
15. Tell me the status, the port used, the backup setup (none + daily dumps,
    or litestream file/s3 + snapshots verified), and any issues.

> After the agent finishes, your app is live on the chosen port.
> For HTTPS, paste the setup-caddy.md prompt.
