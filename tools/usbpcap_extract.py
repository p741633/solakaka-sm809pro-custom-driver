#!/usr/bin/env python3
"""Extract the SOLAKAKA SM809 Pro HID traffic from the USBPcap captures.

The captures were taken on a Windows host with USBPcap/Wireshark 5.0.0 and
contain bus traffic from several unrelated devices. This script:

* parses pcapng Enhanced Packet Blocks and the USBPcap pseudo-header,
* finds the 04f3:809e device descriptor in each capture,
* keeps only control SET_REPORT/GET_REPORT traffic for feature report 6 on
  that device, and the pushed input report 4 status records,
* verifies the report-6 checksum and writes a reproducible JSON fixture.

Usage:
    python3 tools/usbpcap_extract.py
    python3 tools/usbpcap_extract.py --dir usbpcap \
        --out internal/sm809pro/testdata/usbpcap.json
"""
from __future__ import annotations

import argparse
import glob
import json
import os
import struct
import sys

TARGET_VID = 0x04F3
TARGET_PID = 0x809E
REPORT6 = 0x06
STATUS_REPORT = 0x04


def parse_pcapng(path):
    """Yield (frame_number, timestamp_ns, usb_packet_bytes) for each EPB."""
    data = open(path, "rb").read()
    off, idx = 0, 0
    while off + 12 <= len(data):
        btype, blen = struct.unpack_from("<II", data, off)
        if blen < 12 or off + blen > len(data):
            break
        body = data[off + 8 : off + blen - 4]
        if btype == 6:  # Enhanced Packet Block
            iface, ts_hi, ts_lo, caplen, _origlen = struct.unpack_from("<IIIII", body, 0)
            idx += 1
            yield idx, (ts_hi << 32) | ts_lo, body[20 : 20 + caplen]
        off += blen


def parse_urb(pkt):
    hlen = struct.unpack_from("<H", pkt, 0)[0]
    status = struct.unpack_from("<I", pkt, 10)[0]
    func = struct.unpack_from("<H", pkt, 14)[0]
    info = pkt[16]
    bus, dev = struct.unpack_from("<HH", pkt, 17)
    ep = pkt[21]
    xfer = pkt[22]
    dlen = struct.unpack_from("<I", pkt, 23)[0]
    return {
        "hlen": hlen,
        "status": status,
        "func": func,
        "info": info,
        "bus": bus,
        "dev": dev,
        "ep": ep,
        "xfer": xfer,
        "dlen": dlen,
        "payload": pkt[hlen : hlen + dlen],
    }


def find_target(frames):
    """Return (device_address, pid) for the 04f3 SM809 descriptor in a capture."""
    for _idx, _ts, pkt in frames:
        u = parse_urb(pkt)
        p = u["payload"]
        for i in range(max(0, len(p) - 17)):
            if p[i] == 0x12 and p[i + 1] == 0x01:
                vid, pid = struct.unpack_from("<HH", p, i + 8)
                if vid == TARGET_VID and pid == TARGET_PID:
                    return u["dev"], pid
    return None, None


def wire_checksum_ok(wire):
    if len(wire) != 32 or wire[0] != REPORT6:
        return False
    before = list(wire[1:4]) + list(wire[5:32])
    return wire[4] == (6 + sum(before)) & 0xFF


def extract(path):
    frames = list(parse_pcapng(path))
    dev, pid = find_target(frames)
    out = {
        "file": os.path.basename(path),
        "targetAddress": dev,
        "targetPID": f"{pid:04x}" if pid is not None else None,
        "sets": [],
        "feature6Reads": [],
        "statusReports": [],
    }
    if dev is None:
        return out
    for idx, _ts, pkt in frames:
        u = parse_urb(pkt)
        if u["dev"] != dev:
            continue
        p = u["payload"]
        if u["xfer"] == 2 and u["func"] == 0x1B and u["dlen"] >= 8:
            bm, req, wv, wi, wl = struct.unpack("<BBHHH", p[:8])
            if bm == 0x21 and req == 0x09 and wv == 0x0306 and wi == 1:
                data = p[8 : 8 + wl]
                out["sets"].append(
                    {"frame": idx, "wire": data.hex(), "checksumOK": wire_checksum_ok(data)}
                )
        elif u["xfer"] == 2 and u["func"] == 0x08 and (u["info"] & 1) and p:
            # Control-IN completion. Report 6 reads are the firmware ACKs.
            if len(p) >= 2 and p[0] == REPORT6:
                out["feature6Reads"].append({"frame": idx, "data": p.hex()})
        elif (
            u["xfer"] == 1
            and u["ep"] == 0x82
            and (u["info"] & 1)
            and p
            and p[0] == STATUS_REPORT
        ):
            out["statusReports"].append({"frame": idx, "data": p.hex()})
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    here = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    ap.add_argument("--dir", default=os.path.join(here, "usbpcap"))
    ap.add_argument(
        "--out",
        default=os.path.join(here, "internal/sm809pro/testdata/usbpcap.json"),
    )
    args = ap.parse_args()
    captures = []
    for path in sorted(glob.glob(os.path.join(args.dir, "*.pcapng"))):
        captures.append(extract(path))
    doc = {
        "source": "Windows USBPcap captures supplied with the project",
        "target": {"vid": f"{TARGET_VID:04x}", "pid": f"{TARGET_PID:04x}"},
        "captureCount": len(captures),
        "captures": captures,
    }
    with open(args.out, "w") as f:
        json.dump(doc, f, indent=1)
        f.write("\n")
    sets = sum(len(c["sets"]) for c in captures)
    bad = sum(1 for c in captures for s in c["sets"] if not s["checksumOK"])
    print(f"captures: {len(captures)}  report-6 sets: {sets}  bad checksums: {bad}")
    print(f"wrote {args.out}")
    if bad:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
