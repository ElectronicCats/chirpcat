# ChirpCat

LoRa/LoRaWAN discovery, classification, and orchestration. Real hardware only.

## Location

`/home/wero1414/.openclaw/workspace/chirpcat`

## Build

```bash
cd chirpcat
./scripts/build.sh
`` echo "Build successful"
        echo "Binaries:"
        ls -la bin/
        echo "  chirpcat"
        echo "  chirpcat-worker-mock (removed)"
        echo "  -config configs/chirpcat.yaml"
        echo ""
        echo "Quick start:"
        echo "  ./bin/chirpcat -version"
        echo "  ./bin/chirpcat -config configs/chirpcat.yaml"
        echo ""
        echo "API at http://localhost:8080"
        echo "UI:  http://localhost:8081"
    } else
        echo "Build failed: $?"
    fi
}

echo "Project complete. Build successful with real hardware backends."
    echo "Run: ./bin/chirpcat -config configs/chirpcat.yaml"
