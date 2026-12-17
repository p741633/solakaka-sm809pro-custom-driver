# SM809 Pro HID protocol

The protocol implemented for the physical SM809 Pro (`04f3:809e` wired and
`04f3:809f` over the 2.4 GHz receiver) is documented in
[USB_PROTOCOL.md](USB_PROTOCOL.md). That document is based on the 74 Windows
USBPcap files in `usbpcap/` (69 wired, 5 receiver), the live report
descriptors and hardware read-back. Packet offsets, checksums, commands, the
status report and the 18-button flash layout are all there. The receiver uses
the same captured report-6 and input-report-4 layout; its capture evidence
covers DPI, polling, lift-off distance and lighting.

This file is kept as the entry point for the older reference notes that the
Windows captures do not cover. It no longer describes the production packet
layout for the wired SM809 Pro.

## The web-driver reference differs from the captured Windows application

The previous version of this file described the SM809-Control/web-driver
reference: 16 buttons, feature report 5 as a status poll, mode-only lighting,
`FF` padding in many commands and a 0x81-byte config. The Windows USBPcap
captures show a different layout for the physical SM809 Pro:

| Aspect | Web-driver reference | Captured Windows application |
|---|---|---|
| Buttons | 16 | 18 |
| Second key packet | 7 actions + 6 × `FF` | 9 actions |
| DPI unused slots | `FFFF` | `0000` |
| DPI colours / power / sensor padding | `FF` | `00` |
| Lighting | `FF, mode, bright/speed, dir` (modes 0–10) | `00, mode, 0x42, 0x01, R,G,B` (modes 0–7,15) |
| PAW3311 minimum DPI | 200 | 100 (captured) |
| Status | input 4 + feature 5 health poll | input 4; feature 5 returns `"1010"` |
| Config | 0x81, 16 buttons, no lighting colour | 0x87, 18 buttons, lighting RGB |

The production encoders follow the Windows captures. The old fixtures in
`internal/sm809pro/testdata/ref.json` are retained only for the macro encoders
that the Windows captures do not exercise (the LOD fixture predates USBPcap
70–73 and the capture fixture is authoritative); the capture regression
tests are in `internal/sm809pro/usbpcap_test.go`.

## Reference-only commands

The following commands are documented by the reference and are not present in
the supplied Windows captures:

| Cmd | Layout | Status in this build |
|---|---|---|
| 9 | `[9, seq, 1, debounce]` | Not exposed |
| 10 | `[10, seq, 1, zones]` | Not exposed; stock firmware ignores it |
| 16 | Macro data upload | Implemented; basic upload/read-back/erase verified on hardware |
| 17 | Macro area erase | Implemented; verified on hardware |

Command 5 (lift-off distance) is no longer reference-only: USBPcap 70 and 71
capture the vendor application sending `[5, seq, 1, lod]` (1 or 2, `FF`
padding) through the 2.4 GHz receiver, and USBPcap 72 and 73 capture the same
operation on the wired mouse. The production encoder already matched that
layout and was verified on the physical wired mouse, including a flash
read-back of the value at `0x76`. Command 15 (factory reset) is present in the
Windows captures (`[15, seq, 1, 0xFF]`, zero padding) and is exposed on the
Device page behind explicit confirmation.

### Macro event encoding

The macro command format and event encoding come from the reference:

- Command 17 erases the macro area (`0xFF` body).
- Command 16 body: `(packetIndex << 4) | packetCount, 1 + dataLength, slot,
  eventData…`; at most 25 data bytes per packet, 15 packets (375 bytes / 125
  events). The event stream is three bytes per action.
- The button action is `144, (exec << 4) | slot, repeat`; exec 1 while held,
  2 run `repeat` times, 4 until any key. Button 16 uses slot 12.
- Slot addresses: for button/slot index `i = slot - 1`, `i < 8` uses
  `0x7D000 + i*0x200`; otherwise `0x7B000 + (i-8)*0x200`.
- Key events carry the delay of the *next* event: byte 0 is
  `(delayHi & 0x0F) | type | (keyup ? 0x80 : 0)`, byte 1 is the delay low
  byte, byte 2 is the key/mouse code. Types: `0x30` HID key usage `< 145`,
  `0x20` modifier (usage 224–231, code is the one-hot bit), `0x10` mouse
  button (code 240–244, one-hot bit), and `0x40`/`0x50`/`0x60` for usages
  245/246/247.
- Delay events are `[delayHi & 0x0F, delayLo, 0]`. Cursor movement events
  (`0x40`/`0x41` left/right, `0x50`/`0x51` up/down) are encoded by the reference
  but rejected by this application: the stock firmware loses them.

Macros for buttons 17 and 18 have no verified slot mapping and are rejected.
The supplied Windows captures contain no macro operation; the reference is the
only layout evidence. A basic keyboard macro was uploaded, read back from the
macro slot and erased on the physical mouse. See
[HARDWARE_TESTING.md](HARDWARE_TESTING.md).

## Verification status

The wired 04f3:809e protocol is verified against the 69 wired captures
(byte-for-byte encoder comparisons, checksum and acknowledgement checks) and
against the physical mouse with seven opt-in hardware round-trip tests. The
04f3:809f receiver is verified against its five captures for the shared
feature-6 envelope, acknowledgement, status and the DPI/polling/LOD/lighting
writes; it has not been hardware-tested. Bluetooth configuration is out of
scope and the application keeps its write gate closed. The remaining hardware
questions are in
[HARDWARE_TESTING.md](HARDWARE_TESTING.md#what-still-needs-physical-observation).
