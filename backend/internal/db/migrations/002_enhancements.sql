PRAGMA foreign_keys = ON;

ALTER TABLE orders ADD COLUMN is_paid INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN paid_at TEXT;

ALTER TABLE work_entries ADD COLUMN is_paid INTEGER NOT NULL DEFAULT 0;
ALTER TABLE work_entries ADD COLUMN paid_at TEXT;

ALTER TABLE monthly_accruals ADD COLUMN is_paid INTEGER NOT NULL DEFAULT 0;
ALTER TABLE monthly_accruals ADD COLUMN paid_at TEXT;

CREATE TABLE IF NOT EXISTS closed_months (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    profile_id INTEGER NOT NULL REFERENCES work_profiles(id) ON DELETE CASCADE,
    year_month TEXT NOT NULL,
    closed_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    note TEXT NOT NULL DEFAULT '',
    UNIQUE(user_id, profile_id, year_month)
);

CREATE INDEX IF NOT EXISTS idx_closed_months_lookup ON closed_months(user_id, profile_id, year_month);
