# Obol Project Architecture

> Skeleton + Pluggable Domain Modules architecture for Obol (Go + SQLite + React TypeScript PWA + Go Telegram Bot).
> Update when the system undergoes structural changes.
> Changes to stable contracts and transitions between stages are governed by the [lifecycle policy](lifecycle.md).

---

## 1. Architectural Overview (Skeleton + Pluggable Modules)

Obol is a single-binary (or backend + built SPA) personal work CRM backed by a single SQLite database. All domain modules share a small, strict Skeleton and expose typed HTTP/JSON contracts consumed by both the React PWA and the Go Telegram bot logic.

```
                  ┌────────────────────────────────────────┐
                  │           SQLITE SINGLE DB             │
                  │  users, work_profiles, orders, works,  │
                  │  accruals, salary, telegram_links      │
                  └───────────────────┬────────────────────┘
                                      │
                  ┌───────────────────▼────────────────────┐
                  │               SKELETON                 │
                  │  Auth Context │ Migrations │ Finance   │
                  │  HTTP Router  │ Error DTOs │ Theme CSS │
                  └─────┬────────────────────────────┬─────┘
                        │                            │
         REST + JSON    │                            │ Internal Service Calls
                        ▼                            ▼
  ┌───────────────────────────┐        ┌───────────────────────────┐
  │       REACT PWA UI        │        │      TELEGRAM BOT (GO)    │
  │  Desktop Sidebar & Mobile │        │  Commands, Inline Keyboards│
  │  Tab Bar · Semantic Tokens│        │  Deadline Notifications   │
  └───────────────────────────┘        └───────────────────────────┘
```

### 1.1. Skeleton
- **Database & Migrations (`backend/internal/db`)**: Pure-Go SQLite (`modernc.org/sqlite`), `PRAGMA foreign_keys = ON`, `PRAGMA journal_mode = WAL`, embedded versioned SQL migrations, and atomic `VACUUM INTO` hot backups.
- **Authentication & Session Context (`backend/internal/auth`)**: Login + password hashed via `bcrypt`, opaque cryptographically random session tokens stored hashed/indexed in SQLite (`sessions` table) and delivered via `HttpOnly` cookie (with Bearer fallback for API/tests).
- **HTTP Transport & Validation (`backend/internal/httpapi`)**: Go standard library `net/http` (`http.ServeMux` method+path routing), fail-closed JSON decoding, consistent error envelope `{ "error": { "code": "...", "message": "..." } }`, request logging without leaking credentials.
- **Theme-Driven UI Foundation (`frontend/src/styles/tokens.css`)**: Semantic CSS custom properties mapped to Tailwind CSS tokens (Light, Dark, and Auto system theme switching without component edits).

### 1.2. Domain Modules (`backend/internal/*`)
- `model`: Shared validation errors, currency display symbols, date/month helpers, and production calendar country resolution (`OBOL_CALENDAR_COUNTRY` → `app_settings` → `by`).
- `buildinfo`: Build version, short commit SHA, and build timestamp injected via `-ldflags`.
- `profiles`: CRUD for `work_profiles` and `profile_settings` (enabled sections, custom fields schema, statuses, salary/schedule rules).
- `catalog`: Per-profile `work_types` (name, unit, unit_price, currency, description, is_active).
- `orders`: Per-profile `clients`, `orders` (with custom field values JSON and currency), and `order_status_history`.
- `timesheet`: `work_entries` creation/editing/deletion, automatic lookup of `unit` and `unit_price` from `work_types`, immutable snapshot of `unit`, `unit_price`, and `total_amount` at creation.
- `accruals`: `salary_settings`, `salary_monthly_overrides`, `monthly_accruals`, proportional attendance calendar (`profile_day_statuses`, `profile_day_events`, country-scoped `isdayoff.ru` cache), and `salary_payouts` (advance + final salary).
- `analytics`: Calendar-month (`YYYY-MM-01` .. `YYYY-MM-lastDay`) aggregation across all profiles or a single profile, month-over-month comparison, 6-month trend, per-currency subtotals, per-profile & per-work-type distribution, order status counters.
- `telegram`: Pure-Go Telegram Bot API client (`getUpdates` long polling + `sendMessage` + `answerCallbackQuery` + forum topics), linking code flow (`telegram_links`), work logging, orders/status updates, monthly stats, deadline alerts, attendance polls, daily work reminders, rotating backups, and app update status edits.
- `settings`: `app_settings` (theme, currency, `calendar_country`, Telegram/backup schedule), CSV export with formula neutralization, and SQLite backup creation/sanitization.

---

## 2. Data Flow

1. **Incoming request / Telegram update**: Fail-closed validation at the boundary; authenticate user (`session` cookie or linked `telegram_user_id`).
2. **Profile scoping**: Verify the target `work_profile_id` belongs to the authenticated `user_id` before any read or write.
3. **Business rules & Transaction**: Execute domain invariants (e.g., snapshotting `unit_price` into `work_entries`, recording `order_status_history` on order status changes) inside SQLite transactions.
4. **Analytics**: Compute `Earnings = SUM(work_entries.total_amount) + EffectiveFixedSalary + SUM(monthly_accruals.amount)` strictly for the requested calendar month; never include `orders.price` in earned totals.

---

## 3. Architectural Constraints and Security

- SQLite is the sole database; no PostgreSQL, Redis, or external queues.
- Passwords are stored exclusively as `bcrypt` hashes; session tokens and Telegram bot tokens are never logged or returned in unmasked API responses.
- Every query on profile-owned tables filters by `user_id` and `work_profile_id`.
- Unauthenticated requests to `/api/*` (except `/api/health`, `/api/auth/login`, `/api/auth/setup`, `/api/auth/status`) fail closed with `401 Unauthorized`.
