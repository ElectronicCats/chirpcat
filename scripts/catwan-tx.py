#!/usr/bin/env python3
"""
CatWAN USB LoRaWAN packet transmitter for ChirpCat testing.

Generates random LoRaWAN-like packets on a user-defined US915 sub-band
and transmits them via a CatWAN USB Stick's serial AT interface.

Usage:
    python3 catwan-tx.py --port /dev/ttyACM1 --subband 2
    python3 catwan-tx.py --port /dev/ttyACM1 --subband 1 --interval 5 --count 20
    python3 catwan-tx.py --port COM3 --subband 2 --sf 10 --power 14
"""

import argparse
import os
import random
import struct
import sys
import time

try:
    import serial
except ImportError:
    print("pyserial required: pip install pyserial")
    sys.exit(1)

# US915 sub-band definitions: 8 x 125kHz channels per sub-band.
# Sub-band N (1-indexed): channels (N-1)*8 .. (N-1)*8+7
# Channel i frequency: 902.3 + i*0.2 MHz
US915_SUBBANDS = {}
for sb in range(1, 9):
    base = (sb - 1) * 8
    US915_SUBBANDS[sb] = [902300000 + (base + i) * 200000 for i in range(8)]


def make_lorawan_uplink(dev_addr=None, fcnt=None, fport=1, payload=None):
    """Build a fake LoRaWAN UnconfirmedDataUp PHY payload."""
    # MHDR: MType=UnconfirmedDataUp (0b010) | RFU=0 | Major=0
    mhdr = 0x40

    if dev_addr is None:
        dev_addr = random.randint(0x01000000, 0x7FFFFFFF)
    if fcnt is None:
        fcnt = random.randint(0, 0xFFFF)
    if payload is None:
        payload = os.urandom(random.randint(4, 20))

    # FCtrl: ADR=0, ADRACKReq=0, ACK=0, FOptsLen=0
    fctrl = 0x00

    frame = bytearray()
    frame.append(mhdr)
    frame.extend(struct.pack("<I", dev_addr))   # DevAddr (little-endian)
    frame.append(fctrl)                          # FCtrl
    frame.extend(struct.pack("<H", fcnt))        # FCnt (little-endian)
    frame.append(fport)                          # FPort
    frame.extend(payload)                        # FRMPayload
    frame.extend(os.urandom(4))                  # MIC (random, not valid)

    return frame, dev_addr, fcnt


def make_join_request():
    """Build a fake LoRaWAN JoinRequest PHY payload."""
    # MHDR: MType=JoinRequest (0b000) | Major=0
    mhdr = 0x00

    join_eui = os.urandom(8)
    dev_eui = os.urandom(8)
    dev_nonce = os.urandom(2)

    frame = bytearray()
    frame.append(mhdr)
    frame.extend(join_eui)      # JoinEUI
    frame.extend(dev_eui)       # DevEUI
    frame.extend(dev_nonce)     # DevNonce
    frame.extend(os.urandom(4)) # MIC

    return frame, dev_eui.hex(), join_eui.hex()


def send_command(ser, cmd, wait=0.3):
    """Send an AT command and read the response."""
    ser.write((cmd + "\r\n").encode())
    time.sleep(wait)
    resp = ser.read(ser.in_waiting or 1).decode(errors="replace").strip()
    return resp


def configure_radio(ser, freq_hz, sf, bw_khz, power):
    """Configure the CatWAN radio parameters."""
    cmds = [
        f"lora_freq {freq_hz}",
        f"lora_sf {sf}",
        f"lora_bw {bw_khz}",
        "lora_cr 5",
        f"lora_power {power}",
        "lora_syncword public",
        "lora_apply",
    ]
    for cmd in cmds:
        resp = send_command(ser, cmd)
        if resp:
            print(f"  {cmd} -> {resp}")


