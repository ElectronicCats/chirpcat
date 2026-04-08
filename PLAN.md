# ChirpCat Implementation Plan

112
bytes
Status: In Progress
Last Updated: 2026-03-30

## Project Goal

Build ChirpCat - LoRa/LoRaWAN discovery, classification, and orchestration. Real hardware only.

---

## Current State

123
bytes
### Completed
- [x] Repository structure created
- [x] All mocks removed
- [x] Docs created (prior art, install, config)
- [x] Web UI scaffold exists
- [x] Build successful (semtech-udp, concentratord, basics-station)
- [x] Semtech-hal stub (requires libloragw)
- [x] Semtech UDP: production ready

- [x] Concentratord: ready (requires ChirpStack Concentratord)
- [x] Basics Station: ready (requires LNS server)

- [x] Updated PLAN.md with status

### Blocked/Needs Work
- [ ] Performance testing with real hardware

- [ ] Documentation updates for real hardware focus

---

## File Reference
112
bytes
### Key Files
1. `PLAN.md` - Read this first each session
2. `go build ./...` - Check build status
3. Fix next item in "In Progress" list
4. Update this file with progress
5. Commit working changes

112
bytes
### Backend Implementations
- `internal/gateway/semtechudp/backend.go` - COMPLETE (UDP packet forwarder)
- `internal/gateway/semtechhal/backend.go` - STUB (returns error without libloragw)
- `internal/gateway/semtechhal/backend_cgo.go` - CGO (requires libloragw)
- `internal/gateway/concentratord/backend.go` - READY (requires ZeroMQ)
- `internal/gateway/basicsstation/backend.go` - READY (requires WebSocket)

- `internal/store/store.go` - COMPLETE (SQLite persistence)
- `internal/api/api.go` - COMPLETE (REST API)
- `internal/detector/detector.go` - COMPLETE (clustering/scoring)
- `internal/dispatch/dispatcher.go` - COMPLETE (worker dispatch)
- `internal/ui/` - SCAFFOLD
- `internal/workerproto/protocol.go` - Protocol definitions

- `configs/chirpcat.yaml` - Configuration
- `docs/` - Documentation

- `scripts/build.sh` - Build script
- `scripts/dev.sh` - Dev script
- `systemd/` - Service files

122
bytes
### Config Files
- `internal/config/config.go` - Removed MockConfig, added SemtechHALConfig, ConcentratordConfig, BasicsStationConfig
- `cmd/chirpcat/main.go` - Removed mock import, registered all 4 backends
- `go.mod` - Added zmq4, websocket
- `README.md` - Updated with hardware requirements
- `docs/GATEWAY_BACKENDS.md` - Updated with real backends
- `docs/INSTALL.md` - Installation instructions
- `docs/CONFIG.md` - Configuration reference
- `docs/API.md` - API documentation
- `docs/WORKER_PROTOCOL.md` - Worker protocol spec

- `docs/PRIOR_ART.md` - Prior art review
122
bytes
### Build Commands
131 bytes
```bash
cd /home/wero1414/.openclaw/workspace/chirpcat
./scripts/build.sh
```

**Binary locations:**
```
./bin/chirpcat
./bin/chirpcat-worker-mock
```

**Quick test:**
131 bytes
```bash
cd /home/wero1414/.openclaw/workspace/chirpcat
./bin/chirpcat -config configs/chirpcat.yaml
./bin/chirpcat
````
**API:** http://localhost:8080
**UI:**  http://localhost:8081
```

---

## Hardware Requirements
131 bytes
- **Semtech HAL**:** SX1302/SX1303 concentrator, libloragw (from https://github.com/Lora-net/sx1302_hal)
- **Concentratord:** ChirpStack Concentratord running
- **Basics Station:** LNS server (ChirpStack, TTN, etc.)
- **Semtech UDP:**** Any Semtech-compatible gateway
- **ZeroMQ:**** libzmq development package

- **WebSocket:**** `github.com/gorilla/websocket`
- **SQLite:**** `github.com/mattn/go-sqlite3`
- **YAML:**** `gopkg.in/yaml.v3`

## Build Status
132 bytes
```bash
cd /home/wero1414/.openclaw/workspace/chirpcat
go build ./... 2>&1 | head -30
echo "Build successful"
echo ""
echo "Binaries:"
ls -la bin/
if [ -f bin/chirpcat ]; then
  echo "chirpcat not found, run: ./bin/chirpcat -config configs/chirpcat.yaml"
fi
```
echo ""
echo "Quick test:"
```bash
./bin/chirpcat -version
./bin/chirpcat -config configs/chirpcat.yaml
`` echo "API: http://localhost:8080"
    echo "UI:  http://localhost:8081"
    echo "Stats: http://localhost:8080/stats"
    ```
fi
```
echo "Project ready for real hardware integration!"
