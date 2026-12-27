// Package store provides SQLite-based persistence for ChirpCat.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/electroniccats/chirpcat/internal/core"
	_ "github.com/mattn/go-sqlite3"
)

// Store holds the database connection and provides persistence methods.
type Store struct {
	db *sql.DB
	mu sync.RWMutex
}

// New creates a new Store with the given database path.
func New(dbPath string) (*Store, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	store := &Store{db: db}
	if err := store.migrateSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to migrate schema: %w", err)
	}
	if err := store.createTables(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create tables: %w", err)
	}

	return store, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// migrateSchema adds columns that may be missing from older databases.
func (s *Store) migrateSchema() error {
	// Check which columns exist on raw_packets
	rows, err := s.db.Query("PRAGMA table_info(raw_packets)")
	if err != nil {
		return nil // table doesn't exist yet, createTables will handle it
	}
	defer rows.Close()

	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dfltValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
			continue
		}
		existing[name] = true
	}

	if len(existing) == 0 {
		return nil // table doesn't exist yet
	}

	// Columns added after initial schema
	migrations := []struct{ name, def string }{
		{"lorawan_mtype", "TEXT"},
		{"lorawan_dev_addr", "TEXT"},
		{"lorawan_fcnt", "INTEGER"},
		{"lorawan_fport", "INTEGER"},
		{"lorawan_dev_eui", "TEXT"},
		{"lorawan_join_eui", "TEXT"},
		{"lorawan_mic", "TEXT"},
	}

	for _, m := range migrations {
		if !existing[m.name] {
			_, err := s.db.Exec(fmt.Sprintf("ALTER TABLE raw_packets ADD COLUMN %s %s", m.name, m.def))
			if err != nil {
				return fmt.Errorf("migration: add %s: %w", m.name, err)
			}
		}
	}

	return nil
}

// createTables initializes the database schema.
func (s *Store) createTables() error {
	queries := []string{
		subBandListenSchema,
		`CREATE TABLE IF NOT EXISTS raw_packets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_id TEXT NOT NULL UNIQUE,
			timestamp DATETIME NOT NULL,
			gateway_id TEXT NOT NULL,
			backend_type TEXT NOT NULL,
			gateway_vendor TEXT,
			module_id TEXT,
			radio_chain INTEGER,
			channel_index INTEGER,
			frequency_hz INTEGER NOT NULL,
			bandwidth_hz INTEGER NOT NULL,
			spreading_factor INTEGER NOT NULL,
			coding_rate TEXT NOT NULL,
			rssi INTEGER NOT NULL,
			snr REAL NOT NULL,
			status INTEGER NOT NULL,
			raw_payload BLOB,
			metadata TEXT,
			source_address TEXT,
			ingest_mode TEXT,
			lorawan_mtype TEXT,
			lorawan_dev_addr TEXT,
			lorawan_fcnt INTEGER,
			lorawan_fport INTEGER,
			lorawan_dev_eui TEXT,
			lorawan_join_eui TEXT,
			lorawan_mic TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_raw_packets_timestamp ON raw_packets(timestamp)`,
		`CREATE INDEX IF NOT EXISTS idx_raw_packets_gateway_id ON raw_packets(gateway_id)`,
		`CREATE INDEX IF NOT EXISTS idx_raw_packets_freq_sf ON raw_packets(frequency_hz, spreading_factor)`,
		`CREATE INDEX IF NOT EXISTS idx_raw_packets_dev_addr ON raw_packets(lorawan_dev_addr)`,
		`CREATE INDEX IF NOT EXISTS idx_raw_packets_mtype ON raw_packets(lorawan_mtype)`,

		`CREATE TABLE IF NOT EXISTS packet_clusters (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			cluster_id TEXT NOT NULL UNIQUE,
			frequency_hz INTEGER NOT NULL,
			bandwidth_hz INTEGER NOT NULL,
			spreading_factor INTEGER NOT NULL,
			coding_rate TEXT NOT NULL,
			first_seen DATETIME NOT NULL,
			last_seen DATETIME NOT NULL,
			packet_count INTEGER DEFAULT 0,
			average_rssi REAL,
			average_snr REAL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_clusters_freq_sf ON packet_clusters(frequency_hz, spreading_factor)`,

		`CREATE TABLE IF NOT EXISTS detected_targets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			target_id TEXT NOT NULL UNIQUE,
			cluster_id TEXT NOT NULL,
			label TEXT NOT NULL,
			confidence REAL NOT NULL,
			score INTEGER NOT NULL,
			frequency_hz INTEGER NOT NULL,
			spreading_factor INTEGER NOT NULL,
			bandwidth_hz INTEGER NOT NULL,
			coding_rate TEXT NOT NULL,
			first_seen DATETIME NOT NULL,
			last_seen DATETIME NOT NULL,
			packet_count INTEGER DEFAULT 0,
			average_rssi REAL,
			average_snr REAL,
			reason TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_targets_score ON detected_targets(score)`,
		`CREATE INDEX IF NOT EXISTS idx_targets_last_seen ON detected_targets(last_seen)`,

		`CREATE TABLE IF NOT EXISTS workers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			worker_id TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			status TEXT NOT NULL,
			capabilities TEXT,
			bands_supported TEXT,
			max_concurrent_tasks INTEGER DEFAULT 1,
			current_tasks INTEGER DEFAULT 0,
			last_heartbeat DATETIME NOT NULL,
			registered_at DATETIME NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL UNIQUE,
			type TEXT NOT NULL,
			target_id TEXT,
			worker_id TEXT,
			status TEXT NOT NULL,
			parameters TEXT,
			created_at DATETIME NOT NULL,
			started_at DATETIME,
			completed_at DATETIME,
			result TEXT,
			error TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_worker ON tasks(worker_id)`,

		`CREATE TABLE IF NOT EXISTS system_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_id TEXT NOT NULL UNIQUE,
			event_type TEXT NOT NULL,
			timestamp DATETIME NOT NULL,
			message TEXT,
			details TEXT
		)`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("schema error: %w", err)
		}
	}
	return nil
}

