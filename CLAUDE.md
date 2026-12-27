# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What ChirpCat Is

LoRa/LoRaWAN discovery, classification, and orchestration platform written in Go 1.22. It listens to LoRa traffic through one or more pluggable gateway backends, clusters packets by RF characteristics, scores/classifies targets, and dispatches follow/capture tasks to CatSniffer/CatWAN workers over a JSON protocol. Targets the RAK7391 WisGate Connect (Raspberry Pi CM4, linux/arm64) with a RAK5146 USB concentrator (SX1303); also builds for linux/amd64. Real hardware only: there is no mock gateway backend.

## Commands

```bash
# Build (default: stub HAL, UDP packet-forwarder mode)
./scripts/build.sh                       # -> bin/chirpcat; VERSION env overrides version

# Build with direct radio HAL (libloragw required, ARM/Pi)
./scripts/build-libloragw.sh             # once: clones sx1302_hal V2.1.0 into third_party/ and builds it
HAL=1 ./scripts/build.sh                 # adds -tags semtechhal, sets CGO_ENABLED=1

# Run
./bin/chirpcat -config configs/chirpcat.yaml     # API :8080, UI :8081
./bin/chirpcat -version

# Tests (no HAL; the semtechhal stub is what gets tested)
./scripts/test.sh                        # go test -v ./internal/... (does NOT cover cmd/)
go test ./...                            # includes cmd/chirpcat/main_test.go
go test ./internal/lorawan/              # single package
go test -run TestParse ./internal/lorawan/   # single test

# Run the analyzer over a real capture (use a copy: opening it may migrate the schema)
CHIRPCAT_CAPTURE_DB=/path/to/copy.db go test ./internal/analysis/ -run TestCapture -v
```

Every build needs CGo and libzmq, not just the HAL build: `internal/store` uses `mattn/go-sqlite3` and `internal/gateway/concentratord` uses `pebbe/zmq4` (pkg-config `libzmq`). `CGO_ENABLED=0 go build ./cmd/chirpcat` fails to compile. CI installs `libzmq3-dev`; on macOS the Homebrew `zeromq` package provides it.

The test suite needs no radio hardware and runs on a dev machine (macOS included) once Go and libzmq are present.

No linter config or Makefile exists; use `gofmt`/`go vet`. The tree is not gofmt-clean (`gofmt -l cmd internal` lists many files), so format only the files you change instead of running `gofmt -w` over the tree.

CI (`.github/workflows/build.yml`) runs `go test ./internal/...` only, so `cmd/chirpcat/main_test.go` is not exercised there. Its arm64 job cross-compiles without `-tags semtechhal`, so release binaries carry the stub HAL; direct radio access requires a `HAL=1` build on the Pi.

Other scripts: `scripts/setup-pi.sh` provisions the Pi; `scripts/catwan-tx.py` transmits fake LoRaWAN packets from a CatWAN USB stick for testing; `scripts/build-lora-gateway.sh` and `scripts/rak2247-rx.sh` build and bring up the SX1301 HAL for the RAK2247 (run on the Pi, see "Work In Progress"). `scripts/dev.sh` is stale: it defaults to a `mock` backend that does not exist. `systemd/chirpcat.service` is the Pi unit file.

## Build Tags: Semtech HAL

Direct SX1302/SX1303 radio access lives behind the `semtechhal` build tag in `internal/gateway/semtechhal/`:
- `cgo.go` (`//go:build semtechhal`): real CGo implementation, needs libloragw + CGO_ENABLED=1. Also contains the US915 sub-band sweep/auto-lock state machine (lock/unlock thresholds, rescan interval are constants there).
- `stub.go` (`//go:build !semtechhal`): no-op stub so the default build compiles without C deps.

A plain `go build`/`go test` uses the stub. Anything touching real radio behavior must be built with `HAL=1` and can only be verified on the Pi.

The stub's `Start` returns an error, and `main` treats any backend start failure as fatal. Selecting `semtech-hal` in config with a non-HAL binary therefore aborts startup.

`cgo.go` links `libloragw` and `libtinymt32` through relative `#cgo` paths into `third_party/sx1302_hal/` (gitignored, created by `scripts/build-libloragw.sh`).

