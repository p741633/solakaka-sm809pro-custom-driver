# Hardware and feature support

## Target identities

| Connection | VID:PID reported by this mouse | Reference PID | Linux bus | Mode label |
|---|---|---|---|---|
| USB cable | `04f3:809e` | `04f3:026e` | `0x0003` USB | Wired USB |
| 2.4 GHz dongle | `04f3:809f` | `04f3:026f` | `0x0003` USB | 2.4 GHz Wireless |
| Bluetooth | `04f3:809d` | `04f3:026d` | `0x0005` Bluetooth | Bluetooth |

Other PIDs are not enabled. The application's hidden HID grouping keeps all
HID interfaces of one USB/Bluetooth device together.

## Verification labels used here

| Label | Meaning |
|---|---|
| **Protocol fixtures confirmed** | Encoders match the reference project's packet fixtures byte-for-byte, and the packet layout is documented by the reference. This is protocol evidence, not a physical test of this build. |
| **Strongly suspected** | The `809x` PID group has the same vendor, mode ordering and final hex digits as the reference group. It is supported only through the shared HID/status gate. Physical equivalence is still unverified. |
| **Implemented but not physically verified** | Linux code exists and is exercised by automated tests or the mock backend, but no successful run / effect was observed on a physical SM809 Pro in the environment where this build was produced. |
| **Read-only, wired only, not physically verified** | Implemented as an explicitly zero-write-length IAP read, gated to wired mode; physical IAP behavior remains to be verified. |
| **Unsupported / intentionally not exposed** | No UI or API path exists. |

No SM809 Pro hardware was attached to the environment where this build and its
automated tests were produced. The Holtek device that was present is not a
target. Do not read mock results as hardware verification.

## Connection-mode matrix

| Feature | Wired USB | 2.4 GHz Wireless | Bluetooth |
|---|---|---|---|
| Buttons and macros | Yes (after gate) | Yes (after gate) | Yes (after gate) |
| DPI stages and colours | Yes (after gate) | Yes (after gate) | Yes (after gate) |
| Polling rate | Yes (after gate) | Yes (after gate) | Yes (after gate) |
| Sensor options and power | Yes (after gate) | Yes (after gate) | Yes (after gate) |
| Lighting modes | Yes (after gate) | Yes (after gate) | Yes (after gate) |
| Battery / link status | Yes | Yes | Yes (feature report 5) |
| Settings-memory read | Yes, read-only IAP | No — the dongle would answer `0xBF` itself | No — IAP is wired-only |
| Firmware flashing | Never | Never | Never |
| Lighting-zone writes | Not exposed | Not exposed | Not exposed |
| Factory reset (cmd 15) | Not exposed | Not exposed | Not exposed |

“Yes (after gate)” means the feature is implemented and reachable only when
the live descriptor/status gate passes. Capability availability is not the
same as physical confirmation of a write.

## Feature status

