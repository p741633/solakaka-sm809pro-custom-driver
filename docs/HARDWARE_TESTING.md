# Hardware verification

## Environment

The verification in this repository was performed with the physical
SOLAKAKA SM809 Pro connected by USB:

- wired identity `04f3:809e`, `bcdDevice` `0x0109`;
- Linux `hidraw` access to the vendor interface (interface 1, feature reports
  5/6 and input report 4; the wired IAP report `0xBF`);
- the user's real profile store and the udev rule installed on the machine
  (the device nodes were `0666` for the vendor interface).

Physical verification of the wireless dongle and Bluetooth was **not**
available. The receiver's protocol is covered by USBPcap 67–71, but no write
through it has been exercised by this application on hardware. The same LOD
command on the wired mouse is covered by USBPcap 72 and 73. Bluetooth
configuration is out of scope and is not tested. The status is
documented in
[FEATURE_SUPPORT.md](FEATURE_SUPPORT.md).

## Read-only checks

```bash
./solakaka-sm809pro --diagnostics
./solakaka-sm809pro --probe-status
```

`--diagnostics` prints the device, hidraw nodes, parsed report sizes, raw
report descriptors, USB topology, compatibility checks and the capability
matrix. It sends no configuration packet.

`--probe-status` performs one read-only status acquisition. It reads the
pushed input report 4; feature report 5 is only a validated fallback. The
output includes the parsed status and the raw input report. No SET_REPORT is
sent.

On the physical wired mouse both commands reported the compatibility state
`verified`, the write gate `ready`, input report 4 (`reportID: 4`), sensor
`0x11` (PAW3311), polling 500 Hz and lighting mode 2. The report descriptor
check initially failed in an earlier build because `HIDIOCGRDESC` was called
with a zero size field; that bug is fixed and covered by the live hardware
diagnostic.

## Automated hardware tests

The hardware tests are opt-in, write to the mouse, read the flash back, and
restore the original value. They are in
`internal/device/hardware_test.go` behind the `hardware` build tag.

```bash
SM809PRO_HARDWARE_TEST=1 go test -tags hardware ./internal/device \
  -run TestHardware -v -count=1
```

The tests skip when `SM809PRO_HARDWARE_TEST` is not `1` or no supported mouse
is connected. They require a verified, ready device.

| Test | What it changes | What it verifies | Restores |
|---|---|---|---|
| `TestHardwarePollingRoundTrip` | Polling rate to a different captured rate | Live status and the flash byte at `0x75` | Original rate |
| `TestHardwareKeyMappingRoundTrip` | Button 1 to key `a` | Both key packets, button code at `0x1A` | Original button 1 |
| `TestHardwareLightingRoundTrip` | Mode 15, colour `#112233`, brightness/speed `0x42` | Command 6, live mode, flash bytes `0x7F–0x83` | Original colour (via mode 15) and original mode |
| `TestHardwareDPIRoundTrip` | DPI stage 2 to 800 DPI | X and Y packets, flash bytes for both tables | Original stage |
| `TestHardwarePowerAndSensorRoundTrip` | Sleep 10, wake off, light-off off; angle on, motion off, ripple on | Flash bytes at `0x7A`, `0x85`, `0x86`, `0x77–0x79` | Original values |
| `TestHardwareLODRoundTrip` | LOD 1 instead of 2 | Command 5 and the flash byte at `0x76` | Original LOD |
| `TestHardwareMacroRoundTrip` | Macro on button 1, then erase | 2 key packets + command 17 + command 16; button code `144,0x11,0`; event bytes read back at `0x7D000`; erase to `FF` | Original button 1 and an erased macro area |

The macro test skips if the mouse already contains firmware macros, because it
erases the macro area. Back up any macros before using it on a different mouse.

### Result (2026-12-17)

All seven tests passed on the wired `04f3:809e`:

```text
--- PASS: TestHardwarePollingRoundTrip (0.96s)
--- PASS: TestHardwareKeyMappingRoundTrip (1.69s)
--- PASS: TestHardwareLightingRoundTrip (1.71s)
--- PASS: TestHardwareDPIRoundTrip (2.15s)
--- PASS: TestHardwarePowerAndSensorRoundTrip (2.45s)
--- PASS: TestHardwareLODRoundTrip (1.37s)
--- PASS: TestHardwareMacroRoundTrip (2.70s)
```

The tests restored the original configuration. The polling, key, lighting,
DPI, power, sensor and LOD values were read back from flash after the write
and compared. The macro test read the uploaded event bytes back from the macro
slot and then confirmed the erase.

Earlier in the same session the flash layout was mapped with reversible
manual writes and reads (polling `0x75`, keys, DPI X/Y, lighting RGB/mode/
brightness-speed, wake `0x85`, light-off `0x86`, sensor options `0x77–0x79`,
sleep `0x7A`, LOD `0x76`). Those observations are the basis of the offsets in
[USB_PROTOCOL.md](USB_PROTOCOL.md).

## Offline regression tests

These do not touch the mouse:

```bash
go test ./...
go vet ./...
```

`internal/sm809pro/usbpcap_test.go` compares the production encoders byte for
byte with the 74 Windows captures (69 wired, 5 receiver), validates every
captured checksum and acknowledgement, parses every captured input report 4,
checks the 18-button order on all 17 key captures, checks the receiver
identity/descriptor and its DPI/polling/LOD/lighting writes, confirms the LOD
value and checksum placement from captures 70–73 on both connection modes,
and checks that commands 9, 10, 16 and 17 are absent from the captures. It
also checks that the receiver captures contain no keys, DPI-colour, power,
sensor, reset or macro commands, and that the wired LOD captures contain no
status or HID read request. The acknowledgement parser rejects responses with
the wrong report ID, length or payload. `internal/sm809pro/memory_test.go` decodes the real flash dump
and the reference macro slot. The `web` package tests ensure the production UI
does not expose protocol diagnostics or reverse-engineering notes.

The optional browser smoke test is described in
[TESTING.md](TESTING.md#ui-smoke-test). It runs in mock mode and is not hardware
evidence.

## What still needs physical observation

The software can read flash and receive firmware acknowledgements. It cannot
observe the physical effect. The following remain manual checks on the real
mouse:

1. Each lighting mode and each always-on colour visually.
2. A reassigned button actually produces its key/media/mouse action.
3. A button-17/18 assignment and a right-click reassignment (if the lock is
   removed in a future build).
4. A macro's real key output, its repeat modes and a delay event.
5. The visible DPI change at each stage and the DPI indicator colours.
6. Persistence after unplug/reconnect and after a host restart.
7. The 2.4 GHz receiver: status, link, write acknowledgement and persistence
   for every shared group, especially the groups without receiver captures,
   and a flash read-back after the captured LOD and reset writes if a wired
   read-back path can be arranged.

Bluetooth customization is deliberately not tested.

## Capturing more evidence

Additional USBPcap evidence would settle the open questions:

- Capture the Windows application while switching the dongle mode, including
  enumeration and a status change if a new dongle behaviour is suspected.
- Capture every lighting brightness, speed and direction control.
- Capture a macro record/upload and assignment to buttons 16, 17 and 18.
- Capture any onboard-profile or "restore settings" operation beyond the
  already supplied reset captures 01 and 66.
- Capture a `GET_FEATURE(5)` call, if any Windows tool uses one.

Use the same bus-wide USBPcap method and run `tools/usbpcap_extract.py`. The
extractor recognises the USB identities `04f3:809e` (wired) and `04f3:809f`
(2.4 GHz receiver). Bluetooth is out of scope, so no Bluetooth-only capture or
extractor transport path is planned.
