// Package workerproto defines the CatSniffer worker protocol.
// Workers use this protocol to register, heartbeat, and receive tasks.
package workerproto

import (
	"time"
)

// MessageType identifies the type of message in the worker protocol.
type MessageType string

const (
	// Registration
	TypeRegister MessageType = "register"
	TypeRegisterAck MessageType = "register_ack"

	// Heartbeat
	TypeHeartbeat MessageType = "heartbeat"
	TypeHeartbeatAck MessageType = "heartbeat_ack"

	// Task assignment
	TypeTaskAssign MessageType = "task_assign"
	TypeTaskAccept MessageType = "task_accept"
	TypeTaskReject MessageType = "task_reject"

	// Task progress
	TypeTaskProgress MessageType = "task_progress"
	TypeTaskResult MessageType = "task_result"
	TypeTaskError MessageType = "task_error"

	// Control
	TypeTaskCancel MessageType = "task_cancel"
	TypeCancelAck MessageType = "cancel_ack"

	// Status
	TypeStatusRequest MessageType = "status_request"
	TypeStatusResponse MessageType = "status_response"
)

// Message is the base message structure for worker protocol.
type Message struct {
	Type      MessageType `json:"type"`
	Timestamp time.Time   `json:"timestamp"`
	WorkerID  string      `json:"worker_id,omitempty"`
	MessageID string      `json:"message_id,omitempty"`
}

// RegisterMessage is sent by a worker to register with ChirpCat.
type RegisterMessage struct {
	Message
	Name               string   `json:"name"`
	Capabilities       []string `json:"capabilities"`
	BandsSupported     []string `json:"bands_supported"`
	MaxConcurrentTasks int      `json:"max_concurrent_tasks"`
	FirmwareVersion    string   `json:"firmware_version,omitempty"`
	HardwareVersion    string   `json:"hardware_version,omitempty"`
}

// RegisterAckMessage acknowledges worker registration.
type RegisterAckMessage struct {
	Message
	Success   bool   `json:"success"`
	Error     string `json:"error,omitempty"`
	SessionID string `json:"session_id,omitempty"`
}

// HeartbeatMessage is sent periodically by workers.
type HeartbeatMessage struct {
	Message
	CurrentTasks int               `json:"current_tasks"`
	Status       string            `json:"status"` // "idle", "busy", "error"
	Metrics      map[string]float64 `json:"metrics,omitempty"`
}

// HeartbeatAckMessage acknowledges heartbeat.
type HeartbeatAckMessage struct {
	Message
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// TaskAssignMessage assigns a task to a worker.
type TaskAssignMessage struct {
	Message
	TaskID      string                 `json:"task_id"`
	TaskType    string                 `json:"task_type"`
	TargetID    string                 `json:"target_id,omitempty"`
	Parameters  map[string]interface{} `json:"parameters"`
	TimeoutSecs int                    `json:"timeout_secs,omitempty"`
}

// TaskAcceptMessage indicates worker accepted a task.
type TaskAcceptMessage struct {
	Message
	TaskID string `json:"task_id"`
}

// TaskRejectMessage indicates worker rejected a task.
type TaskRejectMessage struct {
	Message
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

// TaskProgressMessage reports task progress.
type TaskProgressMessage struct {
	Message
	TaskID      string                 `json:"task_id"`
	Progress    float64                `json:"progress"` // 0.0 to 1.0
	Status      string                 `json:"status"`
	PacketsSeen int                    `json:"packets_seen,omitempty"`
	Details     map[string]interface{} `json:"details,omitempty"`
}

// TaskResultMessage reports task completion with results.
type TaskResultMessage struct {
	Message
	TaskID         string                 `json:"task_id"`
	Success        bool                   `json:"success"`
	PacketsCaptured int                    `json:"packets_captured"`
	DurationSecs   float64                `json:"duration_secs"`
	ResultData     map[string]interface{} `json:"result_data,omitempty"`
	RawPackets     [][]byte               `json:"raw_packets,omitempty"` // Optional raw captures
}

// TaskErrorMessage reports a task error.
type TaskErrorMessage struct {
	Message
	TaskID    string `json:"task_id"`
	ErrorCode string `json:"error_code"`
	Error     string `json:"error"`
}

// TaskCancelMessage requests task cancellation.
type TaskCancelMessage struct {
	Message
	TaskID string `json:"task_id"`
	Reason string `json:"reason,omitempty"`
}

// CancelAckMessage acknowledges cancellation.
type CancelAckMessage struct {
	Message
	TaskID  string `json:"task_id"`
	Success bool   `json:"success"`
}

// StatusRequestMessage requests worker status.
type StatusRequestMessage struct {
	Message
}

// StatusResponseMessage provides worker status.
type StatusResponseMessage struct {
	Message
	Status           string            `json:"status"`
	ActiveTasks      []string          `json:"active_tasks"`
	CurrentLoad      float64           `json:"current_load"`
	UptimeSecs       float64           `json:"uptime_secs"`
	PacketsProcessed int64             `json:"packets_processed"`
	Errors           int64             `json:"errors"`
	Metrics          map[string]float64 `json:"metrics,omitempty"`
}

// Worker capabilities
const (
	CapFollow      string = "can_follow"
	CapCaptureRaw  string = "can_capture_raw"
	CapTransmit    string = "can_transmit"
	CapWatchJoins  string = "can_watch_joins"
	CapObserveDown string = "can_observe_downlinks"
)

// Task types
const (
	TaskFollowTarget string = "follow_target"
	TaskCaptureRaw   string = "capture_raw"
	TaskWatchJoins   string = "watch_joins"
	TaskObserveDown  string = "observe_downlinks"
)
