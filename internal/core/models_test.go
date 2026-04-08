package core

import (
	"testing"
	"time"
)

func TestPacketEvent_Fields(t *testing.T) {
	event := &PacketEvent{
		EventID:         "test-123",
		Timestamp:       time.Now().UTC(),
		GatewayID:       "gw-001",
		BackendType:     BackendSemtechUDP,
		FrequencyHz:     915000000,
		BandwidthHz:     125000,
		SpreadingFactor: 7,
		CodingRate:      "4/5",
		RSSI:            -42,
		SNR:             9.5,
		Status:          StatusCRCOk,
		RawPayload:      []byte{0x01, 0x02, 0x03},
	}

	if event.EventID != "test-123" {
		t.Errorf("expected EventID test-123, got %s", event.EventID)
	}
	if event.GatewayID != "gw-001" {
		t.Errorf("expected GatewayID gw-001, got %s", event.GatewayID)
	}
	if event.BackendType != BackendSemtechUDP {
		t.Errorf("expected BackendSemtechUDP, got %s", event.BackendType)
	}
	if event.FrequencyHz != 915000000 {
		t.Errorf("expected 915000000 Hz, got %d", event.FrequencyHz)
	}
	if event.SpreadingFactor != 7 {
		t.Errorf("expected SF7, got %d", event.SpreadingFactor)
	}
	if event.RSSI != -42 {
		t.Errorf("expected RSSI -42, got %d", event.RSSI)
	}
}

func TestPacketStatus_Values(t *testing.T) {
	tests := []struct {
		status   PacketStatus
		expected int
	}{
		{StatusNoCRC, 0},
		{StatusCRCOk, 1},
		{StatusCRCCError, 2},
	}

	for _, tt := range tests {
		if int(tt.status) != tt.expected {
			t.Errorf("expected %d, got %d", tt.expected, tt.status)
		}
	}
}

func TestBackendTypes(t *testing.T) {
	types := []GatewayBackendType{
		BackendSemtechUDP,
		BackendSemtechHAL,
		BackendConcentratord,
		BackendBasicsStation,
	}

	for _, bt := range types {
		if bt == "" {
			t.Errorf("backend type should not be empty")
		}
	}
}

func TestTargetLabel_Values(t *testing.T) {
	labels := []TargetLabel{
		LabelUnknownLoRa,
		LabelLikelyLoRaWAN,
		LabelRepeatedTarget,
		LabelPossibleJoin,
		LabelIntermittentBurst,
	}

	for _, label := range labels {
		if label == "" {
			t.Errorf("target label should not be empty")
		}
	}
}

func TestWorkerCapability_Values(t *testing.T) {
	caps := []WorkerCapability{
		CapFollow,
		CapCaptureRaw,
		CapTransmit,
		CapWatchJoins,
		CapObserveDown,
	}

	for _, cap := range caps {
		if cap == "" {
			t.Errorf("worker capability should not be empty")
		}
	}
}

func TestWorkerStatus_Values(t *testing.T) {
	statuses := []WorkerStatus{
		WorkerOnline,
		WorkerBusy,
		WorkerOffline,
		WorkerUnknown,
	}

	for _, status := range statuses {
		if status == "" {
			t.Errorf("worker status should not be empty")
		}
	}
}

func TestTaskStatus_Values(t *testing.T) {
	statuses := []TaskStatus{
		TaskPending,
		TaskRunning,
		TaskCompleted,
		TaskFailed,
		TaskCancelled,
	}

	for _, status := range statuses {
		if status == "" {
			t.Errorf("task status should not be empty")
		}
	}
}

func TestTaskType_Values(t *testing.T) {
	types := []TaskType{
		TaskFollowTarget,
		TaskCaptureRaw,
		TaskWatchJoins,
		TaskObserveDown,
	}

	for _, tt := range types {
		if tt == "" {
			t.Errorf("task type should not be empty")
		}
	}
}
