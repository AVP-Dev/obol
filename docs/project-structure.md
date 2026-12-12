# Project Structure and File Hygiene

> Obol directory layout, ownership boundaries, and conventions.

## Directory Layout

```text
obol/
├── AGENTS.md                  # Working agreements, stack, boundaries, gates
├── docs/                      # Architecture, DESIGN manifest, ADRs, state ledger, tokens
├── scripts/
│   ├── verify-project.sh      # Project verification dispatcher
│   ├── security-scan.sh       # Secret baseline scanner
│   └── verification-profile.tsv # Active required/optional verification checks
├── backend/
│   ├── go.mod / go.sum
│   ├── cmd/obol/              # Main server binary (API + Telegram bot + static PWA)
│   └── internal/
│       ├── auth/              # Password hashing, sessions, auth middleware
│       ├── db/                # SQLite setup, embedded migrations, backup
│       ├── profiles/          # Work profiles & profile settings
│       ├── catalog/           # Work types & rates
│       ├── orders/            # Clients, orders, status history
│       ├── timesheet/         # Work entries (timesheet + history)
│       ├── accruals/          # Salary settings, monthly overrides, additional accruals
│       ├── analytics/         # Dashboard & calendar-month analytics
│       ├── telegram/          # Telegram Bot API client, handlers, deadline notifier
│       ├── settings/          # App settings, CSV export, SQLite backup HTTP handlers
│       └── httpapi/           # Router, JSON helpers, middleware, integration tests
├── frontend/
│   ├── package.json
│   ├── vite.config.ts         # Vite + PWA manifest + service worker build
│   ├── public/                # PWA icons, manifest, sw.js
│   └── src/
│       ├── styles/tokens.css  # Semantic theme tokens (Light/Dark/Auto)
│       ├── api/               # Typed HTTP client & DTOs
│       ├── context/           # Auth, Theme, Active Profile state
│       ├── components/        # Layout (Desktop Sidebar + Mobile Tab Bar), reusable UI
│       └── pages/             # Dashboard, Orders, Timesheet, WorkHistory, Accruals, Catalog, Settings, Login
└── stitch_worktrack_crm/      # Reference design mockups & design system spec (read-only)
```

## Boundaries & Rules

- Keep `stitch_worktrack_crm/` read-only as the design reference.
- Backend packages under `backend/internal/*` interact through Go service/store interfaces and SQLite transactions; HTTP handlers do not duplicate SQL queries.
- Frontend components use semantic CSS variables/Tailwind classes from `frontend/src/styles/tokens.css` (no hardcoded arbitrary hex colors).
- Keep source files focused (generally 150–450 lines per file); split cleanly by responsibility.
