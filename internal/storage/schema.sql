CREATE TABLE IF NOT EXISTS subscriptions (
    id TEXT PRIMARY KEY NOT NULL,
    source TEXT,
    usage_header TEXT NOT NULL DEFAULT '',
    clash_yaml TEXT,
    update_hours INTEGER NOT NULL DEFAULT 0 CHECK (update_hours >= 0),
    updated_at INTEGER NOT NULL,
    CHECK (source IS NOT NULL OR update_hours = 0)
);

CREATE TABLE IF NOT EXISTS nodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    subscription TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    protocol TEXT NOT NULL,
    spec TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS by_subscription ON nodes(subscription);

CREATE TABLE IF NOT EXISTS traffic (
    day TEXT NOT NULL,
    dimension TEXT NOT NULL,
    name TEXT NOT NULL,
    up INTEGER NOT NULL,
    down INTEGER NOT NULL,
    PRIMARY KEY (day, dimension, name)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY NOT NULL,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS proxy_selections (
    group_name TEXT PRIMARY KEY NOT NULL,
    member TEXT NOT NULL
) WITHOUT ROWID;
