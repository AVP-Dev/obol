# Obol — Personal Work Accounting & Order Management System

Obol is a personal PWA and backend platform for managing multiple independent work directions (`work_profiles`), tracking completed work (`work_entries`), managing orders/clients (`orders`, `clients`), controlling deadlines, calculating earnings (`Works + Fixed Salary + Additional Accruals`), and interacting via a Telegram bot.

This file contains the project's working agreements derived from `agent-starter-kit` and [docs/onboarding-protocol.md](docs/onboarding-protocol.md).

## Project context

- **Stack and versions:**
  - Backend & Telegram Bot: Go `1.26.x` (`backend/go.mod`), `modernc.org/sqlite` (single primary SQLite database, no PostgreSQL/Redis), `golang.org/x/crypto/bcrypt`, standard library `net/http`.
  - Frontend PWA: TypeScript + React + Vite + Tailwind CSS (`frontend/package.json`), Material Symbols Outlined + Montserrat / Onest / Roboto Mono fonts, PWA manifest + Service Worker.
  - Visual Design Tokens: `frontend/src/styles/tokens.css` (Crimson Brick & Sage palette, Light/Dark/Auto).
- **Structure and module owners:**
  - `backend/cmd/obol/` — HTTP server + Telegram bot entrypoint and SPA static embedding/serving.
  - `backend/internal/db/` — SQLite connection, WAL/foreign-keys pragmas, embedded versioned SQL migrations, backup (`VACUUM INTO`).
  - `backend/internal/auth/` — User credentials (bcrypt), session tokens, auth middleware.
  - `backend/internal/buildinfo/` — Build version, commit SHA, and build timestamp (`ldflags`).
  - `backend/internal/model/` — Domain errors, currency/date helpers, production calendar country resolution.
  - `backend/internal/httpapi/` — REST router, middleware, rate limiter, SPA static serving.
  - `backend/internal/profiles/` — `work_profiles` and `profile_settings` (enabled sections, custom fields, statuses, payment rules).
  - `backend/internal/catalog/` — `work_types` (per-profile work items, units, rates, currency, active status).
  - `backend/internal/orders/` — `clients`, `orders`, `order_status_history`, custom fields per profile.
  - `backend/internal/timesheet/` — `work_entries` (timesheet + work history, immutable rate snapshot at creation).
  - `backend/internal/accruals/` — `salary_settings`, overrides, attendance calendar (`isdayoff.ru` cache), payouts, and `monthly_accruals`.
  - `backend/internal/analytics/` — Dashboard & monthly reports (calendar month 1..last day, works + salary + accruals, previous month comparison, profile/work-type breakdown).
  - `backend/internal/telegram/` — Pure-Go Telegram Bot API poller, linking codes (`telegram_links`), work logging, orders, stats, deadline alerts, polls, reminders, backups.
  - `backend/internal/settings/` — `app_settings` (incl. `calendar_country`), CSV export, SQLite backup download & sanitization.
  - `frontend/src/` — React PWA (`styles/tokens.css`, `api/`, `components/`, `pages/`, `hooks/`).
- **Development and verification commands:**
  - Backend tests & static checks: `cd backend && go vet ./... && go test ./...`
  - Frontend typecheck & build: `cd frontend && npm run typecheck && npm run build`
  - Security baseline: `./scripts/security-scan.sh`
  - Full Acceptance Gate: `./scripts/verify-project.sh` (configured in `scripts/verification-profile.tsv`)
- **Operational stage and review triggers:**
  - Current stage: `Prototype / MVP` with `Production / Real Data` integrity invariants active for financial calculations, password hashing, SQLite migrations, and backups (see [docs/lifecycle.md](docs/lifecycle.md)).
  - Reconsider stage to `Production / Real Data` upon deployment with live user financial records or public internet exposure (enable HTTPS/TLS reverse proxy, automated backup rotation, rate limiting).

## Mandatory boundaries

The human approvals in this section form the Confirmation Gate. Technical verification does not substitute for explicit approval.

| Zone | Authority |
|---|---|
| Zone 1 | The agent implements reversible changes within the accepted contract. |
| Zone 2 | The human approves a contract change; the agent implements and verifies it. |
| Zone 3 | Irreversible operations and critical decisions remain under human control; execution requires separate authorization. |

- Preserve existing data, other contributors' changes, and user instructions. Validate inputs at trust boundaries and retain error context without disclosing secrets.
- Before changing a stored-data schema (post-initial release), access model, agreed interservice contract, security protocol, or financial transaction rules, obtain explicit approval for the specific change. Briefly state the rationale, affected components, and plan.
- Obtain approval for irreversible operations and publication. Maintain test verifiability and report actual verification results.
- Obtain approval for new external services, paid dependencies, data transfers outside the accepted boundary, significant stack changes (e.g., adding external DBs), and weakening mandatory checks.
- Apply the [lifecycle policy](docs/lifecycle.md) according to the risk of the affected subsystem, including small changes involving real data and financial operations. Security, data integrity, and profile isolation are mandatory at every stage.
- Before committing, inspect status and diff and stage only task-related files. Follow Conventional Commits if used. Pushes, PRs, and releases are separate actions performed on request.

## Working guidance

- Make the smallest coherent change. For substantial decision points, record invariants, failure conditions, and acceptance criteria in [docs/DESIGN.md](docs/DESIGN.md).
- Keep files focused and cohesive (300–500 lines guideline for source files). See [docs/project-structure.md](docs/project-structure.md).
- Apply [docs/architecture.md](docs/architecture.md) and [docs/theme-tokens.md](docs/theme-tokens.md). All UI colors and typography must use the semantic design tokens from `frontend/src/styles/tokens.css`; verify Light, Dark, and Auto theme modes plus Desktop and Mobile PWA viewports.
- Core domain invariants:
  1. **Profile Isolation:** Every domain entity (`work_types`, `work_entries`, `clients`, `orders`, `monthly_accruals`, `salary_settings`, `profile_settings`) belongs to a single `work_profile_id` scoped to `user_id`. Queries for a profile must never leak data from another profile.
  2. **Tariff Immutability:** `work_entries` snapshots `unit`, `unit_price`, and `total_amount` at creation time. Modifying `work_types.unit_price` or deactivating a `work_type` never alters historical `work_entries`.
  3. **Financial Separation:** `Total Earnings = Completed Works + Fixed Salary + Additional Accruals`. Order `price` is never counted as earned income.
  4. **Calendar Month Boundaries:** Monthly stats strictly span `YYYY-MM-01` through the last calendar day of that month.

## Execution and completion

- Implement the full agreed scope within authorized boundaries. Continue the next authorized step without redundant confirmation; preserve the Confirmation Gate and explicit hard limits.
- Stop when all agreed deliverables and applicable acceptance criteria for the requested boundary are satisfied.

## Result verification

1. Identify what is affected and record baseline verification results when necessary.
2. Run project checks relevant to the change; add regression tests for behavior changes.
3. Run unfiltered `./scripts/verify-project.sh` for the full Acceptance Gate before declaring completion.
4. Report what was completed, exact test results, and any unavailable checks.
5. Update [docs/decisions.md](docs/decisions.md) for architectural decisions and [docs/state.md](docs/state.md) at meaningful milestones.
