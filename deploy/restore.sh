#!/usr/bin/env bash
set -euo pipefail
[[ $EUID == 0 ]] || { echo "Run as root" >&2; exit 1; }
[[ $# == 2 && $2 == --confirm-restore && -f $1 ]] || { echo "Usage: restore.sh BACKUP --confirm-restore" >&2; exit 1; }
set -a
source /etc/quiz/quiz.env
set +a
pg_restore --list "$1" >/dev/null
systemctl stop quiz
trap 'echo "Restore failed; service remains stopped. Inspect database and restore a known-good backup." >&2' ERR
pg_restore --dbname="$DATABASE_URL" --clean --if-exists --no-owner --no-privileges --single-transaction --exit-on-error "$1"
systemctl start quiz
