# USBPcap analysis of the SOLAKAKA SM809 Pro

## Scope

`usbpcap/` contains 74 Windows USBPcap captures taken with Wireshark 5.0.0 on
Windows 11 (26100). Files `00`–`66` and `72`–`73` are the wired mouse; files
`67`–`71` are the 2.4 GHz receiver. The files are named after the user
operation performed in the vendor Windows application, for example
`06-dpi[2]-1600-to-24000[max].pcapng` or
`60-button[13]-to-l.pcapng`.

The captures are bus-wide: they include enumeration and traffic from unrelated
USB devices. Every conclusion below is based on frames filtered to the target
device (its device descriptor and address) in that capture.

The wired target is:

- VID:PID `04f3:809e`, `bcdDevice` `0x0109`, product string `SM809Pro`.
- Two HID interfaces: interface 0 (boot mouse, endpoint `0x81`) and interface 1
  (vendor HID, endpoint `0x82`, report descriptor 189 bytes).
- The vendor interface is the one carrying feature report 6 and input report 4.
- The address changed between captures (for example `26` and `28`) after
  re-enumeration; the parser therefore finds the device descriptor in each file
  instead of assuming an address.

The wireless target in captures `67`–`71` is:

- VID:PID `04f3:809f`, `bcdDevice` `0x0109`.
- The same 59-byte configuration descriptor as the wired mouse: two HID
  interfaces, interface 0 boot mouse on endpoint `0x81` and interface 1 vendor
  HID on endpoint `0x82`, with the same 73/189-byte report-descriptor lengths.
- Interface 1 carries feature report 6 and input report 4, exactly as on the
  wired mouse.
- No receiver-specific bootstrap, authentication, mode-switch or vendor
  control request appears before the first configuration write.

## Unrelated devices present in the captures

A typical capture contains descriptors or traffic for these other devices (not
part of the analysis):

```text
046d:c548 04f2:b79c 0b05:17a0 2109:0812 2109:2812
342d:e51a 373b:104d 8087:0033
```

They are filtered out by the device descriptor scan. The target's address is
taken from the `04f3:809e` or `04f3:809f` device descriptor in the same
capture.

## Method

1. Parse every pcapng Enhanced Packet Block.
2. Parse the USBPcap pseudo-header (control transfers use a 28-byte header,
   interrupt transfers a 27-byte header in these files).
3. Find the `12 01 ... f3 04 9e 80` (wired) or `12 01 ... f3 04 9f 80`
   (2.4 GHz receiver) device descriptor and remember its device address and
   identity.
4. Keep control `SET_REPORT` requests with `bmRequestType=0x21`,
   `bRequest=9`, `wValue=0x0306`, `wIndex=1` and their 32-byte HID data, the
   `GET_REPORT` feature-6 completions, interrupt-IN input reports with report
   ID 4, and a per-endpoint/per-report-ID summary of every interrupt-IN
   report.
5. Record every other HID class or vendor control request on the target
   device. The fixture contains none for all 74 captures.
6. Validate every report-6 checksum with the production checksum function.

`tools/usbpcap_extract.py` implements this and writes
`internal/sm809pro/testdata/usbpcap.json`, which is the regression fixture used
by `internal/sm809pro/usbpcap_test.go`.

```bash
python3 tools/usbpcap_extract.py
```

## Capture inventory

| Files | Operation | Command | Report-6 writes |
|---|---|---|---|
| `00-charging-status` | Idle status/charging | none | 0 |
| `01-restore-default` | Restore default | 15 | 1 |
| `02`–`05` | Keep motion wakeup / lighting off while moving | 7 | 4 |
| `06`–`08` | DPI value at stage 2 (24000, 100, 1600) | 2 | 6 |
| `09`–`12` | DPI stage-2 colour (green, red, 255-0-128, blue) | 3 | 4 |
| `13`–`18` | Active DPI stage | 2 | 12 |
| `19`–`30` | Lighting effects and static colours | 6 | 12 |
| `31`–`34` | Polling rate | 4 | 4 |
| `35`–`41` | Sleep time | 7 | 7 |
| `42`–`48` | Motion sync, angle snap, ripple | 8 | 7 |
| `49`–`65` | Button reassignment (all except button 12) | 1 | 34 |
| `66-restore-default` | Restore default | 15 | 1 |
| `67-2.4ghz-dpi-1600-to-1400` | Receiver: DPI stage 2 + lighting refresh | 2, 6 | 3 |
| `68-2.4ghz-polling-rate-500-to-1000` | Receiver: polling rate | 4 | 1 |
| `69-2.4ghz-color-[colorful breathing]-to-[starts twinkle]` | Receiver: lighting mode | 6 | 1 |
| `70-mouse-lod-height-2mm-to-1mm` | Receiver: lift-off distance 2 mm → 1 mm | 5 | 1 |
| `71-mouse-lod-height-1mm-to-2mm` | Receiver: lift-off distance 1 mm → 2 mm | 5 | 1 |
| `72-wired-mouse-lod-height-2mm-to-1mm` | Wired: lift-off distance 2 mm → 1 mm | 5 | 1 |
| `73-wired-mouse-lod-height-1mm-to-2mm` | Wired: lift-off distance 1 mm → 2 mm | 5 | 1 |

