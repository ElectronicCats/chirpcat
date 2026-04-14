// Package core provides the core domain models for Chirpcat.
package core

import (
	"time"
)

// EventID is a unique identifier for each packet event.
type EventID string

// GatewayBackendType identifies the source backend of a packet.
type GatewayBackendType string

const (
	BackendSemtechUDP     GatewayBackendType = "semtech-udp"
	BackendSemtechHAL     GatewayBackendType = "semtech-hal"
	BackendConcentratord  GatewayBackendType = "concentratord"
	BackendBasicsStation  GatewayBackendType = "basics-station"
)

// PacketStatus indicates the validity of a received packet.
type PacketStatus int

const (
	StatusCRCOk    PacketStatus = 1
	StatusCRCCError PacketStatus = 2
	StatusNoCRC     PacketStatus = 0
)

// PacketEvent represents a normalized packet observation from any gateway backend.
// All backends must to convert their specific format to this common model.
type PacketEvent struct {
	// EventID is a unique identifier for this event
	EventID EventID `json:"event_id"`

	// Timestamp when the packet was received (UTC)
	Timestamp time.Time `json:"timestamp"`

	// GatewayID identifies the source gateway
	GatewayID string `json:"gateway_id"`

	// BackendType identifies which backend produced this event
	BackendType GatewayBackendType `json:"backend_type"`

	// GatewayVendor is the vendor name if known (e.g., "RAK", "multitech")
	GatewayVendor string `json:"gateway_vendor,omitempty"`

	// ModuleID identifies the concentrator module if applicable
	ModuleID string `json:"module_id,omitempty"`

	// RadioChain identifies which radio chain processed the packet (0 or 1)
	RadioChain int `json:"radio_chain,omitempty"`

	// ChannelIndex is the channel index within the gateway
	ChannelIndex int `json:"channel_index,omitempty"`

	// FrequencyHz is the center frequency in Hz
	FrequencyHz uint64 `json:"frequency_hz"`

	// BandwidthHz is the bandwidth in Hz
	BandwidthHz uint32 `json:"bandwidth_hz"`

	// SpreadingFactor is the LoRa spreading factor (7-12)
	SpreadingFactor int `json:"spreading_factor"`

	// CodingRate is the coding rate (e.g., "4/5", "4/6", "4/7", "4/8")
	CodingRate string `json:"coding_rate"`

	// RSSI is the received signal strength indicator in dBm
	RSSI int `json:"rssi"`

	// SNR is the signal-to-noise ratio in dB
	SNR float64 `json:"snr"`

	// Status indicates CRC validity
	Status PacketStatus `json:"status"`

	// RawPayload is the raw PHY payload bytes
	RawPayload []byte `json:"raw_payload"`

	// Metadata contains backend-specific additional fields as JSON
	Metadata map[string]interface{} `json:"metadata,omitempty"`

	// SourceAddress is the IP:port of remote gateway if applicable
	SourceAddress string `json:"source_address,omitempty"`

	// IngestMode indicates how this packet was received
	IngestMode string `json:"ingest_mode,omitempty"`

	// LoRaWAN parsed fields (populated by lorawan.Parse)
	LoRaWANMType   string `json:"lorawan_mtype,omitempty"`
	LoRaWANDevAddr string `json:"lorawan_dev_addr,omitempty"`
	LoRaWANFCnt    uint16 `json:"lorawan_fcnt,omitempty"`
	LoRaWANFPort   *uint8 `json:"lorawan_fport,omitempty"`
	LoRaWANDevEUI  string `json:"lorawan_dev_eui,omitempty"`
	LoRaWANJoinEUI string `json:"lorawan_join_eui,omitempty"`
	LoRaWANMIC     string `json:"lorawan_mic,omitempty"`
}

// PacketCluster represents a cluster of packets with similar RF characteristics.
type PacketCluster struct {
	ClusterID       string    `json:"cluster_id"`
	FrequencyHz     uint64    `json:"frequency_hz"`
	BandwidthHz     uint32    `json:"bandwidth_hz"`
	SpreadingFactor int       `json:"spreading_factor"`
	CodingRate      string    `json:"coding_rate"`
	FirstSeen       time.Time `json:"first_seen"`
	LastSeen        time.Time `json:"last_seen"`
	PacketCount     int       `json:"packet_count"`
	AverageRSSI     float64   `json:"average_rssi"`
	AverageSNR      float64   `json:"average_snr"`
}

// TargetLabel represents a classification label for a detected target.
type TargetLabel string

const (
	LabelUnknownLoRa      TargetLabel = "unknown_lora"
	LabelLikelyLoRaWAN    TargetLabel = "likely_lorawan"
	LabelRepeatedTarget   TargetLabel = "repeated_target"
	LabelPossibleJoin      TargetLabel = "possible_join_activity"
	LabelIntermittentBurst TargetLabel = "intermittent_burst"
	LabelIgnored          TargetLabel = "ignored"
)