// InsertPacket stores a raw packet event.
func (s *Store) InsertPacket(event *core.PacketEvent) error {
	if event.EventID == "" {
		event.EventID = core.EventID(generateUUID())
	}

	metadataJSON, _ := json.Marshal(event.Metadata)

	var fport interface{}
	if event.LoRaWANFPort != nil {
		fport = int(*event.LoRaWANFPort)
	}

	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO raw_packets (
			event_id, timestamp, gateway_id, backend_type, gateway_vendor,
			module_id, radio_chain, channel_index, frequency_hz, bandwidth_hz,
			spreading_factor, coding_rate, rssi, snr, status, raw_payload, metadata, source_address, ingest_mode,
			lorawan_mtype, lorawan_dev_addr, lorawan_fcnt, lorawan_fport, lorawan_dev_eui, lorawan_join_eui, lorawan_mic
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.EventID, event.Timestamp, event.GatewayID, string(event.BackendType),
		event.GatewayVendor, event.ModuleID, event.RadioChain, event.ChannelIndex,
		event.FrequencyHz, event.BandwidthHz, event.SpreadingFactor, event.CodingRate,
		event.RSSI, event.SNR, int(event.Status), event.RawPayload, metadataJSON,
		event.SourceAddress, event.IngestMode,
		event.LoRaWANMType, event.LoRaWANDevAddr, event.LoRaWANFCnt, fport,
		event.LoRaWANDevEUI, event.LoRaWANJoinEUI, event.LoRaWANMIC,
	)
	return err
}

