package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/electroniccats/chirpcat/internal/analysis"
	"github.com/electroniccats/chirpcat/internal/api"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/detector"
	"github.com/electroniccats/chirpcat/internal/dispatch"
	"github.com/electroniccats/chirpcat/internal/gateway"
	"github.com/electroniccats/chirpcat/internal/gateway/basicsstation"
	"github.com/electroniccats/chirpcat/internal/gateway/concentratord"
	"github.com/electroniccats/chirpcat/internal/gateway/semtechhal"
	"github.com/electroniccats/chirpcat/internal/gateway/semtechudp"
	"github.com/electroniccats/chirpcat/internal/lorawan"
	"github.com/electroniccats/chirpcat/internal/store"
	"github.com/electroniccats/chirpcat/internal/ui"
)

var (
	Version   = "dev"
	BuildDate = "unknown"
	GitCommit = "unknown"
)

// resolveBackendNames returns the list of gateway backends to run. When
// cfg.Gateway.Backends is set it takes precedence (allowing several
// concentrators concurrently); otherwise the single cfg.Gateway.Backend is
// used for backward compatibility.
func resolveBackendNames(cfg *config.Config) []string {
	if len(cfg.Gateway.Backends) > 0 {
		return cfg.Gateway.Backends
	}
	return []string{cfg.Gateway.Backend}
}

// buildBackend constructs a gateway backend by name and returns it together
// with a human-readable registration message. An unknown name is an error.
func buildBackend(name string, cfg *config.Config) (gateway.Backend, string, error) {
	switch name {
	case "semtech-udp":
		return semtechudp.New(cfg.Gateway.SemtechUDP),
			fmt.Sprintf("Registered Semtech UDP backend (listening on %s:%d)",
				cfg.Gateway.SemtechUDP.ListenAddress, cfg.Gateway.SemtechUDP.ListenPort),
			nil

	case "semtech-hal":
		return semtechhal.New(cfg.Gateway.SemtechHAL),
			fmt.Sprintf("Registered Semtech HAL backend (%s: %s, sweep=%v)",
				cfg.Gateway.SemtechHAL.ComType, cfg.Gateway.SemtechHAL.ComPath, cfg.Gateway.SemtechHAL.Sweep.Enabled),
			nil

	case "concentratord":
		return concentratord.New(cfg.Gateway.Concentratord),
			fmt.Sprintf("Registered Concentratord backend (event: %s)", cfg.Gateway.Concentratord.EventURL),
			nil

	case "basics-station":
		return basicsstation.New(cfg.Gateway.BasicsStation),
			fmt.Sprintf("Registered Basics Station backend (LNS: %s)", cfg.Gateway.BasicsStation.LNSURL),
			nil

	default:
		return nil, "", fmt.Errorf("unknown gateway backend: %s", name)
	}
}

