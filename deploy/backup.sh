#!/usr/bin/env bash
set -euo pipefail
umask 077
: "${DATABASE_URL:?DATABASE_URL is required}"
directory=/var/backups/quiz
target="$directory/quiz-$(date -u +%Y%m%dT%H%M%SZ).dump"
temporary=$(mktemp "$directory/.backup.XXXXXX")
trap 'rm -f "$temporary"' EXIT
pg_dump --dbname="$DATABASE_URL" --format=custom --compress=6 --file="$temporary"
pg_restore --list "$temporary" >/dev/null
mv "$temporary" "$target"
find "$directory" -maxdepth 1 -type f -name 'quiz-*.dump' -mtime +6 -delete
