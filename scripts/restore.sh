#!/usr/bin/env bash
set -euo pipefail

# Safely restore an Obol SQLite backup file.
# Stop the Obol container/process BEFORE running this script.
#
# Usage:
#   ./scripts/restore.sh <backup.sqlite> [target_db_path]
#
# Default target_db_path: ./data/obol.sqlite

usage() {
  printf '%s\n' \
    "Usage: $0 <backup.sqlite> [target_db_path]" \
    "Verifies the backup header, saves a timestamped copy of the current DB (if present)," \
    "removes stale WAL/SHM files, and installs the backup atomically." \
    "Make sure Obol is stopped before running this script."
}

if [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ]; then
  usage
  exit 0
fi

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  usage >&2
  exit 1
fi

BACKUP_FILE="$1"
TARGET_DB="${2:-./data/obol.sqlite}"

if [ ! -f "$BACKUP_FILE" ]; then
  printf 'restore: backup file not found: %s\n' "$BACKUP_FILE" >&2
  exit 1
fi

HEADER="$(head -c 15 "$BACKUP_FILE" || true)"
if [ "$HEADER" != "SQLite format 3" ]; then
  printf 'restore: %s is not a valid SQLite 3 database file\n' "$BACKUP_FILE" >&2
  exit 1
fi

TARGET_DIR="$(dirname "$TARGET_DB")"
mkdir -p "$TARGET_DIR"

if [ -f "$TARGET_DB" ]; then
  SAFETY_COPY="${TARGET_DB}.before-restore-$(date -u +%Y%m%d-%H%M%S)"
  cp -p "$TARGET_DB" "$SAFETY_COPY"
  printf 'restore: saved current DB to %s\n' "$SAFETY_COPY"
fi

rm -f "${TARGET_DB}-wal" "${TARGET_DB}-shm"
TMP_TARGET="${TARGET_DB}.restore-tmp.$$"
cp "$BACKUP_FILE" "$TMP_TARGET"
chmod 0640 "$TMP_TARGET"
mv -f "$TMP_TARGET" "$TARGET_DB"

printf 'restore: restored %s -> %s\n' "$BACKUP_FILE" "$TARGET_DB"
printf 'restore: start Obol now (if telegram_bot_token was stripped, set TELEGRAM_BOT_TOKEN in .env or Settings).\n'
