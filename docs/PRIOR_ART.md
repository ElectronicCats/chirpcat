# ChirpCat Prior Art Review

This document summarizes the prior art reviewed before implementing ChirpCat, and explains what each project solves, what ChirpCat should reuse conceptually, and what ChirpCat must build itself.

---

## 1. LAF (LoRaWAN Auditing Framework) - IOActive

**Repository:** https://github.com/IOActive/laf

### What LAF Solves

LAF is a comprehensive LoRaWAN security auditing toolkit that provides:

- **Packet crafting and parsing**: Tools to craft custom LoRaWAN packets (JoinRequest, JoinAccept, Data messages) from JSON definitions
- **UDP/TCP proxies**: Intercept and optionally fuzz traffic between gateways and network servers
- **MIC generation and validation**: Calculate and verify Message Integrity Codes
- **Session key generation**: Derive AppSKey and NwkSKey from Join exchanges
- **AppKey bruteforcing**: Attempt to crack weak keys using dictionary attacks
- **Traffic analysis**: Detect anomalies like DevNonce reuse, counter resets, replay attacks
- **Gateway channel switching**: Scripts to reconfigure gateway channels for sniffing
- **Database persistence**: Store packets in SQLite or PostgreSQL for analysis
- **Alerting system**: Predefined alerts (LAF-001 through LAF-010) for common security issues

### What ChirpCat Should Reuse Conceptually

- **Proxy-based interception pattern**: LAF's UDP proxy approach is ideal for ingesting Semtech packet-forwarder traffic
- **Packet normalization workflow**: Parse raw packets into structured format with PHY and MAC layer fields
- **Database schema patterns**: How to store packets, metadata, and analysis results
- **Alert/finding structure**: The concept of security findings with IDs, severity, and recommendations
- **Channel scanning approach**: The idea of programmatically switching gateway channels

### What ChirpCat Must Build Itself

- **Real-time ingestion pipeline**: LAF is more analysis-focused; ChirpCat needs continuous live ingestion
- **Multi-gateway support**: LAF typically works with single gateway streams
- **Target clustering and scoring**: LAF doesn't have ChirpCat's focus on identifying interesting targets
- **Worker task dispatch**: LAF doesn't have the action plane concept
- **Web dashboard**: LAF is CLI-focused
- **Gateway adapter abstraction**: LAF hardcodes the Semtech UDP format

---

## 2. LoRaPWN - Trend Micro

**Reference:** https://www.trendmicro.com/en_us/research/21/b/gauging-lorawan-communication-security-with-lorapwn.html
**Based on:** LoRa Craft (enhanced version)

### What LoRaPWN Solves

LoRaPWN is a Scapy-based LoRa/LoRaWAN packet analysis tool that provides:

- **PHY and MAC layer parsing**: Decode both LoRa PHY and LoRaWAN 1.0/1.1 packets
- **Uplink and downlink support**: Handle both directions of communication
- **MIC bruteforcing**: Attack OTAA procedure by bruteforcing MIC fields
- **Payload decryption**: Decrypt Join-Accept and FRMPayload fields with known keys
- **Key validation**: Check MIC against provided keys
- **PCAP capture**: Save and load packet captures
- **SDR integration**: Works with GNU Radio gr-lora for raw RF capture

### What ChirpCat Should Reuse Conceptually

- **Layered packet model**: Clear separation between PHY (preamble, PHDR, CRC) and MAC layers
- **Scapy-style packet representation**: Familiar pattern for security researchers
- **Key bruteforce approach**: Dictionary-based key recovery methods
- **PCAP as interchange format**: Standard format for packet storage and replay

### What ChirpCat Must Build Itself

- **Gateway-native ingestion**: LoRaPWN is SDR-focused; ChirpCat uses existing gateway infrastructure
- **Real-time classification**: LoRaPWN is manual/interactive; ChirpCat needs automated classification
- **Target tracking**: LoRaPWN analyzes individual packets; ChirpCat tracks activity patterns over time
- **Worker dispatch**: No equivalent in LoRaPWN

---

## 3. LoRa Craft - PentHertz

**Repository:** https://github.com/PentHertz/LoRa_Craft

### What LoRa Craft Solves

LoRa Craft is a Scapy layer collection for LoRa PHY and LoRaWAN that provides:

- **Scapy layers for LoRa PHY**: `LoRa` packet class with preamble, PHDR, PHDR_CRC, MType, etc.
- **LoRaWAN 1.0 and 1.1 support**: Parses Join-Request, Join-Accept, Data messages
- **MIC computation**: `getPHY_CMAC`, `checkMIC`, `checkDATAMIC_1x` functions
- **Join-Accept encryption/decryption**: `JoinAcceptPayload_encrypt/decrypt`
- **FRMPayload decryption**: `decryptFRMPayload` function
- **GNU Radio integration**: Works with gr-lora and gr-lora_sdr for SDR capture
- **Multi-spreading-factor decoding**: `LoRa_MultiSF_decode_to_UDP.grc` flowgraph

