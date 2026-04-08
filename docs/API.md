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
