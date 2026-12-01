#!/usr/bin/env bash
set -euo pipefail
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
: "${QUIZ_DOMAIN:?Set QUIZ_DOMAIN to the real domain}"
: "${SSH_PORT:?Set SSH_PORT to the current SSH service port}"
[[ $QUIZ_DOMAIN =~ ^[A-Za-z0-9.-]+$ && $QUIZ_DOMAIN == *.* ]] || { echo "Invalid domain" >&2; exit 1; }
[[ $SSH_PORT =~ ^[0-9]+$ ]] && (( 10#$SSH_PORT >= 1 && 10#$SSH_PORT <= 65535 )) || { echo "Invalid SSH_PORT" >&2; exit 1; }
cd "$(dirname "$0")"
apt-get update
apt-get install -y postgresql caddy ufw unattended-upgrades rsync curl openssl
systemctl enable --now apt-daily.timer apt-daily-upgrade.timer
if [[ ${INSTALL_FAIL2BAN:-0} == 1 ]]; then apt-get install -y fail2ban; fi
systemctl enable --now postgresql
id quiz >/dev/null 2>&1 || useradd --system --home-dir /opt/quiz --shell /usr/sbin/nologin quiz
install -d -o root -g root -m 0755 /opt/quiz
install -d -o root -g quiz -m 0750 /etc/quiz
install -d -o quiz -g quiz -m 0700 /var/backups/quiz
if [[ ! -f /etc/quiz/quiz.env ]]; then
    umask 077
    password=$(openssl rand -hex 32)
    runuser -u postgres -- psql -v ON_ERROR_STOP=1 -c "DO \$\$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='quiz') THEN CREATE ROLE quiz LOGIN; END IF; END \$\$;"
    runuser -u postgres -- psql -v ON_ERROR_STOP=1 -c "ALTER ROLE quiz PASSWORD '$password';" >/dev/null
    if ! runuser -u postgres -- psql -Atqc "SELECT 1 FROM pg_database WHERE datname='quiz'" | grep -qx 1; then
        runuser -u postgres -- createdb -O quiz quiz
    fi
    printf '%s\n' 'APP_ENV=production' 'ADDR=127.0.0.1:8080' "PUBLIC_URL=https://$QUIZ_DOMAIN" "DATABASE_URL=postgres://quiz:$password@127.0.0.1:5432/quiz?sslmode=disable" 'COOKIE_SECURE=true' 'TRUSTED_PROXY=127.0.0.1/32,::1/128' 'LOG_LEVEL=info' > /etc/quiz/quiz.env
fi
if ! grep -Fxq "PUBLIC_URL=https://$QUIZ_DOMAIN" /etc/quiz/quiz.env; then
    echo "Existing PUBLIC_URL differs; update /etc/quiz/quiz.env before changing domain." >&2
    exit 1
fi
chown root:quiz /etc/quiz/quiz.env
chmod 0640 /etc/quiz/quiz.env
install -m 0644 quiz.service quiz-backup.service quiz-backup.timer /etc/systemd/system/
install -m 0755 backup.sh restore.sh /opt/quiz/
install -m 0644 Caddyfile /etc/caddy/Caddyfile
install -d /etc/systemd/system/caddy.service.d
printf '[Service]\nEnvironment=QUIZ_DOMAIN=%s\n' "$QUIZ_DOMAIN" > /etc/systemd/system/caddy.service.d/quiz.conf
systemctl daemon-reload
QUIZ_DOMAIN="$QUIZ_DOMAIN" caddy validate --config /etc/caddy/Caddyfile
systemctl enable --now caddy
systemctl restart caddy
ufw allow "$SSH_PORT/tcp"
ufw allow 80/tcp
ufw allow 443/tcp
ufw --force enable
systemctl enable quiz.service
systemctl enable --now quiz-backup.timer
printf 'Configured %s, SSH port %s. Environment: /etc/quiz/quiz.env. Run first deploy from your laptop.\n' "$QUIZ_DOMAIN" "$SSH_PORT"