def main():
    parser = argparse.ArgumentParser(
        description="CatWAN USB LoRaWAN packet transmitter for ChirpCat testing"
    )
    parser.add_argument(
        "--port", "-p", required=True,
        help="Serial port for CatWAN USB stick (e.g. /dev/ttyACM1, COM3)"
    )
    parser.add_argument(
        "--subband", "-s", type=int, required=True, choices=range(1, 9),
        help="US915 sub-band to transmit on (1-8)"
    )
    parser.add_argument(
        "--interval", "-i", type=float, default=2.0,
        help="Seconds between transmissions (default: 2.0)"
    )
    parser.add_argument(
        "--count", "-n", type=int, default=0,
        help="Number of packets to send (0 = infinite, default: 0)"
    )
    parser.add_argument(
        "--sf", type=int, default=7, choices=range(7, 13),
        help="Spreading factor (default: 7)"
    )
    parser.add_argument(
        "--bw", type=int, default=125, choices=[125, 250, 500],
        help="Bandwidth in kHz (default: 125)"
    )
    parser.add_argument(
        "--power", type=int, default=14,
        help="TX power in dBm (default: 14)"
    )
    parser.add_argument(
        "--dev-addr", type=str, default=None,
        help="Fixed DevAddr as hex (e.g. DEADBEEF). Random if not set."
    )
    parser.add_argument(
        "--join", action="store_true",
        help="Send JoinRequest packets instead of data uplinks"
    )
    parser.add_argument(
        "--hop", action="store_true",
        help="Hop across all 8 channels in the sub-band (default: random)"
    )
    parser.add_argument(
        "--baud", type=int, default=115200,
        help="Serial baud rate (default: 115200)"
    )

    args = parser.parse_args()

    channels = US915_SUBBANDS[args.subband]
    dev_addr = int(args.dev_addr, 16) if args.dev_addr else None

    print(f"CatWAN TX — Sub-band {args.subband}")
    print(f"  Channels: {', '.join(f'{f/1e6:.1f}' for f in channels)} MHz")
    print(f"  SF{args.sf} BW{args.bw}kHz Power {args.power}dBm")
    print(f"  Interval: {args.interval}s, Count: {'infinite' if args.count == 0 else args.count}")
    print(f"  Mode: {'JoinRequest' if args.join else 'UnconfirmedDataUp'}")
    print()

    ser = serial.Serial(args.port, args.baud, timeout=1)
    time.sleep(1)
    # Flush any startup output
    ser.read(ser.in_waiting or 1)

    # Show firmware version
    ver = send_command(ser, "fw_version")
    print(f"Firmware: {ver}")
    print()

    sent = 0
    fcnt = 0
    chan_idx = 0

    try:
        while args.count == 0 or sent < args.count:
            # Pick channel
            if args.hop:
                freq = channels[chan_idx % 8]
                chan_idx += 1
            else:
                freq = random.choice(channels)

            # Configure radio for this transmission
            configure_radio(ser, freq, args.sf, args.bw, args.power)

            # Build packet
            if args.join:
                pkt, dev_eui, join_eui = make_join_request()
                desc = f"JoinReq DevEUI={dev_eui[:8]}..."
            else:
                pkt, addr, fc = make_lorawan_uplink(
                    dev_addr=dev_addr, fcnt=fcnt, fport=1
                )
                fcnt = (fc + 1) & 0xFFFF
                desc = f"DataUp DevAddr={addr:08X} FCnt={fc}"

            hex_payload = pkt.hex().upper()

            # Transmit
            resp = send_command(ser, f"radio TX {hex_payload}", wait=0.5)

            sent += 1
            print(f"[{sent}] {freq/1e6:.3f} MHz | {desc} | {len(pkt)}B | {resp}")

            if args.count != 0 and sent >= args.count:
                break

            time.sleep(args.interval)

    except KeyboardInterrupt:
        print(f"\nStopped. Sent {sent} packets.")
    finally:
        ser.close()


if __name__ == "__main__":
    main()
