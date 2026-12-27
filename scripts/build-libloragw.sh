#!/bin/bash
# Fetch and build libloragw (SX1302/SX1303 HAL) as a static library.
# Run from the repo root: bash scripts/build-libloragw.sh
#
# This places the built library in third_party/sx1302_hal/libloragw/ so the
# CGo LDFLAGS in cgo.go can find it.
#
# Prerequisites: gcc, make (apt-get install gcc make)
set -e

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
HAL_DIR="${REPO_ROOT}/third_party/sx1302_hal"
HAL_REPO="https://github.com/Lora-net/sx1302_hal.git"
HAL_TAG="V2.1.0"

echo "=== Building libloragw ==="

# ── 1. Clone or update sx1302_hal ─────────────────────────────────────────
if [ -d "${HAL_DIR}" ]; then
    echo "sx1302_hal already present in third_party/"
else
    echo "Cloning sx1302_hal ${HAL_TAG}..."
    mkdir -p "$(dirname "${HAL_DIR}")"
    git clone --depth 1 --branch "${HAL_TAG}" "${HAL_REPO}" "${HAL_DIR}"
fi

cd "${HAL_DIR}"
git checkout "${HAL_TAG}" 2>/dev/null || true

# -- 1b. Apply chirpcat's patches (skipped when already applied) -----------
for p in "${REPO_ROOT}"/scripts/patches/sx1302_hal-*.patch; do
    [ -f "$p" ] || continue
    if patch -p1 -R -s -f --dry-run < "$p" >/dev/null 2>&1; then
        echo "Patch already applied: $(basename "$p")"
    else
        echo "Applying patch: $(basename "$p")"
        patch -p1 < "$p"
    fi
done

# ── 2. Build libtools (tinymt32, required by libloragw) ──────────────────
echo "Building libtools..."
cd "${HAL_DIR}/libtools"
make

# ── 3. Build libloragw ───────────────────────────────────────────────────
echo "Building libloragw..."
cd "${HAL_DIR}/libloragw"
make

# ── 4. Verify the static library was produced ─────────────────────────────
if [ ! -f "${HAL_DIR}/libloragw/libloragw.a" ]; then
    echo "ERROR: libloragw.a was not produced!" >&2
    exit 1
fi

if [ ! -f "${HAL_DIR}/libtools/libtinymt32.a" ]; then
    echo "ERROR: libtinymt32.a was not produced!" >&2
    exit 1
fi

echo ""
echo "=== libloragw built ==="
echo "Static library: ${HAL_DIR}/libloragw/libloragw.a"
echo "Headers:        ${HAL_DIR}/libloragw/inc/"
echo ""
echo "To build ChirpCat with HAL support:"
echo "  CGO_ENABLED=1 go build -tags semtechhal -o bin/chirpcat ./cmd/chirpcat"