// GetRecentPackets returns recent packets.
func (s *Store) GetRecentPackets(ctx context.Context, limit int, before time.Time) ([]*core.PacketEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT event_id, timestamp, gateway_id, backend_type, gateway_vendor,
		 module_id, radio_chain, channel_index, frequency_hz, bandwidth_hz,
		 spreading_factor, coding_rate, rssi, snr, status, raw_payload, metadata, source_address, ingest_mode,
		 lorawan_mtype, lorawan_dev_addr, lorawan_fcnt, lorawan_fport, lorawan_dev_eui, lorawan_join_eui, lorawan_mic
		 FROM raw_packets WHERE timestamp < ? ORDER BY timestamp DESC LIMIT ?`,
		before, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*core.PacketEvent
	for rows.Next() {
		e := &core.PacketEvent{}
		var backendType, metadata string
		var rawPayload []byte
		var lorawanMType, lorawanDevAddr, lorawanDevEUI, lorawanJoinEUI, lorawanMIC sql.NullString
		var lorawanFCnt sql.NullInt64
		var lorawanFPort sql.NullInt64
		err := rows.Scan(&e.EventID, &e.Timestamp, &e.GatewayID, &backendType,
			&e.GatewayVendor, &e.ModuleID, &e.RadioChain, &e.ChannelIndex,
			&e.FrequencyHz, &e.BandwidthHz, &e.SpreadingFactor, &e.CodingRate,
			&e.RSSI, &e.SNR, &e.Status, &rawPayload, &metadata, &e.SourceAddress, &e.IngestMode,
			&lorawanMType, &lorawanDevAddr, &lorawanFCnt, &lorawanFPort,
			&lorawanDevEUI, &lorawanJoinEUI, &lorawanMIC)
		if err != nil {
			continue
		}
		e.BackendType = core.GatewayBackendType(backendType)
		e.RawPayload = rawPayload
		if metadata != "" {
			json.Unmarshal([]byte(metadata), &e.Metadata)
		}
		if lorawanMType.Valid {
			e.LoRaWANMType = lorawanMType.String
		}
		if lorawanDevAddr.Valid {
			e.LoRaWANDevAddr = lorawanDevAddr.String
		}
		if lorawanFCnt.Valid {
			e.LoRaWANFCnt = uint16(lorawanFCnt.Int64)
		}
		if lorawanFPort.Valid {
			v := uint8(lorawanFPort.Int64)
			e.LoRaWANFPort = &v
		}
		if lorawanDevEUI.Valid {
			e.LoRaWANDevEUI = lorawanDevEUI.String
		}
		if lorawanJoinEUI.Valid {
			e.LoRaWANJoinEUI = lorawanJoinEUI.String
		}
		if lorawanMIC.Valid {
			e.LoRaWANMIC = lorawanMIC.String
		}
		events = append(events, e)
	}
	return events, nil
}

// ForEachPacket calls fn for every stored packet, oldest first. Only the
// fields needed to analyse a packet are loaded: the event ID, timestamp,
// radio parameters, CRC status and raw payload.
func (s *Store) ForEachPacket(ctx context.Context, fn func(*core.PacketEvent) error) error {
	return s.forEachPacket(ctx, "", nil, fn)
}

// ForEachDevicePacket calls fn for every stored packet of one device, oldest
// first: those with the given DevEUI (Join-Requests), or, when devEUI is
// empty, those with the given DevAddr (data frames). The match is on the
// columns filled in when the packet was stored, whatever its CRC status.
func (s *Store) ForEachDevicePacket(ctx context.Context, devEUI, devAddr string, fn func(*core.PacketEvent) error) error {
	switch {
	case devEUI != "":
		return s.forEachPacket(ctx, "WHERE lorawan_dev_eui = ?", []interface{}{devEUI}, fn)
	case devAddr != "":
		return s.forEachPacket(ctx, "WHERE lorawan_dev_addr = ?", []interface{}{devAddr}, fn)
	}
	return nil
}

// ForEachPacketByRadio calls fn for every stored packet with a valid CRC and
// the given modulation, oldest first.
func (s *Store) ForEachPacketByRadio(ctx context.Context, sf int, bwHz uint32, codingRate string, fn func(*core.PacketEvent) error) error {
	return s.forEachPacket(ctx,
		"WHERE status = ? AND spreading_factor = ? AND bandwidth_hz = ? AND coding_rate = ?",
		[]interface{}{int(core.StatusCRCOk), sf, bwHz, codingRate}, fn)
}

func (s *Store) forEachPacket(ctx context.Context, where string, args []interface{}, fn func(*core.PacketEvent) error) error {
	rows, err := s.db.QueryContext(ctx,
		`SELECT event_id, timestamp, frequency_hz, bandwidth_hz, spreading_factor,
		 coding_rate, rssi, snr, status, raw_payload
		 FROM raw_packets `+where+` ORDER BY timestamp`, args...,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		e := &core.PacketEvent{}
		if err := rows.Scan(&e.EventID, &e.Timestamp, &e.FrequencyHz, &e.BandwidthHz,
			&e.SpreadingFactor, &e.CodingRate, &e.RSSI, &e.SNR, &e.Status, &e.RawPayload); err != nil {
			return err
		}
		if err := fn(e); err != nil {
			return err
		}
	}
	return rows.Err()
}

// GetPacketClusters returns all clusters.
func (s *Store) GetPacketClusters(ctx context.Context) ([]map[string]interface{}, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT cluster_id, frequency_hz, bandwidth_hz, spreading_factor, coding_rate,
		 first_seen, last_seen, packet_count, average_rssi, average_snr
		 FROM packet_clusters ORDER BY last_seen DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var clusters []map[string]interface{}
	for rows.Next() {
		c := map[string]interface{}{}
		var clusterID, codingRate string
		var freqHz, bwHz, sf int
		var firstSeen, lastSeen time.Time
		var packetCount int
		var avgRSSI, avgSNR sql.NullFloat64
		err := rows.Scan(&clusterID, &freqHz, &bwHz, &sf, &codingRate, &firstSeen, &lastSeen, &packetCount, &avgRSSI, &avgSNR)
		if err != nil {
			continue
		}
		c["cluster_id"] = clusterID
		c["frequency_hz"] = freqHz
		c["bandwidth_hz"] = bwHz
		c["spreading_factor"] = sf
		c["coding_rate"] = codingRate
		c["first_seen"] = firstSeen
		c["last_seen"] = lastSeen
		c["packet_count"] = packetCount
		if avgRSSI.Valid {
			c["average_rssi"] = avgRSSI.Float64
		}
		if avgSNR.Valid {
			c["average_snr"] = avgSNR.Float64
		}
		clusters = append(clusters, c)
	}
	return clusters, nil
}

// GetTargets returns all detected targets.
func (s *Store) GetTargets(ctx context.Context) ([]map[string]interface{}, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT target_id, cluster_id, label, confidence, score, frequency_hz,
		 spreading_factor, bandwidth_hz, coding_rate, first_seen, last_seen,
		 packet_count, average_rssi, average_snr, reason
		 FROM detected_targets ORDER BY score DESC, last_seen DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var targets []map[string]interface{}
	for rows.Next() {
		t := map[string]interface{}{}
		var targetID, clusterID, label, codingRate, reason string
		var confidence float64
		var score, freqHz, sf, bwHz, packetCount int
		var firstSeen, lastSeen time.Time
		var avgRSSI, avgSNR sql.NullFloat64
		err := rows.Scan(&targetID, &clusterID, &label, &confidence, &score,
			&freqHz, &sf, &bwHz, &codingRate, &firstSeen, &lastSeen, &packetCount, &avgRSSI, &avgSNR, &reason)
		if err != nil {
			continue
		}
		t["target_id"] = targetID
		t["cluster_id"] = clusterID
		t["label"] = label
		t["confidence"] = confidence
		t["score"] = score
		t["frequency_hz"] = freqHz
		t["spreading_factor"] = sf
		t["bandwidth_hz"] = bwHz
		t["coding_rate"] = codingRate
		t["first_seen"] = firstSeen
		t["last_seen"] = lastSeen
		t["packet_count"] = packetCount
		t["reason"] = reason
		if avgRSSI.Valid {
			t["average_rssi"] = avgRSSI.Float64
		}
		if avgSNR.Valid {
			t["average_snr"] = avgSNR.Float64
		}
		targets = append(targets, t)
	}
	return targets, nil
}

// InsertTarget stores a detected target.
func (s *Store) InsertTarget(target *core.Target, clusterID string) error {
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO detected_targets (
			target_id, cluster_id, label, confidence, score, frequency_hz,
			spreading_factor, bandwidth_hz, coding_rate, first_seen, last_seen,
			packet_count, average_rssi, average_snr, reason
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		target.TargetID, clusterID, string(target.Label), target.Confidence, target.Score,
		target.FrequencyHz, target.SpreadingFactor, target.BandwidthHz, target.CodingRate,
		target.FirstSeen, target.LastSeen, target.PacketCount,
		target.AverageRSSI, target.AverageSNR, target.Reason,
	)
	return err
}

// GetTarget returns a single target by ID.
func (s *Store) GetTarget(ctx context.Context, targetID string) (map[string]interface{}, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT target_id, cluster_id, label, confidence, score, frequency_hz,
		 spreading_factor, bandwidth_hz, coding_rate, first_seen, last_seen,
		 packet_count, average_rssi, average_snr, reason
		 FROM detected_targets WHERE target_id = ?`, targetID,
	)
	t := map[string]interface{}{}
	var targetIDOut, clusterID, label, codingRate, reason string
	var confidence float64
	var score, freqHz, sf, bwHz, packetCount int
	var firstSeen, lastSeen time.Time
	var avgRSSI, avgSNR sql.NullFloat64
	err := row.Scan(&targetIDOut, &clusterID, &label, &confidence, &score,
		&freqHz, &sf, &bwHz, &codingRate, &firstSeen, &lastSeen, &packetCount, &avgRSSI, &avgSNR, &reason)
	if err != nil {
		return nil, err
	}
	t["target_id"] = targetIDOut
	t["cluster_id"] = clusterID
	t["label"] = label
	t["confidence"] = confidence
	t["score"] = score
	t["frequency_hz"] = freqHz
	t["spreading_factor"] = sf
	t["bandwidth_hz"] = bwHz
	t["coding_rate"] = codingRate
	t["first_seen"] = firstSeen
	t["last_seen"] = lastSeen
	t["packet_count"] = packetCount
	t["reason"] = reason
	if avgRSSI.Valid {
		t["average_rssi"] = avgRSSI.Float64
	}
	if avgSNR.Valid {
		t["average_snr"] = avgSNR.Float64
	}
	return t, nil
}

