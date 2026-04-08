// Package basicsstation provides integration with Semtech LoRa Basics Station via WebSocket LNS.
package basicsstation

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

// Backend implements Basics Station LNS protocol via WebSocket.
type Backend struct {
	cfg config.BasicsStationConfig

	conn    *websocket.Conn
	running bool

	packetsReceived uint64
	packetsDropped  uint64
	startTime       time.Time
	lastPacketTime  time.Time

	mu     sync.RWMutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a new Basics Station backend.
func New(cfg config.BasicsStationConfig) *Backend {
	return &Backend{cfg: cfg}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return "basics-station"
}

// Start connects to the LNS server and begins receiving packets.
func (b *Backend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Build WebSocket URL
	u, err := url.Parse(b.cfg.LNSURL)
	if err != nil {
		return fmt.Errorf("invalid LNS URL: %w", err)
	}

	// Add router-specific path
	if u.Path == "" || u.Path == "/" {
		u.Path = "/router-info"
	}

	// Configure dialer
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}

	// Configure TLS if using wss
	if u.Scheme == "wss" {
		dialer.TLSClientConfig = &tls.Config{
			InsecureSkipVerify: b.cfg.TLSSkipVerify,
		}
	}

	// Build headers
	headers := http.Header{}
	if b.cfg.AuthToken != "" {
		headers.Set("Authorization", "Bearer "+b.cfg.AuthToken)
	}

	// Connect
	conn, _, err := dialer.Dial(u.String(), headers)
	if err != nil {
		return fmt.Errorf("failed to connect to LNS at %s: %w", u.String(), err)
	}

	b.conn = conn
	b.running = true
	b.startTime = time.Now()

	// Send router configuration
	if err := b.sendRouterConfig(); err != nil {
		b.conn.Close()
		return fmt.Errorf("failed to send router config: %w", err)
	}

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

	if b.conn != nil {
		b.conn.WriteMessage(websocket.CloseMessage, 
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		b.conn.Close()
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
			"lns_url":    b.cfg.LNSURL,
			"gateway_id": b.cfg.GatewayID,
		},
	}
}

// receiveLoop continuously receives messages from the LNS.
func (b *Backend) receiveLoop(ctx context.Context, eventChan chan<- *core.PacketEvent) {
	defer b.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Set read deadline
		b.conn.SetReadDeadline(time.Now().Add(5 * time.Second))

		_, message, err := b.conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return
			}
			if ctx.Err() != nil {
				return
			}
			// Check for timeout
			if netErr, ok := err.(*websocket.CloseError); !ok && netErr != nil {
				continue
			}
			continue
		}

		events := b.parseMessage(message)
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

