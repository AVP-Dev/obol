# DESIGN: Obol Personal Work Accounting & Order Management

## 0. Decisions & Scope
- **Q1 — SQLite Driver:** Use pure-Go `modernc.org/sqlite` (`database/sql` driver `"sqlite"`) so builds and tests work without CGo toolchain fragility across macOS and Linux.
- **Q2 — Monetary Precision:** Store monetary amounts in minor units (`INTEGER` kopecks/cents, e.g., `8500` = `85.00 BYN`) or exact `INTEGER` minor units in SQLite, while formatting and accepting decimal amounts cleanly in JSON/UI to eliminate floating-point rounding drift.
- **Q3 — Telegram Integration:** Implement a lightweight pure-Go HTTP client against Telegram Bot API (`getUpdates` polling + `sendMessage` + inline keyboards), configurable via `TELEGRAM_BOT_TOKEN` env var or `app_settings` (stored locally in SQLite, masked in UI), with one-time 6-8 char link codes for account binding.
- **Q4 — First-run Setup / Seed:** On an empty database, provide an initial setup screen (`/api/auth/setup`) to create the user's login & password, and optionally seed demo profiles (`Монтажные работы`, `IT-разработка`, `Подработка`) or start clean.

## 1. Metadata and Scope
- **Affected modules:** `backend/`, `frontend/`, `scripts/`, `docs/`.
- **Delegation:** Zone 1/2 (initial greenfield implementation from user specification).
- **Goal:** Deliver a working, verified full-stack Obol PWA + Go backend + SQLite + Telegram bot following the Crimson Brick & Sage design tokens in `frontend/src/styles/tokens.css`.
- **Lifecycle stage:** Prototype / MVP with Production data-integrity invariants for money, auth, and backups.

## 2. System Invariants (What MUST NEVER Happen Under Any Circumstances)
1. **Profile Isolation:** Data belonging to `work_profile A` must never appear when querying `work_profile B` (for orders, clients, work types, work entries, accruals, or salary). All profile resources belong to the authenticated `user_id`.
2. **Tariff Snapshot Immutability:** Updating `work_types.unit_price`, `work_types.unit`, or `work_types.is_active` must NEVER modify existing rows in `work_entries`. Each `work_entry` stores its own `work_type_name`, `unit`, `unit_price_cents`, `quantity`, and `total_cents`.
3. **Inactive Work Type Guard:** Deactivated `work_types` (`is_active = 0`) must not be selectable for new `work_entries` (API rejects `400 Bad Request` on new creation), while remaining visible in historical `work_entries` and analytics.
4. **Financial Separation:** Dashboard/monthly earned totals must equal `Completed Works + Effective Fixed Salary + Additional Accruals`. `orders.price_cents` must NEVER be added to earned totals.
5. **Calendar Month Boundaries:** All monthly queries strictly cover `[YYYY-MM-01, YYYY-MM-lastDay]` inclusive.
6. **Password & Secret Hygiene:** Passwords are stored only as `bcrypt` hashes; Telegram bot token is masked in API responses (`***...1234`) and never logged.
7. **Atomic Transitions:** Order status updates and `order_status_history` inserts occur in a single SQLite transaction.
8. **Closed-Month Lock:** Once `(profile_id, year_month)` is recorded in `closed_months`, creating, editing, or deleting `work_entries`, `monthly_accruals`, or `salary_monthly_overrides` for that profile and month fails with `409 Conflict` until reopened.
9. **Multi-Currency Integrity:** Each profile has `payment_rules.currency`; analytics exposes per-currency subtotals (`currency_totals`) whenever active profiles use different currencies.
10. **Telegram API Purity:** Telegram bot executes work logging, order management, and stats exclusively through Backend HTTP API endpoints with explicit confirmation before saving parsed work entries.

## 3. State Machine: Orders
- **States:** `new` (`Новый`), `in_progress` (`В работе`), `pending` (`Ожидает`), `completed` (`Выполнен`), `cancelled` (`Отменён`).
- **Allowed transitions:** Any valid status transition initiated by the user (via UI or Telegram) is permitted and appends a row to `order_status_history` (`from_status`, `to_status`, `comment`, `changed_at`).
- **Closed state behavior:** Orders in `completed` or `cancelled` are excluded from active/pending/overdue counters. An order is overdue when `deadline < today` and status is in (`new`, `in_progress`, `pending`).

