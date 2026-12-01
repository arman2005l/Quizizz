#!/usr/bin/env bash
set -euo pipefail
: "${SSH_HOST:?Specify SSH_HOST}"
: "${SSH_USER:?Specify SSH_USER}"
: "${SSH_PORT:?Specify SSH_PORT}"
cd "$(dirname "$0")/.."
make release
remote="$SSH_USER@$SSH_HOST"
stage=$(ssh -p "$SSH_PORT" "$remote" 'mktemp -d')
scp -P "$SSH_PORT" dist/quiz "$remote:$stage/quiz"
scp -P "$SSH_PORT" -r migrations "$remote:$stage/migrations"
ssh -p "$SSH_PORT" "$remote" "sudo bash -s -- '$stage'" <<'REMOTE'
set -euo pipefail
stage=$1
trap 'rm -rf -- "$stage"' EXIT
cd /opt/quiz
set -a
source /etc/quiz/quiz.env
set +a
install -m 0755 "$stage/quiz" quiz.next
if [[ -f quiz ]]; then
    runuser -u quiz -- env DATABASE_URL="$DATABASE_URL" /opt/quiz/backup.sh
fi
./quiz.next migrate up
install -d -m 0755 migrations
cp "$stage"/migrations/*.sql migrations/
if [[ -f quiz ]]; then cp -p quiz quiz.previous; fi
mv quiz.next quiz
if systemctl restart quiz; then
for attempt in {1..20}; do
    if curl --fail --silent --max-time 2 http://127.0.0.1:8080/readyz >/dev/null; then echo "Deployment ready"; exit 0; fi
    sleep 1
done
fi
echo "Readiness failed; attempting binary rollback" >&2
if [[ -f quiz.previous ]]; then cp -p quiz.previous quiz.next; mv quiz.next quiz; systemctl restart quiz; else systemctl stop quiz; fi
exit 1
REMOTE