Sub-band sweep facts (measured on the RAK5146 USB, 2026-12-27):
- The concentrator has 8 multi-SF demodulators and two radios of 1 MHz each, so it hears one sub-band (8 of the 64 channels) at a time. An even sweep over 8 sub-bands can never hear one sub-band more than 12.5 percent of the time.
- A hop is `lgw_stop` plus `lgw_start`. Stock sx1302_hal V2.1.0 takes 2.44 s for that, nearly all of it four fixed 500 ms waits in `sx1302_radio_reset`. `scripts/patches/sx1302_hal-sx1250-short-reset-wait.patch` (applied by `scripts/build-libloragw.sh`) cuts it to 0.48 s. A binary linked against an unpatched library hops slowly without any error.
- Changing only the SX1250 frequency while the concentrator runs is not an option: a 2022 Semtech forum report on a RAK5146 got "Failed to set SX1250_0 in STANDBY_RC mode" from it, and no working example was found.
- Listening time: the HAL backend counts the time it receives on each sub-band (`listen_clock.go`); `gateway.RecordListenTime` (started in `main`) saves the growth once a minute and at shutdown into `subband_listen` (one row per UTC hour and sub-band); `/api/v1/coverage` and the dashboard show packets per listened hour. Compare sub-bands with that rate, never with raw packet counts: the lock gives a busy sub-band most of the time.
- The sub-band can be fixed at run time with `POST /api/v1/sweep` (`gateway.SubBandController`); it lasts until restart.
- Lock rule (`sweep_policy.go`, unit tested without the HAL): the first packet in a dwell locks the sub-band; the lock is released after `sweep.pause_on_target_ms` without a packet; while locked the other sub-bands get a 2 s visit every 2 minutes.

## Architecture

`cmd/chirpcat/main.go` is the composition root and the central event loop. It wires all subsystems together via channels and owns the main `select` loop that pulls `*core.PacketEvent` off the gateway event channel, parses LoRaWAN, persists to the store, and fans out to the detector.

Data flow:
```
gateway backend(s) --eventChan--> main loop --> lorawan.Parse --> db.InsertPacket
                                             --> detectorChan --> detector
                                             --> analyzer.Observe (device-level analysis)
detector.TargetEvents --> main loop --> dispatcher.SubmitTask (if auto_dispatch) --> worker
```

Backend selection: `resolveBackendNames` in main.go returns `gateway.backends` (a list, so e.g. `semtech-hal` for the RAK5146 and `semtech-udp` for a RAK2247/SX1301 via packet forwarder can run at once) or falls back to the single `gateway.backend`. `buildBackend` maps each name to a constructor; all backends share one `eventChan`. `gateway.Manager` keys backends by `Backend.Name()`, so only one instance of each backend type can be registered; a second one with the same name silently replaces the first.

Main loop behavior worth knowing before changing it:
- The send to `detectorChan` (buffer 1000) is non-blocking: when the detector falls behind, packets are still stored but are dropped from detection without a log line.
- `lorawan.Parse` errors are ignored. The packet is stored with empty LoRaWAN fields. Payloads shorter than 5 bytes are never parsed.
- Per-packet `[pkt]` debug logging of raw bytes is currently on (added to chase the DevAddr symptom below).

Packages (`internal/`):
- **core**: shared domain types only (`PacketEvent`, `PacketCluster`, `Target`, `Worker`, `Task`, `SystemEvent`). No logic; every other package depends on these.
- **gateway**: `Backend` interface (`adapter.go`) + `Manager` that registers and starts backends. Backends normalize hardware/protocol packets into `*core.PacketEvent`. Implementations: `semtechudp` (production, UDP packet forwarder on :1700), `semtechhal` (direct radio, tag-gated), `concentratord` (ZeroMQ) and `basicsstation` (WebSocket LNS). The last two contain receive loops and parsers, but the docs label them scaffold/stub; treat them as unvalidated against real hardware.
- **lorawan**: from-scratch LoRaWAN frame parser (`parser.go`) and US915 band plan (`us915.go`).
- **detector**: stateful clustering engine. Groups packets into clusters keyed by RF params, scores them, and promotes clusters to `Target`s past a threshold; emits on `TargetEvents`. Tuning via `detector.*` config.
- **analysis**: device-level view and rule checks. `Analyzer` is in-memory only: at startup `main` replays every stored packet through it (`store.ForEachPacket`, time order) and then feeds it live packets; packets that arrive during the replay are held back until it ends. Join-Requests are grouped by DevEUI and data frames by DevAddr (the two cannot be linked without the Join-Accept). Only CRC-valid, coding rate 4/5 frames are attributed to a device. Frames that cannot be LoRaWAN (`lorawan.HeaderProblems`: RFU bits, Major, proprietary MType, length; plus coding rate and all-text payloads) are attributed to no device and are grouped by content and modulation in `other.go` (`/other` endpoints, Other traffic page). `radio.go` holds the time-on-air formula, US915 channel numbering, data rates and payload limits; each constant names its source (FCC 15.247, IFT-008-2015, RP002-1.0.3, LoRaWAN 1.0.2, SX1276 datasheet). Findings are aggregated per device and rule; nothing is written to the database, so a new rule applies to old captures after a restart.
- **dispatch**: assigns tasks to registered workers, tracks heartbeats/retries. Transmit is gated by `dispatcher.transmit_enabled` (default false); auto-dispatch by `auto_dispatch`.
- **workerproto**: JSON message protocol between server and workers (register/heartbeat/task_assign/task_result/...), capability and task-type constants.
- **api**: REST API (gorilla/mux) on :8080. `/health` is at the root; everything else is under `/api/v1`, including the worker WebSocket at `/api/v1/ws/worker`. `analysis.go` adds `/devices` (`?format=csv`), `/devices/{id}`, `/devices/{id}/packets` (CSV), `/findings` (`?format=csv`), `/analysis/overview` and `/packets/{id}/decode` (full hex plus named fields from `lorawan.Fields`); they need `SetAnalyzer` to have been called. `/api/v1/sweep` reports sub-band sweep/lock state by reading the `semtech-hal` entry's `BackendSpecific` map from the gateway manager.
- **store**: SQLite persistence (`mattn/go-sqlite3`, WAL mode). Schema is created at startup; `migrateSchema` adds missing `raw_packets` columns with `ALTER TABLE`, so new packet columns go there, not only in `createTables`.
- **ui**: separate HTTP server on :8081. Templates and static assets are compiled in with `go:embed`, so UI changes need a rebuild. It reverse-proxies `/api/` to the API listen address and serves SSE on `/events`. `static/js/analysis.js` extends `App` with the Devices, device detail and Findings pages and the packet detail dialog; those pages load their data from the API in the browser. `/targets` redirects to `/devices`: targets (frequency plus SF clusters) still exist in the detector, API and dispatcher for worker tasks, but no page shows them.

