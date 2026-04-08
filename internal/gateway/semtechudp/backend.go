// Package semtechudp implements the Semtech UDP packet forwarder protocol backend.
package semtechudp

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

// Semtech packet forwarder protocol constants
const (
	protocolVersion1 = 1
	protocolVersion2 = 2

	tokenPushData = 0x00
	tokenPushAck  = 0x01
	tokenPullData = 0x02
	tokenPullResp = 0x04
	tokenTXAck    = 0x05
)

// BackendStatus contains runtime status information for a backend.
type BackendStatus struct {
	Name            string                 `json:"name"`
	Running         bool                   `json:"running"`
	PacketsReceived uint64                 `json:"packets_received"`
	PacketsDropped  uint64                 `json:"packets_dropped"`
	StartTime       time.Time              `json:"start_time"`
	LastPacketTime  time.Time              `json:"last_packet_time"`
	ErrorMessage    string                 `json:"error_message,omitempty"`
	BackendSpecific map[string]interface{} `json:"backend_specific,omitempty"`
}

// Backend implements the Semtech UDP packet forwarder protocol.
type Backend struct {
	cfg     config.SemtechUDPConfig
	conn    *net.UDPConn
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	mu      sync.RWMutex

	packetsReceived uint64
	packetsDropped  uint64
	startTime       time.Time
	lastPacketTime  time.Time
	running         bool
}

// New creates a new Semtech UDP backend.
func New(cfg config.SemtechUDPConfig) *Backend {
	return &Backend{cfg: cfg}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return "semtech-udp"
}

// Start begins listening for UDP packets.
func (b *Backend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	addr := fmt.Sprintf("%s:%d", b.cfg.ListenAddress, b.cfg.ListenPort)
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return fmt.Errorf("failed to resolve UDP address %s: %w", addr, err)
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("failed to listen on UDP %s: %w", addr, err)
	}

	b.conn = conn
	b.running = true
	b.startTime = time.Now()

	childCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.wg.Add(1)
	go b.receiveLoop(childCtx, eventChan)

	return nil
}

// Stop gracefully shuts down the backend.
func (b *Backend) Stop(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.cancel != nil {
		b.cancel()
	}
	if b.conn != nil {
		b.conn.Close()
	}
	b.wg.Wait()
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
			"listen_address": b.cfg.ListenAddress,
			"listen_port":    b.cfg.ListenPort,
		},
	}
}

// receiveLoop continuously receives and processes UDP packets.
func (b *Backend) receiveLoop(ctx context.Context, eventChan chan<- *core.PacketEvent) {
	defer b.wg.Done()

	buf := make([]byte, 65535)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		n, addr, err := b.conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}

		sourceAddr := ""
		if addr != nil {
			sourceAddr = addr.String()
		}

		events, err := b.parsePacket(buf[:n], sourceAddr)
		if err != nil {
			b.mu.Lock()
			b.packetsDropped++
			b.mu.Unlock()
			continue
		}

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

// parsePacket parses a Semtech UDP packet into normalized events.
func (b *Backend) parsePacket(data []byte, sourceAddr string) ([]*core.PacketEvent, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("packet too short: %d bytes", len(data))
	}

	version := data[0]
	token := data[1]
	_ = binary.BigEndian.Uint16(data[2:4])

	var gatewayID []byte
	if version == protocolVersion2 {
		if len(data) < 12 {
			return nil, fmt.Errorf("v2 packet too short: %d bytes", len(data))
		}
		gatewayID = data[4:12]
		data = data[12:]
	} else {
		data = data[4:]
	}

	switch token {
	case tokenPushData:
		return b.parsePushData(data, gatewayID, sourceAddr, version)
	case tokenPullData:
		go b.sendPullResp(gatewayID)
		return nil, nil
	case tokenTXAck:
		return nil, nil
	default:
		return nil, fmt.Errorf("unknown token: 0x%02x", token)
	}
}

