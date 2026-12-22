# Current Project State (Session Ledger)

> Preserves durable project context: what is done, what is in progress, what is broken, and what comes next.

---

###### Last updated
Date: 2026-12-22 (Status: Verified — `v1.1.2` released and pushed to `AVP-Dev/obol` `main`)

**Current release & tags:**
- `v1.0.0` (`bb20cb2`) → `v1.0.1` (`aafba2a`) → `v1.1.0` (`f2a0fba`) → `v1.1.1` (`338edfb`) → **`v1.1.2`** (`fc421f6`)

**Key results:**
1. **Entrypoint, Domain & Security Fixes:**
   - Restored `backend/cmd/obol/main.go` and anchored `.gitignore` (`/obol`, `/backend/obol`); added `go-build` to `scripts/verification-profile.tsv`.
   - Fixed Telegram backup secret stripping (`settings.SanitizeBackupFile` strips `telegram_bot_token` and `sessions`), deadline alert retry on send failure, and `profile_day_statuses` reminder query.
   - Added currency filtering in salary payouts, `RevokeOtherSessions` on password change, `clientIP()` validation (`net.ParseIP` + `OBOL_TRUST_PRIVATE_PROXY`), and archived profiles restore UI.
2. **Offline PWA & UX Polish:**
   - Bundled PNG icons (`192`, `512`, `maskable`, `apple-touch-icon`) and local `Material Symbols Outlined` `.woff2` subset (`10.84 kB`); bumped `sw.js` cache to `obol-shell-v7`.
   - Improved `QuickWorkDrawer` (last-used defaults in `localStorage`, multi-currency catalog selector, quantity chips, empty custom price placeholder, collapsible optional details).
   - Fixed Settings toast placement, Russian month grammar (`formatMonthName`), nested `<main>`, duplicate logout/mobile-add buttons, and clipped Telegram placeholders.
3. **Code Modularization:**
   - Split `backend/internal/httpapi/server.go` (`server.go`, `handlers_domain.go`, `handlers_finance.go`, `handlers_settings.go`, `client_ip_test.go`).
   - Split `backend/internal/telegram/bot.go` (`bot.go`, `bot_workflows.go`, `bot_jobs.go`, `bot_text.go`).
   - Split `frontend/src/pages/SettingsPage.tsx` into `frontend/src/components/settings/`.
4. **Private Deployment, Build Version Metadata & Auto-Update:**
   - Added `Caddyfile` (`obol.work`, `tls internal`) and optional `caddy` service under `profiles: ["https"]` in `docker-compose.yaml`.
   - Added `backend/internal/buildinfo`, `/api/health` version/commit/built_at fields, live footer in Settings, and startup `CheckAndNotifyAppVersion` (edits one replaceable Telegram status message using UI settings).
   - Standardized `.github/workflows/ci.yml` to **1 commit on `main` = 1 CI run = 1 GHCR build** with GHA layer caching and automatic `v*` tag attachment.
   - Added `scripts/auto-update.sh` (pull-based cron updater with `flock`, WAL-safe pre-update backup, healthcheck wait) and `scripts/restore.sh`.
5. **Verification:**
   - `./scripts/verify-project.sh`: `passed: 6 required check(s), 0 warning(s)` (Go `vet`, `build`, `test -race`, TS `typecheck`, Vite `build`, `security-scan: clean`).

**Work in progress:**
- None.

**Open deployment checks (for deploying agent on home server):**
1. Multi-arch GHCR images (`linux/amd64` and `linux/arm64`) are built automatically by `.github/workflows/ci.yml` — pull `ghcr.io/avp-dev/obol:latest` directly on ARM64 servers (`dietpi-lan`) without local compilation. (Note: `arm64` requires a 64-bit OS `aarch64`.)
2. If migrating from bare-metal `obol.service` (`dietpi-lan`), stop/disable it first and copy the existing SQLite database into the `obol_data` volume (`/data/obol.sqlite`).
3. Configure `.env` (WireGuard bind IP, `COMPOSE_PROFILES=https`, `OBOL_TRUST_PRIVATE_PROXY=true`, `TZ`), point `obol.work` to the WireGuard IP, validate Caddyfile, export & trust `root.crt`, configure Telegram in Settings → System UI, and install `crontab` for `scripts/auto-update.sh`.
