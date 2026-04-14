#!/bin/bash
# ChirpCat setup for WisGate Connect (RAK7391)
# Run from inside the repo: cd ~/chirpcat && bash scripts/setup-pi.sh
#
# Supports two modes:
#   HAL=1  - Direct radio control via SX1303 HAL (recommended for sweep)
#   HAL=0  - Semtech UDP mode, relies on Docker packet forwarder (default)
#
# Prerequisites:
#   - RAK7391 running rakpios
#   - This repo cloned to the Pi
set -e

HAL="${HAL:-0}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
INSTALL_DIR="$(dirname "$SCRIPT_DIR")"

echo "=== ChirpCat Setup for WisGate Connect ==="
echo "Repo: $INSTALL_DIR"
echo "Mode: $([ "$HAL" = "1" ] && echo "Direct HAL (SX1303)" || echo "Semtech UDP")"

# ── 1. System dependencies ──────────────────────────────────────────────────
echo "[1/4] Installing system dependencies..."
sudo apt-get update -q
sudo apt-get install -y gcc make pkg-config

# ── 2. Go ────────────────────────────────────────────────────────────────────
GO_VERSION="1.22.4"
export PATH=$PATH:/usr/local/go/bin

if ! go version 2>/dev/null | grep -q "go1.22"; then
  echo "[2/4] Installing Go ${GO_VERSION}..."
  wget -q "https://go.dev/dl/go${GO_VERSION}.linux-arm64.tar.gz" -O /tmp/go.tar.gz
  sudo rm -rf /usr/local/go
  sudo tar -C /usr/local -xzf /tmp/go.tar.gz
  rm /tmp/go.tar.gz
  grep -qxF 'export PATH=$PATH:/usr/local/go/bin' ~/.bashrc || \
    echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
else
  echo "[2/4] Go already installed: $(go version)"
fi

# ── 3. Build libloragw (HAL mode only) ─────────────────────────────────────
if [ "$HAL" = "1" ]; then
  echo "[3/4] Building libloragw (SX1302/SX1303 HAL)..."
  bash "$SCRIPT_DIR/build-libloragw.sh"

  # Stop the Docker packet forwarder — it conflicts with direct HAL access.
  # These commands can hang, so use timeout and run non-interactively.
  echo "Stopping Docker packet forwarder (if running)..."
  if command -v docker &>/dev/null; then
    docker stop lora-pktfwd 2>/dev/null || true
    docker rm lora-pktfwd 2>/dev/null || true
  fi
  echo "  (If a LoRa container is still running, stop it manually: docker stop <name>)"

  # udev rule for RAK5146 USB — ensures /dev/ttyACM0 is accessible
  if [ ! -f /etc/udev/rules.d/99-rak5146.rules ]; then
    echo "Installing udev rule for RAK5146 USB..."
    sudo tee /etc/udev/rules.d/99-rak5146.rules > /dev/null <<'UDEV'
# RAK5146 USB concentrator (STM32 USB-SPI bridge)
SUBSYSTEM=="tty", ATTRS{idVendor}=="0483", ATTRS{idProduct}=="5740", MODE="0666", SYMLINK+="rak5146"
UDEV
    sudo udevadm control --reload-rules
    sudo udevadm trigger
  fi
else
  echo "[3/4] Skipping libloragw (UDP mode)"
  echo "NOTE: The LoRa packet forwarder must be running via rakpios-cli."
fi

# ── 4. Build ChirpCat ───────────────────────────────────────────────────────
echo "[4/4] Building ChirpCat..."
mkdir -p "$INSTALL_DIR/bin" "$INSTALL_DIR/data"
# Ensure the current user owns these directories (they may have been
# created by root via sudo or systemd in a previous run)
chown "$USER:$(id -gn)" "$INSTALL_DIR/bin" "$INSTALL_DIR/data" 2>/dev/null || \
  sudo chown "$USER:$(id -gn)" "$INSTALL_DIR/bin" "$INSTALL_DIR/data"
cd "$INSTALL_DIR"

# Clean up any stale vendor/ directory (sx1302_hal used to live there)
if [ -d "$INSTALL_DIR/vendor/sx1302_hal" ]; then
  rm -rf "$INSTALL_DIR/vendor/sx1302_hal"
fi
# Remove vendor/ entirely if empty — prevents Go from expecting module vendoring
if [ -d "$INSTALL_DIR/vendor" ] && [ -z "$(ls -A "$INSTALL_DIR/vendor")" ]; then
  rmdir "$INSTALL_DIR/vendor"
fi

if [ "$HAL" = "1" ]; then
  CGO_ENABLED=1 go build -tags semtechhal -o bin/chirpcat ./cmd/chirpcat
  CONFIG_BACKEND="semtech-hal"
else
  go build -o bin/chirpcat ./cmd/chirpcat
  CONFIG_BACKEND="semtech-udp"
fi
echo "Built: bin/chirpcat"

# ── 5. Generate runtime config if not present ──────────────────────────────
RUNTIME_CONFIG="${INSTALL_DIR}/data/chirpcat.yaml"
if [ ! -f "$RUNTIME_CONFIG" ]; then
  echo "Generating runtime config at $RUNTIME_CONFIG..."
  sed "s/backend: \"semtech-udp\"/backend: \"${CONFIG_BACKEND}\"/" \
    "$INSTALL_DIR/configs/chirpcat.yaml" > "$RUNTIME_CONFIG"
fi

# ── 6. Systemd service ──────────────────────────────────────────────────────
echo "Installing ChirpCat systemd service..."

sudo tee /etc/systemd/system/chirpcat.service > /dev/null <<EOF
[Unit]
Description=ChirpCat LoRaWAN Security Auditor
After=network.target

[Service]
User=$USER
WorkingDirectory=${INSTALL_DIR}
ExecStart=${INSTALL_DIR}/bin/chirpcat -config ${RUNTIME_CONFIG}
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable chirpcat

echo ""
echo "=== Done ==="
echo ""
if [ "$HAL" = "1" ]; then
  echo "Mode: Direct HAL (SX1303 via USB)"
  echo "  - Docker packet forwarder has been stopped and disabled"
  echo "  - Concentrator will be accessed directly at /dev/ttyACM0"
  echo "  - Frequency sweep is enabled by default (all 8 US915 sub-bands)"
else
  echo "Mode: Semtech UDP"
  echo "  - Ensure the Docker packet forwarder is running: rakpios-cli status"
fi
echo ""
echo "Config:  $RUNTIME_CONFIG"
echo "Start:   sudo systemctl start chirpcat"
echo "Logs:    journalctl -u chirpcat -f"
echo "API:     http://$(hostname -I | awk '{print $1}'):8080"
echo "UI:      http://$(hostname -I | awk '{print $1}'):8081"