// parseMessage parses a Basics Station message.
func (b *Backend) parseMessage(message []byte) []*core.PacketEvent {
	// Detect message type
	var msgType struct {
		MsgType string `json:"msgtype"`
	}
	if err := json.Unmarshal(message, &msgType); err != nil {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	switch msgType.MsgType {
	case "updf":
		return b.parseUplinkDataFrame(message)
	case "updf_dntime":
		return b.parseUplinkWithDownlinkTime(message)
	case "jreq":
		return b.parseJoinRequest(message)
	case "dntxed":
		// Downlink transmitted confirmation
		return nil
	case "rmtsh":
		// Remote shell (ignore)
		return nil
	default:
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}
}

// updfMessage represents a Basics Station uplink data frame.
type updfMessage struct {
	MsgType string `json:"msgtype"`
	DR      int    `json:"DR"`
	Freq    uint64 `json:"Freq"`
	UpInfo  struct {
		RxTime  float64 `json:"RxDelay"`
		RSSI    int     `json:"RSIG"`
		SNR     float64 `json:"SNR"`
		EUI     string  `json:"EUI"`
		Ant      int    `json:"Ant"`
		Chan     int    `json:"Chan"`
		FPTime   float64 `json:"FPTime"`
		FTTime   float64 `json:"FTTime"`
		GPSPPS   float64 `json:"GPSPps"`
		GPSTime  float64 `json:"GPSTime"`
	} `json:"UpInfo"`
	DevEUI string `json:"DevEui"`
	FPort  int    `json:"FPort"`
	FCnt   int    `json:"FCnt"`
	FOpts  string `json:"FOpts"`
	DRx    int    `json:"DRx"`
	DRxDel int    `json:"DRxDel"`
	Payload string `json:"payload"`
	duv     string `json:"duv"`
	CRC     bool   `json:"CRC"`
}

// parseUplinkDataFrame parses an uplink data frame.
func (b *Backend) parseUplinkDataFrame(message []byte) []*core.PacketEvent {
	var msg updfMessage
	if err := json.Unmarshal(message, &msg); err != nil {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	// Decode payload
	payload, err := base64.StdEncoding.DecodeString(msg.Payload)
	if err != nil {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	// Map DR to SF and BW
	sf, bw := b.drToSFBW(msg.DR)

	// Determine status
	status := core.StatusNoCRC
	if msg.CRC {
		status = core.StatusCRCOk
	}

	event := &core.PacketEvent{
		EventID:         generateEventID(),
		Timestamp:       time.Now().UTC(),
		GatewayID:       b.cfg.GatewayID,
		BackendType:     core.BackendBasicsStation,
		RadioChain:      msg.UpInfo.Ant,
		ChannelIndex:    msg.UpInfo.Chan,
		FrequencyHz:     msg.Freq * 100, // Basics Station uses 100 Hz units
		BandwidthHz:     bw,
		SpreadingFactor: sf,
		CodingRate:      "4/5",
		RSSI:            msg.UpInfo.RSSI,
		SNR:             msg.UpInfo.SNR,
		Status:          status,
		RawPayload:      payload,
		IngestMode:      "basics-station",
		SourceAddress:   b.cfg.LNSURL,
		Metadata: map[string]interface{}{
			"dev_eui": msg.DevEUI,
			"f_port":  msg.FPort,
			"f_cnt":   msg.FCnt,
			"dr":      msg.DR,
		},
	}

	return []*core.PacketEvent{event}
}

// parseUplinkWithDownlinkTime parses an uplink with downlink time.
func (b *Backend) parseUplinkWithDownlinkTime(message []byte) []*core.PacketEvent {
	// Similar to updf but includes suggested downlink time
	return b.parseUplinkDataFrame(message)
}

// jreqMessage represents a Basics Station join request.
type jreqMessage struct {
	MsgType string `json:"msgtype"`
	DR      int    `json:"DR"`
	Freq    uint64 `json:"Freq"`
	UpInfo  struct {
		RxTime  float64 `json:"RxDelay"`
		RSSI    int     `json:"RSIG"`
		SNR     float64 `json:"SNR"`
		EUI     string  `json:"EUI"`
		Ant      int    `json:"Ant"`
		Chan     int    `json:"Chan"`
		FPTime   float64 `json:"FPTime"`
	} `json:"UpInfo"`
	JoinEUI string `json:"JoinEui"`
	DevEUI  string `json:"DevEui"`
	JDevAddr string `json:"JDevAddr"`
	Payload string `json:"payload"`
	CRC     bool   `json:"CRC"`
}

// parseJoinRequest parses a join request.
func (b *Backend) parseJoinRequest(message []byte) []*core.PacketEvent {
	var msg jreqMessage
	if err := json.Unmarshal(message, &msg); err != nil {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	// Decode payload
	payload, err := base64.StdEncoding.DecodeString(msg.Payload)
	if err != nil {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	// Map DR to SF and BW
	sf, bw := b.drToSFBW(msg.DR)

	// Determine status
	status := core.StatusNoCRC
	if msg.CRC {
		status = core.StatusCRCOk
	}

	event := &core.PacketEvent{
		EventID:         generateEventID(),
		Timestamp:       time.Now().UTC(),
		GatewayID:       b.cfg.GatewayID,
		BackendType:     core.BackendBasicsStation,
		RadioChain:      msg.UpInfo.Ant,
		ChannelIndex:    msg.UpInfo.Chan,
		FrequencyHz:     msg.Freq * 100,
		BandwidthHz:     bw,
		SpreadingFactor: sf,
		CodingRate:      "4/5",
		RSSI:            msg.UpInfo.RSSI,
		SNR:             msg.UpInfo.SNR,
		Status:          status,
		RawPayload:      payload,
		IngestMode:      "basics-station",
		SourceAddress:   b.cfg.LNSURL,
		Metadata: map[string]interface{}{
			"join_eui":   msg.JoinEUI,
			"dev_eui":    msg.DevEUI,
			"jdev_addr":  msg.JDevAddr,
			"dr":         msg.DR,
			"is_join":    true,
		},
	}

	return []*core.PacketEvent{event}
}

// drToSFBW converts Basics Station DR to SF and BW.
func (b *Backend) drToSFBW(dr int) (int, uint32) {
	// US915 DR to SF/BW mapping
	switch dr {
	case 0:
		return 10, 125000
	case 1:
		return 9, 125000
	case 2:
		return 8, 125000
	case 3:
		return 7, 125000
	case 4:
		return 8, 500000
	case 5:
		return 7, 500000
	case 6:
		return 7, 500000
	case 7:
		return 8, 500000
	case 8:
		return 12, 500000
	case 9:
		return 11, 500000
	case 10:
		return 10, 500000
	case 11:
		return 9, 500000
	case 12:
		return 8, 500000
	case 13:
		return 7, 500000
	default:
		return 7, 125000
	}
}

// sendRouterConfig sends router configuration to LNS.
func (b *Backend) sendRouterConfig() error {
	config := map[string]interface{}{
		"msgtype":    "router_config",
		"NetID":      b.cfg.NetID,
		"JoinEui":    b.cfg.JoinEUI,
		"region":     b.cfg.Region,
		"hwspec":     b.cfg.HWSpec,
		"freq_range": []uint64{b.cfg.FreqMinHz, b.cfg.FreqMaxHz},
		"Drs":        b.buildDRTable(),
	}

	configJSON, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	return b.conn.WriteMessage(websocket.TextMessage, configJSON)
}

// buildDRTable builds the data rate table.
func (b *Backend) buildDRTable() [][]int {
	// Standard DR table for US915
	return [][]int{
		{10, 125}, // DR0: SF10 BW125
		{9, 125},  // DR1: SF9 BW125
		{8, 125},  // DR2: SF8 BW125
		{7, 125},  // DR3: SF7 BW125
		{8, 500},  // DR4: SF8 BW500
		{7, 500},  // DR5: SF7 BW500 (RX2)
	}
}

// Transmit sends a downlink via LNS.
func (b *Backend) Transmit(frequencyHz uint64, power int, payload []byte, dr int, priority int, xtime uint64, rxDelay int) error {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if !b.running {
		return fmt.Errorf("not connected to LNS")
	}

	dnmsg := map[string]interface{}{
		"msgtype":   "dnmsg",
		"DevEui":    "",
		"diid":      time.Now().UnixNano(),
		"Freq":      frequencyHz / 100, // Basics Station uses 100 Hz units
		"DR":        dr,
		"Power":     power,
		"payload":   base64.StdEncoding.EncodeToString(payload),
		"priority":  priority,
		"RxDelay":   rxDelay,
		"xtime":     xtime,
	}

	dnmsgJSON, err := json.Marshal(dnmsg)
	if err != nil {
		return fmt.Errorf("failed to marshal dnmsg: %w", err)
	}

	return b.conn.WriteMessage(websocket.TextMessage, dnmsgJSON)
}

func generateEventID() core.EventID {
	return core.EventID(fmt.Sprintf("%016x-%08x", time.Now().UnixNano(), uint32(time.Now().Nanosecond())))
}