// Target represents a clustered set of packet observations identified as a potential target.
type Target struct {
	// TargetID is a unique identifier for this target
	TargetID string `json:"target_id"`

	// Label is the classification assigned to this target
	Label TargetLabel `json:"label"`

	// Confidence is the confidence level (0.0 to 1.0)
	Confidence float64 `json:"confidence"`

	// Score is the interestingness score (0-100)
	Score int `json:"score"`

	// FrequencyHz is the primary frequency for this target
	FrequencyHz uint64 `json:"frequency_hz"`

	// SpreadingFactor is the primary SF for this target
	SpreadingFactor int `json:"spreading_factor"`

	// BandwidthHz is the primary bandwidth for this target
	BandwidthHz uint32 `json:"bandwidth_hz"`

	// CodingRate is the primary coding rate for this target
	CodingRate string `json:"coding_rate"`

	// FirstSeen is when this target was first observed
	FirstSeen time.Time `json:"first_seen"`

	// LastSeen is when this target was most recently observed
	LastSeen time.Time `json:"last_seen"`

	// PacketCount is the total number of packets observed for this target
	PacketCount int `json:"packet_count"`

	// AverageRSSI is the average RSSI across all observations
	AverageRSSI float64 `json:"average_rssi"`

	// AverageSNR is the average SNR across all observations
	AverageSNR float64 `json:"average_snr"`

	// Reason contains human-readable explanation for the classification
	Reason string `json:"reason"`
}

// WorkerCapability represents a capability that a worker can advertise.
type WorkerCapability string

const (
	CapFollow       WorkerCapability = "can_follow"
	CapCaptureRaw   WorkerCapability = "can_capture_raw"
	CapTransmit     WorkerCapability = "can_transmit"
	CapWatchJoins   WorkerCapability = "can_watch_joins"
	CapObserveDown  WorkerCapability = "can_observe_downlinks"
)

// WorkerStatus represents the current status of a worker.
type WorkerStatus string

const (
	WorkerOnline    WorkerStatus = "online"
	WorkerBusy     WorkerStatus = "busy"
	WorkerOffline   WorkerStatus = "offline"
	WorkerUnknown   WorkerStatus = "unknown"
)

// Worker represents a registered CatSniffer worker.
type Worker struct {
	// WorkerID is a unique identifier for this worker
	WorkerID string `json:"worker_id"`

	// Name is a human-readable name for this worker
	Name string `json:"name"`

	// Status is the current worker status
	Status WorkerStatus `json:"status"`

	// Capabilities are the capabilities this worker supports
	Capabilities []WorkerCapability `json:"capabilities"`

	// BandsSupported are the frequency bands this worker supports
	BandsSupported []string `json:"bands_supported"`

	// MaxConcurrentTasks is the maximum number of simultaneous tasks
	MaxConcurrentTasks int `json:"max_concurrent_tasks"`

	// CurrentTasks is the number of currently running tasks
	CurrentTasks int `json:"current_tasks"`

	// LastHeartbeat is when the worker last checked in
	LastHeartbeat time.Time `json:"last_heartbeat"`

	// RegisteredAt is when the worker first registered
	RegisteredAt time.Time `json:"registered_at"`
}

// TaskType represents the type of task that can be assigned to a worker.
type TaskType string

const (
	TaskFollowTarget   TaskType = "follow_target"
	TaskCaptureRaw     TaskType = "capture_raw"
	TaskWatchJoins     TaskType = "watch_joins"
	TaskObserveDown    TaskType = "observe_downlinks"
)

// TaskStatus represents the current status of a task.
type TaskStatus string

const (
	TaskPending    TaskStatus = "pending"
	TaskRunning    TaskStatus = "running"
	TaskCompleted  TaskStatus = "completed"
	TaskFailed     TaskStatus = "failed"
	TaskCancelled  TaskStatus = "cancelled"
)

// Task represents a task assigned to a worker.
type Task struct {
	// TaskID is a unique identifier for this task
	TaskID string `json:"task_id"`

	// Type is the type of task
	Type TaskType `json:"type"`

	// TargetID is the target this task relates to (if applicable)
	TargetID string `json:"target_id,omitempty"`

	// WorkerID is the worker assigned to this task
	WorkerID string `json:"worker_id"`

	// Status is the current task status
	Status TaskStatus `json:"status"`

	// Parameters contains task-specific parameters as JSON
	Parameters map[string]interface{} `json:"parameters,omitempty"`

	// CreatedAt is when the task was created
	CreatedAt time.Time `json:"created_at"`

	// StartedAt is when the task started executing
	StartedAt *time.Time `json:"started_at,omitempty"`

	// CompletedAt is when the task finished
	CompletedAt *time.Time `json:"completed_at,omitempty"`

	// Result contains the task result data
	Result map[string]interface{} `json:"result,omitempty"`

	// Error contains an error message if the task failed
	Error string `json:"error,omitempty"`
}

// SystemEvent represents a system-level event for logging and auditing.
type SystemEvent struct {
	// EventID is a unique identifier
	EventID string `json:"event_id"`

	// Timestamp is when the event occurred
	Timestamp time.Time `json:"timestamp"`

	// Type is the event type (e.g., "gateway_connected", "worker_registered")
	Type string `json:"type"`

	// Message is a human-readable description
	Message string `json:"message"`

	// Details contains additional event details
	Details map[string]interface{} `json:"details,omitempty"`
}
