-- modules/store/migrations/0004_hotspot.sql
-- HostPOS WiFi tables (version 4): hotspot configuration, lists, DHCP reservations, usage, traffic samples and events.
-- Applied by modules/store on Open; the numeric filename prefix is the schema version.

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
