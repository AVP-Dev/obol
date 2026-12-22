#!/usr/bin/env bash
set -euo pipefail

# Pull-based background auto-updater for Obol on a private home server
# (no inbound ports, no third-party container with docker.sock access).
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
    "starts the new container, and waits up to 60s for the healthcheck."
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

TARGET_IMAGE="$(grep -E '^OBOL_IMAGE=' .env | tail -n1 | cut -d= -f2- | tr -d "\"' \r" || true)"
if [ -z "$TARGET_IMAGE" ]; then
  printf 'auto-update: OBOL_IMAGE is not set in .env; nothing to pull.\n' >&2
  exit 1
fi

log() {
  printf '[%s] obol-update: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"
}

BEFORE_CID="$(docker compose ps -q obol 2>/dev/null || true)"
BEFORE_ID=""
if [ -n "$BEFORE_CID" ]; then
  BEFORE_ID="$(docker inspect --format '{{.Image}}' "$BEFORE_CID" 2>/dev/null || true)"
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

log "new image detected (${BEFORE_ID:-none} -> ${AFTER_ID})"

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
    log "update succeeded ($AFTER_ID)"
    exit 0
  fi
  sleep 2
done

log "ERROR: container did not become healthy after update. Previous image ID: ${BEFORE_ID:-unknown}"
exit 1
