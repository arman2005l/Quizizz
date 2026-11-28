# Quick Quiz

Phase 1 provides teacher registration and sign-in, a temporary workspace without
an account, and the Persian/English landing page. The quiz and student flows
and Claim Flow are deferred.

Use Go 1.25 or later, Node.js 22.12 or later, and PostgreSQL 15 or later. Create
a PostgreSQL role and a database owned by it, then set the connection string:

```sh
sudo -u postgres createuser --pwprompt quickquiz
sudo -u postgres createdb --owner=quickquiz quickquiz
export DATABASE_URL='postgres://quickquiz:YOUR_PASSWORD@127.0.0.1:5432/quickquiz'
make migrate
make dev
```

Open the address printed by Vite. The frontend proxies API and health requests to
`127.0.0.1:8080` by default; use `VITE_API_TARGET` to proxy to a different backend.
`make dev` defaults to non-Secure cookies for local HTTP only.

`make test` runs the Go tests. Run `npm ci --prefix web` followed by
`npm run check --prefix web` for frontend checks. Run `make generate` after
changing SQL queries or schema. `make build` emits `bin/quickquiz`, a Go binary
with the frontend and both fonts embedded.

| Environment variable | Default |
| --- | --- |
| `DATABASE_URL` | Required |
| `ADDR` | `:8080`; bind to loopback behind Caddy |
| `COOKIE_SECURE` | `true`; keep enabled behind HTTPS |
| `SESSION_TTL` | `720h` |
| `TEMP_OWNER_TTL` | `24h` |
| `LOG_LEVEL` | `info` |

For an Ubuntu VPS, install PostgreSQL and Caddy using apt, create the database
as above, and run the migrations before starting the service. Copy the built
binary to `/usr/local/bin/quickquiz`, create a dedicated `quickquiz` system
user, and put `DATABASE_URL` and `ADDR=127.0.0.1:8080` in
`/etc/quickquiz.env` (root-owned, mode `0600`). Use this systemd unit:

```ini
[Unit]
Description=Quick Quiz
After=network.target postgresql.service

[Service]
User=quickquiz
EnvironmentFile=/etc/quickquiz.env
ExecStart=/usr/local/bin/quickquiz
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

Save it as `/etc/systemd/system/quickquiz.service`, run
`sudo systemctl daemon-reload` and `sudo systemctl enable --now quickquiz`.
Configure Caddy with your domain, then reload it:

```caddyfile
quiz.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Check `/healthz` through Caddy. For a periodic database backup, run the
following from a scheduled job with `DATABASE_URL` set and a private, writable
backup directory:

```sh
umask 077
pg_dump --dbname="$DATABASE_URL" --format=custom --file="/var/backups/quickquiz/$(date -u +%Y%m%dT%H%M%SZ).dump"
```
