# ChirpCat REST API Documentation

Base URL: `http://localhost:8080/api/v1`

## Authentication

Currently no authentication (v1). Add reverse proxy with auth for production.

## Endpoints

### Health

#### GET /health

Returns service health status.

**Response:**
```json
{
  "status": "healthy",
  "timestamp": "2024-01-15T10:30:00Z"
}
```

---

### Packets

#### GET /api/v1/packets

Returns recent packets.

**Query Parameters:**
- `limit` - Number of packets (default: 100)
- `before` - ISO timestamp to get packets before

**Response:**
```json
{
  "packets": [
    {
      "event_id": "pkt-001",
      "timestamp": "2024-01-15T10:30:00Z",
      "gateway_id": "gw-001",
      "backend_type": "semtech-udp",
      "frequency_hz": 902300000,
      "bandwidth_hz": 125000,
      "spreading_factor": 7,
      "coding_rate": "4/5",
      "rssi": -45,
      "snr": 9.5,
      "status": 1,
      "raw_payload": "base64...",
      "metadata": {}
    }
  ],
  "count": 1
}
```

#### GET /api/v1/packets/{id}

Returns a single packet by ID.

---

### Packet decode

```
GET /api/v1/packets/{event_id}/decode
```

One packet with its full payload as hex, the LoRaWAN fields in on-air order
(`name`, `offset`, `length`, `hex`, `value`), the US915 uplink channel,
sub-band and data rate, the computed time on air in ms, the CRC status
(`ok`, `bad`, `none`) and the `device_id` it is attributed to, if any.

### Devices

```
GET /api/v1/devices?kind=&activation=&rule=&q=&sort=&limit=&offset=&format=csv
GET /api/v1/devices/{id}
GET /api/v1/devices/{id}/packets
```

Devices come from the in-memory analyzer. A device ID is `eui-<DevEUI>` for a
device seen sending Join-Requests (`kind: otaa`) or `addr-<DevAddr>` for one
seen sending data frames (`kind: session`). `kind` filters by kind, `rule` by
a finding rule, `q` is a substring of the DevEUI, JoinEUI or DevAddr, `sort`
is `last_seen` (default), `first_seen`, `packets` or `findings`; `limit`
defaults to 100 (maximum 1000). The list response is
`{"devices": [...], "total": N}`. The detail adds the channel and spreading
factor histograms, the findings and the last 50 packets.

`activation` is `otaa` (the device sent a Join-Request), `abp_likely` (the
frame counter restarted near 0 while the DevAddr stayed, LoRaWAN 1.0.2 section
4.3.1.5) or `unknown` (data frames only). A data session cannot be tied to a
Join-Request from a capture: the Join-Accept carrying its DevAddr is encrypted
with the AppKey (LoRaWAN 1.0.2 section 6.2.5). `abp_likely` is a sign, not
proof.

With `format=csv` the list returns every matching device as a CSV download
(`limit` and `offset` are ignored). `/devices/{id}/packets` is always CSV: every
stored packet whose DevEUI or DevAddr column matches the device, oldest first,
whatever its CRC status, with channel, data rate, time on air, frame counter
(or DevNonce) and the full payload in hex.

### Other traffic

```
GET /api/v1/other?format=csv
GET /api/v1/other/{id}
GET /api/v1/other/{id}/packets
```

Frames with a valid CRC that cannot be LoRaWAN uplinks: the MHDR RFU bits are
not zero, the Major version is not LoRaWAN R1, the message type is
proprietary, the length does not fit the message type (LoRaWAN 1.0.2 sections
4.2, 4.3.1 and 6.2.4), the coding rate is not 4/5 (RP002-1.0.3), or a payload
of 12 bytes or more is entirely printable text. They belong to no device, so
they are grouped by kind (`text`, `proprietary`, `binary`), by how the payload
starts and by modulation. One group can hold several transmitters. A frame
that passes these checks is only plausible; proving it needs the MIC and so
the device keys.