Totals: **74 captures, 101 report-6 writes, 101 acknowledgement reads, 159
input status reports**. Wired-only totals are 69 captures, 94 writes, 94
acknowledgements and 147 status reports. Receiver totals are 5 captures,
7 writes, 7 acknowledgements and 12 status reports.

### Command distribution

| Cmd | Writes |
|---|---|
| 1 (keys) | 34 |
| 2 (DPI) | 20 |
| 3 (DPI colours) | 4 |
| 4 (polling) | 5 |
| 5 (LOD) | 4 |
| 6 (lighting) | 14 |
| 7 (power) | 11 |
| 8 (sensor) | 7 |
| 15 (reset) | 2 |

Receiver-only distribution: command 2 (2 packets), 4 (1), 5 (2) and 6 (2).
Command 5 appears on both connection modes (two wired writes in 72/73 and two
receiver writes in 70/71). Commands 1, 3, 7, 8 and 15 appear only on the wired
mouse. Commands 9, 10, 16 and 17 do not occur in the supplied captures.

## Sequence numbers

The wired captures form one application session whose sequence values run from
1 to 117. They increase by one for every report-6 packet, including both
packets of command 1 and both axes of command 2. The gap at 103/104 corresponds
to the skipped button 12 (left click, which the user did not reassign). The
captures confirm:

- `seq` is the byte at report offset 2.
- A group's packets are consecutive.
- The sequence does not reset between separate wired captures; the provider
  kept one rolling counter for that session.

The receiver captures are separate sessions: capture 67 starts at sequence 1
(three packets), capture 68 at 1, capture 69 at 5, capture 70 at `0x19` and
capture 71 at `0x1a`. Captures 70 and 71 are one session with consecutive
values. Captures 72 and 73 are separate wired sessions with sequence values
`0x0b` and `0x0c`; they do not continue the 1–117 session of captures 00–66.
The sequence is therefore a per-session rolling value, not a permanent device
identifier. The Linux application persists its own high-water mark so a new
session never repeats the last command it sent.

## Timing

- `SET_REPORT(6)` to `GET_REPORT(6)` request: about **60–75 ms** in the wired
  captures and **62–66 ms** in the receiver captures (observed 60.4, 65.9,
  66.4, 72.3 and 74.9 ms on the wire, and 62.3–66.4 ms over the receiver,
  including 62.6 ms and 62.3 ms in captures 70 and 71; the wired LOD captures
  72 and 73 measure 65.1 and 63.3 ms).
- The next `SET_REPORT` follows about **0–1 ms after the acknowledgement**.
- Input report 4 is pushed about every **5 seconds**; a hardware measurement
  from an open input node showed arrivals at 0.95, 5.94, 10.94 and 15.94 s.
- In receiver capture 68 the input-report-4 polling code changed 26 ms after
  `SET_REPORT(6)` and before the acknowledgement read; in capture 69 the
  lighting mode changed 24 ms after the write. The receiver therefore applies
  the setting before the application reads the feature-6 acknowledgement.
- The flash sector reflects an acknowledged command within about **one second**
  (measured by IAP read-back on the hardware, which is not part of the capture
  files).

## Acknowledgement reads

Every one of the 101 report-6 SET requests is followed by a `GET_REPORT(6)` that
returns:

```text
06 01 00 00 ... 00
```

That is report ID 6, byte 1 = 1. No other acknowledgement form appears in the
captures, including the seven writes through the 2.4 GHz receiver and the two
wired LOD writes. The Windows application did not read the acknowledgement
from input report 4; input report 4 is status.

