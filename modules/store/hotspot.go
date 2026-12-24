// modules/store/hotspot.go
// SQLite implementation of hotspot.Repository: configuration, lists, traffic and events.
// Used by the HostPOS WiFi module; depends on modules/hotspot, store.go and the standard library.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/hotspot"
)

// HotspotRepository persists HostPOS WiFi data in a Store opened with Open.
type HotspotRepository struct{ s *Store }

// NewHotspotRepository wraps a writable Store as a hotspot repository.
func NewHotspotRepository(s *Store) (*HotspotRepository, error) {
	if s == nil {
		return nil, errors.New("store: hotspot repository: nil store")
	}
	if s.readOnly {
		return nil, fmt.Errorf("store: hotspot repository: %w", ErrReadOnly)
	}
	return &HotspotRepository{s: s}, nil
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func fromMS(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
}

// LoadConfig loads the singleton hotspot configuration.
func (r *HotspotRepository) LoadConfig(ctx context.Context) (hotspot.Config, bool, error) {
	var raw string
	err := r.s.db.QueryRowContext(ctx, `SELECT config_json FROM hotspot_config WHERE id = 1`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return hotspot.Config{}, false, nil
	}
	if err != nil {
		return hotspot.Config{}, false, fmt.Errorf("hotspot store: load config: %w", err)
	}
	var cfg hotspot.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return hotspot.Config{}, false, fmt.Errorf("hotspot store: decode config: %w", err)
	}
	return cfg, true, nil
}

