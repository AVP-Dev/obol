#!/usr/bin/env bash
set -euo pipefail

# Pull-based background auto-updater for Obol on a private home server
# (no inbound ports, no third-party container with docker.sock access).
# Telegram update notifications are handled automatically by Obol itself on startup
# using the bot token, chat ID, and topic ID configured in Settings -> System.
#
# Run via cron or systemd timer every 10-15 minutes:
#   */15 * * * * /path/to/obol/scripts/auto-update.sh >> /var/log/obol-update.log 2>&1
#
# Requirements:
#   - .env contains OBOL_IMAGE=ghcr.io/<owner>/<repo>:latest (and COMPOSE_PROFILES=https if using Caddy)
#   - For private GitHub packages, run once: docker login ghcr.io

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
cd "$PROJECT_ROOT"

if [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ]; then
  printf '%s\n' \
    "Usage: $0" \
    "Pulls OBOL_IMAGE from GHCR and updates the obol container only when a new image ID is available." \
    "Stops obol cleanly so SQLite WAL is flushed, saves a pre-update backup in ./backups/ (keeps last 5)," \
    "starts the new container, waits up to 60s for the healthcheck, and logs old -> new version/commit."
  exit 0
fi

# Prevent overlapping cron runs.
if command -v flock >/dev/null 2>&1; then
  exec 9>"/tmp/obol-auto-update.lock"
  flock -n 9 || exit 0
fi

if [ ! -f ".env" ]; then
  printf 'auto-update: .env not found in %s\n' "$PROJECT_ROOT" >&2
  exit 1
fi

TARGET_IMAGE="$(grep -E '^OBOL_IMAGE=' .env | tail -n1 | cut -d= -f2- | sed "s/\r$//; s/^[\"']//; s/[\"']$//" | tr -d ' ' || true)"
if [ -z "$TARGET_IMAGE" ]; then
  printf 'auto-update: OBOL_IMAGE is not set in .env; nothing to pull.\n' >&2
  exit 1
fi

log() {
  printf '[%s] obol-update: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"
}

read_version() {
  local raw ver commit
  raw="$(docker compose exec -T obol wget -qO- http://127.0.0.1:8080/api/health 2>/dev/null || true)"
  if [ -z "$raw" ]; then
    printf 'unknown'
    return
  fi
  ver="$(printf '%s' "$raw" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')"
  commit="$(printf '%s' "$raw" | sed -n 's/.*"commit":"\([^"]*\)".*/\1/p')"
  if [ -n "$ver" ] && [ -n "$commit" ]; then
    printf '%s (%s)' "$ver" "$commit"
  else
    printf '%s' "${ver:-${commit:-unknown}}"
  fi
}

BEFORE_CID="$(docker compose ps -q obol 2>/dev/null || true)"
BEFORE_ID=""
BEFORE_VER="none"
if [ -n "$BEFORE_CID" ]; then
  BEFORE_ID="$(docker inspect --format '{{.Image}}' "$BEFORE_CID" 2>/dev/null || true)"
  BEFORE_VER="$(read_version)"
fi

docker compose pull --quiet obol

AFTER_ID="$(docker image inspect --format '{{.Id}}' "$TARGET_IMAGE" 2>/dev/null || true)"
if [ -z "$AFTER_ID" ]; then
  log "ERROR: pulled image $TARGET_IMAGE not found locally"
  exit 1
fi

if [ -n "$BEFORE_ID" ] && [ "$BEFORE_ID" = "$AFTER_ID" ]; then
  exit 0
fi

log "new image detected: ${BEFORE_VER} [${BEFORE_ID:-none}] -> [${AFTER_ID}]"

# Save a consistent pre-update SQLite backup (stopping obol first flushes WAL cleanly).
mkdir -p backups
if [ -n "$BEFORE_CID" ]; then
  docker compose stop -t 15 obol >/dev/null
  BACKUP_FILE="backups/obol-pre-update-$(date -u +%Y%m%d-%H%M%S).sqlite"
  if docker compose cp "obol:/data/obol.sqlite" "$BACKUP_FILE" 2>/dev/null; then
    log "saved pre-update backup to $BACKUP_FILE"
    ls -1t backups/obol-pre-update-*.sqlite 2>/dev/null | tail -n +6 | xargs -r rm -f
  else
    log "warning: could not copy pre-update SQLite backup"
  fi
fi

docker compose up -d --no-build obol

# Wait up to 60s for Docker healthcheck.
for _ in $(seq 1 30); do
  CID="$(docker compose ps -q obol 2>/dev/null || true)"
  HEALTH="starting"
  if [ -n "$CID" ]; then
    HEALTH="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$CID" 2>/dev/null || echo starting)"
  fi
  if [ "$HEALTH" = "healthy" ]; then
    AFTER_VER="$(read_version)"
    log "update succeeded: ${BEFORE_VER} -> ${AFTER_VER}"
    exit 0
  fi
  sleep 2
done

log "ERROR: container did not become healthy after update. Previous: ${BEFORE_VER} [${BEFORE_ID:-unknown}]"
exit 1
