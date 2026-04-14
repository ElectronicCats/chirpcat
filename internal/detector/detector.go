// Package detector provides target detection and clustering for ChirpCat.
package detector

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/store"
)

// Detector performs real-time target detection on packet clustering.
type Detector struct {
	config  *config.DetectorConfig
	store   *store.Store
	clusters map[string]*clusterState
	mu      sync.RWMutex
	TargetEvents chan *TargetEvent
	cancel context.CancelFunc
	wg sync.WaitGroup
}

type clusterState struct {
	cluster     *core.PacketCluster
	packets     []*core.PacketEvent
	lastUpdated time.Time
	scored      bool
}

// TargetEvent represents a target detection event.
type TargetEvent struct {
	Target    *core.Target
	ClusterID string
	Timestamp time.Time
}

// NewDetector creates a new detector instance.
func NewDetector(cfg *config.DetectorConfig, store *store.Store) *Detector {
	return &Detector{
		config:       cfg,
		store:        store,
		clusters:     make(map[string]*clusterState),
		TargetEvents: make(chan *TargetEvent, 100),
	}
}

// Start begins processing packets for target detection.
func (d *Detector) Start(ctx context.Context, packetChan <-chan *core.PacketEvent) error {
	childCtx, cancel := context.WithCancel(ctx)
	d.cancel = cancel

	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		for {
			select {
			case <-childCtx.Done():
				return
			case packet, ok := <-packetChan:
				if !ok {
					return
				}
				d.processPacket(childCtx, packet)
			}
		}
	}()

	// Cluster expiry goroutine
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-childCtx.Done():
				return
			case <-ticker.C:
				d.expireClusters()
			}
		}
	}()

	return nil
}

// Stop stops the detector.
func (d *Detector) Stop(ctx context.Context) {
	if d.cancel != nil {
		d.cancel()
	}
	d.wg.Wait()
}

func (d *Detector) processPacket(ctx context.Context, packet *core.PacketEvent) {
	clusterKey := d.getClusterKey(packet)

	d.mu.Lock()
	defer d.mu.Unlock()

	state, exists := d.clusters[clusterKey]
	if !exists {
		state = d.createNewCluster(packet)
		d.clusters[clusterKey] = state
	} else {
		d.updateCluster(state, packet)
	}

	if d.shouldPromoteToTarget(state) {
		target := d.createTarget(state)
		state.scored = true

		// Persist target to database
		if d.store != nil {
			if err := d.store.InsertTarget(target, clusterKey); err != nil {
				// Log but don't block the pipeline
				fmt.Printf("[detector] failed to persist target: %v\n", err)
			}
		}

		select {
		case d.TargetEvents <- &TargetEvent{
			Target:    target,
			ClusterID: clusterKey,
			Timestamp: time.Now(),
		}:
		default:
		}
	}
}

func (d *Detector) getClusterKey(packet *core.PacketEvent) string {
	return fmt.Sprintf("%d_%d_%d_%s",
		packet.FrequencyHz,
		packet.SpreadingFactor,
		packet.BandwidthHz,
		packet.CodingRate,
	)
}

func (d *Detector) createNewCluster(packet *core.PacketEvent) *clusterState {
	cluster := &core.PacketCluster{
		ClusterID:       d.getClusterKey(packet),
		FrequencyHz:     packet.FrequencyHz,
		BandwidthHz:     packet.BandwidthHz,
		SpreadingFactor: packet.SpreadingFactor,
		CodingRate:      packet.CodingRate,
		FirstSeen:       packet.Timestamp,
		LastSeen:        packet.Timestamp,
		PacketCount:     1,
		AverageRSSI:     float64(packet.RSSI),
		AverageSNR:      packet.SNR,
	}

	return &clusterState{
		cluster:     cluster,
		packets:     []*core.PacketEvent{packet},
		lastUpdated: time.Now(),
		scored:      false,
	}
}

func (d *Detector) updateCluster(state *clusterState, packet *core.PacketEvent) {
	now := time.Now()

	state.cluster.LastSeen = now
	state.cluster.PacketCount++

	alpha := 0.1
	state.cluster.AverageRSSI = alpha*float64(packet.RSSI) + (1-alpha)*state.cluster.AverageRSSI
	state.cluster.AverageSNR = alpha*packet.SNR + (1-alpha)*state.cluster.AverageSNR

	state.packets = append(state.packets, packet)
	if len(state.packets) > 100 {
		state.packets = state.packets[len(state.packets)-100:]
	}
	state.lastUpdated = now
}

func (d *Detector) shouldPromoteToTarget(state *clusterState) bool {
	if state.cluster.PacketCount < d.config.MinPacketsForTarget {
		return false
	}
	if state.scored {
		return false
	}
	score := d.calculateScore(state)
	return score >= d.config.ScoreThreshold
}

func (d *Detector) calculateScore(state *clusterState) int {
	score := 0

	if state.cluster.PacketCount >= 10 {
		score += 20
	}
	if state.cluster.PacketCount >= 50 {
		score += 10
	}

	duration := state.cluster.LastSeen.Sub(state.cluster.FirstSeen)
	if duration > 5*time.Minute {
		score += 10
	}
	if duration > time.Hour {
		score += 10
	}

	if state.cluster.AverageRSSI > -50 {
		score += 5
	}
	if state.cluster.AverageRSSI > -70 {
		score += 10
	}
	if state.cluster.AverageRSSI > -90 {
		score += 5
	}

	if state.cluster.AverageSNR > -5 {
		score += 5
	}
	if state.cluster.AverageSNR > 0 {
		score += 10
	}

	if d.config.BurstDetectionEnabled {
		burstiness := d.detectBurstPattern(state)
		if burstiness > 0.5 {
			score += int(burstiness * 15)
		}
	}

	return score
}