// SaveConfig replaces the singleton hotspot configuration.
func (r *HotspotRepository) SaveConfig(ctx context.Context, cfg hotspot.Config) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("hotspot store: encode config: %w", err)
	}
	_, err = r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_config (id, config_json, updated_at) VALUES (1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET config_json = excluded.config_json, updated_at = excluded.updated_at`,
		string(raw), time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("hotspot store: save config: %w", err)
	}
	return nil
}

// ListLabels returns custom labels keyed by MAC.
func (r *HotspotRepository) ListLabels(ctx context.Context) (map[string]string, error) {
	rows, err := r.s.db.QueryContext(ctx, `SELECT mac, label FROM hotspot_labels`)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: list labels: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var mac, label string
		if err := rows.Scan(&mac, &label); err != nil {
			return nil, fmt.Errorf("hotspot store: scan label: %w", err)
		}
		out[mac] = label
	}
	return out, rows.Err()
}

// SetLabel sets or deletes (empty) the label of a MAC.
func (r *HotspotRepository) SetLabel(ctx context.Context, mac, label string) error {
	if strings.TrimSpace(label) == "" {
		_, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_labels WHERE mac = ?`, mac)
		return err
	}
	_, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_labels (mac, label, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET label = excluded.label, updated_at = excluded.updated_at`,
		mac, label, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("hotspot store: set label: %w", err)
	}
	return nil
}

// ListWhitelist returns all whitelist entries.
func (r *HotspotRepository) ListWhitelist(ctx context.Context) ([]hotspot.WhitelistEntry, error) {
	rows, err := r.s.db.QueryContext(ctx,
		`SELECT mac, name, label, created_at FROM hotspot_whitelist ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: list whitelist: %w", err)
	}
	defer rows.Close()
	var out []hotspot.WhitelistEntry
	for rows.Next() {
		var e hotspot.WhitelistEntry
		var created int64
		if err := rows.Scan(&e.MAC, &e.Name, &e.Label, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMS(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

// PutWhitelist inserts or replaces a whitelist entry.
func (r *HotspotRepository) PutWhitelist(ctx context.Context, e hotspot.WhitelistEntry) error {
	_, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_whitelist (mac, name, label, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET name = excluded.name, label = excluded.label,
		 created_at = CASE WHEN hotspot_whitelist.created_at = 0 THEN excluded.created_at
		 ELSE hotspot_whitelist.created_at END`,
		e.MAC, e.Name, e.Label, ms(e.CreatedAt))
	if err != nil {
		return fmt.Errorf("hotspot store: put whitelist: %w", err)
	}
	return nil
}

// DeleteWhitelist removes a MAC from the whitelist.
func (r *HotspotRepository) DeleteWhitelist(ctx context.Context, mac string) error {
	_, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_whitelist WHERE mac = ?`, mac)
	return err
}

// ListBlacklist returns active records (or all, including history when includeInactive).
func (r *HotspotRepository) ListBlacklist(ctx context.Context, includeInactive bool) ([]hotspot.BlacklistEntry, error) {
	q := `SELECT mac, name, label, reason, blocked_at, active, COALESCE(unblocked_at, 0) FROM hotspot_blacklist`
	if !includeInactive {
		q += ` WHERE active = 1`
	}
	rows, err := r.s.db.QueryContext(ctx, q+` ORDER BY blocked_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: list blacklist: %w", err)
	}
	defer rows.Close()
	var out []hotspot.BlacklistEntry
	for rows.Next() {
		var e hotspot.BlacklistEntry
		var blocked, unblocked int64
		var active int
		if err := rows.Scan(&e.MAC, &e.Name, &e.Label, &e.Reason, &blocked, &active, &unblocked); err != nil {
			return nil, err
		}
		e.BlockedAt = fromMS(blocked)
		e.UnblockedAt = fromMS(unblocked)
		e.Active = active != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

// PutBlacklist inserts or replaces a blacklist record.
func (r *HotspotRepository) PutBlacklist(ctx context.Context, e hotspot.BlacklistEntry) error {
	var unblocked any
	if !e.UnblockedAt.IsZero() {
		unblocked = ms(e.UnblockedAt)
	}
	active := 0
	if e.Active {
		active = 1
	}
	_, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_blacklist (mac, name, label, reason, blocked_at, active, unblocked_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET name = excluded.name, label = excluded.label,
		 reason = excluded.reason, blocked_at = excluded.blocked_at, active = excluded.active,
		 unblocked_at = excluded.unblocked_at`,
		e.MAC, e.Name, e.Label, e.Reason, ms(e.BlockedAt), active, unblocked)
	if err != nil {
		return fmt.Errorf("hotspot store: put blacklist: %w", err)
	}
	return nil
}

// DeleteBlacklist removes a blacklist record permanently.
func (r *HotspotRepository) DeleteBlacklist(ctx context.Context, mac string) error {
	_, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_blacklist WHERE mac = ?`, mac)
	return err
}

// ListReservations returns DHCP reservations ordered by IP.
func (r *HotspotRepository) ListReservations(ctx context.Context) ([]hotspot.Reservation, error) {
	rows, err := r.s.db.QueryContext(ctx, `SELECT mac, ip, name, created_at FROM hotspot_reservations ORDER BY name, mac`)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: list reservations: %w", err)
	}
	defer rows.Close()
	var out []hotspot.Reservation
	for rows.Next() {
		var e hotspot.Reservation
		var created int64
		if err := rows.Scan(&e.MAC, &e.IP, &e.Name, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMS(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

// PutReservation inserts or replaces a reservation.
func (r *HotspotRepository) PutReservation(ctx context.Context, e hotspot.Reservation) error {
	_, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_reservations (mac, ip, name, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET ip = excluded.ip, name = excluded.name, created_at = excluded.created_at`,
		e.MAC, e.IP, e.Name, ms(e.CreatedAt))
	if err != nil {
		return fmt.Errorf("hotspot store: put reservation: %w", err)
	}
	return nil
}

// DeleteReservation removes a reservation.
func (r *HotspotRepository) DeleteReservation(ctx context.Context, mac string) error {
	_, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_reservations WHERE mac = ?`, mac)
	return err
}

// AddTrafficSample stores one periodic hotspot sample.
func (r *HotspotRepository) AddTrafficSample(ctx context.Context, s hotspot.TrafficSample) error {
	running := 0
	if s.Running {
		running = 1
	}
	_, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_traffic (ts, download_bps, upload_bps, connected, running, rx_total, tx_total)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ms(s.TS), s.DownloadBPS, s.UploadBPS, s.Connected, running, s.RxTotal, s.TxTotal)
	if err != nil {
		return fmt.Errorf("hotspot store: add traffic sample: %w", err)
	}
	return nil
}

// QueryTrafficSamples returns samples in range, ascending by timestamp.
func (r *HotspotRepository) QueryTrafficSamples(ctx context.Context, tr hotspot.TimeRange, limit int) ([]hotspot.TrafficSample, error) {
	order := ` ORDER BY ts ASC`
	args := []any{ms(tr.From), ms(tr.To)}
	if limit > 0 {
		order = ` ORDER BY ts DESC LIMIT ?`
		args = append(args, limit)
	}
	rows, err := r.s.db.QueryContext(ctx,
		`SELECT ts, download_bps, upload_bps, connected, running, rx_total, tx_total
		 FROM hotspot_traffic WHERE ts >= ? AND ts <= ?`+order, args...)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: query traffic: %w", err)
	}
	defer rows.Close()
	var out []hotspot.TrafficSample
	for rows.Next() {
		var s hotspot.TrafficSample
		var ts int64
		var running int
		if err := rows.Scan(&ts, &s.DownloadBPS, &s.UploadBPS, &s.Connected, &running, &s.RxTotal, &s.TxTotal); err != nil {
			return nil, err
		}
		s.TS, s.Running = fromMS(ts), running != 0
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if limit > 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, nil
}

// AddDeviceTraffic stores per-device delta samples in one transaction.
func (r *HotspotRepository) AddDeviceTraffic(ctx context.Context, samples []hotspot.DeviceTrafficSample) error {
	if len(samples) == 0 {
		return nil
	}
	tx, err := r.s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("hotspot store: device traffic tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO hotspot_device_traffic (ts, mac, down_bytes, up_bytes) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, s := range samples {
		if _, err := stmt.ExecContext(ctx, ms(s.TS), s.MAC, s.DownBytes, s.UpBytes); err != nil {
			return fmt.Errorf("hotspot store: add device traffic: %w", err)
		}
	}
	return tx.Commit()
}

// QueryDeviceConsumption aggregates per-device transfer in the range.
func (r *HotspotRepository) QueryDeviceConsumption(ctx context.Context, tr hotspot.TimeRange) ([]hotspot.DeviceConsumption, error) {
	rows, err := r.s.db.QueryContext(ctx,
		`SELECT mac, COALESCE(SUM(down_bytes), 0), COALESCE(SUM(up_bytes), 0)
		 FROM hotspot_device_traffic WHERE ts >= ? AND ts <= ? GROUP BY mac`, ms(tr.From), ms(tr.To))
	if err != nil {
		return nil, fmt.Errorf("hotspot store: device consumption: %w", err)
	}
	defer rows.Close()
	var out []hotspot.DeviceConsumption
	for rows.Next() {
		var c hotspot.DeviceConsumption
		var down, up int64
		if err := rows.Scan(&c.MAC, &down, &up); err != nil {
			return nil, err
		}
		if down < 0 {
			down = 0
		}
		if up < 0 {
			up = 0
		}
		c.Download, c.Upload = uint64(down), uint64(up)
		c.Total = c.Download + c.Upload
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListDeviceUsage returns persistent per-device counters keyed by MAC.
func (r *HotspotRepository) ListDeviceUsage(ctx context.Context) (map[string]hotspot.DeviceUsage, error) {
	rows, err := r.s.db.QueryContext(ctx,
		`SELECT mac, total_down, total_up, day_key, day_down, day_up, month_key, month_down, month_up, updated_at
		 FROM hotspot_usage`)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: list usage: %w", err)
	}
	defer rows.Close()
	out := map[string]hotspot.DeviceUsage{}
	for rows.Next() {
		var u hotspot.DeviceUsage
		var updated int64
		if err := rows.Scan(&u.MAC, &u.TotalDown, &u.TotalUp, &u.DayKey, &u.DayDown, &u.DayUp,
			&u.MonthKey, &u.MonthDown, &u.MonthUp, &updated); err != nil {
			return nil, err
		}
		u.UpdatedAt = fromMS(updated)
		out[u.MAC] = u
	}
	return out, rows.Err()
}

// UpsertDeviceUsage stores cumulative per-device counters.
func (r *HotspotRepository) UpsertDeviceUsage(ctx context.Context, u hotspot.DeviceUsage) error {
	_, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_usage (mac, total_down, total_up, day_key, day_down, day_up,
		 month_key, month_down, month_up, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(mac) DO UPDATE SET total_down = excluded.total_down, total_up = excluded.total_up,
		 day_key = excluded.day_key, day_down = excluded.day_down, day_up = excluded.day_up,
		 month_key = excluded.month_key, month_down = excluded.month_down, month_up = excluded.month_up,
		 updated_at = excluded.updated_at`,
		u.MAC, u.TotalDown, u.TotalUp, u.DayKey, u.DayDown, u.DayUp,
		u.MonthKey, u.MonthDown, u.MonthUp, ms(u.UpdatedAt))
	if err != nil {
		return fmt.Errorf("hotspot store: upsert usage: %w", err)
	}
	return nil
}

// AddEvent inserts an event and returns its row id.
func (r *HotspotRepository) AddEvent(ctx context.Context, e hotspot.Event) (int64, error) {
	res, err := r.s.db.ExecContext(ctx,
		`INSERT INTO hotspot_events (ts, type, severity, device_mac, device_name, message, details)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ms(e.TS), e.Type, e.Severity, e.DeviceMAC, e.DeviceName, e.Message, e.Details)
	if err != nil {
		return 0, fmt.Errorf("hotspot store: add event: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}

// QueryEvents returns newest-first events matching filter.
func (r *HotspotRepository) QueryEvents(ctx context.Context, f hotspot.EventFilter) ([]hotspot.Event, error) {
	q := `SELECT id, ts, type, severity, device_mac, device_name, message, details FROM hotspot_events WHERE 1 = 1`
	var args []any
	if len(f.Types) > 0 {
		q += ` AND type IN (` + strings.TrimSuffix(strings.Repeat("?,", len(f.Types)), ",") + `)`
		for _, t := range f.Types {
			args = append(args, t)
		}
	}
	if !f.From.IsZero() {
		q += ` AND ts >= ?`
		args = append(args, ms(f.From))
	}
	if !f.To.IsZero() {
		q += ` AND ts <= ?`
		args = append(args, ms(f.To))
	}
	if f.Query != "" {
		q += ` AND (LOWER(device_mac) LIKE ? OR LOWER(device_name) LIKE ? OR LOWER(message) LIKE ? OR LOWER(details) LIKE ? OR type LIKE ?)`
		like := "%" + strings.ToLower(f.Query) + "%"
		args = append(args, like, like, like, like, like)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 500
	}
	q += ` ORDER BY ts DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := r.s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("hotspot store: query events: %w", err)
	}
	defer rows.Close()
	var out []hotspot.Event
	for rows.Next() {
		var e hotspot.Event
		var ts int64
		if err := rows.Scan(&e.ID, &ts, &e.Type, &e.Severity, &e.DeviceMAC, &e.DeviceName, &e.Message, &e.Details); err != nil {
			return nil, err
		}
		e.TS = fromMS(ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

// MaxConnectedSince returns the highest connected count observed since a time.
func (r *HotspotRepository) MaxConnectedSince(ctx context.Context, from time.Time) (int, error) {
	var max int
	err := r.s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(connected), 0) FROM hotspot_traffic WHERE connected > 0 AND ts >= ?`, ms(from)).Scan(&max)
	if err != nil {
		return 0, fmt.Errorf("hotspot store: max connected: %w", err)
	}
	return max, nil
}

// PruneHotspot removes old high-frequency samples while keeping events for 180 extra days.
func (r *HotspotRepository) PruneHotspot(ctx context.Context, before time.Time) error {
	cutoff := ms(before)
	if _, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_traffic WHERE ts < ?`, cutoff); err != nil {
		return fmt.Errorf("hotspot store: prune traffic: %w", err)
	}
	if _, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_device_traffic WHERE ts < ?`, cutoff); err != nil {
		return fmt.Errorf("hotspot store: prune device traffic: %w", err)
	}
	eventCutoff := ms(before.AddDate(0, 0, -180))
	if _, err := r.s.db.ExecContext(ctx, `DELETE FROM hotspot_events WHERE ts < ?`, eventCutoff); err != nil {
		return fmt.Errorf("hotspot store: prune events: %w", err)
	}
	return nil
}
