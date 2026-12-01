# Deploy Quick Quiz to an Ubuntu VPS

The application runs as a single Linux amd64 binary with PostgreSQL and Caddy from Ubuntu's package repositories. No containers, Node.js, Go compiler or separate migration executable are needed on the VPS.

## 1. Prepare the domain and VPS

Choose an Ubuntu VPS with an IPv4 address and a domain from a registrar of your choice. In the domain's DNS panel, create an A record for the desired hostname (for example, `quiz.example.com`) pointing to the VPS IPv4 address. Add an AAAA record only if IPv6 is correctly configured. Allow DNS propagation and verify with `dig +short quiz.example.com`. Caddy needs inbound TCP 80 and 443 and access to its certificate authority. Confirm DNS and certificate issuance from the actual network in Iran.

Use a dedicated VPS and an SSH account with sudo access. Confirm the current SSH port and that your login works before changing any firewall rules. Allow that same port in the VPS provider firewall as well.

## 2. First-time setup

On your laptop, set the actual server values:

```bash
export SSH_HOST=YOUR_VPS_IP
export SSH_USER=YOUR_ADMIN_USER
export SSH_PORT=YOUR_CURRENT_SSH_PORT
export QUIZ_DOMAIN=quiz.example.com
scp -P "$SSH_PORT" -r deploy "$SSH_USER@$SSH_HOST:~/quiz-deploy"
ssh -p "$SSH_PORT" "$SSH_USER@$SSH_HOST"
```

On the VPS, substitute the real domain and existing SSH port:

```bash
sudo env QUIZ_DOMAIN=quiz.example.com SSH_PORT=YOUR_CURRENT_SSH_PORT bash ~/quiz-deploy/setup-server.sh
```

The setup is repeatable for the same domain. It installs dependencies, creates the dedicated database, role, app user and configuration, enables Caddy, installs the service and backup timer, and enables UFW only after allowing the specified SSH port. Existing application configuration is preserved. Set `INSTALL_FAIL2BAN=1` in the setup invocation if desired.

The generated database credential is stored in `/etc/quiz/quiz.env` (root-owned, readable by the quiz service group). Never publish that file. See `.env.example` for configurable pool sizes, timeouts, token lifetimes, and rate limits. Keep `APP_ENV=production`, `COOKIE_SECURE=true`, the HTTPS `PUBLIC_URL`, and trusted proxy addresses restricted to the local Caddy instance. The application listens on loopback; do not expose port 8080 publicly.

## 3. First deploy and updates

From the repository on your laptop, with SSH variables exported:

```bash
bash deploy/deploy.sh
```

The script builds `dist/quiz`, copies it and the migration sources, takes a pre-update database backup if an earlier binary exists, applies embedded migrations and restarts the service. It checks readiness and restores the previous binary if readiness fails. The first deploy has no previous binary to restore. The SSH account needs permission to run the remote deployment through sudo; configure this deliberately or run the remote steps from an interactive administrative session.

Verify from the laptop:

```bash
curl --fail https://quiz.example.com/healthz
curl --fail https://quiz.example.com/readyz
```

Visit the HTTPS URL in a browser. Sign in, create a quiz, start an exam and open its projector. Scan the QR from a phone on another network. Verify entry, answers, waiting, results, live updates, both languages and both themes.

Repeat the deploy command for future updates. Avoid deploying during a live exam. Keep a backup before any schema change.

## 4. Rollback

```bash
bash deploy/rollback.sh
```

This restores the previous executable and checks readiness; it does not automatically reverse schema changes. Migrations must be backward compatible for automatic binary rollback. For a destructive schema change, stop the application and restore a tested pre-update database backup. The binary also supports `migrate up`, `migrate down` (one migration), and `migrate status`; never run down on production without assessing data loss.

## 5. Backups and restore

The timer runs nightly at 02:30 server time and keeps compressed custom-format PostgreSQL dumps for seven days. Files are restricted to the service user; schedule an off-server copy as well.

```bash
sudo systemctl start quiz-backup.service
sudo systemctl list-timers quiz-backup.timer
sudo ls -lh /var/backups/quiz
```

To copy a particular backup off the VPS, use SSH and stream the file to a laptop with restrictive permissions (replace the filename):

```bash
umask 077
ssh -p "$SSH_PORT" "$SSH_USER@$SSH_HOST" 'sudo cat /var/backups/quiz/quiz-YYYYMMDDTHHMMSSZ.dump' > quiz-backup.dump
pg_restore --list quiz-backup.dump
```