Captures 70–73 request the GET_REPORT control transfer for feature report 6
with `wLength=136` (the size used for the 0xBF/0xBD/0xBE style reports) while
the completion returns the usual 32-byte report-6 acknowledgement. The
SET_REPORT is still 32 bytes. The reason for the larger request length is not
explained by the captures or the known report descriptor; the acknowledgement
bytes themselves are identical to every other capture. The application uses
the descriptor-declared 32-byte report and does not reproduce the oversized
request.

## Status reports

The 159 input report 4 records include changing DPI level, polling code,
battery, charge state and lighting mode. Examples:

```text
040100040001060001110001...   # charging; DPI 0; 250 Hz; mode 6
040101020002020001110001...   # DPI 2; 500 Hz; 100%; mode 2
040101026402020001110001...   # after reset: 100%, full, mode 2
0401010200020f0001110001...   # mode 15 (Always on)
040101080002050001110001...   # 125 Hz
```

The receiver's twelve status records use the same layout. On USB power they report
link 1, battery 100%, charge 0, sensor `0x11`, maximum polling code 1 and the
same DPI-level/lighting fields. Capture 68 changes the polling code from 2
(500 Hz) to 1 (1000 Hz); capture 69 changes the lighting mode from 2 to 1.
Capture 67 reports polling code 2 (500 Hz) and lighting mode 2. Captures 70
and 71 follow the earlier polling and lighting changes and report polling code
1 (1000 Hz) and lighting mode 1; both still report link 1, battery 100%,
charge 0 and sensor `0x11`.

The wired LOD captures 72 and 73 contain no input report 4 at all. Their only
interrupt-IN traffic is interface 0 (endpoint `0x81`) mouse data with report
IDs `0x00` and `0x01`; there is no status record and no feature-report read
other than the `GET_REPORT(6)` acknowledgement. The application therefore does
not expect a status change after a wired LOD write.

The status-after-reset frames show the factory state used by the application:
polling code 2 (500 Hz), lighting mode 2, active DPI stage 1 zero-based, full
battery, charging state 2. The default button table in the captures and the
factory flash read-back differ only for button 10's rapid-fire interval
(16 ms in the capture, 50 ms in the flash).

## Lighting captures in detail

From capture 19 onward the Windows application changes the lighting mode and
always sends the currently stored RGB colour:

| Capture | Mode sent | Body after checksum |
|---|---|---|
| 19 | 6 (explosion flash) | `00 06 42 01 00 ff ff` |
| 20 | 7 (coverage) | `00 07 42 01 00 ff ff` |
| 21 | 0 (off) | `00 00 42 01 00 ff ff` |
| 22 | 15 (always on, aqua) | `00 0f 42 01 00 ff ff` |
| 23 | 15, green | `00 0f 42 01 00 ff 00` |
| 24 | 15, yellow | `00 0f 42 01 ff ff 00` |
| 25 | 15, blue | `00 0f 42 01 00 00 ff` |
| 26–30 | effects 1–5, stored blue | `00 mode 42 01 00 00 ff` |

The constant bytes are the scheme byte `0x00`, the opaque brightness/speed
`0x42` and direction `0x01`. The captured status reports confirm mode 15 as a
valid mode.

## Key captures in detail

The 17 button captures change button 1 through 18 to `a` through `q` (skipping
button 12). For each capture both 32-byte reports were compared against the
production encoder. The second report contains nine actions; the old
web-driver's seven actions plus six `FF` padding bytes would have destroyed
buttons 17 and 18.

## Lift-off distance captures in detail

Captures 70 and 71 were taken on the `04f3:809f` receiver; captures 72 and 73
were taken on the wired `04f3:809e` mouse. Each contains exactly one report-6
write and its `GET_REPORT(6)` acknowledgement. No other HID class or vendor
control request appears, so changing LOD needs no initialization, handshake or
additional feature report. The receiver captures contain one input-report-4
status each; the wired captures contain no status at all.

| Capture | Target | Operation | Command-5 data after `sub=1` | Wire checksum | Status record |
|---|---|---|---|---|---|
| 70 | receiver | 2 mm → 1 mm | `01` | `0c` | 1 |
| 71 | receiver | 1 mm → 2 mm | `02` | `0e` | 1 |
| 72 | wired | 2 mm → 1 mm | `01` | `fe` | none |
| 73 | wired | 1 mm → 2 mm | `02` | `00` | none |

The four complete wires are:

```text
06 05 19 01 0c 01 ff ff ... ff   # capture 70, receiver, 2 -> 1 mm, seq 0x19
06 05 1a 01 0e 02 ff ff ... ff   # capture 71, receiver, 1 -> 2 mm, seq 0x1a
06 05 0b 01 fe 01 ff ff ... ff   # capture 72, wired,    2 -> 1 mm, seq 0x0b
06 05 0c 01 00 02 ff ff ... ff   # capture 73, wired,    1 -> 2 mm, seq 0x0c
```

