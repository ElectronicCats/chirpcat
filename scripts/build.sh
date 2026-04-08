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

# Build main binary
echo "Building chirpcat..."
go build -ldflags "${LDFLAGS}" -o bin/chirpcat ./cmd/chirpcat

# Build mock worker
echo "Building chirpcat-worker-mock..."
go build -ldflags "${LDFLAGS}" -o bin/chirpcat-worker-mock ./cmd/chirpcat-worker-mock

echo "Build complete!"
ls -la bin/
