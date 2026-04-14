#!/bin/bash
# Build script for ChirpCat

set -e

VERSION=${VERSION:-"1.0.0"}
BUILD_DATE=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")

LDFLAGS="-X main.Version=${VERSION} \
         -X main.BuildDate=${BUILD_DATE} \
         -X main.GitCommit=${GIT_COMMIT}"

echo "Building ChirpCat ${VERSION} (commit: ${GIT_COMMIT})"

# Build with or without direct HAL support
TAGS=""
if [ "${HAL:-0}" = "1" ]; then
    TAGS="-tags semtechhal"
    echo "Building with SX1302/SX1303 HAL support (CGO required)..."
    export CGO_ENABLED=1
else
    echo "Building without HAL (UDP packet forwarder mode)..."
fi

mkdir -p bin
go build ${TAGS} -ldflags "${LDFLAGS}" -o bin/chirpcat ./cmd/chirpcat

echo "Build complete!"
ls -la bin/