Test restore on a disposable database regularly. To restore the production database, explicitly authorize downtime and replacement of existing data, take a fresh backup, then run on the VPS:

```bash
sudo /opt/quiz/restore.sh /var/backups/quiz/quiz-YYYYMMDDTHHMMSSZ.dump --confirm-restore
```

Check readiness and data after restoring. Failed restore leaves the service stopped.

## 6. Logs and troubleshooting

```bash
sudo journalctl -u quiz -f
sudo journalctl -u caddy -f
sudo journalctl -u quiz-backup.service -n 50
sudo systemctl status quiz caddy postgresql
```

- **502 from Caddy:** check `quiz.service`, PostgreSQL availability, configuration and migration status; test `curl http://127.0.0.1:8080/readyz` on the VPS.
- **SSE not streaming:** verify that the events path uses Caddy's `flush_interval -1`, without compression buffering. Look for the initial snapshot and subsequent live messages in the browser Network panel.
- **Cookies missing:** use the actual HTTPS domain, keep secure cookies enabled, ensure Caddy preserves the original host, examine cookie flags in the Network panel.
- **Wrong client IP:** keep `TRUSTED_PROXY=127.0.0.1/32,::1/128` for local Caddy. Confirm Caddy's remote IP and forwarding behavior; do not trust arbitrary client headers or expose the app port. Rate limits use the rightmost untrusted address supplied by a trusted peer.
- **Failed certificate:** verify the A/AAAA records, firewall and Caddy journal. Certificate authority access can vary on Iranian networks.
- **Migration error:** inspect the migration status using the same database configuration before retrying. Do not edit applied migrations.

## 7. Go-live checklist

- [ ] SSH access survives firewall setup; ports 80/443 are reachable.
- [ ] DNS and valid HTTPS work from the target network.
- [ ] Process health and PostgreSQL readiness both succeed.
- [ ] A real exam works end-to-end on teacher and student devices.
- [ ] QR contains the public HTTPS origin, fonts are local, and CSP reports no violations.
- [ ] Secure cookies, live SSE, and rate limits work behind Caddy.
- [ ] Nightly backup, off-server copy and restore drill succeed.
- [ ] Demo data and local testing credentials are absent from production.
- [ ] Previous release and database backup are available for rollback.

## Local release testing

`make release` builds the frontend and static Linux amd64 executable. Run `dist/quiz version` to see the embedded version and commit.
Use a migrated disposable local database and `APP_ENV=production PUBLIC_URL=https://localhost COOKIE_SECURE=true` behind a local HTTPS proxy for production-like checks. For concurrency tests, create a fresh exam with ten questions and a 30-second attempt duration, then run:

```bash
LOAD_URL=https://localhost:18443 LOAD_CODE=YOUR_TEST_CODE LOAD_STUDENTS=100 LOAD_DURATION=30s LOAD_CRUNCH=true make loadtest
```

Trust the local test CA for HTTPS; the load test is restricted to loopback hosts. The report includes successful attempts, per-stage errors and p50/p95 latency. Use a disposable exam for each run.

### Local verification (December 1, 2026)

Tested with PostgreSQL 18, the static release executable in production mode, a temporary local HTTPS proxy in place of Caddy, and headless Chrome. Embedded migrations (up, status, and one-step down/up on the restored database), SPA fallback, health/readiness, Secure cookies, authenticated SSE snapshot, QR rendering, charts and CSP passed. A compressed database dump was restored successfully into a separate disposable database. Trusted proxy address selection was covered by automated tests. The PostgreSQL integration suite, Go vet and frontend diagnostics passed.

The first 100-student run exposed a bottleneck in the temporary Python proxy (80 completed); after increasing its local connection backlog and moving TLS handshakes into request threads, the same 30-second deadline-crunch scenario completed all 100 attempts:

| Stage | Requests | Errors | p50 | p95 |
| --- | ---: | ---: | ---: | ---: |
| Join | 100 | 0 | 171 ms | 203 ms |
| Start | 100 | 0 | 121 ms | 165 ms |
| Answer | 1,000 | 0 | 161 ms | 192 ms |
| Submit | 100 | 0 | 64 ms | 84 ms |

These are local measurements, not VPS performance guarantees. Caddy installation, public certificate issuance, actual systemd and firewall changes are deferred to the real VPS.
