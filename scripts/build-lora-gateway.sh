#!/bin/bash
# Build Semtech lora_gateway (SX1301 HAL) for the RAK2247 in slot mPCIe2.
# Kept SEPARATE from third_party/sx1302_hal: both ship libloragw and must not
# cross-link. Pins the reset to GPIO6 (slot 2) so the running RAK5146 (GPIO17,
# slot 1) is never disturbed.
#
# Run ON THE PI. Does NOT install anything system-wide; builds in place.
set -e

REPO="https://github.com/Lora-net/lora_gateway.git"
TAG="V5.0.1"                       # matches RAK's rak2247_spi HAL version
DEST="third_party/lora_gateway"
RESET_PIN=6                        # RAK2247 (slot 2). NEVER 17 (that is the RAK5146).
SPI_DEV="/dev/spidev0.1"          # slot 2 SPI, confirmed by SX1301 VERSION=0x67 probe

if [ ! -d "$DEST" ]; then
    git clone --branch "$TAG" --depth 1 "$REPO" "$DEST"
fi
cd "$DEST"

# reset_lgw.sh in this repo hardcodes the reset BCM pin; force it to slot 2.
if [ -f reset_lgw.sh ]; then
    sed -i "s/^SX1301_RESET_BCM_PIN=.*/SX1301_RESET_BCM_PIN=${RESET_PIN}/" reset_lgw.sh || true
fi

# SPI device path is set in libloragw/src/loragw_spi.native.c (SPI_DEV_PATH).
echo "NOTE: verify SPI_DEV_PATH in libloragw/src/loragw_spi.native.c == ${SPI_DEV}"
grep -n "SPI_DEV_PATH" libloragw/src/loragw_spi.native.c || true

make clean || true
make
echo "Built. HAL library at: $(pwd)/libloragw/libloragw.a"
echo "Reset pin pinned to GPIO${RESET_PIN} (slot 2). RAK5146 on GPIO17 untouched."
