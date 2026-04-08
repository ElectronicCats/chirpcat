#!/bin/bash
# Development run script for ChirpCat

set -e

# Default to mock backend
export CHIRPCAT_GATEWAY_BACKEND=${CHIRPCAT_GATEWAY_BACKEND:-"mock"}

echo "Starting ChirpCat in development mode..."
echo "Backend: ${CHIRPCAT_GATEWAY_BACKEND}"

# Create data directory
mkdir -p data

# Run with development config
./bin/chirpcat -config configs/chirpcat.yaml "$@"
