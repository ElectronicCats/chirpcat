#!/bin/bash
# Run tests for ChirpCat

set -e

echo "Running tests..."

# Unit tests
go test -v ./internal/...

# Integration tests (if available)
if [ -d "./tests/integration" ]; then
    echo "Running integration tests..."
    go test -v -tags=integration ./tests/integration/...
fi

echo "All tests passed!"
