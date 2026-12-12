# Current Project State (Session Ledger)

> Preserves durable project context: what is done, what is in progress, what is broken, and what comes next.

---

###### Last updated
Date: 2026-12-12 (Status: Verified — Production-ready MVP deployed to `dietpi-lan`, ready for GitHub)

**Key results of the last session:**
1. **Domain & Finance Consolidation:**
   - Merged Timesheet & Work History into **«Работы»** (`TimesheetPage`), renamed Accruals to **«Выплаты»** (`AccrualsPage`), and renamed Catalog to **«Услуги»** (`CatalogPage`, placed in Mobile «Меню»).
   - Added **Multi-Currency** support per profile (`multi_currency`, migration `005_multi_currency.sql`) allowing per-work-type and per-entry currency selection (`BYN`, `USD`, `EUR`, `RUB`, `USDT`), with official currency symbols (`ObolBrSign` webfont for BYN).
   - Added `advance_next_month` payroll timing option and **Plan vs Fact** payout tracking (`004_salary_payouts.sql`).
2. **Calendar & Telegram Automation:**
   - Upgraded `AttendanceCalendar` with interactive Day Detail Modal (`status`, `note`, `work_entries`) and direct `+ Записать работу` prefill (`workDate`) using a stacked `Modal` manager (`zIndex` stack, topmost `Escape`, shared `body` scroll lock).
   - Added daily Telegram work-logging reminder (`work_reminder.go`) respecting `workdays_mask`, `salary_start_date`, and a skip button.
3. **Desktop & Native PWA UX:**
   - Centralized Desktop Header (page title, live `Wd · DD.MM.YYYY · HH:MM`, theme switcher) and fluid full-width `<main>` layout across all pages when collapsing the sidebar.
   - Removed duplicate Dashboard profile selector; converted `QuickWorkDrawer` to centered `Modal` (bottom sheet on mobile).
   - Applied native PWA polish: dynamic `<meta name="theme-color">` (`#FFF8F5` / `#17130F`), `overscroll-behavior: none`, `user-select: none` on controls, Material 3 bottom-tab active pill, unified Obol SVG logo proportions, and iOS 26/27 Liquid Glass safe-area header clearance.
   - Restored **«Выйти»** button with confirmation modal in `SettingsPage`.
4. **Security Hardening & Docs:**
   - Added `POST /api/auth/login` IP rate-limiter (`loginRateLimiter`: 8 failed attempts / 1 min -> `429`) with `TestLoginRateLimit`.
   - Added Telegram bot token redaction (`redactError`) in HTTP client errors and CSV formula-injection escaping (`sanitizeCSVCell`).
   - Added root `README.md`, updated `docs/decisions.md` (`ADR-011`) and `.gitignore`.
5. **Verification & Deployment:**
   - `./scripts/verify-project.sh`: `passed: 5 required check(s), 0 warning(s)`.
   - Deployed `obol-linux-arm64` (`/opt/obol/bin/obol`) and `frontend/dist` (`/opt/obol/dist`) to `dietpi-lan`; `obol.service` is `active` and `/api/health` returns `HTTP/1.1 200 OK`.

**Work in progress:**
- None.

**Next steps:**
1. Initialize Git repository (`git init`) and push to GitHub.
