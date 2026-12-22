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
