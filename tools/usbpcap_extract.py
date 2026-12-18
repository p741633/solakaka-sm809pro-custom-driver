#!/usr/bin/env python3
"""Extract the SOLAKAKA SM809 Pro HID traffic from the USBPcap captures.

The captures were taken on a Windows host with USBPcap/Wireshark 5.0.0 and
contain bus traffic from several unrelated devices. This script:

* parses pcapng Enhanced Packet Blocks and the USBPcap pseudo-header,
* finds the wired 04f3:809e or 2.4 GHz 04f3:809f device descriptor in each
  capture (both use USB HID),
* keeps control SET_REPORT/GET_REPORT traffic for feature report 6 on that
  device, the pushed input report 4 status records, and a per-endpoint /
  per-report-ID summary of every interrupt-IN report,
* records any other HID class/vendor control request on the target so the
  tests can prove the receiver has no separate initialization or handshake,
* verifies the report-6 checksum and writes a reproducible JSON fixture.

Captures 00-66 and 72-73 contain the wired mouse (04f3:809e). Captures 67-71
contain the 2.4 GHz receiver (04f3:809f), whose vendor interface uses the same
feature-report-6 envelope and input-report-4 status as the wired mouse.
Captures 70-71 (receiver) and 72-73 (wired) are the vendor application's LOD
2mm<->1mm changes; their command-5 payload is one value byte with 0xFF
padding, and the checksum at wire offset 4 must not be mistaken for a second
payload byte. The wired LOD captures contain no input-report-4 status, so the
LOD write is confirmed by its SET_REPORT and GET_REPORT(6) acknowledgement, not
by a status field.
The extractor records the identity, the captured USB descriptors and all
interrupt-IN report IDs so the tests can check the target identity and that no
capture contains an unreported LOD response.

LOD height is not implemented or exposed by this application. The command-5
traffic in these files is retained as historical vendor-application evidence;
no production encoder, decoder, command group or UI path consumes it.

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
# PIDs observed in the supplied USB captures and their connection modes.
TARGETS = {
    0x809E: "wired",
    0x809F: "wireless24",
}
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
    """Return (dev, pid, device_descriptor) for a supported SM809 in a capture."""
    for _idx, _ts, pkt in frames:
        u = parse_urb(pkt)
        p = u["payload"]
        if u["xfer"] != 2 or u["func"] != 0x08 or not (u["info"] & 1):
            continue
        if len(p) != 18 or p[0] != 0x12 or p[1] != 0x01:
            continue
        vid, pid = struct.unpack_from("<HH", p, 8)
        if vid == TARGET_VID and pid in TARGETS:
            return u["dev"], pid, p
    return None, None, None


def find_configuration(frames, dev):
    """Return the first configuration descriptor read from the target device."""
    for _idx, _ts, pkt in frames:
        u = parse_urb(pkt)
        p = u["payload"]
        if u["dev"] != dev:
            continue
        if u["xfer"] != 2 or u["func"] != 0x08 or not (u["info"] & 1):
            continue
        if len(p) >= 9 and p[0] == 0x09 and p[1] == 0x02:
            return p
    return b""


def wire_checksum_ok(wire):
    if len(wire) != 32 or wire[0] != REPORT6:
        return False
    before = list(wire[1:4]) + list(wire[5:32])
    return wire[4] == (6 + sum(before)) & 0xFF


def extract(path):
    frames = list(parse_pcapng(path))
    dev, pid, device_desc = find_target(frames)
    config_desc = find_configuration(frames, dev) if dev is not None else b""
    out = {
        "file": os.path.basename(path),
        "targetAddress": dev,
        "targetPID": f"{pid:04x}" if pid is not None else None,
        "targetMode": TARGETS.get(pid) if pid is not None else None,
        "targetDeviceDescriptor": device_desc.hex() if device_desc else "",
        "targetConfigurationDescriptor": config_desc.hex() if config_desc else "",
        "sets": [],
        "feature6Reads": [],
        "statusReports": [],
        "interruptInputs": [],
        "otherClassVendorRequests": [],
    }
    if dev is None:
        return out
    inputs = {}
    for idx, _ts, pkt in frames:
        u = parse_urb(pkt)
        if u["dev"] != dev:
            continue
        p = u["payload"]
        if u["xfer"] == 2 and u["func"] == 0x1B and (u["info"] & 1) == 0 and u["dlen"] >= 8:
            bm, req, wv, wi, wl = struct.unpack("<BBHHH", p[:8])
            if bm == 0x21 and req == 0x09 and wv == 0x0306 and wi == 1:
                data = p[8 : 8 + wl]
                out["sets"].append(
                    {"frame": idx, "wire": data.hex(), "checksumOK": wire_checksum_ok(data)}
                )
                continue
            if bm == 0xA1 and req == 0x01 and wv == 0x0306 and wi == 1:
                # The companion GET_REPORT(6) request; its completion is
                # recorded below as the firmware acknowledgement.
                continue
            # Any other HID class or vendor request on the target would be
            # receiver initialization, a handshake, or an unknown command
            # channel. The supplied captures must contain none.
            if (bm >> 5) in (1, 2):
                out["otherClassVendorRequests"].append(
                    {
                        "frame": idx,
                        "bmRequestType": f"{bm:02x}",
                        "bRequest": f"{req:02x}",
                        "wValue": f"{wv:04x}",
                        "wIndex": f"{wi:04x}",
                        "wLength": wl,
                    }
                )
        elif u["xfer"] == 2 and u["func"] == 0x08 and (u["info"] & 1) and p:
            # Control-IN completion. Report 6 reads are the firmware ACKs.
            if len(p) >= 2 and p[0] == REPORT6:
                out["feature6Reads"].append({"frame": idx, "data": p.hex()})
        elif u["xfer"] == 1 and (u["info"] & 1) and p:
            key = (u["ep"], p[0], len(p))
            inputs[key] = inputs.get(key, 0) + 1
            if u["ep"] == 0x82 and p[0] == STATUS_REPORT:
                out["statusReports"].append({"frame": idx, "data": p.hex()})
    out["interruptInputs"] = [
        {
            "endpoint": f"0x{ep:02x}",
            "reportID": f"0x{rid:02x}",
            "length": length,
            "count": count,
        }
        for (ep, rid, length), count in sorted(inputs.items())
    ]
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
        "target": {
            "vid": f"{TARGET_VID:04x}",
            "pids": {f"{pid:04x}": mode for pid, mode in TARGETS.items()},
        },
        "captureCount": len(captures),
        "captures": captures,
    }
    with open(args.out, "w") as f:
        json.dump(doc, f, indent=1)
        f.write("\n")
    sets = sum(len(c["sets"]) for c in captures)
    bad = sum(1 for c in captures for s in c["sets"] if not s["checksumOK"])
    missing = sum(1 for c in captures if c["targetPID"] is None)
    print(f"captures: {len(captures)}  report-6 sets: {sets}  bad checksums: {bad}")
    if missing:
        print(f"captures without a supported target: {missing}")
    print(f"wrote {args.out}")
    if bad or missing:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
