#!/bin/bash
# Fetch and build libloragw (SX1302/SX1303 HAL) as a static library.
# Run from the repo root: bash scripts/build-libloragw.sh
#
# This places the built library in vendor/sx1302_hal/libloragw/ so the
# CGo LDFLAGS in cgo.go can find it.
#
# Prerequisites: gcc, make (apt-get install gcc make)
set -e

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VENDOR_DIR="${REPO_ROOT}/third_party/sx1302_hal"
HAL_REPO="https://github.com/Lora-net/sx1302_hal.git"
HAL_TAG="V2.1.0"

echo "=== Building libloragw ==="

# ── 1. Clone or update sx1302_hal ─────────────────────────────────────────
if [ -d "${VENDOR_DIR}" ]; then
    echo "sx1302_hal already present in vendor/"
    cd "${VENDOR_DIR}"
    git fetch --tags 2>/dev/null || true
else
    echo "Cloning sx1302_hal ${HAL_TAG}..."
    mkdir -p "$(dirname "${VENDOR_DIR}")"
    git clone --depth 1 --branch "${HAL_TAG}" "${HAL_REPO}" "${VENDOR_DIR}"
    cd "${VENDOR_DIR}"
fi

git checkout "${HAL_TAG}" 2>/dev/null || true

# ── 2. Build libtools (tinymt32, required by libloragw) ──────────────────
echo "Building libtools..."
cd "${VENDOR_DIR}/libtools"
make clean 2>/dev/null || true
make

# ── 3. Build libloragw ───────────────────────────────────────────────────
echo "Building libloragw..."
cd "${VENDOR_DIR}/libloragw"
make clean 2>/dev/null || true
make

echo ""
echo "=== libloragw built ==="
echo "Static library: ${VENDOR_DIR}/libloragw/libloragw.a"
echo "Headers:        ${VENDOR_DIR}/libloragw/inc/"
echo ""
echo "To build ChirpCat with HAL support:"
echo "  CGO_ENABLED=1 go build -tags semtechhal -o bin/chirpcat ./cmd/chirpcat"