The list is `{"groups": [...], "total": N}`, largest group first; with
`format=csv` it is a CSV download. The detail adds the channel and length
histograms, the text payloads seen, the byte entropy and, per payload length,
a mask of the bytes that never changed. `/other/{id}/packets` is always CSV:
every stored packet of the group, oldest first, with the same columns as the
device packet export plus `text`.

`/packets/{id}/decode` reports `not_lorawan` (the reasons, empty for a
plausible frame) and `other_id` (its group).

### Findings

```
GET /api/v1/findings?rule=&category=&device=&limit=&offset=
GET /api/v1/findings?format=csv
GET /api/v1/analysis/overview
```

A finding is one rule that one device was observed breaking, with a count,
first and last time, up to five evidence packet IDs and the references the
limit comes from. `category` is `regulatory` (FCC 47 CFR 15.247, Mexico
IFT-008-2015), `lorawan` (LoRaWAN specification) or `hygiene`.

Rules: `DWELL_TIME`, `NO_HOPPING`, `PAYLOAD_SIZE`, `JOIN_DATARATE`,
`JOIN_BACKOFF`, `DEVNONCE_REUSE`, `FCNT_RESET`. The overview lists each rule
with its title and references, plus capture-wide counts.

Limits of what a receiver can show: transmit power, spectral density and
EIRP are not measured. The gateway hears one sub-band at a time, so airtime
and channel counts are lower bounds. Only frames with a valid CRC and coding
rate 4/5 are attributed to a device.

### Clusters

#### GET /api/v1/clusters

Returns all packet clusters.

**Response:**
```json
{
  "clusters": [
    {
      "cluster_id": "902300000_7_125000_4/5",
      "frequency_hz": 902300000,
      "bandwidth_hz": 125000,
      "spreading_factor": 7,
      "coding_rate": "4/5",
      "first_seen": "2024-01-15T10:00:00Z",
      "last_seen": "2024-01-15T10:30:00Z",
      "packet_count": 45,
      "average_rssi": -52.3,
      "average_snr": 8.2
    }
  ],
  "count": 1
}
```

---

### Targets

#### GET /api/v1/targets

Returns all detected targets.

**Response:**
```json
{
  "targets": [
    {
      "target_id": "target-001",
      "cluster_id": "902300000_7_125000_4/5",
      "label": "likely_lorawan",
      "confidence": 0.85,
      "score": 72,
      "frequency_hz": 902300000,
      "spreading_factor": 7,
      "bandwidth_hz": 125000,
      "coding_rate": "4/5",
      "first_seen": "2024-01-15T09:00:00Z",
      "last_seen": "2024-01-15T10:30:00Z",
      "packet_count": 156,
      "average_rssi": -48.5,
      "average_snr": 9.1,
      "reason": "156 packets observed; avg RSSI -48.5 dBm; classified as likely_lorawan"
    }
  ],
  "count": 1
}
```

#### GET /api/v1/targets/{id}

Returns a single target.

#### POST /api/v1/targets/{id}/ignore

Marks a target as ignored.

**Response:**
```json
{
  "status": "ignored",
  "target_id": "target-001"
}
```

#### POST /api/v1/targets/{id}/assign

Assigns a target to a worker for observation.

**Request Body:**
```json
{
  "worker_id": "worker-001",
  "task_type": "follow_target",
  "duration_seconds": 300
}
```

---

### Workers

#### GET /api/v1/workers

Returns all registered workers.

**Response:**
```json
{
  "workers": [
    {
      "worker_id": "worker-001",
      "name": "CatSniffer-01",
      "status": "online",
      "capabilities": ["can_follow", "can_capture_raw"],
      "bands_supported": ["868", "915"],
      "max_concurrent_tasks": 1,
      "current_tasks": 0,
      "last_heartbeat": "2024-01-15T10:29:55Z",
      "registered_at": "2024-01-15T09:00:00Z"
    }
  ],
  "count": 1
}
```

#### POST /api/v1/workers

Registers a new worker.

**Request Body:**
```json
{
  "worker_id": "worker-001",
  "name": "CatSniffer-01",
  "capabilities": ["can_follow", "can_capture_raw"],
  "bands_supported": ["868", "915"],
  "max_concurrent_tasks": 1
}
```