// UpdateTargetLabel updates a target's label.
func (s *Store) UpdateTargetLabel(targetID string, label string) error {
	_, err := s.db.Exec(`UPDATE detected_targets SET label = ? WHERE target_id = ?`, label, targetID)
	return err
}

// GetPacket returns a single packet by event ID.
func (s *Store) GetPacket(ctx context.Context, eventID string) (*core.PacketEvent, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT event_id, timestamp, gateway_id, backend_type, gateway_vendor,
		 module_id, radio_chain, channel_index, frequency_hz, bandwidth_hz,
		 spreading_factor, coding_rate, rssi, snr, status, raw_payload, metadata, source_address, ingest_mode,
		 lorawan_mtype, lorawan_dev_addr, lorawan_fcnt, lorawan_fport, lorawan_dev_eui, lorawan_join_eui, lorawan_mic
		 FROM raw_packets WHERE event_id = ?`, eventID,
	)
	e := &core.PacketEvent{}
	var backendType, metadata string
	var rawPayload []byte
	var lorawanMType, lorawanDevAddr, lorawanDevEUI, lorawanJoinEUI, lorawanMIC sql.NullString
	var lorawanFCnt, lorawanFPort sql.NullInt64
	err := row.Scan(&e.EventID, &e.Timestamp, &e.GatewayID, &backendType,
		&e.GatewayVendor, &e.ModuleID, &e.RadioChain, &e.ChannelIndex,
		&e.FrequencyHz, &e.BandwidthHz, &e.SpreadingFactor, &e.CodingRate,
		&e.RSSI, &e.SNR, &e.Status, &rawPayload, &metadata, &e.SourceAddress, &e.IngestMode,
		&lorawanMType, &lorawanDevAddr, &lorawanFCnt, &lorawanFPort,
		&lorawanDevEUI, &lorawanJoinEUI, &lorawanMIC)
	if err != nil {
		return nil, err
	}
	e.BackendType = core.GatewayBackendType(backendType)
	e.RawPayload = rawPayload
	if metadata != "" {
		json.Unmarshal([]byte(metadata), &e.Metadata)
	}
	if lorawanMType.Valid {
		e.LoRaWANMType = lorawanMType.String
	}
	if lorawanDevAddr.Valid {
		e.LoRaWANDevAddr = lorawanDevAddr.String
	}
	if lorawanFCnt.Valid {
		e.LoRaWANFCnt = uint16(lorawanFCnt.Int64)
	}
	if lorawanFPort.Valid {
		v := uint8(lorawanFPort.Int64)
		e.LoRaWANFPort = &v
	}
	if lorawanDevEUI.Valid {
		e.LoRaWANDevEUI = lorawanDevEUI.String
	}
	if lorawanJoinEUI.Valid {
		e.LoRaWANJoinEUI = lorawanJoinEUI.String
	}
	if lorawanMIC.Valid {
		e.LoRaWANMIC = lorawanMIC.String
	}
	return e, nil
}

// InsertWorker registers a new worker.
func (s *Store) InsertWorker(worker *core.Worker) error {
	capsJSON, _ := json.Marshal(worker.Capabilities)
	bandsJSON, _ := json.Marshal(worker.BandsSupported)
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO workers (worker_id, name, status, capabilities, bands_supported, max_concurrent_tasks, current_tasks, last_heartbeat, registered_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		worker.WorkerID, worker.Name, string(worker.Status),
		capsJSON, bandsJSON, worker.MaxConcurrentTasks, worker.CurrentTasks,
		worker.LastHeartbeat, worker.RegisteredAt,
	)
	return err
}

// GetWorkers returns all registered workers.
func (s *Store) GetWorkers(ctx context.Context) ([]map[string]interface{}, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT worker_id, name, status, capabilities, bands_supported, max_concurrent_tasks, current_tasks, last_heartbeat, registered_at FROM workers ORDER BY last_heartbeat DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var workers []map[string]interface{}
	for rows.Next() {
		w := map[string]interface{}{}
		var workerID, name, status string
		var capsJSON, bandsJSON string
		var maxTasks, currentTasks int
		var lastHeartbeat, registeredAt time.Time
		err := rows.Scan(&workerID, &name, &status, &capsJSON, &bandsJSON, &maxTasks, &currentTasks, &lastHeartbeat, &registeredAt)
		if err != nil {
			continue
		}
		w["worker_id"] = workerID
		w["name"] = name
		w["status"] = status
		var caps, bands []string
		json.Unmarshal([]byte(capsJSON), &caps)
		json.Unmarshal([]byte(bandsJSON), &bands)
		w["capabilities"] = caps
		w["bands_supported"] = bands
		w["max_concurrent_tasks"] = maxTasks
		w["current_tasks"] = currentTasks
		w["last_heartbeat"] = lastHeartbeat
		w["registered_at"] = registeredAt
		workers = append(workers, w)
	}
	return workers, nil
}

// GetWorker returns a worker by ID.
func (s *Store) GetWorker(ctx context.Context, workerID string) (map[string]interface{}, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT worker_id, name, status, capabilities, bands_supported, max_concurrent_tasks, current_tasks, last_heartbeat, registered_at FROM workers WHERE worker_id = ?`,
		workerID,
	)
	w := map[string]interface{}{}
	var name, status string
	var capsJSON, bandsJSON string
	var maxTasks, currentTasks int
	var lastHeartbeat, registeredAt time.Time
	err := row.Scan(&workerID, &name, &status, &capsJSON, &bandsJSON, &maxTasks, &currentTasks, &lastHeartbeat, &registeredAt)
	if err != nil {
		return nil, err
	}
	w["worker_id"] = workerID
	w["name"] = name
	w["status"] = status
	var caps, bands []string
	json.Unmarshal([]byte(capsJSON), &caps)
	json.Unmarshal([]byte(bandsJSON), &bands)
	w["capabilities"] = caps
	w["bands_supported"] = bands
	w["max_concurrent_tasks"] = maxTasks
	w["current_tasks"] = currentTasks
	w["last_heartbeat"] = lastHeartbeat
	w["registered_at"] = registeredAt
	return w, nil
}

