#!/bin/bash
set -e

REGION="US915"
SPI_DEV="/dev/spidev0.0"
RESET_GPIO=17
CHIRPCAT_PORT=1700
INSTALL_DIR="$HOME/chirpcat"
PKT_FWD_DIR="$HOME/sx1302_hal"

echo "=== ChirpCat WisGate Setup ($REGION) ==="

# ── 1. System dependencies ────────────────────────────────────────────────────
echo "[1/6] Installing system dependencies..."
sudo apt-get update -q
sudo apt-get install -y git gcc make libusb-1.0-0-dev pkg-config libzmq3-dev wget

# ── 2. Go ─────────────────────────────────────────────────────────────────────
GO_VERSION="1.22.4"
export PATH=$PATH:/usr/local/go/bin

if ! go version 2>/dev/null | grep -q "go1.22"; then
  echo "[2/6] Installing Go ${GO_VERSION}..."
  wget -q "https://go.dev/dl/go${GO_VERSION}.linux-arm64.tar.gz" -O /tmp/go.tar.gz
  sudo rm -rf /usr/local/go
  sudo tar -C /usr/local -xzf /tmp/go.tar.gz
  rm /tmp/go.tar.gz
  grep -qxF 'export PATH=$PATH:/usr/local/go/bin' ~/.bashrc || \
    echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
else
  echo "[2/6] Go already installed: $(go version)"
fi

# ── 3. Build sx1302_hal (lora_pkt_fwd) ───────────────────────────────────────
echo "[3/6] Building sx1302_hal packet forwarder..."
if [ ! -d "$PKT_FWD_DIR" ]; then
  git clone https://github.com/Lora-net/sx1302_hal.git "$PKT_FWD_DIR"
else
  git -C "$PKT_FWD_DIR" pull
fi

make -C "$PKT_FWD_DIR" all

# ── 4. Configure packet forwarder for US915 → localhost:1700 ──────────────────
echo "[4/6] Configuring packet forwarder..."
PKT_FWD_BIN="$PKT_FWD_DIR/packet_forwarder"

# Grab Semtech's official US915 config
cp "$PKT_FWD_DIR/packet_forwarder/global_conf.json.sx1302.US915" \
   "$PKT_FWD_BIN/global_conf.json"

# local_conf overrides: point server to localhost and set SPI/reset
cat > "$PKT_FWD_BIN/local_conf.json" <<EOF
{
  "SX130x_conf": {
    "spidev_path": "${SPI_DEV}",
    "reset_pin": ${RESET_GPIO}
  },
  "gateway_conf": {
    "gateway_ID": "AABBCCDDEE000001",
    "server_address": "127.0.0.1",
    "serv_port_up": ${CHIRPCAT_PORT},
    "serv_port_down": ${CHIRPCAT_PORT},
    "keepalive_interval": 10,
    "stat_interval": 30,
    "push_timeout_ms": 100,
    "forward_crc_valid": true,
    "forward_crc_error": false,
    "forward_crc_disabled": false
  }
}
EOF

# ── 5. Build ChirpCat ─────────────────────────────────────────────────────────
echo "[5/6] Building ChirpCat..."
if [ ! -d "$INSTALL_DIR" ]; then
  git clone https://github.com/ElectronicCats/chripcat.git "$INSTALL_DIR"
else
  git -C "$INSTALL_DIR" pull
fi

mkdir -p "$INSTALL_DIR/bin" "$INSTALL_DIR/data"
cd "$INSTALL_DIR"
go build -o bin/chirpcat ./cmd/chirpcat
echo "Built: $(bin/chirpcat -version 2>/dev/null || echo 'ok')"

# ── 6. Systemd services ───────────────────────────────────────────────────────
echo "[6/6] Installing systemd services..."

# Packet forwarder service
sudo tee /etc/systemd/system/lora-pkt-fwd.service > /dev/null <<EOF
[Unit]
Description=LoRa SX1302 Packet Forwarder
After=network.target
Before=chirpcat.service

[Service]
User=$USER
WorkingDirectory=${PKT_FWD_BIN}
ExecStart=${PKT_FWD_DIR}/packet_forwarder/lora_pkt_fwd
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

# ChirpCat service
sudo tee /etc/systemd/system/chirpcat.service > /dev/null <<EOF
[Unit]
Description=ChirpCat LoRaWAN Detection
After=network.target lora-pkt-fwd.service
Requires=lora-pkt-fwd.service

[Service]
User=$USER
WorkingDirectory=${INSTALL_DIR}
ExecStart=${INSTALL_DIR}/bin/chirpcat -config ${INSTALL_DIR}/configs/chirpcat.yaml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable lora-pkt-fwd chirpcat

echo ""
echo "=== Done ==="
echo ""
echo "Start everything:    sudo systemctl start lora-pkt-fwd chirpcat"
echo "Check forwarder:     sudo systemctl status lora-pkt-fwd"
echo "Check chirpcat:      sudo systemctl status chirpcat"
echo "API:                 http://$(hostname -I | awk '{print $1}'):8080"
echo "UI:                  http://$(hostname -I | awk '{print $1}'):8081"
echo ""
echo "NOTE: If the forwarder fails, check SPI_DEV ($SPI_DEV) and RESET_GPIO ($RESET_GPIO)"
echo "      Edit this script and re-run if needed."
