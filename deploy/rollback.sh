#!/usr/bin/env bash
set -euo pipefail
: "${SSH_HOST:?Specify SSH_HOST}"
: "${SSH_USER:?Specify SSH_USER}"
: "${SSH_PORT:?Specify SSH_PORT}"
ssh -p "$SSH_PORT" "$SSH_USER@$SSH_HOST" 'sudo bash -s' <<'REMOTE'
set -euo pipefail
cd /opt/quiz
test -x quiz.previous
cp -p quiz.previous quiz.next
mv quiz.next quiz
systemctl restart quiz
for attempt in {1..20}; do
    if curl --fail --silent --max-time 2 http://127.0.0.1:8080/readyz >/dev/null; then echo "Rollback ready"; exit 0; fi
    sleep 1
done
echo "Rollback readiness failed; inspect journalctl -u quiz" >&2
exit 1
REMOTE
