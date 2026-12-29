#!/usr/bin/env bash
# Copies the newest automatic backup out of the data volume, verifies it and removes old
# copies. The server creates the backups itself (APP_BACKUP_CRON), so they are consistent.
#
#   ./scripts/backup.sh /mnt/backups/motortown [copies-to-keep]
#
# Run it daily with cron and copy the target directory to another machine.
set -euo pipefail
target=${1:?usage: backup.sh TARGET_DIRECTORY [KEEP]}
keep=${2:-30}
case $keep in ''|*[!0-9]*|0) echo 'KEEP must be a positive number' >&2; exit 2 ;; esac
container=${FLEET_CONTAINER:-$(docker compose -p motortown-fleet ps -q fleet)}
[ -n "$container" ] || { echo 'the fleet container is not running' >&2; exit 1; }
mkdir -p "$target"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

docker cp -q "$container:/app/pb_data/backups" "$work/" || { echo 'there is no backup yet; is APP_BACKUP_CRON set?' >&2; exit 1; }
newest=$(find "$work/backups" -maxdepth 1 -name '*.zip' -printf '%T@ %p\n' | sort -n | tail -1 | cut -d' ' -f2-)
[ -n "$newest" ] || { echo 'there is no backup yet' >&2; exit 1; }
if [ -n "$(find "$newest" -mmin +2880)" ]; then echo 'warning: the newest backup is older than two days' >&2; fi

unzip -tqq "$newest"
# "head" stops reading early, which unzip reports as a failure when the database is large.
[ "$(unzip -p "$newest" data.db 2>/dev/null | head -c 15 || true)" = 'SQLite format 3' ] || { echo 'the archive has no valid database' >&2; exit 1; }
copy="$target/motortown-$(date -u -r "$newest" +%Y%m%d-%H%M%S).zip"
cp "$newest" "$copy.part" && mv "$copy.part" "$copy"
(cd "$target" && sha256sum "$(basename "$copy")" > "$(basename "$copy").sha256")
# Only files that this script created are removed.
find "$target" -maxdepth 1 -name 'motortown-????????-??????.zip' | sort -r | tail -n +"$((keep + 1))" | while read -r old; do rm -f "$old" "$old.sha256"; done
echo "saved $copy ($(du -h "$copy" | cut -f1))"
