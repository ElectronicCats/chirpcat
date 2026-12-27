# ChirpCat Gateway Backends

ChirpCat uses a pluggable adapter architecture to support different gateway types. This document describes the adapter interface and available backends.

## Adapter Interface

All backends implement the `gateway.Backend` interface:

```go
type Backend interface {
    // Name returns the backend type identifier
    Name() string

    // Start initializes the backend and begins packet reception
    Start(ctx context.Context, eventChan chan<- *core.PacketEvent) error

    // Stop gracefully shuts down the backend
    Stop(ctx context.Context) error

    // Status returns current backend status
    Status() BackendStatus
}
```

## Normalized Event Model

All backends emit normalized `PacketEvent` structures:

```go
type PacketEvent struct {
    EventID         string
    Timestamp       time.Time
    GatewayID       string
    BackendType     GatewayBackendType
    FrequencyHz     uint64
    BandwidthHz     uint32
    SpreadingFactor int
    CodingRate      string
    RSSI            int
    SNR             float64
    Status          PacketStatus
    RawPayload      []byte
    Metadata        map[string]interface{}
}
```

This normalization ensures that backend-specific differences do not leak into core logic.

## Available Backends

### 1. mock (v1 - Fully Working)

**Status:** ✅ Production Ready

The mock backend generates realistic packet events without hardware.

**Configuration:**
```yaml
gateway:
  backend: "mock"
  mock:
    enabled: true
    packets_per_minute: 30
    frequency_min_hz: 902300000
    frequency_max_hz: 927500000
    spreading_factors: [7, 8, 9, 10, 11, 12]
    payload_size_min: 10
    payload_size_max: 250
    realistic_timing: true
```

**Use Cases:**
- Development and testing
- Demonstrations
- Algorithm development
- CI/CD pipelines

**Limitations:**
- No real RF data
- Payloads are random bytes

---

### 2. semtech-udp (v1 - Fully Working)

**Status:** ✅ Production Ready

Ingests packets from gateways using the Semtech UDP packet forwarder protocol.

**Configuration:**
```yaml
gateway:
  backend: "semtech-udp"
  semtech_udp:
    listen_address: "0.0.0.0"
    listen_port: 1700
    gateway_id_override: ""
    allow_multiple_gateways: true
```

**Protocol Details:**
- Version 1 and 2 support
- PUSH_DATA (uplink packets)
- PULL_DATA (keepalive)
- TX_ACK (downlink acknowledgment)

**Use Cases:**
- Existing gateway infrastructure
- Multi-vendor support (any Semtech-compatible gateway)
- Remote collector deployment

**Tested Gateways:**
- RAK WisGate
- Multitech Conduit
- Kerlink
- Raspberry Pi + SX130x HATs

**Limitations:**
- Downlink not implemented in v1
- PULL_RESP handling is minimal

---

### 3. semtech-hal (v1 - Scaffold)

**Status:** 🚧 Scaffold Only

Direct integration with Semtech SX1302/SX1303 HAL for local concentrator access.

**Planned Configuration:**
```yaml
gateway:
  backend: "semtech-hal"
  semtech_hal:
    spi_device: "/dev/spidev0.0"
    reset_pin: 17
    config_path: "/etc/chirpcat/global_conf.json"
```

**What's Needed to Complete:**
- cgo bindings to libloragw
- Radio configuration parsing
- Concentrator start/stop logic
- Fine timestamp handling

**Use Cases:**
- Custom gateway builds
- Direct concentrator access
- Lowest latency

---

### 4. concentratord (v1 - Scaffold)

**Status:** 🚧 Scaffold Only

Integration with ChirpStack Concentratord via ZeroMQ.

**Planned Configuration:**
```yaml
gateway:
  backend: "concentratord"
  concentratord:
    event_url: "ipc:///tmp/concentratord_event"
    command_url: "ipc:///tmp/concentratord_command"
```

