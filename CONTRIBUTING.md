# Contributing to Obol

Thank you for your interest in contributing to **Obol**! Bug reports, documentation improvements, ideas, and pull requests are welcome.

*(Issues and PR descriptions can be written in English or Russian.)*

## Guiding Principles

1. **Zero External Dependencies:** SQLite (`modernc.org/sqlite`, pure Go, `CGO_ENABLED=0`) is the only database. Do not introduce PostgreSQL, Redis, or external queues.
2. **Core Domain Invariants:** Follow [AGENTS.md](AGENTS.md) and [docs/DESIGN.md](docs/DESIGN.md):
   - **Profile Isolation:** Every domain record belongs to a single `work_profile_id` scoped to `user_id`.
   - **Tariff Immutability:** `work_entries` snapshots `unit`, `unit_price`, and `total_amount` at creation time.
   - **Financial Separation:** `Total Earnings = Completed Works + Fixed Salary + Additional Accruals`. Order `price` is never counted as earned income.
   - **Calendar Month Boundaries:** Monthly stats strictly span `YYYY-MM-01` through the last calendar day of the month.
3. **Design Tokens:** Use semantic CSS/Tailwind tokens from `frontend/src/styles/tokens.css` so Light, Dark, and Auto themes stay consistent.
4. **Verification First:** Every pull request should pass the full verification gate before merge.

## Development Workflow

### Prerequisites

- **Go** `1.26+` (see `backend/go.mod`)
- **Node.js** `20+` (CI uses `22`) and `npm`
- **Docker** (optional, for testing container builds)

### Local Run

```bash
# 1. Build the frontend PWA
cd frontend
npm ci
npm run build
cd ..

# 2. Run the backend (serves API + built frontend/dist)
cd backend
OBOL_STATIC_DIR=../frontend/dist OBOL_DB_PATH=./data/obol.sqlite go run ./cmd/obol
```

Open `http://localhost:8080` to create a local owner account and test your changes.

### Local Checks

Run the full verification gate before opening a PR:

```bash
./scripts/verify-project.sh
```

Individual checks:

```bash
cd backend && go vet ./... && go test -race ./...
cd frontend && npm run typecheck && npm run build
./scripts/security-scan.sh
```

## Pull Request Guidelines

- Create a focused branch from `main` (`git checkout -b feat/your-feature` or `fix/your-fix`).
- Keep changes scoped to one logical task.
- Follow Conventional Commits when possible (`feat:`, `fix:`, `docs:`, `refactor:`, `chore:`).
- Add or update tests together with behavior changes. Never weaken existing security or domain-invariant checks.
- For significant changes (SQLite schema migrations, auth/session model, financial calculation rules), open an issue first or document an ADR in `docs/decisions.md`.
- Paste the summary of `./scripts/verify-project.sh` in your PR description.

## Reporting Issues

- Open an issue in the [Issue Tracker](https://github.com/AVP-Dev/obol/issues).
- Include your Obol version/commit (from **Settings → System** footer or `/api/health`), OS/architecture, deployment method (Docker or Go binary), steps to reproduce, and redacted logs.
- For security vulnerabilities, please follow [SECURITY.md](SECURITY.md) instead of opening a public issue.
