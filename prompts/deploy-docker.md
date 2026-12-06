# First deploy — APP_NAME on Docker (single container, no compose file needed)

You don't need to understand Docker. Just edit the six placeholders
below, paste this entire file to your AI agent, and answer its questions.
The agent does every step including verification.

Placeholders to replace:

- `APP_NAME` → your app name = repo folder name, lowercase, no spaces
  (e.g. `my-app`). The system user, service, directories, image, and
  container names all derive from this.
- `USER@SERVER_IP` → your SSH login (e.g. root@203.0.113.5)
- `YOUR_USER/YOUR_REPO` → your GitHub repo (e.g. you/my-app)
- `your-domain.com` → your domain (or "none" if no domain yet)
- `/opt/APP_NAME` → where to clone on the server (default `/opt/APP_NAME`)
- `APP_PORT` → pick a port (e.g. 8080, 8084, 9090)

Layout: the repo is cloned to the install path; the SQLite file lives
on the host at /var/lib/APP_NAME/app.db, bind-mounted to /data/app.db
(same path as a systemd install — one mental model; the container runs
as non-root, so the host dir must be owned by UID 65532).
No .env file needed — config goes in as -e flags (see step 6).

Deploy my APP_NAME app on my VPS using Docker. Here are the details:

- SSH: ssh USER@SERVER_IP
- App name: APP_NAME
- GitHub repo: https://github.com/YOUR_USER/YOUR_REPO.git
- Domain: your-domain.com (or "none" if no domain yet)
- Install path: /opt/APP_NAME
- App port: APP_PORT

Steps:
1. SSH into the server.
2. Install Docker if not already installed (docker --version).
3. Check if the app port is already in use (ss -tlnp | grep APP_PORT).
   If it is, pick the next available port and use that instead.
4. Clone the repo to the install path. Create the data dir and give
   it to the container user (the image runs as non-root UID 65532):
   `mkdir -p /var/lib/APP_NAME && chown -R 65532:65532 /var/lib/APP_NAME`.
5. Build the image: `docker build -t APP_NAME:latest .`
   (single-stage asset build + binary happen inside; needs network).
6. Run it (replace the email vars with yours; resend recommended):
   ```
   docker run -d --name APP_NAME-app --restart unless-stopped \
     -p APP_PORT:8080 \
     -e APP_ENV=prod -e BASE_URL=https://your-domain.com \
     -e EMAIL_DRIVER=resend -e RESEND_API_KEY=re_... \
     -e FROM_EMAIL=noreply@your-domain.com \
     -e DB_PATH=/data/app.db \
     -e TRUST_PROXY=true \
     -v /var/lib/APP_NAME:/data \
     APP_NAME:latest
   ```
   (If no domain yet: BASE_URL=http://SERVER_IP:<port>.)
   (Behind Cloudflare/Caddy: keep TRUST_PROXY=true.)
7. If the port is not in UFW rules, allow it: sudo ufw allow <port>/tcp.
8. Verify: curl http://localhost:<port>/healthz should return 200, and
   `docker logs APP_NAME-app` should show "listening" with no errors.
9. Set up the daily backup cron (SQLite has no replicas here — this is
   the only safety net). The DB file is directly on the host.
   Option A (recommended): the repo's snapshot script (VACUUM INTO + gzip
   + prune, S3/R2 hint; needs Go on the host):
   ```
   (crontab -l 2>/dev/null; echo '0 3 * * * cd <the install path from above> && DB_PATH=/var/lib/APP_NAME/app.db BACKUP_DIR=/var/backups S3_ENDPOINT=${S3_ENDPOINT:-} S3_BUCKET=${S3_BUCKET:-} go run ./scripts/backup >>/var/log/APP_NAME-backup.log 2>&1') | crontab -
   ```
   Keeps BACKUP_KEEP snapshots (default 7). For offsite, set S3_*
   (S3_ENDPOINT/S3_BUCKET, e.g. R2) or run Litestream continuously
   (see litestream.example.yml — lower disk usage, recommended with S3/R2).
   Option B (no Go): host sqlite3 `.backup` (`apt install -y sqlite3` if
   missing — the container itself has no sqlite3).
10. Save these lines to a file called `deploy.env` in my local
   project root (NOT on the server) and add it to .gitignore.
   Use the actual values from above (not the placeholders):
   ```
   DEPLOY_SSH=<the USER@SERVER_IP from above>
   DEPLOY_PATH=<the install path from above>
   DEPLOY_CONTAINER=APP_NAME-app
   DEPLOY_PORT=<the port you chose in step 3>
   ```
11. Tell me the status, the port used, and any issues.

> After the agent finishes, your app is live on the chosen port inside a
> container. For HTTPS, paste the setup-caddy.md prompt.
