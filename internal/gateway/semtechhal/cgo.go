//go:build semtechhal

// Package semtechhal provides direct SX1302/SX1303 concentrator access via libloragw.
package semtechhal

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/sx1302_hal/libloragw/inc
#cgo LDFLAGS: -L${SRCDIR}/../../../third_party/sx1302_hal/libloragw -L${SRCDIR}/../../../third_party/sx1302_hal/libtools -lloragw -ltinymt32 -lrt -lm

#include <loragw_hal.h>
#include <stdlib.h>
#include <string.h>
*/
import "C"
import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
	"unsafe"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/gateway"
	"github.com/electroniccats/chirpcat/internal/lorawan"
)

// maxRxPackets is the maximum number of packets lgw_receive can return at once.
const maxRxPackets = 16

// Backend implements direct concentrator access via the SX1302/SX1303 HAL.
type Backend struct {
	cfg config.SemtechHALConfig

	running         bool
	packetsReceived uint64
	packetsDropped  uint64
	startTime       time.Time
	lastPacketTime  time.Time

	// Current sub-band the concentrator is tuned to (1-indexed).
	currentSubBand int

	mu     sync.RWMutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a new Semtech HAL backend.
func New(cfg config.SemtechHALConfig) *Backend {
	sb := cfg.FixedSubBand
	if sb < 1 || sb > 8 {
		sb = 1
	}
	return &Backend{
		cfg:            cfg,
		currentSubBand: sb,
	}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return "semtech-hal"
}

// Start initializes the concentrator and begins receiving.
func (b *Backend) Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if err := b.configureAndStart(b.currentSubBand); err != nil {
		return fmt.Errorf("HAL start failed: %w", err)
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
func (b *Backend) Stop(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.cancel != nil {
		b.cancel()
	}
	b.wg.Wait()

	ret := C.lgw_stop()
	if ret != 0 {
		log.Printf("[semtech-hal] lgw_stop warning: returned %d", ret)
	}

	b.running = false
	return nil
}

// Status returns current backend status including sweep state.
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
			"com_type":        b.cfg.ComType,
			"com_path":        b.cfg.ComPath,
			"sweep_enabled":   b.cfg.Sweep.Enabled,
			"current_subband": b.currentSubBand,
		},
	}
}

