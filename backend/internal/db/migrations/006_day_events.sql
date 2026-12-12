PRAGMA foreign_keys = ON;

-- Allow empty status in profile_day_statuses when storing a day note,
-- preserving all existing rows.
CREATE TABLE profile_day_statuses_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    profile_id INTEGER NOT NULL REFERENCES work_profiles(id) ON DELETE CASCADE,
    work_date TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT '' CHECK (status IN ('','worked','working','day_off','unpaid','vacation','sick','study','extra')),
    note TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(profile_id, work_date)
);

INSERT INTO profile_day_statuses_new (id, profile_id, work_date, status, note, created_at, updated_at)
SELECT id, profile_id, work_date, status, note, created_at, updated_at
FROM profile_day_statuses;

DROP TABLE profile_day_statuses;
ALTER TABLE profile_day_statuses_new RENAME TO profile_day_statuses;

CREATE INDEX IF NOT EXISTS idx_profile_day_statuses_profile_date
    ON profile_day_statuses(profile_id, work_date);

-- Multiple important events / notes per day per profile.
CREATE TABLE IF NOT EXISTS profile_day_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    profile_id INTEGER NOT NULL REFERENCES work_profiles(id) ON DELETE CASCADE,
    work_date TEXT NOT NULL,
    title TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX IF NOT EXISTS idx_profile_day_events_profile_date
    ON profile_day_events(profile_id, work_date);

-- Migrate any existing non-empty day notes into profile_day_events.
INSERT INTO profile_day_events (profile_id, work_date, title, created_at)
SELECT profile_id, work_date, trim(note), created_at
FROM profile_day_statuses
WHERE trim(note) != '';
