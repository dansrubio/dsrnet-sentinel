-- modules/store/migrations/0002_geo_cache.sql
-- Geo cache table (version 2); in its own table so geolocation payloads never pollute metrics or events.
-- Applied by modules/store on Open; the numeric filename prefix is the schema version.

CREATE TABLE IF NOT EXISTS geo_cache (
    key          TEXT PRIMARY KEY,
    payload_json TEXT NOT NULL,
    expires_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_geo_cache_expires ON geo_cache(expires_at);