// configureAndStart sets up the board, RF chains, and IF channels for the
// given sub-band (1-indexed), then starts the concentrator.
func (b *Backend) configureAndStart(subBand int) error {
	subbands := lorawan.US915SubBands()
	if subBand < 1 || subBand > 8 {
		return fmt.Errorf("invalid sub-band: %d", subBand)
	}
	sb := subbands[subBand-1]

	// ── Board configuration ──────────────────────────────────────────────
	var boardConf C.struct_lgw_conf_board_s
	C.memset(unsafe.Pointer(&boardConf), 0, C.sizeof_struct_lgw_conf_board_s)

	boardConf.lorawan_public = C.bool(true)
	boardConf.clksrc = 0 // RF chain 0 provides the clock

	switch b.cfg.ComType {
	case "USB":
		boardConf.com_type = C.LGW_COM_USB
	case "SPI":
		boardConf.com_type = C.LGW_COM_SPI
	default:
		return fmt.Errorf("unsupported com_type: %s", b.cfg.ComType)
	}

	comPath := C.CString(b.cfg.ComPath)
	defer C.free(unsafe.Pointer(comPath))
	// com_path is a char[64] in lgw_conf_board_s
	C.strncpy(&boardConf.com_path[0], comPath, C.size_t(unsafe.Sizeof(boardConf.com_path)-1))

	if ret := C.lgw_board_setconf(&boardConf); ret != 0 {
		return fmt.Errorf("lgw_board_setconf failed: %d", ret)
	}

	// ── RF chain configuration ───────────────────────────────────────────
	// RF0: lower 4 channels of the sub-band
	var rf0 C.struct_lgw_conf_rxrf_s
	C.memset(unsafe.Pointer(&rf0), 0, C.sizeof_struct_lgw_conf_rxrf_s)
	rf0.enable = C.bool(true)
	rf0.freq_hz = C.uint32_t(sb.RF0CenterHz)
	rf0._type = C.LGW_RADIO_TYPE_SX1250
	rf0.rssi_offset = C.float(b.cfg.RSSIOffset)
	rf0.tx_enable = C.bool(false)

	if ret := C.lgw_rxrf_setconf(0, &rf0); ret != 0 {
		return fmt.Errorf("lgw_rxrf_setconf(0) failed: %d", ret)
	}

	// RF1: upper 4 channels of the sub-band
	var rf1 C.struct_lgw_conf_rxrf_s
	C.memset(unsafe.Pointer(&rf1), 0, C.sizeof_struct_lgw_conf_rxrf_s)
	rf1.enable = C.bool(true)
	rf1.freq_hz = C.uint32_t(sb.RF1CenterHz)
	rf1._type = C.LGW_RADIO_TYPE_SX1250
	rf1.rssi_offset = C.float(b.cfg.RSSIOffset)
	rf1.tx_enable = C.bool(false)

	if ret := C.lgw_rxrf_setconf(1, &rf1); ret != 0 {
		return fmt.Errorf("lgw_rxrf_setconf(1) failed: %d", ret)
	}

	// ── IF channel configuration (8 multi-SF demodulators) ───────────────
	ifOffsets := lorawan.US915IFOffsets()
	ifRFChain := lorawan.US915IFRFChain()

	for i := 0; i < 8; i++ {
		var ifConf C.struct_lgw_conf_rxif_s
		C.memset(unsafe.Pointer(&ifConf), 0, C.sizeof_struct_lgw_conf_rxif_s)
		ifConf.enable = C.bool(true)
		ifConf.rf_chain = C.uint8_t(ifRFChain[i])
		ifConf.freq_hz = C.int32_t(ifOffsets[i])
		// datarate and bandwidth are 0 for multi-SF channels (auto-detect)

		if ret := C.lgw_rxif_setconf(C.uint8_t(i), &ifConf); ret != 0 {
			return fmt.Errorf("lgw_rxif_setconf(%d) failed: %d", i, ret)
		}
	}

	// Disable channels 8 (LoRa service) and 9 (FSK) — not needed for scanning
	for i := 8; i < 10; i++ {
		var ifConf C.struct_lgw_conf_rxif_s
		C.memset(unsafe.Pointer(&ifConf), 0, C.sizeof_struct_lgw_conf_rxif_s)
		ifConf.enable = C.bool(false)
		C.lgw_rxif_setconf(C.uint8_t(i), &ifConf)
	}

	// ── Start ────────────────────────────────────────────────────────────
	if ret := C.lgw_start(); ret != 0 {
		return fmt.Errorf("lgw_start failed: %d", ret)
	}

	b.currentSubBand = subBand
	log.Printf("[semtech-hal] Started on sub-band %d (%s), RF0=%d Hz, RF1=%d Hz",
		sb.Index, sb.Name, sb.RF0CenterHz, sb.RF1CenterHz)

	return nil
}

// retune stops the concentrator, reconfigures for a new sub-band, and restarts.
func (b *Backend) retune(subBand int) error {
	ret := C.lgw_stop()
	if ret != 0 {
		return fmt.Errorf("lgw_stop failed during retune: %d", ret)
	}

	// Small delay to let the radio settle after stop
	time.Sleep(50 * time.Millisecond)

	if err := b.configureAndStart(subBand); err != nil {
		return fmt.Errorf("retune to sub-band %d failed: %w", subBand, err)
	}

	return nil
}

