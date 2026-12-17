# SOLAKAKA SM809 Pro — captured USB/HID protocol

This document describes the protocol implemented by `internal/sm809pro` and
exercised through Linux `hidraw`. It is based on the 74 Windows USBPcap files
in `usbpcap/` (69 wired, 5 through the 2.4 GHz receiver), the live HID report
descriptors read from the physical wired mouse, and reversible hardware
read-back tests. It is not the same packet layout as the web-driver reference
described in the SM809-Control project; see
[Capture versus web-driver reference](#12-capture-versus-web-driver-reference).

Every claim below has one of these confidence levels:

- **Confirmed** — observed in the supplied captures and/or read back from the
  physical mouse.
- **Strongly inferred** — the bytes are clear but their human meaning is not.
- **Reference-only** — documented by the web-driver reference, not present in
  the supplied Windows captures.

## 1. Device and USB topology

The wired target in captures `00`–`66` and `72`–`73` is `04f3:809e` (Elan
Microelectronics), product string `SM809Pro`, `bcdDevice` `0x0109`. The 2.4 GHz
receiver files `67`–`71` target `04f3:809f`.

| Property | Value |
|---|---|
| VID:PID | `04f3:809e` |
| Device release | `0x0109` |
| USB version | `0x0110` (1.10) |
| Device class | 0 (defined by interfaces) |
| bMaxPacketSize0 | 64 |
| Configurations | 1 |
| Configuration | 59 bytes total, 2 interfaces, 50 mA, remote wakeup |
| Interface 0 | HID, boot subclass, mouse protocol, 1 interrupt-IN endpoint `0x81`, 64 bytes, interval 1, report descriptor 73 bytes |
| Interface 1 | HID, no subclass/protocol, 1 interrupt-IN endpoint `0x82`, 64 bytes, interval 1, report descriptor 189 bytes |

Device descriptor (18 bytes):

```text
12 01 10 01 00 00 00 40 f3 04 9e 80 09 01 00 02 00 01
```

Configuration descriptor:

- Interface 0 is the ordinary boot mouse. Its 73-byte report descriptor is the
  standard five-button + wheel mouse descriptor.
- Interface 1 is the vendor configuration interface. The Windows application
  sends feature report 6 through this interface and receives input report 4
  from its interrupt endpoint `0x82`.
- The captures were bus-wide; unrelated devices appear in them. The analysis
  filters by the device descriptor and the device address. See
  [USBPCAP_ANALYSIS.md](USBPCAP_ANALYSIS.md).

On Linux the two HID interfaces appear as two hidraw nodes. The application
uses the interface-1 node (for example `/dev/hidraw3`) for feature reports and
for reading the input-report stream. The node is found by parsing each node's
report descriptor, not by assuming a node number.

### 2.4 GHz receiver (`04f3:809f`)

The receiver has the same 59-byte configuration descriptor as the wired mouse:
two HID interfaces with the same classes, endpoints, endpoint sizes and
73/189-byte report-descriptor lengths. Interface 1 again carries feature
report 6 and input report 4. The receiver captures contain no vendor request
before the first `SET_REPORT(6)`; enumeration is ordinary USB HID and there is
no separate handshake, authentication, mode switch or commit command.

The command bytes, checksum, sequence, acknowledgement and status are the same
as on the wired mouse. The differences are in evidence and capability, not the
captured packet format:

| Aspect | Wired `04f3:809e` | Receiver `04f3:809f` |
|---|---|---|
| Feature report 6 / input report 4 | Captured and hardware-verified | Captured in 67–71 |
| DPI (command 2), polling (4), lighting (6) | Captured and hardware-verified | Captured through the receiver |
| LOD (command 5) | Captured in 72/73 and hardware-verified | Captured through the receiver (70, 71); not hardware-tested on the receiver |
| Keys (1), DPI colours (3), power (7), sensor (8), reset (15), macros (16/17) | Captured/hardware-verified | Shared encoder; no receiver capture or receiver hardware test |
| IAP memory read (`0xBF`) | Wired only | Refused by the application; the dongle would answer the channel itself |

The receiver writes were DPI X/Y at 1400 DPI in stage 2 and a lighting refresh
(capture 67), polling 500 → 1000 Hz (capture 68), lighting mode 1 with the
stored aqua colour (capture 69), and LOD 2 mm → 1 mm and 1 mm → 2 mm
(captures 70 and 71). Captures 72 and 73 repeat the 2 mm ↔ 1 mm LOD change on
the wired mouse. Each is one SET_REPORT(6) followed by the standard
acknowledgement. The receiver's status changed after the polling and lighting
writes; LOD is not carried in the status report. The wired LOD captures contain
no status record at all.

## 2. HID report descriptors (interface 1)

The physical report descriptor read through sysfs/hidraw is 189 bytes:

```text
05010906a1018501050719e029e71500250175019508810295067508150026ff00
050719002aff008100c0050c0901a101850219002a9c031500269c0395017510
8100c005010980a101850305012501150075010a81000a82000a830095038102
95058101c0050a0900a1010901850419002900150025007508951f8102c0050a
0900a10109018505150026ff007508951fb10209018506951fb102090185bc
9507b102090185bd9587b102090185be9587b102090185bf9587b102c0
```

Summary:

| Report | Type | Data after report ID | Use |
|---|---|---|---|
| `0x01` | Input | 8 modifier bits + 6 key bytes (boot keyboard) | Vendor-interface keyboard reports |
| `0x02` | Input | 16-bit consumer usage | Media/browser actions |
| `0x03` | Input | 3 system-control bits | Power/system actions |
| `0x04` | Input | 31 bytes | Vendor status; pushed by the mouse |
| `0x05` | Feature | 31 bytes | Present; **not a status record on this firmware** |
| `0x06` | Feature | 31 bytes | Command and acknowledgement channel |
| `0xBC` | Feature | 7 bytes | Present, unused |
| `0xBD`, `0xBE` | Feature | 135 bytes | Present, unused |
| `0xBF` | Feature | 135 bytes | Wired-only IAP flash read/command channel |

Linux `hidraw` includes the report ID in the buffer. Feature report 6 is
therefore 32 bytes: one report-ID byte plus 31 payload bytes.

## 3. Linux transport

- **Feature reports** — `HIDIOCSFEATURE` to send, `HIDIOCGFEATURE` to read.
  The buffer includes the report ID. The kernel requires the buffer length and
  the report descriptor's declared size to agree.
- **Status input** — read the input-report stream from the interface-1 node.
  `HIDIOCGINPUT(0x04)` returns `EPIPE` on the physical SM809 Pro; the status is
  delivered as an unsolicited interrupt-IN report about every five seconds and
  on change.
- **Report descriptor** — `HIDIOCGRDESCSIZE` followed by `HIDIOCGRDESC`. The
  descriptor-size field must be set to the value returned by `GRDESCSIZE`
  before the second ioctl; a zero size is rejected or returns no descriptor.
  This was a real bug in earlier builds and closed the live gate on hardware.
- The application never detaches the kernel HID driver, never uses libusb and
  never uses USBFS for configuration.

## 4. Feature report 6 command envelope

All command traffic is a 32-byte feature report:

```text
byte 0     0x06                 report ID
byte 1     cmd                  command number
byte 2     seq                  sequence, 1..255
byte 3     sub                  selector: packet half, axis, or 1
byte 4     checksum
byte 5..31 body                 27 bytes, command-specific, zero padded
```

Checksum:

```text
checksum = (0x06 + cmd + seq + sub + sum(body[0..26])) & 0xFF
```

Equivalently, the checksum is inserted after the first three payload bytes by
`SetChecksum`. The report ID is included in the sum; the checksum byte itself
is not.

The sequence counter rolls over 1..255 and never uses zero. It advances once
per packet. The firmware ignores a command whose sequence equals the
immediately previous command; the Windows application uses that to make an
identical retry safe. The wired captures run continuously from 1 to 117 across
one session; the two packets of a group use consecutive numbers. The receiver
captures are separate sessions starting at 1 (capture 69 uses 5), so the value
is a per-session rolling counter, not a permanent identifier. The application
persists its own high-water mark.

### Acknowledgement

After each `SET_REPORT(6)` the Windows application issues `GET_REPORT(6)` and
expects a 32-byte response with report ID 6 and byte 1 equal to 1:

```text
06 01 00 00 00 ... 00
```

Captured SET→GET timing is 60–75 ms on the wire and 63–66 ms through the
receiver. The next command in the group is sent about 0–1 ms after the
acknowledgement. The acknowledgement is a firmware response, not merely a
successful USB write. It confirms that the command was accepted; it does not
itself prove that the flash sector was rewritten. The application reports
exactly this distinction.

The production sender waits 60 ms before reading the acknowledgement and
retries up to three times with the identical packet and sequence. The
fixed `--diagnostics` and hardware tests read the flash back separately when
persistence needs to be proven.

## 5. Commands present in the Windows captures

The captures contain 101 report-6 writes: command 1 (34 packets), 2 (20), 3 (4),
4 (5), 5 (4), 6 (14), 7 (11), 8 (7) and 15 (2). The receiver contributes
commands 2 (2 packets), 4 (1), 5 (2) and 6 (2); commands 1, 3, 7, 8 and 15
appear only on the wired mouse. Commands 9, 10, 16 and 17 do not appear.

| Cmd | Name | `sub` | Body (after byte 4) | Padding | Captured |
|---|---|---|---|---|---|
| 1 | Button actions | 2 then 18 | 9 × 3-byte actions per packet | none | Yes, 17 captures |
| 2 | DPI | 2 (X), 18 (Y) | `current, mask, 8×(lo,hi)` | `00` | Yes |
| 3 | DPI indicator colours | 1 | `8×(R,G,B)` | `00` | Yes |
| 4 | Polling rate | 1 | `code` | `00` | Yes |
| 5 | Lift-off distance | 1 | `lod` (1 or 2) | `FF` | Yes, wired 72/73 and receiver 70/71; hardware-tested on wired |
| 6 | Lighting | 1 | `scheme, mode, brightnessSpeed, direction, R, G, B` | `00` | Yes |
| 7 | Power / wake | 1 | `sleepMin, wake, lightOffWhileMoving` | `00` | Yes |
| 8 | Sensor options | 1 | `angleSnap, motionSync, ripple` | `00` | Yes |
| 9 | Debounce (hidden) | 1 | `debounce` | `FF` reference | No; not exposed |
| 10 | Lighting zones (patched firmware) | 1 | `zones` | `FF` reference | No; not exposed |
| 15 | Factory reset | 1 | `0xFF` | `00` | Yes; exposed on the Device page |
| 16 | Macro data | 1 | `(packet<<4)|count, 1+len, slot, data` | `00` | No; hardware-tested basic |
| 17 | Erase macro area | 1 | `0xFF` | `00` | No; hardware-tested |

### 5.1 Command 1 — button actions

The Windows application sends two feature reports. Each carries nine
three-byte actions; the second packet has no trailing `FF` padding:

```text
packet A: sub=2   buttons 12,13,14,15,16,10,11,1,2
packet B: sub=18  buttons  3, 4, 5, 6, 9, 7, 8,17,18
```

This is the same first 16-button order used by the reference, extended by the
real buttons 17 and 18. The reference's 16-button form put seven actions and
six `FF` bytes in the second packet; that would overwrite buttons 17 and 18 on
the physical mouse and is not used here.

Example (`49-button[1]-to-a.pcapng`, button 1 = `a`, historical seq 81/82):

```text
06 01 51 02 70  10 01 00 10 02 00 10 04 00 40 02 00
40 03 00 30 10 02 80 94 01 70 00 04 70 00 1f
06 01 52 12 01  70 00 20 10 10 00 70 00 22 70 00 23
10 08 00 70 00 24 70 00 25 10 20 00 10 40 00
```

### 5.2 Command 2 — DPI

```text
body: currentStage, enabledMask, 8 × uint16 little-endian DPI codes
```

- `sub` is 2 for the X table and 18 for the Y table. The Windows application
  sends both, with the same values and the same current stage.
- `code = DPI/step - 1`. The firmware step comes from the sensor type in the
  status report. For the PAW3311 (`0x11`) the step is 100.
- `enabledMask` is `0x3F` for the six exposed stages.
- Slots above the enabled stage count are stored as `0x0000`, not `0xFFFF`.
  All remaining body bytes are zero.
- The Windows application accepted 100 DPI on the PAW3311 (`code = 0`). The
  application therefore uses a 100-DPI minimum for this sensor. Other sensors
  keep the conservative reference minimums in the sensor table.

Example (`06-dpi[2]-1600-to-24000[max].pcapng`, stage 2 becomes 24000,
historical seq 13/14):

```text
06 02 0d 02 65 01 3f 0b 00 ef 00 17 00 1f 00 3f 00 9f 00 00 00 00 00 ...
06 02 0e 12 76 01 3f 0b 00 ef 00 17 00 1f 00 3f 00 9f 00 00 00 00 00 ...
```

The DPI values are 1200, 24000, 2400, 3200, 6400 and 16000.

### 5.3 Command 3 — DPI indicator colours

```text
body: 8 × (R,G,B), then three zero padding bytes
```

The captured factory palette is:

```text
#ff0000 #0000ff #00ff00 #ffff00 #00ffff #ff00ff #e26b0a #ffffff
```

Example (`09-dpi[2]-1600-color-blue-to-green.pcapng`):

```text
06 03 13 01 68 ff 00 00 00 ff 00 00 ff 00 ff ff 00 00 ff ff ff 00 ff
e2 6b 0a ff ff ff 00 00 00
```

### 5.4 Command 4 — polling rate

```text
body: code, then zero padding
```

| Code | Rate |
|---|---|
| 8 | 125 Hz |
| 4 | 250 Hz |
| 2 | 500 Hz |
| 1 | 1000 Hz |
| 17 | 2000 Hz (reference, not captured) |
| 18 | 4000 Hz (reference, not captured) |
| 20 | 8000 Hz (reference, not captured) |

The factory status reports maximum polling code 1 (1000 Hz). Example
(`31-polling-rate-500hz-to-1000hz.pcapng`, historical seq 59):

```text
06 04 3b 01 47 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 ...
```

### 5.5 Command 5 — lift-off distance

```text
body: 1 or 2 (millimetres), then 0xFF padding
```

USBPcap 70 and 71 captured the vendor application changing LOD through the
2.4 GHz receiver; USBPcap 72 and 73 captured the same 2 mm → 1 mm and
1 mm → 2 mm operations on the wired mouse. Only 1 mm and 2 mm are confirmed,
and the application accepts no other value. Each operation is a single
command-5 write; no initialization, commit or additional feature report is
sent. The `GET_REPORT(6)` acknowledgement is the usual `06 01` response.

```text
06 05 19 01 0c 01 ff ff ... ff   # capture 70, receiver: 1 mm, sequence 0x19
06 05 1a 01 0e 02 ff ff ... ff   # capture 71, receiver: 2 mm, sequence 0x1a
06 05 0b 01 fe 01 ff ff ... ff   # capture 72, wired:    1 mm, sequence 0x0b
06 05 0c 01 00 02 ff ff ... ff   # capture 73, wired:    2 mm, sequence 0x0c
```

The checksum is at report offset 4, after `sub=1`, and covers the ID, command,
sequence, sub, value and `FF` padding. The `0c`, `0e`, `fe` and `00` bytes are
checksums, not a second payload byte. The wired and receiver wires differ only
in the sequence and its checksum; the command, `sub=01`, value and padding are
identical. The captured body is identical in layout to the web-driver
reference, so the production encoder is unchanged: `EncodeLOD` in
`internal/sm809pro/protocol.go`. `DecodeLOD` maps the captured value byte back
to millimetres, and the wired settings decode rejects any stored value outside
1/2 instead of substituting a default.

No status field carries LOD, and no capture contains a command-5 read.
On wired USB the stored value is read from flash offset `0x76` through the
read-only IAP path and decoded with the same 1/2 mapping. The wired LOD
captures do not include a flash read either, so persistence is established by
the separate wired hardware round-trip: the same encoder changed that flash
byte 2 → 1 → 2. The receiver captures do not include a flash read and the
application refuses the receiver IAP channel, so LOD is write-only over
2.4 GHz; persistence after the wireless write is not directly observed.

### 5.6 Command 6 — lighting

```text
body: 0x00, mode, brightnessSpeed, direction, R, G, B, then zero padding
```

- Modes 0–7 are the effects below; mode 15 is **Always on**.
- The RGB colour is stored by the mouse. In the captures the Windows
  application sends the current stored colour with every mode. Read-back
  showed that the firmware updates the stored colour only while mode 15 is
  selected; an effect mode keeps the previously stored colour.
- `brightnessSpeed` and `direction` were constant in every supplied capture
  (`0x42`, `0x01`). The factory configuration contains `0x33`, `0x01`. Their
  human meaning (brightness/speed nibbles, direction) is strongly inferred but
  no capture changes them; the application preserves the bytes and does not
  expose them as verified controls.
- The first body byte is `0x00` in every Windows capture. The reference web
  driver used `0xFF`; that byte is preserved as an opaque scheme value.

| Mode | Meaning |
|---|---|
| 0 | Off |
| 1 | Twinkling stars |
| 2 | Colorful streaming |
| 3 | Seven-color stretch |
| 4 | Seven-color flashing |
| 5 | Colorful breathing |
| 6 | Explosion flash |
| 7 | Colorful coverage |
| 15 | Always on (RGB colour) |

The reference web-driver modes 8/9/10 (red/green/blue) are not used here; the
store migrates them to mode 15 with the corresponding colour.

Example (`22-color-[off]-to-[light alway on-aqua].pcapng`, mode 15, aqua,
historical seq 48):

```text
06 06 30 01 8d 00 0f 42 01 00 ff ff 00 00 00 00 00 00 00 00 00 00 00 ...
```

Example (`26-color-[light alway on-blue]-to-[stars twinkle].pcapng`, mode 1,
stored colour blue, historical seq 54):

```text
06 06 36 01 86 00 01 42 01 00 00 ff 00 00 00 00 00 00 00 00 00 00 00 ...
```

### 5.7 Command 7 — power and wake

```text
body: sleepMinutes, moveWakeup, lightOffWhileMoving, zero padding
```

Factory status/configuration after reset: sleep 20, wake 1, lighting off while
moving 1. Captured sequences change one field at a time but always send the
complete three-byte tuple, so the command is self-contained.

Example (`02-keep-motion-wakeup-unchecked.pcapng`):

```text
06 07 02 01 25 14 00 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 ...
```

### 5.8 Command 8 — sensor options

```text
body: angleSnap, motionSync, rippleControl, zero padding
```

Factory defaults after reset: angle snap 0, motion sync 1, ripple 0. Example
(`48-motion-sync-checked-and-ripple-control-checked.pcapng`):

```text
06 08 50 01 61 00 01 01 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 ...
```

### 5.9 Command 15 — factory reset

```text
body: 0xFF, zero padding
```

Captured twice (`01-restore-default`, `66-restore-default`). The command is
implemented in the encoder and covered by the capture fixture. The production
Device page exposes it behind an explicit confirmation, a closed write-gate
check and a local backup. No additional initialization command follows it.
The input-report-4 status after the acknowledgement shows active DPI stage 1
(zero-based), polling code 2 (500 Hz) and lighting mode 2. The captures do not
read the full flash, so the restored button, DPI-value, colour, power, sensor
and macro contents are inferred from the factory flash dump rather than
observed after the reset.

```text
06 0f 01 01 16 ff 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 ...
```

The application calls this through the standalone `GroupReset` command group.
It is not part of `AllGroups`, so "write entire profile" can never include it.
After an attempted reset the app clears its per-device journal record, because
previously acknowledged signatures no longer describe the mouse. Local
profiles are not changed. The implementation is
`internal/sm809pro/protocol.go` (`EncodeReset`), `internal/app/reset.go` and
the Device page in `web/app.js`.

### 5.10 Commands 16 and 17 — firmware macros

Not present in the supplied Windows captures. The reference project documents
the command format, and a basic upload/read-back/erase was verified on the
physical mouse.

- Command 17 erases the macro area: body `0xFF`, zero padding.
- Command 16 uploads one packet: body
  `(packetIndex << 4) | packetCount, 1 + dataLength, slot, eventData…`.
  At most 25 event bytes per packet and 15 packets (375 bytes, 125 three-byte
  events).
- A macro assignment is the three-byte action `144, (exec << 4) | slot, repeat`.
  `exec` is 1 while held, 2 run N times, 4 until any key. Physical button 16
  uses slot 12. Buttons 17 and 18 have no verified macro slot and the
  application refuses to assign macros to them.
- Macro slot addresses: for button `b`, index `i = slot - 1`; `i < 8` uses
  `0x7D000 + i*0x200`, otherwise `0x7B000 + (i-8)*0x200`. Button 1 was read
  back from `0x7D000` after an upload.
- Event encoding follows the reference: delays are 12-bit milliseconds plus a
  zero third byte; key events carry the delay of the *next* event; key up sets
  bit 7. Cursor movement is rejected because the stock firmware loses it.
- Macros are stored and executed by the mouse firmware; this application does
  not intercept or execute them on the host.

## 6. Button action codes

Each assignment is three bytes.

| Kind | Bytes | Meaning |
|---|---|---|
| Mouse | `16, bits, 0` | bits 1 left, 2 right, 4 middle, 8 back, 16 forward, 32 and 64 captured on buttons 17/18 |
| Rapid fire | `48, intervalMs, count` | count 0 fires while held |
| DPI | `64, action, 0` | 1 cycle, 2 plus, 3 minus |
| DPI lock | `80, n, 0` | `(n+1)×100` DPI, n=1..11 |
| Disabled | `96, 0, 0` | disable |
| Lighting toggle | `96, 4, 0` | toggle lighting |
| Key / combo | `112, modifiers, HID usage` | modifiers 1 Ctrl, 2 Shift, 4 Alt, 8 Win |
| Consumer | `128, low, high` | 16-bit W3C consumer usage, little endian |
| Macro | `144, (exec<<4)|slot, repeat` | see above |

Mouse bits 32 and 64 are captured as the default actions of buttons 17 and
18. Wheel up/down is strongly inferred from the two defaults; the Windows
application labels were not available. The application exposes them as
"Wheel up" and "Wheel down" and marks them as inferred in the developer
documentation.

### Captured factory button table

| Button | Default | Code |
|---|---|---|
| 1 | Win+D | `112,8,7` |
| 2 | `2` | `112,0,31` |
| 3 | `3` | `112,0,32` |
| 4 | Forward | `16,16,0` |
| 5 | `5` | `112,0,34` |
| 6 | `6` | `112,0,35` |
| 7 | `7` | `112,0,36` |
| 8 | `8` | `112,0,37` |
| 9 | Back | `16,8,0` |
| 10 | Rapid fire 16 ms × 2 | `48,16,2` |
| 11 | This PC | `128,148,1` |
| 12 | Left click (locked in this app) | `16,1,0` |
| 13 | Right click (locked in this app) | `16,2,0` |
| 14 | Middle click | `16,4,0` |
| 15 | DPI + | `64,2,0` |
| 16 | DPI − | `64,3,0` |
| 17 | Mouse bit 0x20 | `16,32,0` |
| 18 | Mouse bit 0x40 | `16,64,0` |

Button 10 is the one discrepancy between the Windows capture (16 ms × 2) and
the factory flash read-back (50 ms × 2). The capture is treated as the
application default; the firmware value is preserved when a profile is read
from the mouse.

## 7. Status input report 4

The mouse pushes a 32-byte input report on endpoint `0x82`. The Windows
application did not call `GET_FEATURE(5)` at all; it consumed this report.

| Index | Meaning | Observed |
|---|---|---|
| 0 | Report ID | `0x04` |
| 1 | Link | 0/1 |
| 2 | Current DPI stage, zero-based | 0–5 |
| 3 | Polling-rate code | 1,2,4,8 |
| 4 | Battery percent | 0 or 100 in the captures |
| 5 | Charge state | 0 on battery, 1 charging, 2 full |
| 6 | Lighting mode | 0–7 or 15 |
| 7 | Unused | 0 |
| 8 | Maximum polling-rate code | 1 |
| 9 | Sensor type | `0x11` PAW3311 |
| 10–11 | Unknown | `00 01` |
| 12–31 | Zero in the captures | 0 |

Examples:

```text
04 01 01 02 64 02 02 00 01 11 00 01 ...   # link, DPI 2, 500 Hz, 100%, full, mode 2
04 01 01 02 00 02 0f 00 01 11 00 01 ...   # mode 15 (Always on)
04 01 00 04 00 01 06 00 01 11 00 01 ...   # charging, 250 Hz, mode 6
04 01 01 08 00 02 05 00 01 11 00 01 ...   # 125 Hz
```

The report arrives about every five seconds and on change. A measurement on
the physical mouse after opening the input node showed reports at about 0.95 s,
5.94 s, 10.94 s and 15.94 s. A status read therefore waits up to seven seconds.

The twelve receiver status records in captures 67–71 use the same layout. On
USB power they report link 1, battery 100%, charge 0, sensor `0x11`, maximum
polling code 1, and the same DPI-level and lighting fields. Capture 68 changes
the polling field from code 2 (500 Hz) to code 1 (1000 Hz) after command 4;
capture 69 changes the lighting field to mode 1 after command 6. Captures 70
and 71 carry that same polling/lighting state. The wired LOD captures 72 and
73 contain no input-report-4 record; their only interrupt-IN reports are
interface-0 mouse data. This is the same input-report-4
record the compatibility gate validates.

The battery value is smoothed exactly as in the reference: the first 15
seconds after a link comes up are suppressed, a drop of a step is held for
three minutes, a rise against the expected direction for 30 minutes, and a
large jump is accepted immediately. Charge state changes are applied at once.

## 8. Feature report 5 is not a status report on this firmware

`GET_FEATURE(5)` on the physical wired mouse returns:

```text
05 31 30 31 30 01 01 00 00 00 ... 00
```

The bytes `31 30 31 30` are ASCII `"1010"`. They fail the status parser
(link byte `0x31` is outside 0/1). The reference project used feature report 5
as a status/health poll on some firmware; this application therefore tries it
only as a validated fallback. If it does not parse, the input-report-4 stream
is used. On the captured wired SM809 Pro the input stream is authoritative.

## 9. Settings memory (wired only, read-only IAP)

Feature report `0xBF` is a 136-byte report (report ID plus 135 data bytes).
The read request body is:

```text
[0] write length = 0 always
[1] read length  = 1..128
[2] command      = 0 always
[3] 0
[4..6] flash address, big endian
[7..] zero
```

The application never sends a non-zero write length or command. The response
echoes the first seven payload bytes and returns the requested data from byte
8. The dongle answers the channel itself, so memory reads are refused on the
wireless modes. Bluetooth is not a supported configuration mode at all; the
application identifies the 809d identity but closes the write gate instead of
sending configuration commands.

### Configuration sector 0x7C000

The physical 18-button firmware stores **0x87 meaningful bytes**, not the
0x81 bytes of the 16-button web-driver layout. The current factory dump
(`internal/sm809pro/testdata/flash/config_7C000_sm809pro.bin`) is:

```text
0000: 9c 8c 51 17 9c 10 01 00 10 02 00 10 04 00 40 02
0010: 00 40 03 00 30 32 02 80 94 01 70 08 07 70 00 1f
0020: 70 00 20 10 10 00 70 00 22 70 00 23 10 08 00 70
0030: 00 24 70 00 25 10 20 00 10 40 00 01 3f 0b 00 0f
0040: 00 17 00 1f 00 3f 00 9f 00 00 00 00 00 0b 00 0f
0050: 00 17 00 1f 00 3f 00 9f 00 00 00 00 00 ff 00 00
0060: 00 00 ff 00 ff 00 ff ff 00 00 ff ff ff 00 ff e2
0070: 6b 0a ff ff ff 02 02 00 01 00 14 02 01 11 00 00
0080: ff ff 02 33 01 01 01 ff ff ff ff ff ff ff ff ff
```

| Offset | Field |
|---|---|
| `0x00–0x04` | 5-byte header (`9c 8c 51 17 9c` in the factory dump) |
| `0x05–0x3A` | 18 buttons × 3 bytes, in key-packet order |
| `0x3B` | current DPI stage |
| `0x3C` | enabled DPI stage mask |
| `0x3D–0x4C` | DPI X, 8 × little-endian codes |
| `0x4D–0x5C` | DPI Y, 8 × little-endian codes |
| `0x5D–0x74` | DPI indicator colours, 8 × RGB |
| `0x75` | polling-rate code |
| `0x76` | lift-off distance |
| `0x77` | angle snap |
| `0x78` | motion sync |
| `0x79` | ripple control |
| `0x7A` | sleep minutes |
| `0x7B` | debounce (hidden command 9) |
| `0x7C` | reserved; observed `0x01` |
| `0x7D` | sensor type (`0x11` PAW3311) |
| `0x7E` | lighting/zones value (command 10) |
| `0x7F–0x81` | lighting always-on colour R, G, B |
| `0x82` | lighting mode |
| `0x83` | lighting brightness/speed byte |
| `0x84` | lighting direction byte |
| `0x85` | wake on movement |
| `0x86` | lighting off while moving |
| `0x87+` | `0xFF` padding in the observed sector |

The `0x7C` and `0x7E` meanings are inferred from the reference layout; neither
field was varied by the supplied captures. Command 10 was not exercised.

Read-back confirmed each writable field: polling at `0x75`, the 18 buttons at
`0x05–0x3A`, DPI X/Y, DPI colours, sensor options `0x77–0x79`, sleep `0x7A`,
lighting `0x7F–0x84`, LOD at `0x76`, wake `0x85` and light-off `0x86`. The LOD
read-back used the same encoder that USBPcap 70–73 confirm on the receiver
and wired mouse.

### Macro slots

See section 5.10. Macro slots are read only for buttons whose stored action
is a macro. The rest of the macro region is not interpreted.

## 10. Commit, ordering and persistence

- There is **no separate commit command** and no read-modify-write of the whole
  configuration. Each command is self-contained and acknowledged.
- The 2.4 GHz receiver has **no separate initialization, handshake or vendor
  request** in the supplied captures. Its interface 1 command channel is used
  directly after ordinary USB enumeration.
- The Windows application writes only the feature being changed:
  DPI → two command-2 packets; DPI colours → one command-3; polling → one
  command-4; LOD → one command-5; lighting → one command-6; power → one
  command-7; sensor → one command-8; a button change → the two command-1
  packets; reset → command 15.
- The two packets of commands 1 and 2 must be sent in one group with
  consecutive sequence numbers. The order within the group is fixed by the
  application (keys: first half then second; DPI: X then Y).
- After an acknowledged command the firmware updates the flash sector within
  about one second. A read through the IAP channel a few milliseconds after the
  acknowledgement may still show the old value; the hardware tests wait and
  poll for up to ten seconds.
- The receiver applied the polling and lighting changes before the application
  read the feature-6 acknowledgement (24–26 ms after `SET_REPORT`). That is
  additional status evidence for those writes, but it does not prove flash
  persistence, which cannot be read back over the dongle.
- Retries reuse the identical packet and sequence. A duplicate immediately
  previous sequence is ignored by the firmware, making the retry safe.
- The application records acknowledged groups in an app-side journal and skips
  groups whose signature matches. The journal is not a live device read. The
  read-only IAP path is the only way this application can verify the stored
  configuration, and it is wired-only.
- On a failed group the application does not record success. The failed
  group's device state is reported as unknown. The user-facing UI says that
  the mouse did not confirm all settings and does not claim persistence.
- A factory reset is one standalone command-15 packet. It is not part of the
  profile write-all path. Because the mouse's configuration changes wholesale,
  the application clears that device's app-side record after the attempt and
  never presents old signatures as matching. Local profiles are not touched.

## 11. Profiles

There is no onboard profile storage or profile-switch command in the supplied
captures and none in the reference project's command table. The mouse stores
one active configuration in flash. Local profiles belong to the application;
switching one never writes the mouse. The Windows application may keep
profiles on the host and write the selected one. The Linux application keeps
unlimited local profiles, and the `Apply to mouse` action is explicit.

## 12. Capture versus web-driver reference

| Aspect | Web-driver reference | Captured Windows application / 809e |
|---|---|---|
| Button count | 16 | 18 |
| Second key packet | 7 actions + 6 × `FF` | 9 actions |
| DPI unused slots | `FFFF` | `0000` |
| DPI colours padding | `FF` | `00` |
| Power / sensor padding | `FF` | `00` |
| Reset padding | `00` | `00` |
| Lighting | `FF, mode, bright/speed, dir` (modes 0–10) | `00, mode, 0x42, 0x01, R,G,B` (modes 0–7,15) |
| PAW3311 minimum DPI | 200 (2 × step) | 100 (1 × step), captured |
| Status | input report 4; feature 5 health poll | input report 4; feature 5 returns `"1010"` |
| Config length | `0x81` | `0x87` |
| Config buttons | 16 | 18 |
| Config lighting | mode / bright / dir | RGB / mode / bright / dir |
| Macro support | reference | captured nowhere; basic upload verified on hardware |
| 2.4 GHz receiver | not described | 04f3:809f, same report-6/status layout; commands 2, 4, 5 and 6 captured |

The old `internal/sm809pro/testdata/ref.json` fixtures are retained for the
macro encoders that the Windows captures do not exercise; the LOD fixture is
now superseded by USBPcap 70–73. The current
capture fixtures are in `internal/sm809pro/testdata/usbpcap.json` and every
`usbpcap/` file.

## 13. Confidence summary

**Confirmed by captures and hardware read-back**

- Report-6 envelope, checksum, rolling sequence and GET_REPORT(6)
  acknowledgement.
- Commands 1, 2, 3, 4, 5, 6, 7, 8 and 15 at the packet level.
- 18-button layout and all 17 captured button reassignments.
- Input-report-4 status field offsets and mode 15.
- Lighting mode/colour storage; polling, DPI, button, power, sensor and LOD
  flash storage.
- Read-only IAP configuration read and the 0x87-byte layout.
- Basic firmware macro upload, read-back and erase.
- 04f3:809f receiver: same feature-6 command/acknowledgement and input-report-4
  status layout as the wired mouse; DPI, polling, LOD and lighting writes
  captured.

**Strongly inferred**

- Mouse bits `0x20`/`0x40` are wheel up/down.
- The lighting brightness/speed and direction bytes mean what the reference
  calls "brightness/speed" and "direction"; no capture varies them, so they
  are preserved but not exposed.
- The remaining shared groups (keys, macros, DPI colours, power, sensor and
  reset) behave the same through the 809f receiver.
- The macro slot mapping and button-16 slot 12.
- Feature report 5 content is a firmware string; its exact meaning is unknown.

**Reference-only**

- Commands 9, 10 and macro commands 16/17 were not in the Windows captures
  (16 and 17 were tested on hardware; 9 and 10 are not exposed).
- Higher polling-rate codes 17/18/20 and sensors other than the PAW3311 come
  from the reference/web-driver table.

**Not supported**

- Firmware flashing, bootloader entry, IAP writes or erases.
- Lighting zones, key debounce through the UI, cursor movement in macros.
- Host-side macro execution.
- Bluetooth configuration. The vendor software does not support customization
  over Bluetooth and no Bluetooth traffic exists in the captures.

## 14. Questions that need more captures

1. Receiver writes of keys, macros, DPI colours, power, sensor and reset
   commands, and whether the receiver's IAP channel is present (the application
   refuses it regardless).
2. Lighting brightness/speed and direction: which Windows controls change
   bytes 2 and 3 of command 6, and what are the valid ranges?
3. Which Windows operation assigns a macro to buttons 17/18 (if any)?
4. The reference-only debounce (command 9) and zones (command 10) values on
   this firmware.