**What's Needed to Complete:**
- ZeroMQ SUB socket for events
- ZeroMQ REQ socket for commands
- Concentratord message format parsing
- Capability discovery

**Use Cases:**
- ChirpStack-based infrastructure
- Multi-application gateway sharing
- Managed gateway deployments

---

### 5. basics-station (Planned)

**Status:** 📋 Planned

Support for Semtech LoRa Basics Station protocol.

**Planned Configuration:**
```yaml
gateway:
  backend: "basics-station"
  basics_station:
    lns_url: "wss://localhost:5001"
    cups_url: "https://localhost:5000"
```

**What's Needed:**
- WebSocket client
- LNS protocol implementation
- CUPS protocol for configuration
- Certificate handling

---

### 6. replay (v1 - Planned)

**Status:** 📋 Planned

Replay packets from recorded log files.

**Planned Configuration:**
```yaml
gateway:
  backend: "replay"
  replay:
    path: "./replays/session001.jsonl"
    speed: 1.0  # 1x realtime
    loop: true
```

**Use Cases:**
- Testing with real captures
- Algorithm benchmarking
- Bug reproduction

---

## Adding a New Backend

1. Create package in `internal/gateway/<name>/`
2. Implement `gateway.Backend` interface
3. Register in main.go based on config
4. Add configuration struct
5. Update documentation

Example structure:

```
internal/gateway/mybackend/
├── backend.go        # Backend implementation
├── parser.go         # Protocol parsing (if needed)
└── types.go          # Backend-specific types
```

## Backend Selection Guide

| Scenario | Recommended Backend |
|----------|---------------------|
| Development | mock |
| Testing with real data | replay (when available) |
| Existing gateways | semtech-udp |
| Custom hardware | semtech-hal |
| ChirpStack user | concentratord |
| Modern deployment | basics-station |

## Multi-Backend Support

ChirpCat can run several gateway backends at once, each feeding the same packet
pipeline. Set `gateway.backends` to a list of backend names; when present it
takes precedence over the single `gateway.backend` field. Each name must be one
of the backends above, and names must be unique (each backend registers under
its own type name).

```yaml
gateway:
  backends:
    - "semtech-hal"    # RAK5146 (SX1302/SX1303) over the direct HAL
    - "semtech-udp"    # a second concentrator via a packet forwarder on :1700
```

Per-backend settings still come from the existing `semtech_hal`, `semtech_udp`,
etc. blocks.

### Running a RAK2247 (SX1301) alongside a RAK5146

The RAK2247 is an **SX1301** concentrator (SX1301 + 2x SX1257), a different chip
family from the RAK5146's SX1302/SX1303. The `semtech-hal` backend links against
`libloragw` from `sx1302_hal`, which supports only SX1302/SX1303 - it cannot
drive an SX1301. Ingest the RAK2247 through an SX1301 packet forwarder instead:

1. Run an SX1301 packet forwarder for the RAK2247 - RAK's
   `rak_common_for_gateway`, or Semtech's `lora_gateway` + `packet_forwarder`
   with an SX1301 `global_conf.json` - and point its `server_address` at
   `127.0.0.1` port `1700`.
   - USB variant: appears as an FTDI FT2232H (`0403:6010`).
   - SPI variant: on `/dev/spidevX.Y`; reset via that slot's GPIO (on a RAK7391,
     slot #1 = `spidev0.0`/GPIO17, slot #2 = `spidev0.1`/GPIO6).
2. Configure ChirpCat with both backends:

```yaml
gateway:
  backends:
    - "semtech-hal"    # RAK5146, direct HAL
    - "semtech-udp"    # RAK2247 packets arriving from the SX1301 packet forwarder
  semtech_udp:
    listen_address: "0.0.0.0"
    listen_port: 1700
```

The RAK5146 is read directly over the HAL while the RAK2247's packets arrive over
UDP, and both flow into the same detector/store pipeline.
