# RAK2247 (SX1301) Direct-HAL Downlink Capture - Design Notes

Goal: use the RAK2247 in slot mPCIe2 (/dev/spidev0.1) as a passive receiver for
LoRaWAN downlinks in the RX1/RX2 windows, driven directly through a forked
Semtech lora_gateway HAL (no packet forwarder). Path A: patch the SX1301 RX
polarity so it demodulates inverted-IQ downlink signals.

All facts below are verified from source, not from model memory.

## Verified constraints (Lora-net/lora_gateway v5, loragw_hal.h)

- LGW_RF_CHAIN_NB = 2 (two SX1257 radios), LGW_MULTI_NB = 8 (8-channel multi-SF),
  LGW_IF_CHAIN_NB = 10.
- No runtime frequency change: lgw_rxrf_setconf() must be called before
  lgw_start(); there is NO API to move a radio center while running. Moving
  frequency requires lgw_stop() -> reconfigure -> lgw_start(), and lgw_start()
  reloads cal/arbiter/AGC firmware. => per-uplink retuning cannot hit the 1 s
  RX1 window. Strategy is STATIC parking on downlink frequencies instead.
- RX struct lgw_pkt_rx_s has no IQ-inversion field; only TX (lgw_pkt_tx_s) has
  invert_pol "for orthogonal downlinks". The stock HAL RXes uplink polarity
  only. To hear downlinks we must flip the modem RX polarity at register level.

## Verified RX-polarity registers (Lora-net/lora_gateway loragw_reg.c)

- CHIRP_INVERT_RX        page 0, addr 89, bit 1, reset value 1  (8-ch multi-SF RX)
- MBWSSF_RX_CHIRP_INVERT page 1, addr 58, bit 3, reset value 1  (LoRa service modem RX)
- Supporting: RX_INVERT_IQ, MODEM_INVERT_IQ, MBWSSF_MODEM_INVERT_IQ.

These are modem config registers (not firmware). Hypothesis to test on hardware:
they can be toggled live with lgw_reg_w() after lgw_start(), without a restart.
The uplink-vs-downlink meaning of value 0/1 must be mapped EMPIRICALLY (test 2).

## Verified US915 uplink RF plan (RAK rak_common_for_gateway, rak2247_spi, us_902_928)

Saved verbatim at internal/gateway/rak2247sx1301/config/global_conf.us915_uplink.json
- radio_0 center 904.300 MHz, radio_1 center 905.000 MHz (this is UPLINK sub-band 0)
- IF offsets: multiSF 0-3 on radio_0 at -400/-200/0/+200 kHz; 4-7 on radio_1 at
  -300/-100/+100/+300 kHz. => each radio usable span ~+/-400 kHz (~0.8-1 MHz).

## Downlink target plan (US915 Regional Parameters - VERIFY against RP2 before coding)

- RX2 fixed: 923.3 MHz, SF12/BW500. Universal fallback; catches any downlink a
  node misses on RX1. Always cover this.
- RX1 downlink channels: 923.3 + 0.6*n MHz, n=0..7 -> 923.3..927.5 (span 4.2 MHz),
  DR/SF derived from the uplink DR.
- Coverage math: 2 radios * ~0.8 MHz each cannot span 4.2 MHz. Static parking
  covers RX2 plus ~3 adjacent RX1 channels. Remaining channels need a retune
  (costly) or are out of scope. Recommended park:
    radio_0 ~ 923.700 MHz  -> covers 923.3 (if -400k) + 923.9/924.1
    radio_1 ~ 925.100 MHz  -> covers 924.5..925.7 cluster
  (Exact centers to finalize after test 2.)

## Safety (reset GPIO)

- RAK2247 (slot 2) reset = GPIO6. RAK5146 (slot 1) reset = GPIO17.
- All SX1301 tooling MUST pin SX1301_RESET_BCM_PIN=6 so it never disturbs the
  running RAK5146. Never pulse GPIO17 from RAK2247 code.
- Worst case of a bad register write: garbled modem config; recovery is
  lgw_stop/lgw_start or reset_lgw.sh on GPIO6. Volatile only; nothing persistent.

## Build isolation

- lora_gateway and sx1302_hal BOTH produce libloragw. They must be built and
  linked separately (distinct install prefix / static link) so symbols never
  collide with the existing semtechhal backend.

## Implementation steps

1. Build lora_gateway v5.0.1 on the Pi against /dev/spidev0.1, reset GPIO6.
2. Polarity probe: TX a known inverted-IQ downlink from the CatWAN stick; sweep
   CHIRP_INVERT_RX in {0,1} and record which value receives it, and whether the
   toggle works live (no lgw_start). This measured value drives the backend.
3. New tag-gated backend internal/gateway/rak2247sx1301/ (tag sx1301hal + stub),
   implementing gateway.Backend, radios parked per the plan above, polarity set
   to the measured value. Register it in buildBackend and add to gateway.backends.

## Hardware bringup - MEASURED on the RAK7391 (2026-08-25)

Verified on the actual board, not theory:
- lora_gateway v5.0.1 built with SPI_DEV_PATH patched to /dev/spidev0.1.
  (tag is lowercase v5.0.1; V5.0.1 does not exist.)
- SPI healthy: libloragw/test_loragw_reg reads register 2 = 0x67 (SX1301
  VERSION signature) every time. Reset and SPI are never the failure.
- Concentrator STARTS with clksrc=1 (radio B). clksrc=0 => "Impossible to
  start concentrator". RAK2247 clock is on radio_1/B.
- Reset that works: GPIO6, settle low, assert HIGH 500ms, release low 200ms,
  then settle ~1s before lgw_start. Short pulses (100-200ms) start only
  intermittently.
- lgw_start RF calibration is intermittent (~1 success in 3) even with a good
  reset. MUST retry lgw_start on failure - the stock packet forwarder does the
  same. util_pkt_logger came up on attempt 3 and ran a full capture.
- Reproduce with scripts/rak2247-rx.sh (reset + start-retry + logging).
- RAK5146 (slot 1) never disturbed: it is USB (ttyACM0) reset via its STM32,
  and its GPIO17 stayed "unused input" throughout. GPIO6 only touches slot 2.
- Ambient capture recorded 0 packets: environment is quiet on US915 sub-band 2
  (radio centers 904.3/905.0). Not a radio fault - RX path armed ("packet can
  now be received"). Confirm end-to-end RX with a controlled TX when available.

### Go backend implications (step 3)
- The rak2247sx1301 backend MUST retry lgw_start (loop, ~10 attempts) - a single
  call will often fail calibration. Set clksrc=1. Do the GPIO6 reset (500ms/1s)
  before each start attempt. Never drive GPIO17.
- No inverted-IQ transmitter was confirmed on the Pi (both CH340 ttyUSB devices
  did not answer the CatWAN AT protocol; catwan-tx.py has no IQ-invert option).
  The CHIRP_INVERT_RX downlink-polarity mapping still needs an inverted-IQ TX
  source and remains the open item before downlink capture is proven.

### Calibration retry count (re-measured 2026-08-25, second session)
lgw_start success is variable: observed on tries 3, 5, and 14 across separate
runs; 10 retries was sometimes insufficient. scripts/rak2247-rx.sh now retries
up to 25 times. SPI/VERSION (0x67) reads clean every attempt - only the RF
calibration is marginal, not the bus. The Go backend must retry lgw_start
generously (>=25) before declaring the radio dead.