The checksum is at report offset 4, after the `sub=1` byte, and is computed
over the report ID (`06`), the command, sequence and `sub` bytes, the LOD
value and all `FF` padding. That makes the checksum bytes `0c`, `0e`, `fe` and
`00` look like a second payload byte if the checksum position is misread. They
are not payload. The LOD value itself is a single byte: `01` for 1 mm and `02`
for 2 mm. The wired and receiver wires differ only in the rolling sequence
(and therefore the checksum); command `05`, `sub=01`, the value byte and the
`FF` padding are identical. This is the same four-byte prefix and `FF` padding
as the web-driver reference, so the production encoder required no change; the
captures supply wired-path evidence and confirm the two values on both modes.

No status field carries LOD, and no capture contains a command-5 read or a
feature-report read other than the standard acknowledgement. The wired
captures 72 and 73 still contain no IAP read, so the flash byte after the
wired LOD write is not directly observed in these captures. On the wired mouse
the flash byte at `0x76` is the LOD value; the application reads that byte
through the read-only IAP path and decodes it with the same 1/2 mapping. A
separate hardware round-trip of the same encoder changed that byte 2 → 1 → 2
on the wired mouse. The receiver has no captured read path and the application
refuses its IAP channel, so LOD is write-only over 2.4 GHz. The new wired
observation is capture-verified; the receiver write remains capture-verified
without a receiver hardware test.

## Reset captures in detail

Captures 01 and 66 each contain one command-15 write and no follow-up command:

```text
06 0f 01 01 16 ff 00 ... 00   # capture 01, seq 0x01
06 0f 75 01 8a ff 00 ... 00   # capture 66, seq 0x75
```

The body is a single `0xFF`; the remaining bytes are zero padding and the
checksum is at report offset 4. The next input-report-4 status shows active DPI
level 1, polling code 2 (500 Hz) and lighting mode 2. There is no additional
set-up packet after the acknowledgement. The captures do not read the full
flash, so the button, DPI-stage and macro contents restored by a reset are not
directly observed; the factory flash dump and the application's 18-button
default table are the separate evidence for those defaults.

## What the captures do not contain

- No HID report descriptor request. The report descriptors used by the
  application were read from the live device through sysfs/hidraw and are
  recorded in [USB_PROTOCOL.md](USB_PROTOCOL.md).
- No `GET_FEATURE(5)` request. The Windows application consumes input report 4;
  feature report 5 is not trusted as status.
- No IAP/`0xBF` read. The settings-memory layout was read from the hardware
  separately, read-only.
- No macro operation, profile switching or onboard-profile command.
- No writes of commands 9, 10, 16 or 17.
- No LOD read-back or status field on either connection mode. LOD writes are
  present on both (receiver 70/71 and wired 72/73), but no capture contains a
  command-5 read request.
- No read-back of the flash contents after the LOD writes or after reset.
- No 04f3:809d Bluetooth traffic.
- No receiver writes of commands 1 (keys), 3 (DPI colours), 7 (power), 8
  (sensor), 15 (reset), 16/17 (macros), and no IAP/`0xBF` request through the
  receiver.
- No vendor control request through the receiver other than the feature-report-6
  command channel and its acknowledgement.
- No Windows lighting brightness, speed or direction change; those bytes are
  constant in all captures.

## Implementation map

