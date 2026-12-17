# USBPcap analysis of the SOLAKAKA SM809 Pro

## Scope

`usbpcap/` contains 70 Windows USBPcap captures taken with Wireshark 5.0.0 on
Windows 11 (26100). Files `00`–`66` are the wired mouse; files `67`–`69` are
the 2.4 GHz receiver. The files are named after the user operation performed
in the vendor Windows application, for example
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

The wireless target in captures `67`–`69` is:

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
4. Keep only control `SET_REPORT` requests with `bmRequestType=0x21`,
   `bRequest=9`, `wValue=0x0306`, `wIndex=1` and their 32-byte HID data, the
   `GET_REPORT` feature-6 completions, and interrupt-IN input reports with
   report ID 4.
5. Record every other HID class or vendor control request on the target
   device. The fixture contains none for all 70 captures.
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

Totals: **70 captures, 97 report-6 writes, 97 acknowledgement reads, 157 input
status reports**. Wired-only totals are 67 captures, 92 writes, 92
acknowledgements and 147 status reports.

### Command distribution

| Cmd | Writes |
|---|---|
| 1 (keys) | 34 |
| 2 (DPI) | 20 |
| 3 (DPI colours) | 4 |
| 4 (polling) | 5 |
| 6 (lighting) | 14 |
| 7 (power) | 11 |
| 8 (sensor) | 7 |
| 15 (reset) | 2 |

Commands 5, 9, 10, 16 and 17 do not occur in the supplied captures.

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

The three receiver captures are separate sessions: capture 67 starts at
sequence 1 (three packets), capture 68 at 1 and capture 69 at 5. The sequence
is therefore a per-session rolling value, not a permanent device identifier.
The Linux application persists its own high-water mark so a new session never
repeats the last command it sent.

## Timing

- `SET_REPORT(6)` to `GET_REPORT(6)` request: about **60–75 ms** in the wired
  captures and **63–66 ms** in the receiver captures (observed 60.4, 65.9,
  66.4, 72.3 and 74.9 ms on the wire, and 64/63/66 ms over the receiver).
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

Every one of the 97 report-6 SET requests is followed by a `GET_REPORT(6)` that
returns:

```text
06 01 00 00 ... 00
```

That is report ID 6, byte 1 = 1. No other acknowledgement form appears in the
captures, including the five writes through the 2.4 GHz receiver. The Windows
application did not read the acknowledgement from input report 4; input report
4 is status.

## Status reports

The 157 input report 4 records include changing DPI level, polling code,
battery, charge state and lighting mode. Examples:

```text
040100040001060001110001...   # charging; DPI 0; 250 Hz; mode 6
040101020002020001110001...   # DPI 2; 500 Hz; 100%; mode 2
040101026402020001110001...   # after reset: 100%, full, mode 2
0401010200020f0001110001...   # mode 15 (Always on)
040101080002050001110001...   # 125 Hz
```

The receiver's ten status records use the same layout. On USB power they report
link 1, battery 100%, charge 0, sensor `0x11`, maximum polling code 1 and the
same DPI-level/lighting fields. Capture 68 changes the polling code from 2
(500 Hz) to 1 (1000 Hz); capture 69 changes the lighting mode from 2 to 1.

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

## What the captures do not contain

- No HID report descriptor request. The report descriptors used by the
  application were read from the live device through sysfs/hidraw and are
  recorded in [USB_PROTOCOL.md](USB_PROTOCOL.md).
- No `GET_FEATURE(5)` request. The Windows application consumes input report 4;
  feature report 5 is not trusted as status.
- No IAP/`0xBF` read. The settings-memory layout was read from the hardware
  separately, read-only.
- No macro operation, profile switching or onboard-profile command.
- No writes of commands 5, 9, 10, 16 or 17.
- No 04f3:809d Bluetooth traffic.
- No receiver writes of commands 1 (keys), 3 (DPI colours), 5 (LOD), 7
  (power), 8 (sensor), 15 (reset), 16/17 (macros), and no IAP/`0xBF` request
  through the receiver.
- No vendor control request through the receiver other than the feature-report-6
  command channel and its acknowledgement.
- No Windows lighting brightness, speed or direction change; those bytes are
  constant in all captures.

## Confidence

**Confirmed by the captures:** report-6 envelope and checksum; rolling sequence;
GET_REPORT acknowledgement; commands 1, 2, 3, 4, 6, 7, 8 and 15 on the wired
mouse; the 18-button order and all 17 reassignments; the lighting
mode/colour layout; status input report 4 field behaviour.

**Confirmed by the receiver captures:** the 04f3:809f receiver uses the same
feature-report-6 envelope, checksum, sequence, GET_REPORT acknowledgement,
input-report-4 status and USB interface layout as the wired mouse; commands 2
(DPI), 4 (polling) and 6 (lighting) were written through it and its status
changed accordingly. The receiver itself has no separate bootstrap sequence in
these captures.

**Confirmed by captures plus hardware read-back:** flash persistence and the
0x87-byte configuration layout; control of polling, DPI, buttons, lighting,
power, sensor and LOD.

**Strongly inferred:** the semantic names of mouse bits 32/64 and of the
opaque lighting brightness/speed and direction bytes; the remaining shared
groups (keys, macros, DPI colours, LOD, power, sensor) behaving the same
through the 809f receiver; the 809d Bluetooth protocol sharing the 809e layout.

**Reference-only:** commands 5, 9, 10, 16/17 (some hardware-tested as noted),
higher polling codes and sensors other than PAW3311.

**Unsupported:** firmware flashing, IAP writes, factory reset from the UI,
lighting zones, cursor movement in macros, host-side macro execution.
