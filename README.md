# ChirpCat

LoRa/LoRaWAN discovery, classification, and orchestration platform. Real hardware only.

ChirpCat listens to LoRa traffic via a gateway backend, clusters packets by RF characteristics, scores and classifies targets, and dispatches follow/capture tasks to CatSniffer workers.

Designed to run on the [RAK WisGate Connect](https://www.rakwireless.com/en-us/products/wisgate-connect) (Raspberry Pi CM4, linux/arm64). Pre-built ARM64 binaries are available in [Releases](../../releases).

## Quick Start

```bash
# Build
./scripts/build.sh

# Run
./bin/chirpcat -config configs/chirpcat.yaml

# API available at http://localhost:8080
# UI  available at http://localhost:8081
```

## Installation

See [docs/INSTALL.md](docs/INSTALL.md) for full installation instructions including systemd service setup.

## Configuration

Configuration is YAML-based. The default config at `configs/chirpcat.yaml` covers all options. See [docs/CONFIG.md](docs/CONFIG.md) for the full reference.

## Gateway Backends

| Backend | Status | Description |
|---|---|---|
| `semtech-udp` | Production ready | UDP packet forwarder protocol (port 1700) |
| `concentratord` | Stub | ChirpStack Concentratord via ZeroMQ |
| `basics-station` | Stub | LoRa Basics Station WebSocket LNS |
| `semtech-hal` | Stub | Direct SX1302/SX1303 (requires libloragw) |

See [docs/GATEWAY_BACKENDS.md](docs/GATEWAY_BACKENDS.md) for setup and comparison details.

## API

REST API documentation with endpoint examples: [docs/API.md](docs/API.md)

## Worker Protocol

CatSniffer workers register over a JSON message protocol. See [docs/WORKER_PROTOCOL.md](docs/WORKER_PROTOCOL.md) for the full spec.

## Prior Art

ChirpCat draws concepts from these projects:

| Project | What ChirpCat borrows |
|---|---|
| [LAF (IOActive)](https://github.com/IOActive/laf) | UDP proxy interception, packet normalization, SQLite schema patterns |
| [LoRa Craft (PentHertz)](https://github.com/PentHertz/LoRa_Craft) | Packet field structure, MIC/AES-CMAC patterns |
| [LoRaPWN (Trend Micro)](https://www.trendmicro.com/en_us/research/21/b/gauging-lorawan-communication-security-with-lorapwn.html) | Layered PHY/MAC packet model, PCAP interchange format |
| [ChirpOTLE (SEEMOO Lab)](https://github.com/seemoo-lab/chirpotle) | Controller/agent architecture, task-based experiment model |
| [sx1302_hal (Semtech)](https://github.com/Lora-net/sx1302_hal) | HAL API patterns, packet metadata format |
| [ChirpStack Concentratord](https://github.com/chirpstack/chirpstack-concentratord) | Daemon pattern, ZeroMQ-based hardware abstraction |
| [LoRa Basics Station](https://github.com/lorabasics/basicstation) | LNS protocol understanding, modern auth patterns |

See [docs/PRIOR_ART.md](docs/PRIOR_ART.md) for a full breakdown.

## License

See [LICENSE](LICENSE).