### What ChirpCat Should Reuse Conceptually

- **Packet field structure**: The exact field names and hierarchy for LoRa/LoRaWAN packets
- **MIC calculation approach**: How to compute and verify MICs properly
- **Crypto primitives**: AES-CMAC usage for MIC, AES-CTR for payload encryption
- **SDR integration pattern**: How to receive decoded packets over UDP from GNU Radio

### What ChirpCat Must Build Itself

- **Go implementation**: LoRa Craft is Python/Scapy; ChirpCat uses Go
- **Database persistence**: LoRa Craft doesn't store packets
- **Real-time analysis**: LoRa Craft is interactive
- **Worker protocol**: Not applicable to LoRa Craft

---

## 4. ChirpOTLE - TU Darmstadt / SEEMOO

**Repository:** https://github.com/seemoo-lab/chirpotle
**Paper:** ChirpOTLE: A Framework for Practical LoRaWAN Security Evaluation (WiSec '20)

### What ChirpOTLE Solves

ChirpOTLE is a comprehensive LoRaWAN security evaluation framework that provides:

- **Testbed management**: Deploy and manage multiple LoRa nodes from a central controller
- **Node abstraction**: Support for LoPy 4, Dragino HAT, Adafruit Feather M0, T-Beam
- **RPC-based control**: Control remote nodes via RPC over SSH
- **Experiment orchestration**: Python 3 interface for running experiments
- **Built-in attack functions**: Receive, transmit, jam, sniff capabilities
- **Wormhole implementation**: Predefined building blocks for vulnerability assessment
- **Jupyter integration**: Notebook-based experiment workflows
- **Configuration management**: Centralized node and controller configuration

### What ChirpCat Should Reuse Conceptually

- **Controller/agent architecture**: Central controller managing distributed nodes
- **Node capability advertisement**: Nodes report what they can do (TX, RX, jam, etc.)
- **Task-based experiments**: Concept of assigning tasks to nodes
- **Configuration-driven setup**: YAML/JSON configuration for testbed setup
- **Experiment reproducibility**: Storing experiment configurations and results

### What ChirpCat Must Build Itself

- **Gateway-focused discovery**: ChirpOTLE is node-focused; ChirpCat uses gateways for discovery
- **Passive observation first**: ChirpOTLE is active testing; ChirpCat starts passive
- **Target scoring**: ChirpOTLE doesn't have the target prioritization concept
- **Web UI**: ChirpOTLE uses Jupyter; ChirpCat has a dedicated dashboard
- **Semtech UDP ingestion**: ChirpOTLE doesn't ingest from existing gateways

---

## 5. IoT-Scan (Conceptual Reference)

**Context:** Wireless reconnaissance and classification tools for IoT

### What IoT-Scan Patterns Solve

IoT scanning tools typically provide:

- **Device fingerprinting**: Identify device types from RF characteristics
- **Activity clustering**: Group observations by frequency, timing, modulation
- **Anomaly detection**: Identify unusual patterns in spectrum
- **Service discovery**: Map what protocols and services are in use
- **Network mapping**: Understand topology and relationships

### What ChirpCat Should Reuse Conceptually

- **Clustering approach**: Group packets by RF parameters (freq, SF, BW, CR)
- **Temporal analysis**: Look for patterns in timing (periodic, bursty, random)
- **Fingerprinting concepts**: Use RF signature + packet structure to identify device types
- **Scoring methodology**: Prioritize interesting targets based on multiple factors

### What ChirpCat Must Build Itself

- **LoRa-specific features**: IoT-Scan tools are usually WiFi/BLE/Zigbee focused
- **Gateway-based passive scanning**: Most IoT-Scan tools are active scanners
- **LoRaWAN-specific heuristics**: Detect OTAA vs ABP, guess device types

---

## 6. Semtech sx1302_hal / libloragw / Packet Forwarder

**Repository:** https://github.com/Lora-net/sx1302_hal

### What sx1302_hal Solves

The Semtech HAL provides:

- **Direct concentrator access**: Low-level API for SX1302/SX1303 concentrators
- **libloragw library**: C library for configuring and reading from concentrator
- **Packet forwarder**: Reference implementation for UDP-based packet forwarding
- **SPI/USB support**: Communicate with concentrator via SPI or USB (CoreCell)
- **Radio configuration**: Configure SX1250/SX1255/SX1257 radios
- **Fine timestamping**: Support for TDOA localization
- **Spectral scan**: Use auxiliary SX1261 for spectrum analysis
- **LBT (Listen-Before-Talk)**: Required for some regulatory regions

### What ChirpCat Should Reuse Conceptually

- **libloragw API patterns**: How to interface with concentrator hardware
- **Packet structure**: The metadata format from the HAL (timestamp, RSSI, SNR, etc.)
- **Channel configuration**: How multi-SF channels are configured
- **JSON configuration format**: global_conf.json / local_conf.json structure

### What ChirpCat Must Build Itself

- **Go bindings**: HAL is C; ChirpCat needs cgo bindings or pure Go reimplementation
- **Daemon integration**: ChirpCat wraps HAL in a managed service
- **Multi-gateway aggregation**: HAL is single-gateway
- **Normalized output**: Convert HAL-specific format to ChirpCat's normalized model

---

## 7. ChirpStack Concentratord

**Repository:** https://github.com/chirpstack/chirpstack-concentratord

### What Concentratord Solves

ChirpStack Concentratord provides:

- **Concentrator daemon**: Background service managing concentrator hardware
- **ZeroMQ API**: Abstract hardware behind a message-based API
- **Multi-application support**: Multiple consumers can use the same gateway
- **Hardware abstraction**: Hide SPI/USB differences behind unified API
- **Decoupled architecture**: Packet forwarder logic separate from hardware control

### What ChirpCat Should Reuse Conceptually

- **Daemon pattern**: Run as a background service
- **Message-based API**: Decouple consumers from hardware
- **Capability reporting**: Advertise what the gateway can do
- **Event streaming**: Push packets to consumers rather than polling

### What ChirpCat Must Build Itself

- **Integration with Concentratord**: ChirpCat should be able to consume from Concentratord
- **Alternative ingestion path**: ChirpCat needs its own direct paths too
- **Discovery focus**: Concentratord is a pipe; ChirpCat adds intelligence

---

## 8. LoRa Basics Station

**Repository:** https://github.com/lorabasics/basicstation

### What Basics Station Solves

Basics Station provides:

- **Modern gateway firmware**: Replacement for legacy packet forwarder
- **LNS protocol**: WebSocket-based communication with network servers
- **CUPS protocol**: Centralized update and configuration management
- **Authentication**: Client certificates, auth tokens
- **Remote management**: Interactive shell, remote configuration
- **Time synchronization**: GNSS-free time sync via downlink
- **Class B/C support**: Full LoRaWAN class support

### What ChirpCat Should Reuse Conceptually

- **LNS protocol understanding**: How Basics Station communicates
- **Modern auth patterns**: Certificate-based gateway authentication
- **Configuration management**: How to centrally manage gateways

### What ChirpCat Must Build Itself

- **LNS interception**: ChirpCat may need to intercept LNS traffic
- **CUPS integration**: Optionally integrate with CUPS for gateway management
- **WebSocket ingestion**: Support for LNS protocol as an ingestion path

---

## Summary: What ChirpCat Reuses vs Builds

### Concepts to Reuse

| Source | Concept |
|--------|---------|
| LAF | UDP proxy interception, packet normalization, database schema |
| LoRaPWN/LoRa Craft | Packet field structure, MIC/crypto patterns, PCAP format |
| ChirpOTLE | Controller/agent architecture, task-based experiments |
| IoT-Scan | Clustering, scoring, fingerprinting approaches |
| sx1302_hal | HAL API patterns, packet metadata format |
| Concentratord | Daemon pattern, ZeroMQ-based abstraction |
| Basics Station | LNS protocol, modern auth patterns |

### What ChirpCat Must Build Uniquely

1. **Normalized gateway adapter layer**: Unified interface across Semtech UDP, HAL, Concentratord, Basics Station
2. **Real-time target detection engine**: Clustering + scoring + classification
3. **Worker dispatch protocol**: CatSniffer-specific task assignment
4. **Integrated web dashboard**: Live packet view, target management, worker status
5. **REST API**: Full programmatic access to all features
6. **SQLite-based persistence**: Optimized schema for packet and target storage
7. **Mock/replay backend**: Development without hardware

### Key Architectural Decisions Based on Prior Art

1. **Go language**: Better for daemons, concurrency, deployment (vs Python in LAF/LoRaPWN)
2. **Semtech UDP as primary v1 backend**: Most widely deployed, documented in sx1302_hal
3. **Normalized event model**: Decouple backends from core logic (pattern from Concentratord)
4. **Task-based worker protocol**: Pattern from ChirpOTLE's experiment orchestration
5. **REST + WebSocket API**: Modern interface pattern (vs LAF's CLI focus)

---

## References

- LAF: https://github.com/IOActive/laf
- LoRa Craft: https://github.com/PentHertz/LoRa_Craft
- LoRaPWN: https://www.trendmicro.com/en_us/research/21/b/gauging-lorawan-communication-security-with-lorapwn.html
- ChirpOTLE: https://github.com/seemoo-lab/chirpotle
- sx1302_hal: https://github.com/Lora-net/sx1302_hal
- Concentratord: https://github.com/chirpstack/chirpstack-concentratord
- Basics Station: https://github.com/lorabasics/basicstation
- brocaar/lorawan (Go library used by LAF): https://github.com/brocaar/lorawan