## Configuration

Single YAML file, `configs/chirpcat.yaml`, loaded via `-config`. Full reference in `docs/CONFIG.md`. There is no env-var override layer: `dev.sh` exports `CHIRPCAT_GATEWAY_BACKEND` but the config loader does not read it; set backends in YAML.

- With no `-config` flag the binary runs on `config.DefaultConfig()` (backend `semtech-udp`).
- Unknown YAML keys are ignored without error (`yaml.Unmarshal`, no `KnownFields`), so a typo in a key name fails silently. The shipped file's `store:` block maps to nothing; the database path comes from `core:`.
- `logging:` is parsed but no code reads it. Logging is the stdlib `log` package throughout.

## Work In Progress: RAK2247 (SX1301) Downlink Capture

`docs/RAK2247_DOWNLINK.md` (design plus measured bring-up results) and `docs/RAK2247_DOWNLINK.md.progress` (open problem and next steps) describe a planned second direct-HAL backend, `internal/gateway/rak2247sx1301/` (tag `sx1301hal` plus a stub). No Go code exists for it yet; the directory holds only a reference `global_conf` JSON. Read both docs before touching it. Hard constraints recorded there:
- The RAK2247 reset is GPIO6 and its SPI device is `/dev/spidev0.1`. GPIO17 belongs to the RAK5146 and must never be driven from RAK2247 code.
- Semtech `lora_gateway` (SX1301) and `sx1302_hal` both produce a `libloragw`. They must be built and linked separately so their symbols never collide with the `semtechhal` backend.
- `lgw_start` RF calibration on the RAK2247 fails intermittently; the backend must reset and retry (the doc measured up to 14 attempts and recommends 25 or more).

## Known Unverified Areas (see HANDOFF.md)

Treat these as suspect, not as ground truth, and verify against the spec or a known-good source before building on them:
- `internal/lorawan/parser.go`: its field decoding is now checked against the `lora-packet` library (v0.9.4) in `reference_test.go` with `testdata/lora_packet_vectors.json`, and the stored DevAddr of 6030 captured data frames matched an independent decode. MIC verification and payload decryption are not implemented.
- `internal/lorawan/us915.go`: `us915_std_test.go` checks that RF centre plus IF offset lands on the RP002-1.0.3 channel frequencies. The RF centres differ from Semtech's reference `global_conf.json.sx1250.US915` (which centres radio 0 400 kHz above the first channel and puts the 500 kHz channel at IF +300 kHz); chirpcat centres it 300 kHz above and uses IF +400 kHz for IF chain 8. Reception of 500 kHz (DR4) uplinks through IF chain 8 has not been confirmed with a real packet.
- `semtechhal/cgo.go` stdout suppression via dup2, C.GoBytes payload copy, and mutex use around blocking C calls need review.

## Conventions

- Adding a gateway backend: implement `gateway.Backend`, add a package under `internal/gateway/`, and add a case to `buildBackend` in `main.go`. Keep hardware/C dependencies behind a build tag with a matching stub.
- `core` stays logic-free; put behavior in the consuming package.
- Plain ASCII in all files and commit messages: no emojis, no em-dashes. No AI attribution in commits.

## Additional Docs

`HANDOFF.md` has project state and known issues as of April 2026. `docs/` holds API.md, CONFIG.md, GATEWAY_BACKENDS.md, INSTALL.md, WORKER_PROTOCOL.md, PRIOR_ART.md and the RAK2247 notes above.

Several docs lag the code; when they disagree, the code wins:
- `README.md` lists `semtech-hal` as a stub; `cgo.go` implements it.
- `HANDOFF.md` describes only the single `gateway.backend` setting, places SSE in the API (it is in `ui`), and says Go is not installed on the dev machine.
- `PLAN.md` was last updated 2026-03-30.

Naming: the Go module path is `github.com/electroniccats/chirpcat`, but the git remote is `ElectronicCats/chripcat` (transposed letters) and the RAK2247 scripts reference `~/chripcat` on the Pi. Do not "correct" one to match the other without checking which the target actually uses.
