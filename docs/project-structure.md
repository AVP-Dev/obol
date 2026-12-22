# Project Structure and File Hygiene

> Obol directory layout, ownership boundaries, and conventions.

## Directory Layout

```text
obol/
├── AGENTS.md                  # Working agreements, stack, boundaries, gates
├── docs/                      # Architecture, DESIGN manifest, ADRs, state ledger, tokens, screenshots/
├── scripts/
│   ├── verify-project.sh      # Project verification dispatcher
│   ├── security-scan.sh       # Secret baseline scanner
│   ├── auto-update.sh         # Pull-based Docker auto-updater (Linux cron)
│   ├── restore.sh             # Safe local SQLite backup restore script
│   └── verification-profile.tsv # Active required/optional verification checks
├── backend/
│   ├── go.mod / go.sum
│   ├── cmd/obol/              # Main server binary (API + Telegram bot + static PWA)
│   └── internal/
│       ├── accruals/          # Salary settings, attendance calendar, payouts, additional accruals
│       ├── analytics/         # Dashboard & calendar-month analytics
│       ├── auth/              # Password hashing, sessions, auth middleware
│       ├── buildinfo/         # Build version, commit, and timestamp metadata (ldflags)
│       ├── catalog/           # Work types & rates
│       ├── db/                # SQLite setup, embedded migrations (001..006), backup
│       ├── httpapi/           # Router, JSON helpers, middleware, rate limiter, SPA static handler
│       ├── model/             # Domain errors, currency/date helpers, calendar country resolution
│       ├── orders/            # Clients, orders, status history
│       ├── profiles/          # Work profiles & profile settings
│       ├── settings/          # App settings, CSV export, SQLite backup & sanitization
│       ├── telegram/          # Telegram Bot API client, handlers, polls, reminders, backups
│       └── timesheet/         # Work entries (timesheet + history, immutable rate snapshots)
├── frontend/
│   ├── package.json
│   ├── vite.config.ts         # Vite build config
│   ├── public/                # PWA icons, manifest, sw.js
│   └── src/
│       ├── styles/tokens.css  # Semantic theme tokens (Light/Dark/Auto)
│       ├── api/               # Typed HTTP client & DTOs
│       ├── context/           # Auth, Theme, Active Profile state
│       ├── components/        # Layout, AttendanceCalendar, modals, settings/ sections
│       └── pages/             # Dashboard, Orders, Timesheet, WorkHistory, Accruals, Catalog, Settings, Login
├── Caddyfile                  # Optional local HTTPS reverse proxy (tls internal)
├── Dockerfile
└── docker-compose.yaml
```

## Boundaries & Rules

- Backend packages under `backend/internal/*` interact through Go service/store interfaces and SQLite transactions; HTTP handlers do not duplicate SQL queries.
- Frontend components use semantic CSS variables/Tailwind classes from `frontend/src/styles/tokens.css` (no hardcoded arbitrary hex colors).
- Keep source files focused (generally 150–450 lines per file); split cleanly by responsibility.