// parsePushData parses PUSH_DATA JSON payload.
func (b *Backend) parsePushData(data []byte, gatewayID []byte, sourceAddr string, version byte) ([]*core.PacketEvent, error) {
	var payload struct {
		RXPK []struct {
			Time string  `json:"time"`
			Tmst uint32  `json:"tmst"`
			Freq float64 `json:"freq"`
			Chan uint8   `json:"chan"`
			RFCH uint8   `json:"rfch"`
			Stat int8    `json:"stat"`
			Modu string  `json:"modu"`
			Datr string  `json:"datr"`
			Codr string  `json:"codr"`
			LSnr float64 `json:"lsnr"`
			RSSI int16   `json:"rssi"`
			Size uint16  `json:"size"`
			Data string  `json:"data"`
		} `json:"rxpk"`
	}

	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	var events []*core.PacketEvent

	gwID := ""
	if gatewayID != nil {
		gwID = fmt.Sprintf("%016X", gatewayID)
	}
	if b.cfg.GatewayIDOverride != "" {
		gwID = b.cfg.GatewayIDOverride
	}

	for _, rxpk := range payload.RXPK {
		rawPayload, err := base64.StdEncoding.DecodeString(rxpk.Data)
		if err != nil {
			b.mu.Lock()
			b.packetsDropped++
			b.mu.Unlock()
			continue
		}

		freqHz := uint64(rxpk.Freq * 1e6)
		sf, bw := parseDataRate(rxpk.Datr)
		cr := rxpk.Codr

		status := core.StatusNoCRC
		if rxpk.Stat == 1 {
			status = core.StatusCRCOk
		} else if rxpk.Stat == -1 {
			status = core.StatusCRCCError
		}

		event := &core.PacketEvent{
			EventID:         generateEventID(),
			Timestamp:       time.Now().UTC(),
			GatewayID:       gwID,
			BackendType:     core.BackendSemtechUDP,
			RadioChain:      int(rxpk.RFCH),
			ChannelIndex:    int(rxpk.Chan),
			FrequencyHz:     freqHz,
			BandwidthHz:     bw,
			SpreadingFactor: sf,
			CodingRate:      cr,
			RSSI:            int(rxpk.RSSI),
			SNR:             rxpk.LSnr,
			Status:          status,
			RawPayload:      rawPayload,
			SourceAddress:   sourceAddr,
			IngestMode:      "remote",
		}
		events = append(events, event)
	}

	return events, nil
}

// parseDataRate parses the data rate string (e.g., "SF7BW125") into SF and bandwidth.
func parseDataRate(datr string) (int, uint32) {
	sf := 7
	bw := uint32(125000)

	var sfVal int
	_, err := fmt.Sscanf(datr, "SF%d", &sfVal)
	if err == nil && sfVal >= 7 && sfVal <= 12 {
		sf = sfVal
	}

	for i := 0; i < len(datr)-4; i++ {
		if datr[i:i+2] == "BW" {
			var bwVal int
			_, err := fmt.Sscanf(datr[i+2:], "%d", &bwVal)
			if err == nil {
				bw = uint32(bwVal * 1000)
			}
			break
		}
	}

	return sf, bw
}

// sendPullResp sends a PULL_RESP to a gateway.
func (b *Backend) sendPullResp(gatewayID []byte) {
	b.mu.RLock()
	conn := b.conn
	b.mu.RUnlock()

	if conn == nil {
		return
	}

	resp := make([]byte, 12)
	resp[0] = protocolVersion2
	resp[1] = tokenPullResp
	binary.BigEndian.PutUint16(resp[2:4], 0)
	if len(gatewayID) == 8 {
		copy(resp[4:12], gatewayID)
	}
	resp = append(resp, []byte(`{"txpk":{}}`)...)
	conn.Write(resp)
}

// generateEventID creates a unique event ID.
func generateEventID() core.EventID {
	return core.EventID(fmt.Sprintf("%016x-%08x", time.Now().UnixNano(), uint32(time.Now().Nanosecond())))
}
