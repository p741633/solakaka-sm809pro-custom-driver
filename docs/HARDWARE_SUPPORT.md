# Hardware and feature support

## Target identities

| Connection | PID | Linux bus | Mode | Status |
|---|---|---|---|---|
| USB cable | `04f3:809e` | `0x0003` USB | Wired USB | Captured and hardware-verified |
| 2.4 GHz dongle | `04f3:809f` | `0x0003` USB | 2.4 GHz Wireless | Captured in 67–69 (DPI, polling, lighting) with status and layout in 67–71; no hardware test |
| Bluetooth | `04f3:809d` | `0x0005` Bluetooth | Bluetooth | Identified only; configuration is out of scope, write gate closed, no capture |

All HID interfaces of one USB or Bluetooth device are grouped into one UI
entry by the hidden HID grouping logic.

## Verification labels

| Label | Meaning |
|---|---|
| **Verified on hardware** | Exercised on the physical wired `04f3:809e` in this environment and read back. |
| **Stored, effect not observed** | The firmware stored the value and the flash read-back matched; the physical effect (for example the visible LED colour) was not observed by software. |
| **Windows capture** | The exact packet and sequence appear in the supplied USBPcap files. |
| **Windows capture (receiver)** | The exact packet appears in captures 67–71 through the 04f3:809f receiver. |
| **Reference only** | Documented by the SM809-Control/web-driver reference, not present in the supplied Windows captures. |
| **Unsupported / not exposed** | No UI or API path exists, or the operation is intentionally absent. |

A capture is protocol evidence; the hardware tests are separate read-back
evidence. Neither is a substitute for observing the physical LED or key output.
The hardware-verified rows are from the 2026-12-17 wired session; the later
LOD removal and power-down dropdown changes were not re-tested on hardware.

## Connection-mode matrix

| Feature | Wired USB | 2.4 GHz Wireless | Bluetooth |
|---|---|---|---|
| Buttons, DPI, polling, lighting, power | Yes (after live gate) | DPI, polling and lighting captured; keys, DPI colours, power, sensor and reset share the path but have no receiver capture or hardware test | Out of scope; no configuration path |
| Battery / link status | Yes, input report 4 | Yes, same input report 4 layout captured in 67–71 (battery 100%, charge 0 on USB power) | Identification only; no configuration supported |
| Settings-memory read | Yes, read-only IAP, 0x87 config | No — the dongle would answer `0xBF` itself | No — IAP is wired-only |
| Firmware flashing | Never | Never | Never |
| Lighting zones | Not exposed | Not exposed | Not exposed |
| Factory reset (cmd 15) | Exposed on the Device page behind confirmation | Shared encoder; no receiver capture or hardware test | Not available |

## Feature status

| Feature | Implementation | Status |
|---|---|---|
| Detection of the 809x identities | Grouped hidraw enumeration by USB device/Bluetooth identity | Wired 809e verified; 809f detected as `2.4 GHz Wireless` from the captures; 809d identified but not configurable |
| Compatibility gate | Vendor page, input 4, feature 6, live descriptor, live input-report-4 status | Verified on the wired mouse |
| Buttons (18) | Two 9-action packets, captured order and defaults | Byte-exact against all 17 captures; button-1 hardware round-trip passed |
| Keyboard, media and mouse actions | Reference action catalog | Implemented; physical output of individual actions not tested |
| Rapid fire | `48, interval, count` | Implemented; action encoding from the reference/captures |
| DPI lock | `80, n, 0`, 200–1200 DPI | Implemented |
| Firmware macros | 15 packets × 25 bytes, key/mouse events, delays, hold/repeat/until-key | Basic keyboard upload, read-back and erase verified; complex events not individually tested |
| DPI stages | Sensor table and live sensor type | Hardware round-trip passed; PAW3311 minimum 100 DPI verified |
| DPI colours | Eight RGB values | Hardware round-trip stored/restored |
| Polling rate | Captured codes and max-rate policy | Hardware round-trip passed |
| Power down time, wake and sensor options | Commands 7, 8; power-down dropdown 20/10/8/5/4/3/2/1 minutes | Hardware round-trips passed; all eight intervals are captured byte-exact |
| Lighting | Modes 0–7 and 15, RGB, opaque brightness/speed/direction | Mode/colour storage verified; visible effect not observed |
| Battery / charging / link | Input report 4, settle and smoothing | Verified; feature report 5 is not status on this firmware. Receiver captures use the same status layout |
| Multiple-device handling | No automatic selection | Unit tested |
| Settings memory read | Read-only wired IAP, double-read comparison, 0x87 config | Verified on hardware |
| Debounce command 9, zones command 10 | Reference only | Not exposed |
| Factory reset command 15 | Captured; Device page sends one standalone packet and clears the app-side record | Implemented; UI flow not hardware-tested |
| Firmware flash / bootloader | IAP write path | Never implemented |
| KDE/KWin pointer settings | Host D-Bus/KConfig integration | Platform tests use a fake KWin; not re-tested on a physical KDE session |
| Local profiles | Application store | Schema-1 and schema-2 migrations tested; switching never writes the mouse |
| LOD height | Not implemented | No control, profile field, command group or encoder; vendor command-5 captures 70–73 are historical evidence only |

