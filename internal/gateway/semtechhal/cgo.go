//go:build semtechhal

// Package semtechhal provides direct SX1302/SX1303 concentrator access via libloragw.
package semtechhal

/*
#cgo LDFLAGS: -lloragw
#include <loragw_hal.h>
#include <loragw_reg.h>
#include <loragw_spi.h>
#include <stdlib.h>
#include <string.h>
*/
import "C"
import (
	"context"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
)

// HALBackend implements direct concentrator access via Semtech HAL with cgo.
type HALBackend struct {
	cfg          config.SemtechHALConfig
	running      bool
	spiDevice    string
	resetPin     int
	concentrator *C.struct_lgw_conf

	packetsReceived uint64
	packetsDropped  uint64
	startTime       time.Time
	lastPacketTime  time.Time

	mu     sync.RWMutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewHAL creates a new Semtech HAL backend with cgo support.
func NewHAL(cfg config.SemtechHALConfig) *HALBackend {
	return &HALBackend{
		cfg:       cfg,
		spiDevice: cfg.SPIDevice,
		resetPin:  cfg.ResetPin,
	}
}

// Name returns the backend identifier.
func (b *HALBackend) Name() string {
	return "semtech-hal"
}

// Start initializes the concentrator via libloragw.
func (b *HALBackend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	spiPath := C.CString(b.spiDevice)
	defer C.free(unsafe.Pointer(spiPath))

	ret := C.lgw_spi_open(spiPath)
	if ret != 0 {
		return fmt.Errorf("failed to open SPI device %s: error %d", b.spiDevice, ret)
	}

	b.running = true
	b.startTime = time.Now()

	childCtx, cancel := context.WithCancel(ctx)
	b.cancel = cancel
	b.wg.Add(1)
	go b.receiveLoop(childCtx, eventChan)

	return nil
}

// Stop gracefully shuts down the concentrator.
func (b *HALBackend) Stop(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.cancel != nil {
		b.cancel()
	}
	b.wg.Wait()

	C.lgw_stop()
	C.lgw_spi_close()

	b.running = false
	return nil
}

// Status returns current backend status.
func (b *HALBackend) Status() gateway.BackendStatus {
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
			"spi_device": b.spiDevice,
			"reset_pin":  b.resetPin,
		},
	}
}

func (b *HALBackend) receiveLoop(ctx context.Context, eventChan chan<- *core.PacketEvent) {
	defer b.wg.Done()

	var rxPkt C.struct_lgw_pkt_rx_s
	var nbPkt C.int

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		nbPkt = C.lgw_receive(unsafe.Pointer(&rxPkt), 1)

		if nbPkt <= 0 {
			time.Sleep(10 * time.Millisecond)
			continue
		}

		event := b.parsePacket(&rxPkt)
		if event != nil {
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

func (b *HALBackend) parsePacket(pkt *C.struct_lgw_pkt_rx_s) *core.PacketEvent {
	payloadSize := int(pkt.size)
	if payloadSize == 0 || payloadSize > 255 {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	payload := C.GoBytes(unsafe.Pointer(&pkt.payload), C.int(payloadSize))

	status := core.StatusNoCRC
	if pkt.status == C.CRC_OK {
		status = core.StatusCRCOk
	} else if pkt.status == C.CRC_BAD {
		status = core.StatusCRCCError
	}

	bw := b.bandwidthCodeToHz(uint32(pkt.bandwidth))

	cr := "4/5"
	switch pkt.coderate {
	case 1:
		cr = "4/6"
	case 2:
		cr = "4/7"
	case 3:
		cr = "4/8"
	}

	return &core.PacketEvent{
		EventID:         generateEventID(),
		Timestamp:       time.Now().UTC(),
		GatewayID:       b.cfg.GatewayID,
		BackendType:     core.BackendSemtechHAL,
		RadioChain:      int(pkt.rf_chain),
		ChannelIndex:    int(pkt.if_chain),
		FrequencyHz:     uint64(pkt.freq_hz),
		BandwidthHz:     bw,
		SpreadingFactor: int(pkt.datarate),
		CodingRate:      cr,
		RSSI:            int(pkt.rssi),
		SNR:             float64(pkt.snr),
		Status:          status,
		RawPayload:      payload,
		IngestMode:      "local",
	}
}

func (b *HALBackend) bandwidthCodeToHz(code uint32) uint32 {
	switch code {
	case 1:
		return 250000
	case 2:
		return 500000
	default:
		return 125000
	}
}

func generateEventID() core.EventID {
	return core.EventID(fmt.Sprintf("%016x-%08x", time.Now().UnixNano(), uint32(time.Now().Nanosecond())))
}