// receiveLoop continuously receives packets and handles sweep timing.
func (b *Backend) receiveLoop(ctx context.Context, eventChan chan<- *core.PacketEvent) {
	defer b.wg.Done()

	var rxPkts [maxRxPackets]C.struct_lgw_pkt_rx_s
	dwellTimer := time.NewTimer(time.Duration(b.cfg.Sweep.DwellTimeMs) * time.Millisecond)
	if !b.cfg.Sweep.Enabled {
		dwellTimer.Stop()
	}

	sweepBands := b.cfg.Sweep.SubBands
	if len(sweepBands) == 0 {
		sweepBands = []int{1, 2, 3, 4, 5, 6, 7, 8}
	}
	sweepIdx := 0
	// Find current sub-band in the sweep list
	for i, sb := range sweepBands {
		if sb == b.currentSubBand {
			sweepIdx = i
			break
		}
	}

	for {
		select {
		case <-ctx.Done():
			return

		case <-dwellTimer.C:
			// Time to hop to the next sub-band
			sweepIdx = (sweepIdx + 1) % len(sweepBands)
			nextBand := sweepBands[sweepIdx]

			b.mu.Lock()
			err := b.retune(nextBand)
			b.mu.Unlock()

			if err != nil {
				log.Printf("[semtech-hal] Retune error: %v", err)
				// Try to continue on current band
			}
			dwellTimer.Reset(time.Duration(b.cfg.Sweep.DwellTimeMs) * time.Millisecond)

		default:
			nbPkt := C.lgw_receive(C.uint8_t(maxRxPackets), &rxPkts[0])
			if nbPkt <= 0 {
				time.Sleep(10 * time.Millisecond)
				continue
			}

			for i := 0; i < int(nbPkt); i++ {
				event := b.parsePacket(&rxPkts[i])
				if event == nil {
					continue
				}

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

			// If we received packets and pause-on-target is configured,
			// reset the dwell timer to extend listening on this band.
			if b.cfg.Sweep.Enabled && b.cfg.Sweep.PauseOnTargetMs > 0 && int(nbPkt) > 0 {
				dwellTimer.Reset(time.Duration(b.cfg.Sweep.PauseOnTargetMs) * time.Millisecond)
			}
		}
	}
}

// parsePacket converts a C lgw_pkt_rx_s to a core.PacketEvent.
func (b *Backend) parsePacket(pkt *C.struct_lgw_pkt_rx_s) *core.PacketEvent {
	payloadSize := int(pkt.size)
	if payloadSize == 0 || payloadSize > 255 {
		b.mu.Lock()
		b.packetsDropped++
		b.mu.Unlock()
		return nil
	}

	payload := C.GoBytes(unsafe.Pointer(&pkt.payload), C.int(payloadSize))

	status := core.StatusNoCRC
	switch pkt.status {
	case C.STAT_CRC_OK:
		status = core.StatusCRCOk
	case C.STAT_CRC_BAD:
		status = core.StatusCRCCError
	}

	bw := bandwidthToHz(uint8(pkt.bandwidth))
	cr := codingRateToString(uint8(pkt.coderate))

	b.mu.RLock()
	currentSB := b.currentSubBand
	b.mu.RUnlock()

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
		RSSI:            int(pkt.rssic),
		SNR:             float64(pkt.snr),
		Status:          status,
		RawPayload:      payload,
		IngestMode:      "local",
		SourceAddress:   fmt.Sprintf("subband:%d", currentSB),
	}
}

func bandwidthToHz(bw uint8) uint32 {
	switch bw {
	case C.BW_125KHZ:
		return 125000
	case C.BW_250KHZ:
		return 250000
	case C.BW_500KHZ:
		return 500000
	default:
		return 125000
	}
}

func codingRateToString(cr uint8) string {
	switch cr {
	case C.CR_LORA_4_5:
		return "4/5"
	case C.CR_LORA_4_6:
		return "4/6"
	case C.CR_LORA_4_7:
		return "4/7"
	case C.CR_LORA_4_8:
		return "4/8"
	default:
		return "4/5"
	}
}

func generateEventID() core.EventID {
	return core.EventID(fmt.Sprintf("%016x-%08x", time.Now().UnixNano(), uint32(time.Now().Nanosecond())))
}