| Operation | Captures | Protocol encoder | Application / GUI | Verification |
|---|---|---|---|---|
| Report-6 envelope and acknowledgement | all | `SetChecksum`, `WirePayload`, `ParseCommandAck`, `SendCommandTimed` in `internal/sm809pro` | `internal/device/backend.go`, `internal/hidraw` | Byte-exact against every capture; wired hardware tested |
| Factory reset (command 15) | 01, 66 | `EncodeReset`, `BuildGroup(GroupReset)` | `internal/app/reset.go`, Device page button, `internal/app/handlers.go` | Wire compared with both captures; new UI flow tested against the mock backend, not hardware |
| Power / wake (command 7) | 02–05, 35–41 | `EncodePower` | Performance page, profile apply | Byte-exact; wired hardware round-trip |
| DPI (command 2) | 06–08, 13–18, 67 | `EncodeDPI` | Performance page, profile apply | Byte-exact; wired hardware round-trip; receiver DPI X/Y captured |
| DPI indicator colours (command 3) | 09–12 | `EncodeDPIColors` | Performance page per-stage colour inputs | Byte-exact; wired hardware read-back; no receiver capture |
| Polling rate (command 4) | 31–34, 68 | `EncodePollRate` | Performance page | Byte-exact; wired hardware round-trip; receiver captured |
| LOD height (command 5) | 70–73 | `EncodeLOD`, `LODValue`, `DecodeLOD` | Performance page LOD select, profile apply | Byte-exact on receiver and wired; wired flash read-back at `0x76` and hardware round-trip; receiver captured, not hardware tested |
| Lighting (command 6) | 19–30, 67, 69 | `EncodeLighting` | Lighting page | Byte-exact; wired hardware storage tested; receiver captured |
| Sensor options (command 8) | 42–48 | `EncodeSensor` | Performance page | Byte-exact; wired hardware round-trip |
| Button actions (command 1) | 49–65 | `EncodeKeys` | Keys page | Byte-exact for all 17 reassignments; wired hardware round-trip |
| Flash read-back | none | `ReadIAP`, `DecodeMouse` | Device page read action | Wired hardware only; never over the receiver |

The operation-specific GUI and apply paths are described in
[USB_PROTOCOL.md](USB_PROTOCOL.md). No Bluetooth path is implemented: the
`04f3:809d` identity is recognized only so the application can explain why the
write gate stays closed.

## Known uncertainties

- LOD writes over the 2.4 GHz receiver are acknowledged, but no receiver
  capture contains a flash read. Persistence of the wireless LOD write is
  therefore not directly proven by the captures; the wired flash read-back and
  hardware round-trip are separate evidence.
- The wired LOD captures 72 and 73 also contain no flash read, so wired
  persistence is established by the separate hardware read-back, not by the
  capture.
- Captures 70–73 issue `GET_REPORT(6)` with `wLength=136` while the
  completion is the usual 32-byte acknowledgement. The reason is not known.
  The application uses the descriptor-declared 32-byte report and does not
  reproduce the oversized request.
- The post-reset status proves only the active DPI stage, polling code and
  lighting mode. The captured reset does not read the full flash, so the
  restored button table, DPI values, colours, power, sensor and macro contents
  are inferred from the factory flash dump rather than observed after reset.
- Receiver captures do not cover keys, DPI colours, power, sensor, reset,
  macros or any IAP read. Those remain on the shared 809x path and are marked
  unverified for the receiver in the application.
- No Bluetooth traffic exists in the supplied captures. Bluetooth
  configuration is explicitly out of scope and is not implemented.

## Confidence

**Confirmed by the captures:** report-6 envelope and checksum; rolling sequence;
GET_REPORT acknowledgement; commands 1, 2, 3, 4, 5, 6, 7, 8 and 15 on the wired
mouse; the 18-button order and all 17 reassignments; the lighting
mode/colour layout; status input report 4 field behaviour; the command-15
reset and its post-reset status; the command-5 LOD write on the wired mouse
(72/73) and its absence from the status stream.

**Confirmed by the receiver captures:** the 04f3:809f receiver uses the same
feature-report-6 envelope, checksum, sequence, GET_REPORT acknowledgement,
input-report-4 status and USB interface layout as the wired mouse; commands 2
(DPI), 4 (polling), 5 (LOD, 1 mm and 2 mm) and 6 (lighting) were written
through it; the polling and lighting status changed after their writes. The
receiver itself has no separate bootstrap sequence in these captures.

**Confirmed by comparison of wired and receiver captures:** the command-5 LOD
wire layout is the same on both paths (command `05`, `sub=01`, value `01`/`02`,
`FF` padding, checksum at wire offset 4). The only differences are the rolling
sequence and its checksum, and the presence of a status record only on the
receiver.

**Confirmed by captures plus hardware read-back:** flash persistence and the
0x87-byte configuration layout; control of polling, DPI, buttons, lighting,
power, sensor and LOD on the wired mouse.

**Strongly inferred:** the semantic names of mouse bits 32/64 and of the
opaque lighting brightness/speed and direction bytes; the remaining shared
groups (keys, macros, DPI colours, power, sensor) behaving the same through
the 809f receiver.

**Reference-only:** commands 9, 10, 16/17 (some hardware-tested as noted),
higher polling codes and sensors other than PAW3311.

**Unsupported:** firmware flashing, IAP writes, lighting zones, cursor movement
in macros, host-side macro execution and Bluetooth configuration (out of
scope; no Bluetooth capture exists).