## 4. Database Schema (SQLite, migrations `001..006`)
1. `users` (`id`, `username`, `password_hash`, `created_at`, `updated_at`)
2. `sessions` (`id`, `user_id`, `token_hash`, `expires_at`, `created_at`)
3. `work_profiles` (`id`, `user_id`, `name`, `description`, `activity_type`, `sort_order`, `is_archived`, `created_at`, `updated_at`)
4. `profile_settings` (`profile_id`, `enabled_sections_json`, `accounting_model_json`, `payment_rules_json`, `custom_order_fields_json`, `order_statuses_json`, `updated_at`)
5. `work_types` (`id`, `profile_id`, `name`, `unit`, `unit_price_cents`, `currency`, `description`, `is_active`, `created_at`, `updated_at`)
6. `clients` (`id`, `profile_id`, `name`, `contact_info`, `notes`, `created_at`, `updated_at`)
7. `orders` (`id`, `profile_id`, `client_id`, `title`, `client_name`, `contact_info`, `description`, `deadline`, `price_cents`, `currency`, `status`, `comments`, `custom_fields_json`, `is_paid`, `paid_at`, `created_at`, `updated_at`, `closed_at`)
8. `order_status_history` (`id`, `order_id`, `from_status`, `to_status`, `comment`, `changed_at`)
9. `work_entries` (`id`, `profile_id`, `work_type_id`, `order_id`, `work_date`, `work_type_name`, `object_location`, `quantity`, `unit`, `unit_price_cents`, `total_cents`, `currency`, `comment`, `is_paid`, `paid_at`, `created_at`, `updated_at`)
10. `salary_settings` (`id`, `profile_id`, `base_salary_cents`, `auto_accrue`, `updated_at`)
11. `salary_monthly_overrides` (`id`, `profile_id`, `year_month`, `amount_cents`, `is_auto`, `note`, `updated_at`)
12. `monthly_accruals` (`id`, `profile_id`, `year_month`, `accrual_type`, `title`, `amount_cents`, `currency`, `accrual_date`, `comment`, `is_paid`, `paid_at`, `created_at`, `updated_at`)
13. `closed_months` (`id`, `user_id`, `profile_id`, `year_month`, `closed_at`, `note`)
14. `profile_day_statuses` (`id`, `profile_id`, `work_date`, `status`, `note`, `created_at`, `updated_at`)
15. `profile_day_events` (`id`, `profile_id`, `work_date`, `title`, `created_at`)
16. `production_calendar_cache` (`year_month`, `day_date`, `kind`, `source`, `updated_at` — `source` stores `isdayoff:<cc>`)
17. `salary_payouts` (`id`, `user_id`, `profile_id`, `year_month`, `kind`, `planned_cents`, `actual_cents`, `status`, `paid_date`, `note`, `notified_at`, `created_at`, `updated_at`)
18. `telegram_links` (`id`, `user_id`, `telegram_user_id`, `telegram_username`, `active_profile_id`, `link_code`, `link_code_expires_at`, `notifications_enabled`, `linked_at`)
19. `telegram_deadline_alerts` (`id`, `order_id`, `alert_kind`, `alert_date`, `sent_at`)
20. `telegram_poll_alerts` (`id`, `profile_id`, `period_key`, `sent_date`, `sent_at`)
21. `app_settings` (`key`, `value`, `updated_at` — includes `calendar_country`, `currency`, `default_theme`, Telegram/backup settings)

## 5. Visual and Theme Contract
- Follows the **Crimson Brick & Sage** palette defined in `frontend/src/styles/tokens.css`:
  - Light: `--surface: #FFF8F5`, `--surface-container-low: #FCF2EB`, `--surface-container-lowest: #FFFFFF`, `--primary: #93000B`, `--secondary: #456818`, `--tertiary: #00497F`, `--outline-variant: #E4BEB9`.
  - Dark: `--surface: #17130F`, `--surface-container-low: #1F1B17`, `--surface-container-lowest: #110D0A`, `--primary: #FFB4AB`, `--secondary: #A9D477`, `--tertiary: #A0CAFF`, `--outline-variant: #5B403D`.
- Fonts: `Montserrat` (headings/display), `Onest` (UI body/labels), `Roboto Mono` (`tabular-nums` for amounts, quantities, dates).
- Modes: `light`, `dark`, `auto` (`prefers-color-scheme: dark`).
- Layout: Desktop fixed sidebar (`256px` / `w-64`) + sticky/top header; Mobile PWA sticky compact header + fixed 5-tab bottom navigation bar.
- Strategy: Crisp Hairline & Tonal Layers (1px `outline-variant` borders, zero drop-shadows or blur).

## 6. Acceptance Invariants & Verification Gate
- Backend: `go vet ./...`, `go test -race ./...` covering auth, profile isolation, tariff snapshot immutability, inactive work-type guard, financial formula separation, calendar-month filtering, order status history, salary auto/override, CSV export, SQLite backup, and Telegram command/callback flows.
- Frontend: `npm run typecheck`, `npm run build` (producing PWA assets + manifest + service worker), component/unit tests if configured.
- Security: `./scripts/security-scan.sh`.
