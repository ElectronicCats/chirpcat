#!/bin/bash
# Bring up the RAK2247 (SX1301, slot mPCIe2) and run util_pkt_logger.
# Measured-good parameters (verified on the RAK7391, 2026-08-25):
#   - SPI: /dev/spidev0.1   reset: GPIO6 (NEVER GPIO17 = RAK5146 slot 1)
#   - clksrc=1 (radio B). clksrc=0 fails to start.
#   - Reset: settle low, assert HIGH 500ms, release low 200ms, settle 1s.
#   - lgw_start calibration is INTERMITTENT (~1 in 3). Retry on failure -
#     the stock Semtech packet forwarder does the same. SPI itself is healthy
#     (test_loragw_reg reads VERSION reg = 0x67 every time).
# Run ON THE PI. Safe to run while chirpcat/RAK5146 is active (separate bus+GPIO).
set -e
HAL_DIR=~/chripcat/third_party/lora_gateway
DUR=${1:-40}

reset_sx1301() {
    pkill gpioset 2>/dev/null || true; sleep 0.2
    gpioset -m time -u 100000 gpiochip0 6=0
    gpioset -m time -u 500000 gpiochip0 6=1
    gpioset -m time -u 200000 gpiochip0 6=0
    gpioset -m signal gpiochip0 6=0 & HOLD=$!
    sleep 1
}

cd "$HAL_DIR/util_pkt_logger"
for t in $(seq 1 25); do
    reset_sx1301
    timeout "$DUR" ./util_pkt_logger > /tmp/rak2247_rx.txt 2>&1 &
    PL=$!; sleep 3
    if grep -q "packet can now be received" /tmp/rak2247_rx.txt; then
        echo "RAK2247 concentrator started (attempt $t), logging ${DUR}s..."
        wait $PL; kill $HOLD 2>/dev/null || true
        grep -iE "recorded" /tmp/rak2247_rx.txt | tail -1
        exit 0
    fi
    kill $PL $HOLD 2>/dev/null || true
    echo "start attempt $t failed (calibration), retrying..."
done
echo "ERROR: RAK2247 failed to start after 25 attempts" >&2
exit 1
