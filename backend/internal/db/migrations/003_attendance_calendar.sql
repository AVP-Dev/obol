PRAGMA foreign_keys = ON;

-- Per-day attendance exceptions for salary profiles.
-- status: worked | working | day_off | unpaid | vacation | sick | study | extra
CREATE TABLE IF NOT EXISTS profile_day_statuses (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    profile_id INTEGER NOT NULL REFERENCES work_profiles(id) ON DELETE CASCADE,
    work_date TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('worked','working','day_off','unpaid','vacation','sick','study','extra')),
    note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(profile_id, work_date)
);

CREATE INDEX IF NOT EXISTS idx_profile_day_statuses_profile_date
    ON profile_day_statuses(profile_id, work_date);

-- Cached production calendar days (isdayoff.ru, cc=by).
-- kind: 0 = working day, 1 = day off / holiday, 2 = shortened pre-holiday day.
CREATE TABLE IF NOT EXISTS production_calendar_cache (
    year_month TEXT NOT NULL,
    day_date TEXT NOT NULL,
    kind INTEGER NOT NULL CHECK (kind IN (0, 1, 2)),
    source TEXT NOT NULL DEFAULT 'isdayoff',
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (year_month, day_date)
);

-- Deduplication for Telegram attendance polls (weekly/monthly).
CREATE TABLE IF NOT EXISTS telegram_poll_alerts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    profile_id INTEGER NOT NULL REFERENCES work_profiles(id) ON DELETE CASCADE,
    period_key TEXT NOT NULL,
    sent_date TEXT NOT NULL,
    sent_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(profile_id, period_key, sent_date)
);

CREATE INDEX IF NOT EXISTS idx_telegram_poll_alerts_profile
    ON telegram_poll_alerts(profile_id, period_key);