| Feature | Implementation | Verification status |
|---|---|---|
| Detection of all six target identities | Grouped hidraw enumeration by USB device/Bluetooth physical identity | Implemented; reference identities documented; `809x` detection reported by the physical hardware but not exercised here |
| Compatibility gate | HID usage page, report 4/5/6 sizes, live descriptor, live status probe | Implemented; tested structurally and with a fake backend |
| Buttons (16) | Two keys packets, vendor button order, locked primary clicks | Implemented; packet encoders match fixtures; physical effect unverified |
| Keyboard combos and consumer controls | Reference codes `112`, `128` | Implemented; physical effect unverified |
| Rapid fire | `48, interval, count` | Implemented; physical effect unverified |
| DPI lock | `80, n, 0` for 200–1200 DPI | Implemented; physical effect unverified |
| Macros | 15 packets × 25 bytes, key events and delays, hold/repeat/until-key | Implemented; cursor moves rejected; physical effect unverified |
| DPI stages | Sensor-specific step/limits from the live sensor type | Implemented; fixture encoding verified; physical effect unverified |
| Polling rate | Vendor max-rate logic from the status report | Implemented; physical effect unverified |
| Lift-off, sensor options, power | Commands 5, 7, 8 | Implemented; physical effect unverified |
| Lighting modes | Modes 0–10, only mode parameter sent | Implemented; fixture encoding verified; physical effect unverified |
| Battery, charging, full state | Feature report 5, 15 s settle, jitter smoothing | Implemented; parsing fixture tested; physical readings unverified |
| Connection mode labels | PID + HID bus | Implemented; simulator tests cover selection and mode switching |
| Multiple-device handling | No auto-selection; explicit selection | Implemented and unit tested |
| Settings memory read | Read-only wired IAP, double-read comparison | Implemented; actual IAP timing/behavior unverified |
| Wired-only memory channel policy | Dongle/Bluetooth refused | Implemented and unit tested |
| Debounce command 9 | Known but hidden | Not exposed |
| Zones command 10 | Known; patch detection read-only | Writes not exposed |
| Factory reset command 15 | Known | Not exposed |
| Firmware flash / bootloader | IAP write path | Never implemented; no GUI/API path |
| KDE/KWin pointer settings | Host D-Bus/KConfig integration | Implemented; platform tests use a fake KWin; not re-tested on a physical KDE session in this environment |

## Why some controls are absent

- **No brightness/speed/RGB lighting controls**: the SM809 lighting scheme does
  not carry those fields. Showing them would be fake controls.
- **No cursor-move macros**: the reference confirmed the stock firmware loses
  those events.
- **No zone controls**: stock firmware ignores command 10; the reference's
  zone split requires a firmware patch. This application never flashes.
- **No polling rates above the reported max**: the UI offers the base
  125–1000 Hz rates and higher rates only when the reported max-rate field
  supports them.
- **No DPI values outside the reported sensor's limits/step**: the DPI
  editor uses the sensor table and live sensor type. If no sensor type is
  available, DPI editing is disabled instead of assuming PAW3311.
- **No memory read over dongle/Bluetooth**: the dongle answers the IAP channel
  itself and Bluetooth does not carry it.
- **No firmware-version display**: the protocol has no firmware-version
  request. The Device page shows the USB device release instead.

## Primary-button safety

The application locks physical button 12 (Left click) and button 13 (Right
click) to `16,1,0` and `16,2,0`. The protocol API and store reject any other
assignment for those slots. This is stricter than the reference application
(which protects the main left click) and preserves the original Linux port's
safety convention. Profiles read from the mouse that violate this rule are
rejected with an explanation instead of being silently changed.

## Permissions and udev

The bundled rule is
[`packaging/udev/70-solakaka-sm809pro.rules`](../packaging/udev/70-solakaka-sm809pro.rules).
It contains explicit `MODE="0666"` rules for the matching USB device nodes and
HIDRAW nodes of all six identifiers. The rules are limited to the exact VID/PID
pairs; there is no vendor-wide rule. The application checks access at runtime
and reports `permission-denied` rather than detaching drivers or asking for
root.

Install it with:

```bash
sudo ./packaging/install-udev.sh
```

Then unplug/reconnect the mouse. For Bluetooth, disconnect and reconnect the
pairing. The **Device** page shows the current udev check and the per-node
access state. The GUI refuses to run as root. To verify permissions directly,
see [INSTALLATION.md](INSTALLATION.md#verify-device-permissions).

## Hardware questions still open

See [PID_DISCREPANCY.md](PID_DISCREPANCY.md) and
[HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md). The most important open
questions are physical, not code questions:

- Does `04f3:809x` use the same report sizes/protocol on all three modes?
- Does Bluetooth acknowledge feature-report-6 writes on the physical mouse?
- Does the reported status/max-rate on the physical mouse expose 1000 Hz or
  higher?
- Does the wired IAP read return the reference config/macro layout on this
  firmware?
- Do the physical buttons correspond to the reference numbering used by the
  mouse photograph and action table?