// GetTask returns a task by ID.
func (s *Store) GetTask(taskID string) (*TaskInfo, error) {
	row := s.db.QueryRow(`SELECT task_id, type, target_id, worker_id, status, parameters, created_at, started_at, completed_at, result, error FROM tasks WHERE task_id = ?`, taskID)
	
	task := &TaskInfo{}
	var taskType, status string
	var targetID, workerID, paramsJSON, resultJSON, errMsg sql.NullString
	var createdAt time.Time
	var startedAt, completedAt sql.NullTime
	
	err := row.Scan(&task.TaskID, &taskType, &targetID, &workerID, &status, &paramsJSON, &createdAt, &startedAt, &completedAt, &resultJSON, &errMsg)
	if err != nil {
		return nil, err
	}
	
	task.Type = taskType
	task.Status = status
	task.CreatedAt = createdAt
	
	if targetID.Valid {
		task.TargetID = targetID.String
	}
	if workerID.Valid {
		task.WorkerID = workerID.String
	}
	if startedAt.Valid {
		task.StartedAt = &startedAt.Time
	}
	if completedAt.Valid {
		task.CompletedAt = &completedAt.Time
	}
	if errMsg.Valid {
		task.Error = errMsg.String
	}
	if paramsJSON.Valid && paramsJSON.String != "" {
		json.Unmarshal([]byte(paramsJSON.String), &task.Parameters)
	}
	
	return task, nil
}

