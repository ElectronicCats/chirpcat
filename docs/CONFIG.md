# ChirpCat Configuration Reference

Configuration is loaded from a YAML file specified with `-config` flag.

## Configuration File Structure

```yaml
core:
  data_dir: "./data"
  database_path: "./data/chirpcat.db"
  event_buffer_size: 10000

gateway:
  backend: "mock"
  # ... backend-specific config

detector:
  cluster_window_minutes: 5
  # ... detection config

api:
  listen_address: "0.0.0.0:8080"

dispatcher:
  enabled: true
  # ... dispatcher config

logging:
  level: "info"
  format: "json"
```

## Core Settings

```yaml
core:
  # Directory for persistent data
  data_dir: "./data"

  # SQLite database path
  database_path: "./data/chirpcat.db"

  # Number of packet events to buffer in memory
  event_buffer_size: 10000
```

## Gateway Settings

### Backend Selection

```yaml
gateway:
  backend: "mock"  # Options: mock, semtech-udp, semtech-hal, concentratord
```

### Mock Backend

```yaml
gateway:
  mock:
    enabled: true
    packets_per_minute: 30
    frequency_min_hz: 902300000    # 902.3 MHz (US915)
    frequency_max_hz: 927500000    # 927.5 MHz
    spreading_factors: [7, 8, 9, 10, 11, 12]
    payload_size_min: 10
    payload_size_max: 250
    realistic_timing: true
```

### Semtech UDP Backend

```yaml
gateway:
  semtech_udp:
    listen_address: "0.0.0.0"
    listen_port: 1700
    gateway_id_override: ""          # Optional: override gateway ID
    allow_multiple_gateways: true    # Allow multiple gateway IDs
```

## Detector Settings

```yaml
detector:
  # Time window for clustering packets (minutes)
  cluster_window_minutes: 5

  # Minimum packets to consider something a target
  min_packets_for_target: 3

  # Minimum score to be considered interesting (0-100)
  score_threshold: 50

  # Enable detection of join activity
  join_detection_enabled: true

  # Enable burst pattern detection
  burst_detection_enabled: true
```

### Scoring Factors

The detector scores targets based on:

| Factor | Max Points | Description |
|--------|-----------|-------------|
| Packet count | 30 | More packets = higher score |
| Time span | 20 | Longer duration = higher score |
| Signal strength | 20 | Better RSSI = higher score |
| SNR quality | 15 | Better SNR = higher score |
| Burst patterns | 15 | Irregular timing = higher score |

## API Settings

```yaml
api:
  # Listen address (host:port)
  listen_address: "0.0.0.0:8080"

  # Enable/disable API
  enabled: true

  # Enable CORS headers
  enable_cors: true
```

## Dispatcher Settings

```yaml
dispatcher:
  # Enable/disable worker task dispatch
  enabled: true

  # Seconds before marking worker offline
  heartbeat_timeout_seconds: 60

  # Maximum retries for failed tasks
  max_retries: 3

  # ⚠️ WARNING: Enable transmit only in controlled lab environments!
  transmit_enabled: false
```

## Logging Settings

```yaml
logging:
  # Log level: debug, info, warn, error
  level: "info"

  # Output format: json, text
  format: "json"

  # Output destination: stdout, file
  output: "stdout"

  # Log file path (if output is file)
  file_path: "/var/log/chirpcat/chirpcat.log"
```

## Environment Variables

Configuration values can be overridden with environment variables:

```bash
export CHIRPCAT_API_LISTEN_ADDRESS="0.0.0.0:9090"
export CHIRPCAT_GATEWAY_BACKEND="semtech-udp"
```

Format: `CHIRPCAT_<SECTION>_<KEY>` in uppercase with underscores.

## Configuration Validation

ChirpCat validates configuration on startup and logs warnings for:

- Invalid combinations
- Deprecated options
- Missing required fields

## Example Configurations

### Minimal (Lab Mode)

```yaml
gateway:
  backend: "mock"

api:
  enabled: true
```

### Production (UDP Collector)

```yaml
core:
  data_dir: "/var/lib/chirpcat"

gateway:
  backend: "semtech-udp"
  semtech_udp:
    listen_address: "0.0.0.0"
    listen_port: 1700

detector:
  score_threshold: 60

api:
  listen_address: "0.0.0.0:8080"

dispatcher:
  enabled: true
  transmit_enabled: false

logging:
  level: "warn"
  output: "file"
  file_path: "/var/log/chirpcat/chirpcat.log"
```

### Development

```yaml
gateway:
  backend: "mock"
  mock:
    packets_per_minute: 100

detector:
  min_packets_for_target: 2

api:
  enable_cors: true

logging:
  level: "debug"
  format: "text"
```
