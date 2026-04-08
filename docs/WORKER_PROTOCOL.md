# ChirpCat Worker Protocol

This document specifies the protocol for CatSniffer workers communicating with ChirpCat.

## Overview

The worker protocol enables:
- Worker registration and capability advertisement
- Periodic heartbeats for liveness
- Task assignment and status reporting
- Result delivery

## Transport

Workers communicate with ChirpCat via:
- **HTTP REST API** (v1) - Simple, widely compatible
- **WebSocket** (planned) - Real-time task delivery

Base URL: `http://<chirpcat-host>:8080/api/v1`

## Message Types

### Registration

#### POST /api/v1/workers

Worker registers itself with ChirpCat.

**Request:**
```json
{
  "worker_id": "catsniffer-001",
  "name": "Lab CatSniffer #1",
  "capabilities": [
    "can_follow",
    "can_capture_raw",
    "can_watch_joins",
    "can_observe_downlinks"
  ],
  "bands_supported": ["868", "915", "923"],
  "max_concurrent_tasks": 1,
  "firmware_version": "1.0.0",
  "hardware_version": "2.1"
}
```

**Response:**
```json
{
  "worker_id": "catsniffer-001",
  "name": "Lab CatSniffer #1",
  "status": "online",
  "registered_at": "2024-01-15T10:00:00Z"
}
```

### Heartbeat

#### POST /api/v1/workers/{id}/heartbeat

Worker sends periodic heartbeat.

**Request:**
```json
{
  "current_tasks": 1,
  "status": "busy",
  "metrics": {
    "packets_seen": 234,
    "cpu_percent": 45.2
  }
}
```

**Response:**
```json
{
  "status": "ok"
}
```

Workers should send heartbeats every **10-30 seconds**. ChirpCat will mark workers offline after **60 seconds** without heartbeat.

### Task Assignment

Tasks are assigned via the REST API. Workers poll for tasks or receive them via WebSocket (planned).

#### GET /api/v1/workers/{id}/tasks

Returns tasks assigned to this worker.

**Response:**
```json
{
  "tasks": [
    {
      "task_id": "task-001",
      "type": "follow_target",
      "target_id": "target-001",
      "parameters": {
        "frequency_hz": 902300000,
        "spreading_factor": 7,
        "bandwidth_hz": 125000,
        "duration_seconds": 300
      }
    }
  ]
}
```

### Task Status Updates

#### POST /api/v1/tasks/{id}/status

Worker reports task progress/completion.

**Progress Update:**
```json
{
  "status": "running",
  "progress": 0.5,
  "packets_seen": 45,
  "message": "Following target on 902.3 MHz SF7"
}
```

**Completion:**
```json
{
  "status": "completed",
  "packets_captured": 89,
  "duration_seconds": 300.5,
  "result_data": {
    "frequencies_observed": [902300000, 902500000],
    "avg_rssi": -52.3,
    "avg_snr": 8.5
  }
}
```

**Error:**
```json
{
  "status": "failed",
  "error_code": "RX_TIMEOUT",
  "error": "No packets received after 60 seconds"
}
```

## Capabilities

Workers advertise capabilities they support:

| Capability | Description |
|------------|-------------|
| `can_follow` | Can follow a specific target by frequency/SF |
| `can_capture_raw` | Can capture raw PHY payloads |
| `can_transmit` | Can transmit packets (lab only!) |
| `can_watch_joins` | Can specifically detect join requests |
| `can_observe_downlinks` | Can receive and log downlink packets |

## Task Types

### follow_target

Follow a specific target by RF characteristics.

**Parameters:**
```json
{
  "frequency_hz": 902300000,
  "spreading_factor": 7,
  "bandwidth_hz": 125000,
  "coding_rate": "4/5",
  "duration_seconds": 300
}
```

### capture_raw

Capture all raw packets in a frequency range.

**Parameters:**
```json
{
  "frequency_min_hz": 902000000,
  "frequency_max_hz": 928000000,
  "duration_seconds": 60,
  "save_payloads": true
}
```

### watch_joins

Watch for and capture join request/accept exchanges.

**Parameters:**
```json
{
  "bands": ["868", "915"],
  "duration_seconds": 600,
  "capture_raw": true
}
```

### observe_downlinks

Monitor and log downlink activity.

**Parameters:**
```json
{
  "frequency_hz": 923300000,
  "duration_seconds": 300
}
```

## Safety: Transmit Tasks

**Transmit capability is disabled by default in ChirpCat.**

To enable (lab only):

```yaml
dispatcher:
  transmit_enabled: true  # ⚠️ LAB ONLY
```

Transmit tasks require:
1. Explicit config enablement
2. Worker advertising `can_transmit` capability
3. User confirmation in UI

## Example Worker Implementation

```python
import requests
import time

class CatSnifferWorker:
    def __init__(self, server_url, worker_id):
        self.server_url = server_url
        self.worker_id = worker_id

    def register(self):
        resp = requests.post(f"{self.server_url}/api/v1/workers", json={
            "worker_id": self.worker_id,
            "name": "CatSniffer Worker",
            "capabilities": ["can_follow", "can_capture_raw"],
            "bands_supported": ["915"],
            "max_concurrent_tasks": 1
        })
        return resp.json()

    def heartbeat(self):
        resp = requests.post(
            f"{self.server_url}/api/v1/workers/{self.worker_id}/heartbeat",
            json={"current_tasks": 0, "status": "idle"}
        )
        return resp.json()

    def poll_tasks(self):
        resp = requests.get(
            f"{self.server_url}/api/v1/workers/{self.worker_id}/tasks"
        )
        return resp.json().get("tasks", [])

    def report_progress(self, task_id, progress, packets_seen):
        requests.post(
            f"{self.server_url}/api/v1/tasks/{task_id}/status",
            json={
                "status": "running",
                "progress": progress,
                "packets_seen": packets_seen
            }
        )

    def report_complete(self, task_id, packets_captured):
        requests.post(
            f"{self.server_url}/api/v1/tasks/{task_id}/status",
            json={
                "status": "completed",
                "packets_captured": packets_captured
            }
        )

# Usage
worker = CatSnifferWorker("http://localhost:8080", "catsniffer-001")
worker.register()

while True:
    worker.heartbeat()
    tasks = worker.poll_tasks()
    for task in tasks:
        # Execute task...
        worker.report_complete(task["task_id"], 42)
    time.sleep(10)
```

## Mock Worker

ChirpCat includes a mock worker for testing:

```bash
./chirpcat-worker-mock -id mock-worker-001 -server http://localhost:8080
```
