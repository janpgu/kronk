-- Schema from a v0.3.0 database (15db174), with fixed timestamps for test data.
CREATE TABLE jobs (
    id INTEGER PRIMARY KEY,
    name TEXT UNIQUE NOT NULL,
    command TEXT NOT NULL,
    schedule_raw TEXT NOT NULL,
    schedule_cron TEXT NOT NULL,
    max_retries INTEGER DEFAULT 0,
    status TEXT DEFAULT 'active',
    created_at DATETIME,
    updated_at DATETIME,
    last_run_at DATETIME,
    next_run_at DATETIME
);

CREATE TABLE runs (
    id INTEGER PRIMARY KEY,
    job_id INTEGER REFERENCES jobs(id),
    started_at DATETIME,
    finished_at DATETIME,
    exit_code INTEGER,
    stdout TEXT,
    stderr TEXT,
    attempt INTEGER DEFAULT 1
);

INSERT INTO jobs (id, name, command, schedule_raw, schedule_cron, max_retries, status) VALUES
    (1, 'backup', 'echo done', 'every night', '0 2 * * *', 2, 'active'),
    (2, 'disabled', 'exit 9', 'every hour', '0 * * * *', 0, 'failed'),
    (3, 'paused', 'echo paused', 'every hour', '0 * * * *', 0, 'paused'),
    (4, 'unfinished', 'echo restored', 'every hour', '0 * * * *', 0, 'active');

UPDATE jobs SET created_at = '2025-01-01 01:00:00 +0000 UTC',
                updated_at = '2025-01-01 02:00:01 +0000 UTC',
                next_run_at = '2025-01-02 02:00:00 +0000 UTC';
UPDATE jobs SET last_run_at = updated_at WHERE id IN (1, 2);

INSERT INTO runs VALUES
    (1, 1, '2025-01-01 02:00:00 +0000 UTC', '2025-01-01 02:00:01 +0000 UTC', 0, 'done', '', 3),
    (2, 2, '2025-01-01 03:00:00 +0000 UTC', '2025-01-01 03:00:01 +0000 UTC', 9, '', 'failed', 1),
    (3, 4, '2025-01-01 04:00:00 +0000 UTC', NULL, NULL, NULL, NULL, 1);
