# Current Project State (Session Ledger)

> Preserves durable project context: what is done, what is in progress, what is broken, and what comes next.

---

###### Last updated
Date: 2026-12-25 (Status: Verified — `v1.4.1` released and pushed to `AVP-Dev/obol` `main`)

**Current release & tags:**
- `v1.0.0` (`bb20cb2`) → `v1.0.1` (`aafba2a`) → `v1.1.0` (`f2a0fba`) → `v1.1.1` (`338edfb`) → `v1.1.2` (`fc421f6`) → `v1.2.0` (`bd8c27a`) → `v1.3.0` (`e8127bd`) → `v1.4.0` (`d3dfd91`) → **`v1.4.1`**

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
5. **Open-Source Readiness, Calendar Config & UI Polish (`v1.2.0`):**
   - Added `LICENSE` (MIT), `CONTRIBUTING.md`, `SECURITY.md`, `.github/ISSUE_TEMPLATE/`, `.github/PULL_REQUEST_TEMPLATE.md`; removed `stitch_worktrack_crm/` and private deployment host references.
   - Made production calendar country configurable with precedence `OBOL_CALENDAR_COUNTRY` → `app_settings.calendar_country` (UI: Settings → System → `CalendarSection.tsx`) → `by`, with country-scoped cache and non-BY weekend-only offline fallback.
   - Fixed desktop `AttendanceCalendar.tsx` markers (CSS dot + inline SVG star, subtle pill borders, fixed row heights) and shortened the Settings new-password placeholder.
   - Added demo screenshots (`docs/screenshots/`) and updated `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/DESIGN.md`, and `docs/project-structure.md`.
6. **Light-Theme Alpha Tokens, Cross-Month Cashflow & Period Stats (`v1.3.0`):**
   - Added `--color-*-rgb` variables in `frontend/src/styles/tokens.css` and switched Tailwind `light-*` colors to `rgb(var(--color-*-rgb) / <alpha-value>)` so all 23 light-theme opacity utilities (`bg-light-error-container/40`, `border-light-error/40`, `border-light-outline-variant/60`, `text-light-error/80`, badge borders, etc.) compile cleanly in Tailwind v3.
   - Added server-computed `cashflow` on `GET /api/analytics/dashboard` fixing confirmed-final double-counting across multiple profiles, showing the next-month payout date, and surfacing previous-month payouts received/expected inside the selected month.
   - Replaced the month comparison dropdown with `PeriodStatsChart.tsx` (`from_month`/`to_month`, quick presets `3 мес` / `6 мес` / `12 мес` / `Год`, period totals, average/month, clickable stacked bars).
   - Added edit-modal banner and `+ Записать работу` shortcut for completed/cancelled orders in `OrdersPage.tsx`.
7. **Instant Calendar & Mobile-Friendly Works Export (`v1.4.0`):**
   - Converted `isdayoff.ru` fetching in `backend/internal/accruals/calendar.go` to non-blocking background refresh with in-flight deduplication, global failure backoff (`2m`), country-switch guard, and single-transaction SQLite cache writes (cold months respond in ~2–3 ms).
   - Added client-side month cache, stale-request guard, dimmed loading state (no stale days/salary under new month header), and one-shot quiet fallback upgrade in `frontend/src/components/AttendanceCalendar.tsx`.
   - Added range-based works export (`backend/internal/settings/export.go`, `GET /api/export/report`, `from`/`to` on `GET /api/export/csv`) producing standalone responsive HTML reports (strict CSP, XSS-escaped, print-to-PDF ready), plain text chat summaries, and CSV.
   - Added `frontend/src/components/WorksExportModal.tsx` and made `Выгрузка` always visible in `WorkHistoryPage.tsx` (both standalone and embedded in `TimesheetPage`), defaulting to the 1st and last day of the active month with native Web Share API support.
   - Grouped breakdown amounts cleanly in `frontend/src/components/PeriodStatsChart.tsx` to avoid orphan line wrapping at `1440px`.
8. **Calendar & Compact Period Chart Polish (`v1.4.1`):**
   - Removed the redundant `Календарь · ` prefix from the month header in `AttendanceCalendar.tsx`, fixed `min-w-[144px]` so navigation arrows stay aligned, trimmed extra helper prose, and styled `Пн–Вс` weekday labels as distinct pills (neutral for weekdays, subtle rose accent for weekends).
   - Redesigned `PeriodStatsChart.tsx` to be compact and chart-first: single-row header with short period pill (`formatCompactPeriod`, e.g. `Июл – Дек 26`) opening collapsible `С`/`По` inputs, segmented `3м`/`6м`/`12м`/`Год` presets, merged summary + inline legend strip (`Раб.`/`Окл.`/`Нач.`), and definite-height (`h-[260px] md:h-[290px]`) stacked bar area with dashed guide lines.
9. **Verification:**
   - `./scripts/verify-project.sh`: `passed: 6 required check(s), 0 warning(s)` (Go `vet`, `build`, `test -race`, TS `typecheck`, Vite `build`, `security-scan: clean`).

**Work in progress:**
- None (changes ready locally for commit/push on request).

**Open deployment notes:**
1. Multi-arch GHCR images (`linux/amd64` and `linux/arm64`) are built automatically by `.github/workflows/ci.yml` — pull `ghcr.io/avp-dev/obol:latest` directly on x86_64 or ARM64 hosts (including Apple Silicon Macs and Raspberry Pi on 64-bit `aarch64`) without local compilation.
2. See [README.md](../README.md) for cross-platform Docker Compose and standalone Go binary deployment instructions.
