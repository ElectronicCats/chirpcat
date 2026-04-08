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

	"github.com/electroniccats/chirpcat/internal/api"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/core"
	"github.com/electroniccats/chirpcat/internal/detector"
	"github.com/electroniccats/chirpcat/internal/dispatch"
	"github.com/electroniccats/chirpcat/internal/gateway"
	"github.com/electroniccats/chirpcat/internal/gateway/semtechudp"
	"github.com/electroniccats/chirpcat/internal/gateway/semtechhal"
	"github.com/electroniccats/chirpcat/internal/gateway/concentratord"
	"github.com/electroniccats/chirpcat/internal/gateway/basicsstation"
	"github.com/electroniccats/chirpcat/internal/store"
	"github.com/electroniccats/chirpcat/internal/ui"
)

var (
	Version   = "dev"
	BuildDate = "unknown"
	GitCommit = "unknown"
)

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

	eventChan := make(chan *core.PacketEvent, cfg.Core.EventBufferSize)
	gatewayMgr := gateway.NewManager()

	switch cfg.Gateway.Backend {
	case "semtech-udp":
		udpBackend := semtechudp.New(cfg.Gateway.SemtechUDP)
		gatewayMgr.Register(udpBackend)
		log.Printf("Registered Semtech UDP backend (listening on %s:%d)",
			cfg.Gateway.SemtechUDP.ListenAddress, cfg.Gateway.SemtechUDP.ListenPort)

	case "semtech-hal":
		halBackend := semtechhal.New(cfg.Gateway.SemtechHAL)
		gatewayMgr.Register(halBackend)
		log.Printf("Registered Semtech HAL backend (SPI: %s)", cfg.Gateway.SemtechHAL.SPIDevice)

	case "concentratord":
		concBackend := concentratord.New(cfg.Gateway.Concentratord)
		gatewayMgr.Register(concBackend)
		log.Printf("Registered Concentratord backend (event: %s)", cfg.Gateway.Concentratord.EventURL)

	case "basics-station":
		bsBackend := basicsstation.New(cfg.Gateway.BasicsStation)
		gatewayMgr.Register(bsBackend)
		log.Printf("Registered Basics Station backend (LNS: %s)", cfg.Gateway.BasicsStation.LNSURL)

	default:
		log.Fatalf("Unknown gateway backend: %s", cfg.Gateway.Backend)
	}

	if err := gatewayMgr.StartAll(ctx, eventChan); err != nil {
		log.Fatalf("Failed to start gateway backends: %v", err)
	}
	defer gatewayMgr.StopAll(ctx)

	log.Printf("Gateway backends started")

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

	apiServer := api.NewAPI(cfg, db, gatewayMgr)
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

			if err := db.InsertPacket(event); err != nil {
				log.Printf("Error storing packet: %v", err)
			}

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