func main() {
	configPath := flag.String("config", "", "Path to configuration file")
	showVersion := flag.Bool("version", false, "Show version information")
	flag.Parse()

	if *showVersion {
		fmt.Printf("ChirpCat %s (built %s, commit %s)\n", Version, BuildDate, GitCommit)
		os.Exit(0)
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Starting ChirpCat %s", Version)
	log.Printf("Gateway backend: %s", cfg.Gateway.Backend)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		log.Printf("Received signal %v, shutting down...", sig)
		cancel()
	}()

	if err := os.MkdirAll(cfg.Core.DataDir, 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	db, err := store.New(cfg.Core.DatabasePath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	log.Printf("Database initialized at %s", cfg.Core.DatabasePath)

	// The device analyzer keeps its state in memory and rebuilds it from the
	// stored packets at startup. Live packets are held back until that is
	// done, so history is always applied first.
	analyzer := analysis.New()
	analyzer.BeginBootstrap()
	go func() {
		start := time.Now()
		err := db.ForEachPacket(ctx, func(e *core.PacketEvent) error {
			analyzer.Replay(e)
			return nil
		})
		analyzer.EndBootstrap()
		if err != nil {
			log.Printf("Analyzer: loading stored packets failed: %v", err)
			return
		}
		o := analyzer.Overview()
		log.Printf("Analyzer: replayed %d stored packets in %s (%d OTAA devices, %d sessions)",
			o.Packets, time.Since(start).Round(time.Millisecond), o.OTAADevices, o.Sessions)
	}()

	eventChan := make(chan *core.PacketEvent, cfg.Core.EventBufferSize)
	gatewayMgr := gateway.NewManager()

	backendNames := resolveBackendNames(cfg)
	for _, name := range backendNames {
		backend, logMsg, err := buildBackend(name, cfg)
		if err != nil {
			log.Fatalf("Gateway backend %q: %v", name, err)
		}
		gatewayMgr.Register(backend)
		log.Printf("%s", logMsg)
	}

	if err := gatewayMgr.StartAll(ctx, eventChan); err != nil {
		log.Fatalf("Failed to start gateway backends: %v", err)
	}
	defer gatewayMgr.StopAll(ctx)

	log.Printf("Gateway backends started")

	// Record how long the radio listens on each sub-band: without it the
	// packet counts of different sub-bands cannot be compared. The last
	// minute is saved at shutdown, before the backends stop.
	listenDone := make(chan struct{})
	go func() {
		defer close(listenDone)
		gateway.RecordListenTime(ctx, gatewayMgr, db, time.Minute)
	}()
	defer func() {
		cancel()
		select {
		case <-listenDone:
		case <-time.After(6 * time.Second):
		}
	}()

	det := detector.NewDetector(&cfg.Detector, db)
	detectorChan := make(chan *core.PacketEvent, 1000)

	if err := det.Start(ctx, detectorChan); err != nil {
		log.Fatalf("Failed to start detector: %v", err)
	}
	defer det.Stop(ctx)

	log.Printf("Detector started")

	dispatcher := dispatch.NewDispatcher(&cfg.Dispatcher, db)
	if err := dispatcher.Start(ctx); err != nil {
		log.Fatalf("Failed to start dispatcher: %v", err)
	}
	defer dispatcher.Stop(ctx)

	log.Printf("Dispatcher started (transmit enabled: %v)", cfg.Dispatcher.TransmitEnabled)

	apiServer := api.NewAPI(cfg, db, gatewayMgr, dispatcher)
	apiServer.SetAnalyzer(analyzer)
	if err := apiServer.Start(ctx); err != nil {
		log.Fatalf("Failed to start API server: %v", err)
	}
	defer apiServer.Stop(ctx)

	log.Printf("API server started on %s", cfg.API.ListenAddress)

	uiServer := ui.New(cfg, db)
	if err := uiServer.Start(ctx); err != nil {
		log.Printf("Warning: UI server not started: %v", err)
	}
	defer uiServer.Stop(ctx)

	log.Printf("ChirpCat ready - http://%s", cfg.API.ListenAddress)

	packetsProcessed := uint64(0)
	statsTicker := time.NewTicker(60 * time.Second)
	defer statsTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("Shutting down...")
			return

		case event := <-eventChan:
			packetsProcessed++

			// Parse LoRaWAN MAC header
			if len(event.RawPayload) >= 5 {
				hdr := event.RawPayload
				if len(hdr) > 12 {
					hdr = hdr[:12]
				}
				log.Printf("[pkt] %d MHz raw[0:%d]=%X size=%d", event.FrequencyHz/1000000, len(hdr), hdr, len(event.RawPayload))
				if frame, err := lorawan.Parse(event.RawPayload); err == nil {
					event.LoRaWANMType = frame.MType.String()
					event.LoRaWANDevAddr = frame.DevAddr
					event.LoRaWANFCnt = frame.FCnt
					event.LoRaWANFPort = frame.FPort
					event.LoRaWANDevEUI = frame.DevEUI
					event.LoRaWANJoinEUI = frame.JoinEUI
					event.LoRaWANMIC = frame.MIC
					log.Printf("[pkt] parsed: MType=%s DevAddr=%s FCnt=%d", frame.MType, frame.DevAddr, frame.FCnt)
				}
			}

			if err := db.InsertPacket(event); err != nil {
				log.Printf("Error storing packet: %v", err)
			}
			analyzer.Observe(event)

			select {
			case detectorChan <- event:
			default:
			}

			if packetsProcessed%100 == 0 {
				log.Printf("Processed %d packets", packetsProcessed)
			}

		case targetEvent := <-det.TargetEvents:
			log.Printf("Target detected: %s (score: %d, label: %s)",
				targetEvent.Target.TargetID,
				targetEvent.Target.Score,
				targetEvent.Target.Label)

			// Auto-dispatch follow_target task if enabled and workers are available
			if cfg.Dispatcher.AutoDispatch && cfg.Dispatcher.Enabled {
				available := dispatcher.GetAvailableWorkers()
				if len(available) > 0 {
					task := &core.Task{
						TaskID:   fmt.Sprintf("auto-%d", time.Now().UnixNano()),
						Type:     core.TaskFollowTarget,
						TargetID: targetEvent.Target.TargetID,
						Status:   core.TaskPending,
						Parameters: map[string]interface{}{
							"frequency_hz":     targetEvent.Target.FrequencyHz,
							"spreading_factor": targetEvent.Target.SpreadingFactor,
							"bandwidth_hz":     targetEvent.Target.BandwidthHz,
							"coding_rate":      targetEvent.Target.CodingRate,
						},
						CreatedAt: time.Now(),
					}
					if err := dispatcher.SubmitTask(task); err != nil {
						log.Printf("Auto-dispatch failed for target %s: %v", targetEvent.Target.TargetID, err)
					} else {
						log.Printf("Auto-dispatched follow_target task for %s", targetEvent.Target.TargetID)
					}
				}
			}

		case dispatchEvent := <-dispatcher.Events():
			log.Printf("Dispatch event: %s", dispatchEvent.Type)

		case <-statsTicker.C:
			stats, err := db.GetStats(ctx)
			if err != nil {
				log.Printf("Error getting stats: %v", err)
				continue
			}
			log.Printf("Stats: packets=%d, targets=%d, workers=%d",
				stats.TotalPackets, stats.ActiveTargets, stats.ActiveWorkers)
		}
	}
}
