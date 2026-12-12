PRAGMA foreign_keys = ON;

-- Planned vs actual salary payouts (advance in current month, final salary in next month).
CREATE TABLE IF NOT EXISTS salary_payouts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    profile_id INTEGER NOT NULL REFERENCES work_profiles(id) ON DELETE CASCADE,
    year_month TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('advance', 'final')),
    planned_cents INTEGER NOT NULL DEFAULT 0,
    actual_cents INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'confirmed')),
    paid_date TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    notified_at TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(profile_id, year_month, kind)
);

CREATE INDEX IF NOT EXISTS idx_salary_payouts_lookup
    ON salary_payouts(user_id, profile_id, year_month);
