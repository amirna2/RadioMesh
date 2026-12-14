// Package store keeps hubs and frames in a SQLite database.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"radiomesh/console/backend/internal/contract"
)

// Hub is one hub as the console knows it.
type Hub struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Fw        string    `json:"fw"`
	IP        string    `json:"ip"`
	Inclusion string    `json:"inclusion"`
	Online    bool      `json:"online"`
	Contract  int       `json:"contract"`
	WifiRssi  *int      `json:"wifiRssi,omitempty"`
	Up        int64     `json:"up"`
	Dropped   int64     `json:"dropped"`
	LastSeen  time.Time `json:"lastSeen"`
}

// Frame is one frame a hub received from the mesh, with its arrival time at the console.
type Frame struct {
	ID  int64  `json:"id"`
	Hub string `json:"hub"`
	contract.Rx
	ReceivedAt time.Time `json:"receivedAt"`
}

// Store is the console database.
type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS hubs (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL DEFAULT '',
    contract  INTEGER NOT NULL DEFAULT 0,
    fw        TEXT NOT NULL DEFAULT '',
    ip        TEXT NOT NULL DEFAULT '',
    wifi_rssi INTEGER,
    uptime    INTEGER NOT NULL DEFAULT 0,
    inclusion TEXT NOT NULL DEFAULT '',
    dropped   INTEGER NOT NULL DEFAULT 0,
    online    INTEGER NOT NULL DEFAULT 0,
    last_seen INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS frames (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    hub_id      TEXT NOT NULL,
    device_id   TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    dst         TEXT NOT NULL,
    topic       INTEGER NOT NULL,
    dev_type    INTEGER NOT NULL,
    hops        INTEGER NOT NULL,
    last_hop    TEXT NOT NULL,
    fc          INTEGER NOT NULL,
    rssi        INTEGER NOT NULL,
    snr         REAL NOT NULL,
    len         INTEGER NOT NULL,
    data        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS frames_by_device ON frames (hub_id, device_id, id);
`

// Open creates dir and the database in it if needed, and marks every hub offline: a hub is
// online only once it has said so to this run of the console.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "rmconsole.db"))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	// One connection: every caller is serialized and there is no locking to configure.
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{
		`PRAGMA journal_mode = WAL`,
		schema,
		`UPDATE hubs SET online = 0, inclusion = ''`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: %w", err)
		}
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// ApplyStatus records a status message from a hub and returns the hub as stored. A status
// with Online false (the last-will) only marks the hub offline; its other fields are kept.
func (s *Store) ApplyStatus(hub string, st contract.Status, at time.Time) (Hub, error) {
	var err error
	if st.Online {
		_, err = s.db.Exec(`
INSERT INTO hubs (id, name, contract, fw, ip, wifi_rssi, uptime, inclusion, dropped, online, last_seen)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name, contract = excluded.contract, fw = excluded.fw, ip = excluded.ip,
    wifi_rssi = excluded.wifi_rssi, uptime = excluded.uptime, inclusion = excluded.inclusion,
    dropped = excluded.dropped, online = 1, last_seen = excluded.last_seen`,
			hub, st.Name, st.Contract, st.Fw, st.IP, st.WifiRssi, st.Up, st.Inclusion, st.Dropped,
			at.UnixMilli())
	} else {
		_, err = s.db.Exec(`
INSERT INTO hubs (id, last_seen) VALUES (?, ?)
ON CONFLICT (id) DO UPDATE SET online = 0, inclusion = ''`,
			hub, at.UnixMilli())
	}
	if err != nil {
		return Hub{}, fmt.Errorf("store: apply status: %w", err)
	}
	return s.hub(hub)
}

// EnsureHub returns the hub, creating it offline with empty fields if it is not known.
func (s *Store) EnsureHub(hub string, at time.Time) (Hub, error) {
	_, err := s.db.Exec(`INSERT INTO hubs (id, last_seen) VALUES (?, ?) ON CONFLICT (id) DO NOTHING`,
		hub, at.UnixMilli())
	if err != nil {
		return Hub{}, fmt.Errorf("store: ensure hub: %w", err)
	}
	return s.hub(hub)
}

// HasHub reports whether the hub is known.
func (s *Store) HasHub(hub string) (bool, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM hubs WHERE id = ?`, hub).Scan(&n); err != nil {
		return false, fmt.Errorf("store: has hub: %w", err)
	}
	return n > 0, nil
}

// AddFrame stores one frame received by a hub.
func (s *Store) AddFrame(hub string, rx contract.Rx, at time.Time) (Frame, error) {
	at = at.UTC().Truncate(time.Millisecond)
	res, err := s.db.Exec(`
INSERT INTO frames (hub_id, device_id, received_at, dst, topic, dev_type, hops, last_hop, fc, rssi, snr, len, data)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		hub, rx.Src, at.UnixMilli(), rx.Dst, rx.Topic, rx.DevType, rx.Hops, rx.LastHop, rx.Fc,
		rx.Rssi, rx.Snr, rx.Len, rx.Data)
	if err != nil {
		return Frame{}, fmt.Errorf("store: add frame: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Frame{}, fmt.Errorf("store: add frame: %w", err)
	}
	return Frame{ID: id, Hub: hub, Rx: rx, ReceivedAt: at}, nil
}

// Hubs returns every hub, ordered by ID. The result is never nil.
func (s *Store) Hubs() ([]Hub, error) {
	rows, err := s.db.Query(hubSelect + ` ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: hubs: %w", err)
	}
	defer rows.Close()
	hubs := []Hub{}
	for rows.Next() {
		h, err := scanHub(rows)
		if err != nil {
			return nil, fmt.Errorf("store: hubs: %w", err)
		}
		hubs = append(hubs, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: hubs: %w", err)
	}
	return hubs, nil
}

// FrameCount returns the number of frames stored for a hub.
func (s *Store) FrameCount(hub string) (int64, error) {
	var n int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM frames WHERE hub_id = ?`, hub).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: frame count: %w", err)
	}
	return n, nil
}

const hubSelect = `SELECT id, name, contract, fw, ip, wifi_rssi, uptime, inclusion, dropped, online, last_seen FROM hubs`

func (s *Store) hub(id string) (Hub, error) {
	h, err := scanHub(s.db.QueryRow(hubSelect+` WHERE id = ?`, id))
	if err != nil {
		return Hub{}, fmt.Errorf("store: hub %s: %w", id, err)
	}
	return h, nil
}

func scanHub(row interface{ Scan(...any) error }) (Hub, error) {
	var h Hub
	var wifiRssi sql.NullInt64
	var lastSeen int64
	err := row.Scan(&h.ID, &h.Name, &h.Contract, &h.Fw, &h.IP, &wifiRssi, &h.Up, &h.Inclusion,
		&h.Dropped, &h.Online, &lastSeen)
	if err != nil {
		return Hub{}, err
	}
	if wifiRssi.Valid {
		v := int(wifiRssi.Int64)
		h.WifiRssi = &v
	}
	h.LastSeen = time.UnixMilli(lastSeen).UTC()
	return h, nil
}
