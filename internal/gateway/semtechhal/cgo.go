//go:build semtechhal

// Package semtechhal provides direct SX1302/SX1303 concentrator access via libloragw.
package semtechhal

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/sx1302_hal/libloragw/inc
#cgo LDFLAGS: -L${SRCDIR}/../../../third_party/sx1302_hal/libloragw -L${SRCDIR}/../../../third_party/sx1302_hal/libtools -lloragw -ltinymt32 -lrt -lm

#include <loragw_hal.h>
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <unistd.h>
#include <fcntl.h>

// Suppress libloragw's verbose C printf output during init/retune.
static int saved_stdout = -1;
static void suppress_stdout(void) {
    fflush(stdout);
    saved_stdout = dup(STDOUT_FILENO);
    int devnull = open("/dev/null", O_WRONLY);
    if (devnull >= 0) {
        dup2(devnull, STDOUT_FILENO);
        close(devnull);
    }
}
static void restore_stdout(void) {
    if (saved_stdout >= 0) {
        fflush(stdout);
        dup2(saved_stdout, STDOUT_FILENO);
        close(saved_stdout);
        saved_stdout = -1;
    }
}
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

// sweepState tracks the adaptive sweep engine's state.
type sweepState struct {
	// Per-sub-band packet counts since last reset.
	bandHits [9]int // 1-indexed, [0] unused

	// Which sub-band we're locked to (0 = not locked, sweeping).
	lockedBand int

	// How long we've been locked on the current band.
	lockStart time.Time

	// When the last packet was heard on the locked band. The lock is
	// released once lockHold has passed since then.
	lastLockedPacket time.Time

	// Sub-band the radio stays on without sweeping (0 = sweeping). Starts
	// from the configuration and changes with SetFixedSubBand.
	fixedBand int
}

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

	sweep sweepState

	// Time spent receiving on each sub-band (retunes excluded).
	listen listenClock

	// Requests from SetFixedSubBand for the receive loop: 1-8 or 0.
	ctrl chan int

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
	b := &Backend{
		cfg:            cfg,
		currentSubBand: sb,
		ctrl:           make(chan int, 1),
	}
	if !cfg.Sweep.Enabled {
		b.sweep.fixedBand = sb
	}
	return b
}

// ListenTotals returns, per sub-band, how long the radio has been receiving
// there since the backend started and how many frames it returned.
func (b *Backend) ListenTotals() []core.SubBandListen {
	b.mu.RLock()
	defer b.mu.RUnlock()

	listened, visits := b.listen.totals(time.Now())
	out := make([]core.SubBandListen, 0, 8)
	for sb := 1; sb <= 8; sb++ {
		out = append(out, core.SubBandListen{
			SubBand:  sb,
			Listened: listened[sb],
			Visits:   visits[sb],
			Packets:  b.sweep.bandHits[sb],
		})
	}
	return out
}

// SetFixedSubBand keeps the radio on one sub-band (1-8) without sweeping, or
// resumes the sweep (0). It lasts until the backend stops; the configuration
// is not changed. The receive loop applies it within one poll.
func (b *Backend) SetFixedSubBand(subBand int) error {
	if subBand < 0 || subBand > 8 {
		return fmt.Errorf("invalid sub-band: %d", subBand)
	}
	b.mu.RLock()
	running := b.running
	b.mu.RUnlock()
	if !running {
		return fmt.Errorf("semtech-hal backend is not running")
	}
	// Only the latest request matters: drop one that is still waiting.
	select {
	case <-b.ctrl:
	default:
	}
	select {
	case b.ctrl <- subBand:
	default:
	}
	return nil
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

	C.suppress_stdout()
	ret := C.lgw_stop()
	C.restore_stdout()
	if ret != 0 {
		log.Printf("[semtech-hal] lgw_stop warning: returned %d", ret)
	}
	b.listen.stop(time.Now())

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
			"sweep_enabled":   b.sweep.fixedBand == 0,
			"fixed_subband":   b.sweep.fixedBand,
			"current_subband": b.currentSubBand,
			"locked_band":     b.sweep.lockedBand,
			"band_hits":       b.sweep.bandHits[1:], // 1-8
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

	// IF chain 8 (LoRa service channel): the 500 kHz uplink channel of the
	// sub-band, which devices use for DR4 (SF8) Join-Requests and data.
	{
		var ifConf C.struct_lgw_conf_rxif_s
		C.memset(unsafe.Pointer(&ifConf), 0, C.sizeof_struct_lgw_conf_rxif_s)
		ifConf.enable = C.bool(true)
		ifConf.rf_chain = C.uint8_t(0)
		ifConf.freq_hz = C.int32_t(lorawan.US915LoRaStdIFOffset())
		ifConf.bandwidth = C.BW_500KHZ
		ifConf.datarate = C.DR_LORA_SF8
		if ret := C.lgw_rxif_setconf(8, &ifConf); ret != 0 {
			return fmt.Errorf("lgw_rxif_setconf(8) failed: %d", ret)
		}
	}

	// Disable channel 9 (FSK): not used by LoRaWAN US915.
	{
		var ifConf C.struct_lgw_conf_rxif_s
		C.memset(unsafe.Pointer(&ifConf), 0, C.sizeof_struct_lgw_conf_rxif_s)
		ifConf.enable = C.bool(false)
		C.lgw_rxif_setconf(9, &ifConf)
	}

	// ── Start ────────────────────────────────────────────────────────────
	C.suppress_stdout()
	ret := C.lgw_start()
	C.restore_stdout()
	if ret != 0 {
		return fmt.Errorf("lgw_start failed: %d", ret)
	}

	b.currentSubBand = subBand
	b.listen.start(subBand, time.Now())
	log.Printf("[semtech-hal] Started on sub-band %d (%s), RF0=%d Hz, RF1=%d Hz",
		sb.Index, sb.Name, sb.RF0CenterHz, sb.RF1CenterHz)

	return nil
}

