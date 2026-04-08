// Package concentratord provides integration with ChirpStack Concentratord via ZeroMQ.
package concentratord

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/pebbe/zmq4"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

// Backend implements Concentratord integration via ZeroMQ.
type Backend struct {
	cfg config.ConcentratordConfig

	eventSocket  *zmq4.Socket
	commandSocket *zmq4.Socket
	running      bool

	packetsReceived uint64
	packetsDropped  uint64
	startTime       time.Time
	lastPacketTime  time.Time

	mu     sync.RWMutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a new Concentratord backend.
func New(cfg config.ConcentratordConfig) *Backend {
	return &Backend{cfg: cfg}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return "concentratord"
}

// Start connects to Concentratord and begins receiving events.
func (b *Backend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	var err error

	// Create SUB socket for events
	b.eventSocket, err = zmq4.NewSocket(zmq4.SUB)
	if err != nil {
		return fmt.Errorf("failed to create event socket: %w", err)
	}

	err = b.eventSocket.Connect(b.cfg.EventURL)
	if err != nil {
		b.eventSocket.Close()
		return fmt.Errorf("failed to connect event socket to %s: %w", b.cfg.EventURL, err)
	}

	// Subscribe to all messages
	b.eventSocket.SetSubscribe("")

	// Create REQ socket for commands
	b.commandSocket, err = zmq4.NewSocket(zmq4.REQ)
	if err != nil {
		b.eventSocket.Close()
		return fmt.Errorf("failed to create command socket: %w", err)
	}

	err = b.commandSocket.Connect(b.cfg.CommandURL)
	if err != nil {
		b.eventSocket.Close()
		b.commandSocket.Close()
		return fmt.Errorf("failed to connect command socket to %s: %w", b.cfg.CommandURL, err)
	}

	// Set timeout for command socket
	b.commandSocket.SetRcvtimeo(5000 * time.Millisecond)
	b.commandSocket.SetSndtimeo(5000 * time.Millisecond)

	// Query gateway ID
	gatewayID, err := b.getGatewayID()
	if err != nil {
		// Non-fatal, continue without gateway ID
		fmt.Printf("Warning: failed to get gateway ID: %v\n", err)
	} else {
		b.cfg.GatewayID = gatewayID
	}

	b.running = true
	b.startTime = time.Now()

	childCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.wg.Add(1)
	go b.receiveLoop(childCtx, eventChan)

	return nil
}

// Stop gracefully shuts down the connection.
func (b *Backend) Stop(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.cancel != nil {
		b.cancel()
	}
	b.wg.Wait()

	if b.eventSocket != nil {
		b.eventSocket.Close()
	}
	if b.commandSocket != nil {
		b.commandSocket.Close()
	}

	b.running = false
	return nil
}

// Status returns current backend status.
func (b *Backend) Status() gateway.BackendStatus {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return gateway.BackendStatus{
		Name:            b.Name(),
		Running:         b.running,
		PacketsReceived: b.packetsReceived,
		PacketsDropped:  b.packetsDropped,
		StartTime:       b.startTime,
		LastPacketTime:  b.lastPacketTime,
		BackendSpecific: map[string]interface{}{
			"event_url":   b.cfg.EventURL,
			"command_url": b.cfg.CommandURL,
			"gateway_id":  b.cfg.GatewayID,
		},
	}
}

// receiveLoop continuously receives events from Concentratord.
func (b *Backend) receiveLoop(ctx context.Context, eventChan chan<- *core.PacketEvent) {
	defer b.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Receive with timeout to allow context cancellation check
		msg, err := b.eventSocket.RecvMessageBytes(zmq4.DONTWAIT)
		if err != nil {
			// Check for "no message" condition (EAGAIN)
			if err.Error() == "resource temporarily unavailable" {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			if ctx.Err() != nil {
				return
			}
			continue
		}

		events := b.parseMessage(msg)
		for _, event := range events {
			select {
			case eventChan <- event:
				b.mu.Lock()
				b.packetsReceived++
				b.lastPacketTime = time.Now()
				b.mu.Unlock()
			case <-ctx.Done():
				return
			}
		}
	}
}

// parseMessage parses a Concentratord event message.
func (b *Backend) parseMessage(msg [][]byte) []*core.PacketEvent {
	if len(msg) < 2 {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	// Message format: [topic, JSON payload]
	topic := string(msg[0])
	payload := msg[1]

	var events []*core.PacketEvent

	switch topic {
	case "up":
		events = b.parseUplink(payload)
	case "up_gnss":
		events = b.parseGNSS(payload)
	case "status":
		// Status messages, not packet events
		return nil
	default:
		// Unknown topic
		return nil
	}

	return events
}

// Concentratord uplink message structure
type uplinkMessage struct {
	MessageType string `json:"message_type"`
	PHY         struct {
		FrequencyHz     uint64  `json:"frequency"`
		DR              int     `json:"dr"`
		Modulation      string  `json:"modulation"`
		CodingRate      string  `json:"cr"`
		RSSI            int     `json:"rssi"`
		SNR             float64 `json:"snr"`
		Timestamp       uint32  `json:"timestamp"`
		FineTimestamp   uint64  `json:"fine_timestamp"`
		FineTimestampNs uint64  `json:"fine_timestamp_ns"`
		CRC             string  `json:"crc"`
	} `json:"phy"`
	Payload   []byte `json:"payload"`
	Time      string `json:"time"`
	GatewayID string `json:"gateway_id"`
	Board     int    `json:"board"`
	Antenna   int    `json:"antenna"`
	Context   string `json:"context"`
}

// parseUplink parses an uplink message.
func (b *Backend) parseUplink(payload []byte) []*core.PacketEvent {
	var msg uplinkMessage
	if err := json.Unmarshal(payload, &msg); err != nil {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	// Parse data rate (DR to SF mapping)
	sf := b.drToSF(msg.PHY.DR)
	bw := b.drToBW(msg.PHY.DR)

	// Determine status
	status := core.StatusNoCRC
	switch msg.PHY.CRC {
	case "OK":
		status = core.StatusCRCOk
	case "BAD":
		status = core.StatusCRCCError
	}

	event := &core.PacketEvent{
		EventID:         generateEventID(),
		Timestamp:       time.Now().UTC(),
		GatewayID:       msg.GatewayID,
		BackendType:     core.BackendConcentratord,
		RadioChain:      msg.Board,
		ChannelIndex:    msg.Antenna,
		FrequencyHz:     msg.PHY.FrequencyHz,
		BandwidthHz:     bw,
		SpreadingFactor: sf,
		CodingRate:      msg.PHY.CodingRate,
		RSSI:            msg.PHY.RSSI,
		SNR:             msg.PHY.SNR,
		Status:          status,
		RawPayload:      msg.Payload,
		IngestMode:      "concentratord",
		SourceAddress:   b.cfg.EventURL,
	}

	return []*core.PacketEvent{event}
}

// parseGNSS parses a GNSS message (for future use).
func (b *Backend) parseGNSS(payload []byte) []*core.PacketEvent {
	// TODO: Implement GNSS message parsing when needed
	b.mu.Lock()
	b.packetsDropped++
	b.mu.Unlock()
	return nil
}

// drToSF converts Concentratord DR to spreading factor.
func (b *Backend) drToSF(dr int) int {
	// EU868 DR to SF mapping
	switch dr {
	case 0:
		return 12
	case 1:
		return 11
	case 2:
		return 10
	case 3:
		return 9
	case 4:
		return 8
	case 5:
		return 7
	case 6:
		return 7 // FSK
	default:
		return 7
	}
}

// drToBW converts Concentratord DR to bandwidth.
func (b *Backend) drToBW(dr int) uint32 {
	// EU868 DR to BW mapping
	switch dr {
	case 0, 1, 2, 3, 4, 5:
		return 125000
	case 6:
		return 50000 // FSK
	default:
		return 125000
	}
}

// getGatewayID queries the gateway ID from Concentratord.
func (b *Backend) getGatewayID() (string, error) {
	req := map[string]string{"command": "gateway_id"}
	reqJSON, _ := json.Marshal(req)

	_, err := b.commandSocket.Send(string(reqJSON), 0)
	if err != nil {
		return "", fmt.Errorf("send failed: %w", err)
	}

	resp, err := b.commandSocket.Recv(0)
	if err != nil {
		return "", fmt.Errorf("recv failed: %w", err)
	}

	var result struct {
		GatewayID string `json:"gateway_id"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal([]byte(resp), &result); err != nil {
		return "", fmt.Errorf("parse failed: %w", err)
	}

	if result.Error != "" {
		return "", fmt.Errorf("command error: %s", result.Error)
	}

	return result.GatewayID, nil
}

// Transmit sends a downlink via Concentratord.
func (b *Backend) Transmit(frequencyHz uint64, power int, payload []byte, sf int, bw uint32, cr string, timing string, timestamp uint32) error {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if !b.running {
		return fmt.Errorf("not connected to concentratord")
	}

	req := map[string]interface{}{
		"command": "downlink",
		"frequency": frequencyHz,
		"power": power,
		"payload": payload,
		"modulation": "LORA",
		"dr": b.sfBWToDR(sf, bw),
		"cr": cr,
		"timing": timing,
	}

	if timing == "timestamp" {
		req["timestamp"] = timestamp
	}

	reqJSON, _ := json.Marshal(req)

	_, err := b.commandSocket.Send(string(reqJSON), 0)
	if err != nil {
		return fmt.Errorf("send failed: %w", err)
	}

	resp, err := b.commandSocket.Recv(0)
	if err != nil {
		return fmt.Errorf("recv failed: %w", err)
	}

	var result struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(resp), &result); err != nil {
		return fmt.Errorf("parse failed: %w", err)
	}

	if result.Error != "" {
		return fmt.Errorf("downlink error: %s", result.Error)
	}

	return nil
}

// sfBWToDR converts SF and bandwidth to DR.
func (b *Backend) sfBWToDR(sf int, bw uint32) int {
	// EU868 SF to DR mapping (assumes 125 kHz)
	switch sf {
	case 12:
		return 0
	case 11:
		return 1
	case 10:
		return 2
	case 9:
		return 3
	case 8:
		return 4
	case 7:
		return 5
	default:
		return 5
	}
}

func generateEventID() core.EventID {
	return core.EventID(fmt.Sprintf("%016x-%08x", time.Now().UnixNano(), uint32(time.Now().Nanosecond())))
}