func (d *Detector) detectBurstPattern(state *clusterState) float64 {
	if len(state.packets) < 3 {
		return 0
	}

	var intervals []float64
	for i := 1; i < len(state.packets); i++ {
		interval := state.packets[i].Timestamp.Sub(state.packets[i-1].Timestamp).Seconds()
		intervals = append(intervals, interval)
	}

	if len(intervals) == 0 {
		return 0
	}

	var sum float64
	for _, i := range intervals {
		sum += i
	}
	mean := sum / float64(len(intervals))
	if mean == 0 {
		return 0
	}

	var variance float64
	for _, i := range intervals {
		diff := i - mean
		variance += diff * diff
	}
	variance /= float64(len(intervals))
	if variance == 0 {
		return 0
	}

	cv := variance / (mean * mean)
	return cv
}

func (d *Detector) createTarget(state *clusterState) *core.Target {
	now := time.Now()

	target := &core.Target{
		TargetID:        generateTargetID(),
		Label:           d.determineLabel(state),
		Confidence:      d.calculateConfidence(state),
		Score:           d.calculateScore(state),
		FrequencyHz:     state.cluster.FrequencyHz,
		SpreadingFactor: state.cluster.SpreadingFactor,
		BandwidthHz:     state.cluster.BandwidthHz,
		CodingRate:      state.cluster.CodingRate,
		FirstSeen:       state.cluster.FirstSeen,
		LastSeen:        now,
		PacketCount:     state.cluster.PacketCount,
		AverageRSSI:     state.cluster.AverageRSSI,
		AverageSNR:      state.cluster.AverageSNR,
		Reason:          d.generateReason(state),
	}

	return target
}

func (d *Detector) determineLabel(state *clusterState) core.TargetLabel {
	label := core.LabelUnknownLoRa

	if d.config.JoinDetectionEnabled {
		for _, pkt := range state.packets {
			// Use parsed LoRaWAN MType if available
			if pkt.LoRaWANMType == "JoinRequest" || pkt.LoRaWANMType == "JoinAccept" || pkt.LoRaWANMType == "RejoinRequest" {
				label = core.LabelPossibleJoin
				break
			}
		}
	}

	if state.cluster.PacketCount >= 10 {
		label = core.LabelRepeatedTarget
	}

	if d.config.BurstDetectionEnabled {
		if d.detectBurstPattern(state) > 1.0 {
			label = core.LabelIntermittentBurst
		}
	}

	return label
}

func (d *Detector) calculateConfidence(state *clusterState) float64 {
	confidence := 0.5

	if state.cluster.PacketCount >= 5 {
		confidence += 0.1
	}
	if state.cluster.PacketCount >= 20 {
		confidence += 0.1
	}
	if state.cluster.PacketCount >= 50 {
		confidence += 0.1
	}

	duration := state.cluster.LastSeen.Sub(state.cluster.FirstSeen)
	if duration > 10*time.Minute {
		confidence += 0.1
	}
	if duration > time.Hour {
		confidence += 0.1
	}

	if state.cluster.AverageRSSI > -70 {
		confidence += 0.05
	}
	if state.cluster.AverageSNR > 0 {
		confidence += 0.05
	}

	if confidence > 0.95 {
		confidence = 0.95
	}

	return confidence
}

func (d *Detector) generateReason(state *clusterState) string {
	var reasons []string

	reasons = append(reasons, fmt.Sprintf("%d packets observed", state.cluster.PacketCount))
	reasons = append(reasons, fmt.Sprintf("avg RSSI %.1f dBm", state.cluster.AverageRSSI))
	reasons = append(reasons, fmt.Sprintf("avg SNR %.1f dB", state.cluster.AverageSNR))
	reasons = append(reasons, fmt.Sprintf("duration %v", state.cluster.LastSeen.Sub(state.cluster.FirstSeen).Round(time.Minute)))
	reasons = append(reasons, fmt.Sprintf("classified as %s", d.determineLabel(state)))

	return strings.Join(reasons, "; ")
}

func generateTargetID() string {
	return fmt.Sprintf("target-%d", time.Now().UnixNano())
}

// GetClusters returns all current clusters.
func (d *Detector) GetClusters() map[string]*clusterState {
	d.mu.RLock()
	defer d.mu.RUnlock()

	result := make(map[string]*clusterState)
	for k, v := range d.clusters {
		result[k] = v
	}
	return result
}

// expireClusters removes clusters that haven't received packets within the configured window.
func (d *Detector) expireClusters() {
	d.mu.Lock()
	defer d.mu.Unlock()

	window := time.Duration(d.config.ClusterWindowMinutes) * time.Minute
	if window == 0 {
		window = 5 * time.Minute
	}
	cutoff := time.Now().Add(-window)

	for key, state := range d.clusters {
		if state.lastUpdated.Before(cutoff) {
			delete(d.clusters, key)
		}
	}
}
