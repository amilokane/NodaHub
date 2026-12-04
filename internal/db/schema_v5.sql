CREATE TABLE notification_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    event_type TEXT NOT NULL,
    target_key TEXT NOT NULL,
    title TEXT NOT NULL,
    message TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('sent', 'failed')),
    error TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX idx_notify_created ON notification_logs(created_at DESC);
CREATE INDEX idx_notify_event_key ON notification_logs(event_type, target_key, created_at DESC);

CREATE TABLE sub_pull_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_ip TEXT NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    format TEXT NOT NULL,
    endpoint_count INTEGER NOT NULL DEFAULT 0,
    pulled_at INTEGER NOT NULL
);
CREATE INDEX idx_sub_pull_user_time ON sub_pull_logs(user_id, pulled_at DESC);

CREATE TABLE external_nodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    protocol TEXT NOT NULL,
    host TEXT NOT NULL,
    port INTEGER NOT NULL,
    config_json TEXT NOT NULL,
    raw_uri TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '[]',
    enabled INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    remark TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

CREATE TABLE relays (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'client_chain',
    entry_inbound_id INTEGER NOT NULL REFERENCES inbounds(id) ON DELETE CASCADE,
    exit_type TEXT NOT NULL,
    exit_inbound_id INTEGER REFERENCES inbounds(id) ON DELETE CASCADE,
    exit_external_id INTEGER REFERENCES external_nodes(id) ON DELETE CASCADE,
    tags TEXT NOT NULL DEFAULT '[]',
    enabled INTEGER NOT NULL DEFAULT 1,
    sort_order INTEGER NOT NULL DEFAULT 0,
    remark TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

INSERT OR IGNORE INTO settings VALUES ('telegram_config', '{}');
INSERT INTO schema_migrations VALUES (5);