#### GET /api/v1/workers/{id}

Returns a single worker.

#### POST /api/v1/workers/{id}/heartbeat

Updates worker heartbeat.

**Response:**
```json
{
  "status": "ok"
}
```

---

### Tasks

#### GET /api/v1/tasks

Returns tasks.

**Query Parameters:**
- `status` - Filter by status (pending, running, completed, failed)

**Response:**
```json
{
  "tasks": [
    {
      "task_id": "task-001",
      "type": "follow_target",
      "target_id": "target-001",
      "worker_id": "worker-001",
      "status": "running",
      "parameters": {
        "duration_seconds": 300
      },
      "created_at": "2024-01-15T10:00:00Z",
      "started_at": "2024-01-15T10:00:05Z",
      "result": null,
      "error": ""
    }
  ],
  "count": 1
}
```

#### POST /api/v1/tasks

Creates a new task.

**Request Body:**
```json
{
  "type": "follow_target",
  "target_id": "target-001",
  "worker_id": "worker-001",
  "parameters": {
    "duration_seconds": 300
  }
}
```

#### GET /api/v1/tasks/{id}

Returns a single task.

#### POST /api/v1/tasks/{id}/cancel

Cancels a running task.

---

### Status

#### GET /api/v1/status

Returns system status.

**Response:**
```json
{
  "stats": {
    "total_packets": 15432,
    "packets_last_hour": 523,
    "packets_last_day": 12453,
    "active_gateways": ["gw-001", "gw-002"],
    "active_targets": 5,
    "active_workers": 2
  },
  "gateways": {
    "semtech-udp": {
      "running": true,
      "packets_received": 15432,
      "last_packet_time": "2024-01-15T10:30:00Z"
    }
  }
}
```

---

### Configuration

#### GET /api/v1/config

Returns current configuration (sanitized).

---

## Error Responses

All errors follow this format:

```json
{
  "error": "Error message"
}
```

Common HTTP status codes:
- `400` - Bad Request
- `404` - Not Found
- `500` - Internal Server Error
- `503` - Service Unavailable

---

## CORS

CORS is enabled by default. Configure in `chirpcat.yaml`:

```yaml
api:
  enable_cors: true
```

---

## Server-Sent Events

Connect to `/events` for real-time updates:

```javascript
const source = new EventSource('/events');
source.onmessage = (event) => {
  console.log(event.data);
};
source.addEventListener('stats', (event) => {
  console.log('Stats update:', JSON.parse(event.data));
});
```

## Sub-band sweep (semtech-hal backend)

`GET /api/v1/sweep` reports the radio's sweep state: `mode` (`sweeping`, `locked:SBn` or `fixed:SBn`), `current_subband`, `locked_band`, `fixed_sub_band` (0 while sweeping), `enabled`, `dwell_time_ms`, `sub_bands` and `band_hits` (packets per sub-band since start).

`POST /api/v1/sweep` with `{"fixed_sub_band": N}` keeps the radio on sub-band N (1 to 8) without sweeping; `{"fixed_sub_band": 0}` resumes the sweep. The choice lasts until the next restart; the configuration file is not changed. Answers 400 for a value outside 0 to 8 and 503 when the semtech-hal backend is not running.

```bash
curl -X POST -d '{"fixed_sub_band": 8}' http://localhost:8080/api/v1/sweep
```

## Sub-band coverage

`GET /api/v1/coverage` reports how long the radio listened on each sub-band and what it heard there. A sweeping radio hears each sub-band only part of the time, so packet counts of different sub-bands are only comparable as `packets_per_hour` (packets per hour of listening on that sub-band; null when it was never listened to). Each of the 8 entries in `sub_bands` has `listen_seconds`, `share` (its part of all listening time), `visits`, `packets` (every frame the radio returned, CRC errors included) and `packets_per_hour`. `since` is the first hour counted.

Query: `hours=N` counts only the last N hours; `format=csv` returns the stored rows, one per UTC hour and sub-band. Time spent changing sub-band is not listening time. Figures are saved once a minute and at shutdown, and exist only from the first run of a version that records them.
