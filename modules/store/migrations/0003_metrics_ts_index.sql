-- modules/store/migrations/0003_metrics_ts_index.sql
-- Index on metric timestamp alone (version 3): makes the newest-metric lookup and the historical statistics scans avoid sorting the whole table.
-- Applied by modules/store on Open; the numeric filename prefix is the schema version.

CREATE INDEX IF NOT EXISTS idx_metrics_ts ON metrics(ts);