## Why some controls are absent

- **Lighting brightness/speed and direction**: the captured Windows
  application sends constant `0x42`/`0x01`; no capture changes them. The bytes
  are preserved, but no control is exposed because valid ranges and effects
  were not verified. The RGB colour is exposed for Always-on mode.
- **LOD height**: this application does not expose the PAW3311 LOD height
  setting. Command 5 is not implemented and no such USB/HID command is sent.
- **Host-side macro execution**: macros are stored and executed by the mouse
  firmware. The application does not intercept or replay input on the host.
- **Cursor movement in macros**: the stock firmware loses those events.
- **Lighting zones**: the stock firmware ignores command 10; the optional zone
  split needs a firmware patch that this application does not create or flash.
- **Polling rates above the reported maximum**: the UI offers the captured
  125–1000 Hz range and higher reference rates only when the status report's
  maximum-rate code supports them.
- **DPI values outside the sensor limits**: the DPI editor uses the live
  sensor table and minimum. It does not hard-code a PAW3311 for other sensors.
- **Memory read over dongle**: the dongle answers the IAP channel itself.
  Bluetooth is not a supported configuration path at all.
- **Bluetooth configuration**: the vendor software does not support mouse
  customization over Bluetooth, no Bluetooth capture exists, and this
  application identifies the 809d identity only to explain the closed write
  gate.
- **Firmware version**: no firmware-version request is known. The diagnostics
  show the USB device release instead; the production GUI does not display
  protocol details.

## Primary-button safety

The application locks physical button 12 (Left click) and button 13 (Right
click) to `16,1,0` and `16,2,0`. The protocol API and store reject any other
assignment for those slots. This is stricter than the Windows application: the
capture `60-button[13]-to-l.pcapng` shows the vendor software reassigning the
right button. This application keeps both primary clicks locked as its safety
convention.

## Permissions and udev

The bundled rule is
[`packaging/udev/70-solakaka-sm809pro.rules`](../packaging/udev/70-solakaka-sm809pro.rules).
It contains explicit `MODE="0666"` rules for the matching USB device nodes and
HIDRAW nodes of the target VID/PID pairs. The rules are limited to exact
VID/PID values; there is no vendor-wide rule. The application checks access at
runtime and reports `permission-denied` rather than detaching drivers or asking
for root.

Install it with:

```bash
sudo ./packaging/install-udev.sh
```

Then unplug/reconnect the mouse. The **Device** page shows the udev status and
access state. Bluetooth is not a configuration path, so no Bluetooth
reconnection procedure is needed for configuring the mouse. The GUI
refuses to run as root. To verify permissions directly, see
[INSTALLATION.md](INSTALLATION.md#verify-device-permissions).

## Open hardware questions

See [HARDWARE_TESTING.md](HARDWARE_TESTING.md#what-still-needs-physical-observation).
The main open questions are:

- Do keys, macros, DPI colours, power, sensor and reset commands work through
  the 809f receiver? The envelope and package layout match, but no receiver
  capture or receiver hardware test covers them.
- Does the Windows application change lighting brightness/speed or direction
  for any control not exercised in the supplied captures?
- How are macros assigned to buttons 17 and 18, if at all?
- Do the physical buttons match the logical numbering used by the Windows
  application and the mouse photograph?
