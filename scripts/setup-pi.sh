#!/bin/bash
# Run from inside the repo: cd ~/chripcat && bash scripts/setup-pi.sh
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
INSTALL_DIR="$(dirname "$SCRIPT_DIR")"
PKT_FWD_DIR="$HOME/sx1302_hal"
SPI_DEV="/dev/spidev0.0"
RESET_GPIO=17

echo "=== ChirpCat WisGate Setup (US915) ==="
echo "Repo: $INSTALL_DIR"

# ── 1. System dependencies ───────────────────────────────────────────────────
echo "[1/5] Installing system dependencies..."
sudo apt-get update -q
sudo apt-get install -y gcc make libusb-1.0-0-dev pkg-config libzmq3-dev wget

# ── 2. Go ────────────────────────────────────────────────────────────────────
GO_VERSION="1.22.4"
export PATH=$PATH:/usr/local/go/bin

if ! go version 2>/dev/null | grep -q "go1.22"; then
  echo "[2/5] Installing Go ${GO_VERSION}..."
  wget -q "https://go.dev/dl/go${GO_VERSION}.linux-arm64.tar.gz" -O /tmp/go.tar.gz
  sudo rm -rf /usr/local/go
  sudo tar -C /usr/local -xzf /tmp/go.tar.gz
  rm /tmp/go.tar.gz
  grep -qxF 'export PATH=$PATH:/usr/local/go/bin' ~/.bashrc || \
    echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
else
  echo "[2/5] Go already installed: $(go version)"
fi

# ── 3. Build sx1302_hal packet forwarder ─────────────────────────────────────
echo "[3/5] Building sx1302_hal packet forwarder..."
if [ ! -d "$PKT_FWD_DIR" ]; then
  git clone https://github.com/Lora-net/sx1302_hal.git "$PKT_FWD_DIR"
fi
make -C "$PKT_FWD_DIR" all

# Configure US915 sub-band 2 (903.9–905.3 MHz) → localhost
PKT_FWD_BIN="$PKT_FWD_DIR/packet_forwarder"

cat > "$PKT_FWD_BIN/global_conf.json" <<'GLOBALCONF'
{
  "SX130x_conf": {
    "lorawan_public": true,
    "clksrc": 0,
    "antenna_gain": 0,
    "radio_0": {
      "enable": true,
      "type": "SX1250",
      "freq": 904300000,
      "rssi_offset": -215.4,
      "rssi_tcomp": {"coeff_a": 0, "coeff_b": 0, "coeff_c": 20.41, "coeff_d": 2162.56, "coeff_e": 0},
      "tx_enable": true,
      "tx_freq_min": 923000000,
      "tx_freq_max": 928000000
    },
    "radio_1": {
      "enable": true,
      "type": "SX1250",
      "freq": 905000000,
      "rssi_offset": -215.4,
      "rssi_tcomp": {"coeff_a": 0, "coeff_b": 0, "coeff_c": 20.41, "coeff_d": 2162.56, "coeff_e": 0},
      "tx_enable": false
    },
    "chan_multiSF_0": {"enable": true, "radio": 0, "if": -400000},
    "chan_multiSF_1": {"enable": true, "radio": 0, "if": -200000},
    "chan_multiSF_2": {"enable": true, "radio": 0, "if":       0},
    "chan_multiSF_3": {"enable": true, "radio": 0, "if":  200000},
    "chan_multiSF_4": {"enable": true, "radio": 1, "if": -300000},
    "chan_multiSF_5": {"enable": true, "radio": 1, "if": -100000},
    "chan_multiSF_6": {"enable": true, "radio": 1, "if":  100000},
    "chan_multiSF_7": {"enable": true, "radio": 1, "if":  300000},
    "chan_Lora_std":  {"enable": true, "radio": 0, "if": 300000, "bandwidth": 500000, "spread_factor": 8, "implicit_hdr": false, "implicit_payload_length": 17, "implicit_crc_en": false, "implicit_coderate": 1},
    "chan_FSK":       {"enable": false}
  }
}
GLOBALCONF

cat > "$PKT_FWD_BIN/local_conf.json" <<EOF
{
  "SX130x_conf": {
    "spidev_path": "${SPI_DEV}",
    "reset_pin": ${RESET_GPIO}
  },
  "gateway_conf": {
    "gateway_ID": "AABBCCDDEE000001",
    "server_address": "127.0.0.1",
    "serv_port_up": 1700,
    "serv_port_down": 1700,
    "keepalive_interval": 10,
    "stat_interval": 30,
    "push_timeout_ms": 100,
    "forward_crc_valid": true,
    "forward_crc_error": false,
    "forward_crc_disabled": false
  }
}
EOF

# ── 4. Build ChirpCat ───────────────────────────────────────────────────────
echo "[4/5] Building ChirpCat..."
mkdir -p "$INSTALL_DIR/bin" "$INSTALL_DIR/data"
cd "$INSTALL_DIR"
go build -o bin/chirpcat ./cmd/chirpcat
echo "Built: bin/chirpcat"

# ── 5. Systemd services ─────────────────────────────────────────────────────
echo "[5/5] Installing systemd services..."

sudo tee /etc/systemd/system/lora-pkt-fwd.service > /dev/null <<EOF
[Unit]
Description=LoRa SX1302 Packet Forwarder
After=network.target

[Service]
User=$USER
WorkingDirectory=${PKT_FWD_BIN}
ExecStart=${PKT_FWD_BIN}/lora_pkt_fwd
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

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
echo "Start:  sudo systemctl start lora-pkt-fwd chirpcat"
echo "API:    http://$(hostname -I | awk '{print $1}'):8080"
echo "UI:     http://$(hostname -I | awk '{print $1}'):8081"