// TaskInfo holds task information returned by GetTask.
type TaskInfo struct {
	TaskID      string
	Type        string
	TargetID    string
	WorkerID    string
	Status      string
	Parameters  map[string]interface{}
	CreatedAt   time.Time
	StartedAt   *time.Time
	CompletedAt *time.Time
	Error       string
}

// UpdateWorkerHeartbeat updates worker heartbeat time.
func (s *Store) UpdateWorkerHeartbeat(workerID string) error {
	_, err := s.db.Exec(`UPDATE workers SET last_heartbeat = ? WHERE worker_id = ?`, time.Now(), workerID)
	return err
}

// UpdateWorkerStatus updates worker status.
func (s *Store) UpdateWorkerStatus(workerID string, status core.WorkerStatus) error {
	_, err := s.db.Exec(`UPDATE workers SET status = ? WHERE worker_id = ?`, string(status), workerID)
	return err
}

// InsertTask creates a new task.
func (s *Store) InsertTask(task *core.Task) error {
	if task.TaskID == "" {
		task.TaskID = generateUUID()
	}
	paramsJSON, _ := json.Marshal(task.Parameters)
	_, err := s.db.Exec(
		`INSERT OR REPLACE INTO tasks (task_id, type, target_id, worker_id, status, parameters, created_at, started_at, completed_at, result, error)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.TaskID, string(task.Type), task.TargetID, task.WorkerID,
		string(task.Status), paramsJSON, task.CreatedAt, task.StartedAt,
		task.CompletedAt, task.Result, task.Error,
	)
	return err
}

// GetTasks returns tasks, optionally filtered by status.
func (s *Store) GetTasks(ctx context.Context, status *core.TaskStatus) ([]map[string]interface{}, error) {
	var rows *sql.Rows
	var err error
	if status != nil {
		rows, err = s.db.QueryContext(ctx,
			`SELECT task_id, type, target_id, worker_id, status, parameters, created_at, started_at, completed_at, result, error FROM tasks WHERE status = ? ORDER BY created_at DESC`,
			string(*status),
		)
	} else {
		rows, err = s.db.QueryContext(ctx,
			`SELECT task_id, type, target_id, worker_id, status, parameters, created_at, started_at, completed_at, result, error FROM tasks ORDER BY created_at DESC`,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []map[string]interface{}
	for rows.Next() {
		t := map[string]interface{}{}
		var taskID, taskType, status string
		var targetID, workerID, paramsJSON, resultJSON, errMsg sql.NullString
		var createdAt time.Time
		var startedAt, completedAt sql.NullTime
		err := rows.Scan(&taskID, &taskType, &targetID, &workerID, &status,
			&paramsJSON, &createdAt, &startedAt, &completedAt, &resultJSON, &errMsg)
		if err != nil {
			continue
		}
		t["task_id"] = taskID
		t["type"] = taskType
		t["status"] = status
		t["created_at"] = createdAt
		if targetID.Valid {
			t["target_id"] = targetID.String
		}
		if workerID.Valid {
			t["worker_id"] = workerID.String
		}
		if startedAt.Valid {
			t["started_at"] = startedAt.Time
		}
		if completedAt.Valid {
			t["completed_at"] = completedAt.Time
		}
		if errMsg.Valid {
			t["error"] = errMsg.String
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// UpdateTaskStatus updates task status and result.
func (s *Store) UpdateTaskStatus(taskID string, status core.TaskStatus, result map[string]interface{}, errMsg string) error {
	resultJSON, _ := json.Marshal(result)
	var completedAt interface{}
	if status == core.TaskCompleted || status == core.TaskFailed {
		completedAt = time.Now()
	}
	_, err := s.db.Exec(
		`UPDATE tasks SET status = ?, completed_at = ?, result = ?, error = ? WHERE task_id = ?`,
		string(status), completedAt, resultJSON, errMsg, taskID,
	)
	return err
}

// UpdateTaskAssignment assigns a task to a worker.
func (s *Store) UpdateTaskAssignment(taskID, workerID string, status core.TaskStatus) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET worker_id = ?, status = ?, started_at = ? WHERE task_id = ?`,
		workerID, string(status), time.Now(), taskID,
	)
	return err
}