// retune stops the concentrator, reconfigures for a new sub-band, and restarts.
func (b *Backend) retune(subBand int) error {
	b.listen.stop(time.Now())
	C.suppress_stdout()
	ret := C.lgw_stop()
	C.restore_stdout()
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

// Adaptive sweep thresholds.
const (
	// lockThreshold: lock onto a sub-band after this many packets in one dwell.
	lockThreshold = 1

	// rescanInterval: while locked, briefly sweep other bands at this interval
	// to discover new targets.
	rescanInterval = 2 * time.Minute
)

// receiveLoop continuously receives packets and handles sweep timing.
// Adaptive strategy:
//  1. Discovery: sweep all configured sub-bands round-robin.
//  2. Lock: when >= lockThreshold packets arrive in one dwell, lock to that band.
//  3. While locked: listen continuously. Every rescanInterval, do one quick
//     sweep of the other bands then return to the locked band.
//  4. Unlock: once the locked band has been silent for lockHold
//     (sweep.pause_on_target_ms), resume full sweep.
func (b *Backend) receiveLoop(ctx context.Context, eventChan chan<- *core.PacketEvent) {
	defer b.wg.Done()

	var rxPkts [maxRxPackets]C.struct_lgw_pkt_rx_s
	dwellMs := b.cfg.Sweep.DwellTimeMs
	hold := lockHold(b.cfg.Sweep.PauseOnTargetMs, dwellMs)
	dwellTimer := time.NewTimer(time.Duration(dwellMs) * time.Millisecond)
	sweeping := b.cfg.Sweep.Enabled
	if !sweeping {
		dwellTimer.Stop()
	}

	sweepBands := b.cfg.Sweep.SubBands
	if len(sweepBands) == 0 {
		sweepBands = []int{1, 2, 3, 4, 5, 6, 7, 8}
	}
	sweepIdx := 0
	for i, sb := range sweepBands {
		if sb == b.currentSubBand {
			sweepIdx = i
			break
		}
	}

	// Packets received on the current band during this dwell period.
	dwellPkts := 0

	// Rescan ticker: while locked, periodically sweep other bands.
	rescanTicker := time.NewTicker(rescanInterval)
	rescanTicker.Stop() // only runs while locked

	for {
		select {
		case <-ctx.Done():
			rescanTicker.Stop()
			return

		case fixed := <-b.ctrl:
			// A request from the API: stay on one sub-band, or sweep again.
			rescanTicker.Stop()
			dwellTimer.Stop()
			dwellPkts = 0
			b.mu.Lock()
			b.sweep.lockedBand = 0
			b.sweep.fixedBand = fixed
			var err error
			if fixed > 0 && b.currentSubBand != fixed {
				err = b.retune(fixed)
			}
			b.mu.Unlock()
			if err != nil {
				log.Printf("[sweep] Retune to fixed SB%d error: %v", fixed, err)
			}
			sweeping = fixed == 0
			if sweeping {
				log.Printf("[sweep] Sweep resumed on request")
				dwellTimer.Reset(time.Duration(dwellMs) * time.Millisecond)
			} else {
				log.Printf("[sweep] Fixed on SB%d on request, sweep stopped", fixed)
			}

		case <-rescanTicker.C:
			// While locked, do a quick one-pass sweep of other bands.
			b.mu.Lock()
			lockedBand := b.sweep.lockedBand
			b.mu.Unlock()

			if lockedBand == 0 {
				continue
			}

			log.Printf("[sweep] Rescan: quick sweep while locked on SB%d", lockedBand)
			rescanStart := time.Now()
			for _, sb := range sweepBands {
				if sb == lockedBand {
					continue
				}
				b.mu.Lock()
				if err := b.retune(sb); err != nil {
					b.mu.Unlock()
					log.Printf("[sweep] Rescan retune error: %v", err)
					continue
				}
				b.mu.Unlock()

				// Short dwell for discovery — just 2 seconds per band.
				deadline := time.After(2 * time.Second)
			rescanDwell:
				for {
					select {
					case <-ctx.Done():
						rescanTicker.Stop()
						return
					case <-deadline:
						break rescanDwell
					default:
						n := C.lgw_receive(C.uint8_t(maxRxPackets), &rxPkts[0])
						if n <= 0 {
							time.Sleep(10 * time.Millisecond)
							continue
						}
						for j := 0; j < int(n); j++ {
							if event := b.parsePacket(&rxPkts[j]); event != nil {
								select {
								case eventChan <- event:
									b.mu.Lock()
									b.packetsReceived++
									b.lastPacketTime = time.Now()
									if sb >= 1 && sb <= 8 {
										b.sweep.bandHits[sb]++
									}
									b.mu.Unlock()
								case <-ctx.Done():
									return
								}
							}
						}
					}
				}
			}

			// Return to the locked band.
			b.mu.Lock()
			if err := b.retune(lockedBand); err != nil {
				log.Printf("[sweep] Retune back to locked SB%d error: %v", lockedBand, err)
			}
			// The locked band was not heard during the rescan, so that time
			// does not count as silence on it.
			b.sweep.lastLockedPacket = b.sweep.lastLockedPacket.Add(time.Since(rescanStart))
			b.mu.Unlock()
			log.Printf("[sweep] Rescan done, back on SB%d", lockedBand)

		case <-dwellTimer.C:
			if !sweeping {
				// A tick that was already due when the sweep was stopped.
				continue
			}
			b.mu.Lock()
			currentBand := b.currentSubBand
			locked := b.sweep.lockedBand
			b.mu.Unlock()

			if locked > 0 {
				b.mu.Lock()
				last := b.sweep.lastLockedPacket
				b.mu.Unlock()

				if !lockExpired(last, time.Now(), hold) {
					// Stay locked, reset dwell timer.
					dwellPkts = 0
					dwellTimer.Reset(time.Duration(dwellMs) * time.Millisecond)
					continue
				}

				log.Printf("[sweep] Unlocking from SB%d: no packet for %s, resuming sweep", locked, hold)
				b.mu.Lock()
				b.sweep.lockedBand = 0
				b.mu.Unlock()
				rescanTicker.Stop()
				// Fall through to normal sweep hop below
			}

			// Normal sweep: hop to next band.
			sweepIdx = (sweepIdx + 1) % len(sweepBands)
			nextBand := sweepBands[sweepIdx]
			_ = currentBand

			b.mu.Lock()
			err := b.retune(nextBand)
			b.mu.Unlock()
			if err != nil {
				log.Printf("[sweep] Retune error: %v", err)
			}

			dwellPkts = 0
			dwellTimer.Reset(time.Duration(dwellMs) * time.Millisecond)

		default:
			nbPkt := C.lgw_receive(C.uint8_t(maxRxPackets), &rxPkts[0])
			if nbPkt <= 0 {
				time.Sleep(10 * time.Millisecond)
				continue
			}

			received := int(nbPkt)
			for i := 0; i < received; i++ {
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

			dwellPkts += received

			// Track per-band hits.
			b.mu.Lock()
			sb := b.currentSubBand
			if sb >= 1 && sb <= 8 {
				b.sweep.bandHits[sb] += received
			}
			if b.sweep.lockedBand == sb {
				b.sweep.lastLockedPacket = time.Now()
			}

			// Auto-lock: if we just received enough packets and we're not
			// already locked, lock onto this band.
			if sweeping && b.sweep.lockedBand == 0 && dwellPkts >= lockThreshold {
				b.sweep.lockedBand = sb
				b.sweep.lockStart = time.Now()
				b.sweep.lastLockedPacket = time.Now()
				b.mu.Unlock()

				log.Printf("[sweep] LOCKED on SB%d — %d packets detected, staying here",
					sb, dwellPkts)

				// Stop the normal dwell timer (we're locked now, use longer dwell).
				dwellTimer.Reset(time.Duration(dwellMs) * time.Millisecond)
				rescanTicker.Reset(rescanInterval)
			} else {
				b.mu.Unlock()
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
