package workerproto

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRegisterMessage_Serialize(t *testing.T) {
	msg := RegisterMessage{
		Message: Message{
			Type:      TypeRegister,
			Timestamp: time.Now().UTC(),
			WorkerID:  "worker-001",
		},
		Name:               "catsniffer-001",
		Capabilities:       []string{CapFollow, CapCaptureRaw},
		BandsSupported:     []string{"US915", "EU868"},
		MaxConcurrentTasks: 2,
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded RegisterMessage
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if decoded.WorkerID != msg.WorkerID {
		t.Errorf("expected WorkerID %s, got %s", msg.WorkerID, decoded.WorkerID)
	}

	if decoded.Name != msg.Name {
		t.Errorf("expected Name %s, got %s", msg.Name, decoded.Name)
	}

	if len(decoded.Capabilities) != 2 {
		t.Errorf("expected 2 capabilities, got %d", len(decoded.Capabilities))
	}
}

func TestHeartbeatMessage_Serialize(t *testing.T) {
	msg := HeartbeatMessage{
		Message: Message{
			Type:      TypeHeartbeat,
			Timestamp: time.Now().UTC(),
			WorkerID:  "worker-001",
		},
		CurrentTasks: 1,
		Status:       "busy",
		Metrics: map[string]float64{
			"cpu": 45.5,
			"mem": 32.1,
		},
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded HeartbeatMessage
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if decoded.WorkerID != msg.WorkerID {
		t.Errorf("expected WorkerID %s, got %s", msg.WorkerID, decoded.WorkerID)
	}

	if decoded.Status != "busy" {
		t.Errorf("expected Status busy, got %s", decoded.Status)
	}
}

func TestTaskAssignMessage_Serialize(t *testing.T) {
	msg := TaskAssignMessage{
		Message: Message{
			Type:      TypeTaskAssign,
			Timestamp: time.Now().UTC(),
			WorkerID:  "worker-001",
		},
		TaskID:   "task-123",
		TaskType: TaskFollowTarget,
		TargetID: "target-456",
		Parameters: map[string]interface{}{
			"frequency_hz": 915000000,
			"sf":           7,
		},
		TimeoutSecs: 300,
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded TaskAssignMessage
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if decoded.TaskID != msg.TaskID {
		t.Errorf("expected TaskID %s, got %s", msg.TaskID, decoded.TaskID)
	}

	if decoded.TaskType != TaskFollowTarget {
		t.Errorf("expected TaskType %s, got %s", TaskFollowTarget, decoded.TaskType)
	}
}

func TestTaskResultMessage_Serialize(t *testing.T) {
	msg := TaskResultMessage{
		Message: Message{
			Type:      TypeTaskResult,
			Timestamp: time.Now().UTC(),
			WorkerID:  "worker-001",
		},
		TaskID:          "task-123",
		Success:         true,
		PacketsCaptured: 42,
		DurationSecs:    60.5,
		ResultData: map[string]interface{}{
			"avg_rssi": -65.3,
		},
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var decoded TaskResultMessage
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if decoded.TaskID != msg.TaskID {
		t.Errorf("expected TaskID %s, got %s", msg.TaskID, decoded.TaskID)
	}

	if !decoded.Success {
		t.Error("expected Success to be true")
	}

	if decoded.PacketsCaptured != 42 {
		t.Errorf("expected 42 packets, got %d", decoded.PacketsCaptured)
	}
}

func TestMessageType_Constants(t *testing.T) {
	types := []MessageType{
		TypeRegister,
		TypeHeartbeat,
		TypeTaskAssign,
		TypeTaskResult,
		TypeTaskCancel,
	}

	for _, mt := range types {
		if mt == "" {
			t.Error("message type should not be empty")
		}
	}
}

func TestCapabilities_Constants(t *testing.T) {
	caps := []string{
		CapFollow,
		CapCaptureRaw,
		CapTransmit,
		CapWatchJoins,
		CapObserveDown,
	}

	for _, cap := range caps {
		if cap == "" {
			t.Error("capability should not be empty")
		}
	}
}

func TestTaskTypes_Constants(t *testing.T) {
	types := []string{
		TaskFollowTarget,
		TaskCaptureRaw,
		TaskWatchJoins,
		TaskObserveDown,
	}

	for _, tt := range types {
		if tt == "" {
			t.Error("task type should not be empty")
		}
	}
}
