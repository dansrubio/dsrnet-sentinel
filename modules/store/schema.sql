-- modules/store/schema.sql
-- Documentation of the current SQLite schema; the executable copy is the migrations/*.sql files, keep both in sync.
-- Read by developers; the tests of modules/store check that it matches every migration concatenated.

CREATE TABLE IF NOT EXISTS schema_version (
    version INTEGER NOT NULL PRIMARY KEY
);

CREATE TABLE IF NOT EXISTS metrics (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    ts          INTEGER NOT NULL,              -- unix millis UTC
    source      TEXT NOT NULL,                 -- "iface", "ping", "dns", "http", "geo", ...
    metric      TEXT NOT NULL,                 -- "rx_rate", "tx_rate", "rtt_ms", ...
    labels_json TEXT NOT NULL DEFAULT '{}',    -- always a JSON object
    value       REAL NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_metrics_metric_ts ON metrics(metric, ts);
CREATE INDEX IF NOT EXISTS idx_metrics_source_ts ON metrics(source, ts);

CREATE TABLE IF NOT EXISTS events (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    type         TEXT NOT NULL,
    severity     TEXT NOT NULL,
    started_at   INTEGER NOT NULL,             -- unix millis UTC
    ended_at     INTEGER,                      -- NULL while open
    labels_json  TEXT NOT NULL DEFAULT '{}',   -- always a JSON object
    payload_json TEXT NOT NULL DEFAULT '{}'    -- always a JSON object
);

CREATE INDEX IF NOT EXISTS idx_events_type_started ON events(type, started_at);
CREATE INDEX IF NOT EXISTS idx_events_ended ON events(ended_at);

CREATE TABLE IF NOT EXISTS geo_cache (
    key          TEXT PRIMARY KEY,
    payload_json TEXT NOT NULL,
    expires_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_geo_cache_expires ON geo_cache(expires_at);

CREATE INDEX IF NOT EXISTS idx_metrics_ts ON metrics(ts);
CREATE TABLE IF NOT EXISTS hotspot_config (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    config_json TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS hotspot_labels (
    mac TEXT PRIMARY KEY,
    label TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS hotspot_whitelist (
    mac TEXT PRIMARY KEY,
    name TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS hotspot_blacklist (
    mac TEXT PRIMARY KEY,
    name TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    blocked_at INTEGER NOT NULL,
    active INTEGER NOT NULL DEFAULT 1,
    unblocked_at INTEGER
);

CREATE TABLE IF NOT EXISTS hotspot_reservations (
    mac TEXT PRIMARY KEY,
    ip TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS hotspot_usage (
    mac TEXT PRIMARY KEY,
    total_down INTEGER NOT NULL DEFAULT 0,
    total_up INTEGER NOT NULL DEFAULT 0,
    day_key TEXT NOT NULL DEFAULT '',
    day_down INTEGER NOT NULL DEFAULT 0,
    day_up INTEGER NOT NULL DEFAULT 0,
    month_key TEXT NOT NULL DEFAULT '',
    month_down INTEGER NOT NULL DEFAULT 0,
    month_up INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS hotspot_device_traffic (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ts INTEGER NOT NULL,
    mac TEXT NOT NULL,
    down_bytes INTEGER NOT NULL,
    up_bytes INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_hotspot_device_traffic_ts ON hotspot_device_traffic(ts);
CREATE INDEX IF NOT EXISTS idx_hotspot_device_traffic_mac_ts ON hotspot_device_traffic(mac, ts);

CREATE TABLE IF NOT EXISTS hotspot_traffic (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ts INTEGER NOT NULL,
    download_bps REAL NOT NULL,
    upload_bps REAL NOT NULL,
    connected INTEGER NOT NULL,
    running INTEGER NOT NULL,
    rx_total INTEGER NOT NULL DEFAULT 0,
    tx_total INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_hotspot_traffic_ts ON hotspot_traffic(ts);

CREATE TABLE IF NOT EXISTS hotspot_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ts INTEGER NOT NULL,
    type TEXT NOT NULL,
    severity TEXT NOT NULL,
    device_mac TEXT NOT NULL DEFAULT '',
    device_name TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL DEFAULT '',
    details TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_hotspot_events_ts ON hotspot_events(ts);
CREATE INDEX IF NOT EXISTS idx_hotspot_events_type_ts ON hotspot_events(type, ts);
CREATE INDEX IF NOT EXISTS idx_hotspot_events_mac_ts ON hotspot_events(device_mac, ts);
