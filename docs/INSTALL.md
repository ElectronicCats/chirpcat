# ChirpCat Installation Guide

## System Requirements

- **OS**: Linux (Arch, Debian, Ubuntu tested)
- **Architecture**: x86_64, ARM64 (Raspberry Pi compatible)
- **Go**: 1.22 or later
- **SQLite**: 3.x
- **Memory**: 256MB minimum, 512MB recommended
- **Disk**: 100MB minimum, more depending on packet storage

## Installation Methods

### Method 1: Build from Source

```bash
# Install Go (if not already installed)
# On Arch Linux:
sudo pacman -S go

# On Debian/Ubuntu:
sudo apt install golang-go

# Clone repository
git clone https://github.com/electroniccats/chirpcat
cd chirpcat

# Build binaries
go build -o chirpcat ./cmd/chirpcat
go build -o chirpcat-worker-mock ./cmd/chirpcat-worker-mock

# Install system-wide (optional)
sudo cp chirpcat chirpcat-worker-mock /usr/local/bin/
```

### Method 2: Pre-built Binaries

Download from releases page (when available):

```bash
tar xzf chirpcat-linux-amd64.tar.gz
sudo cp chirpcat /usr/local/bin/
```

### Method 3: systemd Service (Recommended for Production)

```bash
# Create chirpcat user
sudo useradd -r -s /bin/false chirpcat

# Create directories
sudo mkdir -p /opt/chirpcat/data
sudo mkdir -p /etc/chirpcat
sudo mkdir -p /var/log/chirpcat

# Copy binaries
sudo cp chirpcat chirpcat-worker-mock /opt/chirpcat/

# Copy configuration
sudo cp configs/chirpcat.yaml /etc/chirpcat/

# Copy systemd units
sudo cp systemd/chirpcat.service /etc/systemd/system/
sudo cp systemd/chirpcat-worker-mock.service /etc/systemd/system/

# Set permissions
sudo chown -R chirpcat:chirpcat /opt/chirpcat /var/log/chirpcat

# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable chirpcat
sudo systemctl start chirpcat

# Optional: start mock worker
sudo systemctl enable chirpcat-worker-mock
sudo systemctl start chirpcat-worker-mock
```

## Configuration

1. Copy the sample configuration:

```bash
cp configs/chirpcat.yaml /etc/chirpcat/chirpcat.yaml
```

2. Edit configuration for your environment:

```bash
nano /etc/chirpcat/chirpcat.yaml
```

Key settings to configure:

```yaml
gateway:
  backend: "mock"  # or "semtech-udp"

api:
  listen_address: "0.0.0.0:8080"

logging:
  level: "info"
```

## Deployment Modes

### Mode A: Local on Gateway

Install ChirpCat directly on a gateway host:

1. Build or install binaries on gateway
2. Configure `gateway.backend: "semtech-hal"` (when available) or use UDP loopback
3. Point local packet forwarder to ChirpCat's UDP port

### Mode B: Remote Collector

Install ChirpCat on a separate host and ingest from multiple gateways:

1. Configure `gateway.backend: "semtech-udp"`
2. Set `gateway.semtech_udp.listen_port: 1700`
3. Configure each gateway to forward to ChirpCat's IP:1700

Gateway configuration example (global_conf.json):

```json
{
  "gateway_conf": {
    "gateway_ID": "AA555A0000000000",
    "server_address": "192.168.1.100",
    "serv_port_up": 1700,
    "serv_port_down": 1700
  }
}
```

### Mode C: Lab Mode

Run with mock backend for development:

1. Configure `gateway.backend: "mock"`
2. Configure `gateway.mock.packets_per_minute: 30`
3. No hardware required

## Verification

### Check Service Status

```bash
sudo systemctl status chirpcat
```

### Check Logs

```bash
# systemd journal
sudo journalctl -u chirpcat -f

# Or if logging to file
tail -f /var/log/chirpcat/chirpcat.log
```

### Check API

```bash
curl http://localhost:8080/health
# Expected: {"status":"healthy","timestamp":"..."}
```

### Check Web UI

Open http://localhost:8081 in a browser.

## Database Management

### Location

Default: `./data/chirpcat.db` or `/opt/chirpcat/data/chirpcat.db`

### Backup

```bash
sqlite3 /opt/chirpcat/data/chirpcat.db ".backup /backup/chirpcat-$(date +%Y%m%d).db"
```

### Vacuum (reclaim space)

```bash
sqlite3 /opt/chirpcat/data/chirpcat.db "VACUUM;"
```

### Query Statistics

```bash
sqlite3 /opt/chirpcat/data/chirpcat.db "SELECT COUNT(*) FROM raw_packets;"
```

## Troubleshooting

### UDP Packets Not Received

1. Check firewall allows UDP 1700:

```bash
sudo ufw allow 1700/udp
# or
sudo iptables -A INPUT -p udp --dport 1700 -j ACCEPT
```

2. Verify gateway is sending:

```bash
sudo tcpdump -i any udp port 1700 -A
```

### Permission Denied

Ensure chirpcat user has write access:

```bash
sudo chown -R chirpcat:chirpcat /opt/chirpcat/data
```

### Memory Issues

Reduce event buffer size in config:

```yaml
core:
  event_buffer_size: 1000
```

## Upgrading

1. Stop service:

```bash
sudo systemctl stop chirpcat
```

2. Backup database

3. Replace binary:

```bash
sudo cp chirpcat /opt/chirpcat/
```

4. Check config for new options

5. Start service:

```bash
sudo systemctl start chirpcat
```