// GetStats returns database statistics.
func (s *Store) GetStats(ctx context.Context) (*Stats, error) {
	stats := &Stats{}

	row := s.db.QueryRow(`SELECT COUNT(*) FROM raw_packets`)
	row.Scan(&stats.TotalPackets)

	row = s.db.QueryRow(`SELECT COUNT(*) FROM raw_packets WHERE timestamp > ?`, time.Now().Add(-time.Hour))
	row.Scan(&stats.PacketsLastHour)

	row = s.db.QueryRow(`SELECT COUNT(*) FROM raw_packets WHERE timestamp > ?`, time.Now().Add(-24*time.Hour))
	row.Scan(&stats.PacketsLastDay)

	rows, err := s.db.Query(`SELECT DISTINCT gateway_id FROM raw_packets`)
	if err != nil {
		// At shutdown the database is closed while a dashboard may still
		// be connected.
		return nil, fmt.Errorf("failed to read stats: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var gw string
		rows.Scan(&gw)
		stats.ActiveGateways = append(stats.ActiveGateways, gw)
	}

	row = s.db.QueryRow(`SELECT COUNT(*) FROM detected_targets`)
	row.Scan(&stats.ActiveTargets)

	row = s.db.QueryRow(`SELECT COUNT(*) FROM workers WHERE status = 'online'`)
	row.Scan(&stats.ActiveWorkers)

	return stats, nil
}

// Stats holds database statistics.
type Stats struct {
	TotalPackets    int64    `json:"total_packets"`
	PacketsLastHour int64    `json:"packets_last_hour"`
	PacketsLastDay  int64    `json:"packets_last_day"`
	ActiveGateways  []string `json:"active_gateways"`
	ActiveTargets   int64    `json:"active_targets"`
	ActiveWorkers   int64    `json:"active_workers"`
}

// generateUUID creates a unique identifier.
func generateUUID() string {
	return fmt.Sprintf("%016x", time.Now().UnixNano())
}
