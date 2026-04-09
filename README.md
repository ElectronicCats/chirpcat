# ChirpCat

LoRa/LoRaWAN discovery, classification, and orchestration platform. Real hardware only.

ChirpCat listens to LoRa traffic via a gateway backend, clusters packets by RF characteristics, scores and classifies targets, and dispatches follow/capture tasks to CatSniffer workers.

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

## License

See [LICENSE](LICENSE).
