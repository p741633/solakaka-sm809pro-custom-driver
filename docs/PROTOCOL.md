# SM809 Pro HID protocol

This is the protocol implemented by `internal/sm809pro` and exercised through
Linux hidraw. It is a port of the reverse-engineered reference project
[SM809-Control](https://github.com/maxim4ik163/SM809-Control) (MIT, copyright
2026 maxim4ik163), which in turn mirrors the vendor's WebHID driver
(`driver.yuandaxin-tech.com/HYX/V1000_SM809_3311`).

The encoder implementation is in
[`internal/sm809pro/protocol.go`](../internal/sm809pro/protocol.go), the reference packet fixtures are in
[`internal/sm809pro/testdata/ref.json`](../internal/sm809pro/testdata/ref.json),
and the packet-equivalence tests are in
[`internal/sm809pro/protocol_test.go`](../internal/sm809pro/protocol_test.go).

## Identities

| Mode | Reference PID | Reported physical PID | Linux HID bus |
|---|---|---|---|
| Wired USB | `04f3:026e` | `04f3:809e` | `0x0003` (USB) |
| 2.4 GHz dongle | `04f3:026f` | `04f3:809f` | `0x0003` (USB) |
| Bluetooth | `04f3:026d` | `04f3:809d` | `0x0005` (Bluetooth) |

The PID group is not sufficient by itself. The Linux gate additionally requires
the vendor HID report layout and a live status probe; see
[PID_DISCREPANCY.md](PID_DISCREPANCY.md).

## HID reports

The vendor top-level collection uses usage page `0x000A`. The reports used by
this application are:

| Report | Direction | Type | Payload after report ID | Purpose |
|---|---|---|---|---|
| `0x04` | device → host | Input | 31 data bytes (32 with ID) | Pushed status |
| `0x05` | host request | Feature | 31 data bytes (32 with ID, observed) | Status poll / health |
| `0x06` | both directions | Feature | 31 data bytes (32 with ID) | Command and acknowledgement |
| `0xBC` | — | Feature | 7 data bytes | Present in the vendor descriptor, not used |
| `0xBD/0xBE/0xBF` | — | Feature | 135 data bytes (136 with ID) | `0xBF` is the wired IAP flash channel; no 0xBD/0xBE protocol is implemented |

The Linux report-descriptor parser (`internal/sm809pro/descriptor.go`) sums
Input/Output/Feature item bits per report ID and tracks whether the item is in
a collection whose usage page is `0x000A`. The gate requires:

- vendor collections exist;
- Input report 4 is vendor-owned and has at least 10 data bytes;
- Feature report 5 is vendor-owned and has at least 10 data bytes;
- Feature report 6 is vendor-owned and has at least 31 data bytes;
- the live command node's descriptor still has those properties;
- the live status node's descriptor still exposes feature report 5;
- feature report 5 returns a plausible status with a known sensor.

Opening the feature channel may expose a report with a payload larger than 31
bytes. The protocol command itself is always 31 bytes after the report ID.
Linux's hidraw interface receives the report ID as part of the buffer.

## Command envelope

A command report has the form:

```text
report id 0x06 | cmd | seq | sub | checksum | data ... | padding
```

All payloads are padded before the checksum is inserted. Ordinary commands are
padded to 30 bytes; the checksum is inserted at index 3, producing 31 bytes.
The checksum is:

```text
(6 + sum(payload bytes before checksum)) & 0xFF
```

The leading 6 is the report ID. Macro data packets are padded to 31 bytes
before the checksum, producing a 32-byte encoder buffer; the vendor HID layer
sends the first 31 bytes after the report ID and drops the final padding zero.
`sm809pro.WirePayload` centralises this behaviour.

### Sequence numbers

- The sequence is a rolling counter over `1..255`, never 0.
- A new command gets a new sequence.
- A retry resends the identical packet with the identical sequence.
- The current sequence high-water mark is persisted in the local store and
  reserved *before* sending, so a crash cannot make the next session start with
  a recently used sequence.
- The firmware ignores a command whose sequence equals the immediately
  previous command. That is what makes the identical retry safe.

### Acknowledgement, timing and retries

The Linux sender (`internal/sm809pro/sender.go`) follows the reference timing:

1. wait `100 + 50*i` ms before attempt `i` (`i = 0,1,2`);
2. send feature report 6;
3. wait 60 ms;
4. read feature report 6; byte 1 must be `1` and the report ID must be 6.

Up to three attempts are made. The same packet and sequence are reused. If a
`SET_REPORT` fails, the sender does not read a possibly stale acknowledgement
from the previous command; it retries. A failure is reported as an unknown
device state, not as success. A successful write result is labelled
**firmware acknowledged**. It is not a proof that the flash sector was
rewritten or that a physical effect occurred.

## Status — input report 4 / feature report 5

Both reports use the same layout. Byte indices below include the report ID at
index 0; the table in the reference documentation uses indices after the ID.

| Index | Meaning |
|---|---|
| 0 | Report ID (`0x04` for input, `0x05` for the feature poll) |
| 1 | Link (`0` = mouse offline behind a dongle) |
| 2 | Current DPI level, zero-based |
| 3 | Current polling-rate code |
| 4 | Battery percentage |
| 5 | Charge state: 0 on battery, 1 charging, 2 fully charged |
| 6 | Lighting mode |
| 8 | Max polling-rate code reported by the firmware |
| 9 | Sensor type |

A status is accepted only when the link field is 0/1, the DPI level is 0..7,
the polling code is known, battery is 0..100, charge state is 0..2, the lighting
mode is 0..10, and the sensor ID is in the vendor sensor table. The application
polls feature report 5; it does not rely on continuously reading input report
4. Feature report 5 is also polled by the vendor tools and is the reliable path
on Bluetooth.

The battery display follows the reference project's behavior: readings in the
first 15 seconds after a link comes up are suppressed while a previous value is
retained, and the firmware's 10% step jitter is smoothed. Invalid or transient
reports are never displayed as real percentages. If no previous reading exists,
the UI shows an em dash.

## Commands

The firmware command value is byte 0. `D` below is the payload before checksum.
All values are decimal unless prefixed with `0x`.

| Cmd | Payload | Notes |
|---|---|---|
| 1 | `[1, seq, 1, button×9]` | Normal keys form, at most 9 buttons |
| 1 | `[1, seq, 2, …]` and `[1, seq, 18, …]` | 16-button SM809 form |
| 2 | `[2, seq, 2 or 18, curLevel, enableMask, 8×(lo,hi)]` | DPI X/Y |
| 3 | `[3, seq, 1, 8×(R,G,B)]` | DPI stage colours |
| 4 | `[4, seq, 1, rate]` | Polling rate |
| 5 | `[5, seq, 1, lod]` | 1 or 2 mm |
| 6 | `[6, seq, 1, 255, mode, 0, 0]` | Lighting mode |
| 7 | `[7, seq, 1, sleepMin, moveWakeup, moveLightOff]` | Power |
| 8 | `[8, seq, 1, angleSnap, motionSync, rippleControl]` | Sensor options |
| 9 | `[9, seq, 1, debounce]` | Hidden key debounce; not exposed |
| 10 | `[10, seq, 1, zones]` | Patched-firmware lighting zones; not exposed |
| 15 | `[15, seq, 1, 255]` | Factory reset; not exposed |
| 16 | `[16, seq, (packet<<4)|numPackets, 1+len, slot, data≤25]` | Macro data |
| 17 | `[17, seq, 1, 255, pad…]` | Erase macro area |

The two-button packet order for command 1 is the reference order:

```text
[11, 12, 13, 14, 15, 9, 10, 0, 1]  then  [2, 3, 4, 5, 8, 6, 7]
```

Array indices are zero-based; physical button numbers are one-based. A zero
key code is encoded as `FF FF FF` (unassigned).

### Button actions

Each action is three bytes:

| Kind | Bytes | Meaning |
|---|---|---|
| Mouse | `16, bits, 0` | Left 1, right 2, middle 4, back 8, forward 16 |
| Rapid fire | `48, intervalMs, count` | `count=0` fires while held |
| DPI | `64, action, 0` | 1 cycle, 2 plus, 3 minus |
| DPI lock | `80, n, 0` | `(n+1)×100` DPI for `n=1..11` |
| Disabled | `96, 0, 0` | Disable |
| Lighting toggle | `96, 4, 0` | Toggle lighting |
| Key / combo | `112, modifiers, HID usage` | modifiers bits: 1 Ctrl, 2 Shift, 4 Alt, 8 Win |
| Consumer | `128, usageLow, usageHigh` | 16-bit W3C consumer usage |
| Macro | `144, (execMode<<4)|slot, repeat` | exec 1,2,4; button 16 uses slot 12 |

### DPI

The DPI code is `dpi / sensorStep - 1`, stored little-endian; unused stages are
filled with 1600 in the reference encoder. The axis sub-value is 2 for X and 18
for Y. The sensor table is based on the vendor web driver:

| Type | Sensor | Step | Max DPI |
|---|---|---|---|
| `0x11` | PAW3311 | 100 | 24000 |
| `0x95` | PAW3395 | 50 | 26000 |
| `0x50` | PAW3950 | 50 | 30000 |
| `0x20` | PAW3220 | 100 | 8000 |
| `0x12` | PAW3212 | 100 | 4800 |
| `0x09` | PMW3809 | 100 | 6000 |
| `0x06` | S205 | 100 | 12800 |
| `0x70` | OM70 | 100 | 30000 |

The reference validates values from `2×step` up to the sensor maximum in step
increments. This application implements that rule and rejects values that do
not fit the reported sensor. Up to six DPI stages are exposed; the protocol
still sends eight storage slots.

### Polling codes

| Code | Hz |
|---|---|
| 8 | 125 |
| 4 | 250 |
| 2 | 500 |
| 1 | 1000 |
| 17 | 2000 |
| 18 | 4000 |
| 20 | 8000 |

The offered UI options follow the vendor web driver's max-rate logic in
`SupportedPollingRates`. The base range 125–1000 Hz is always offered; higher
rates require the corresponding max-rate code from the status report. A
profile value the current connection does not report as supported is shown
with a warning and rejected on apply.

### Lighting

The SM809 lighting scheme carries only the mode:

| Mode | Name |
|---|---|
| 0 | Off |
| 1 | Twinkling stars |
| 2 | Colorful streaming |
| 3 | Seven-color stretch |
| 4 | Seven-color flashing |
| 5 | Colorful breathing |
| 6 | Explosion flash |
| 7 | Colorful coverage |
| 8 | Red |
| 9 | Green |
| 10 | Blue |

The brightness/speed/RGB parameters described for other vendor schemes are not
present in the SM809 scheme, so the UI does not show them.

### Macros

Event streams are encoded in 3-byte events, sorted by the event index:

- Delay: 12-bit milliseconds high nibble + low byte, third byte 0.
- Cursor move: encoded by the reference (0x40/0x41/0x50/0x51) but **not
  accepted by validation or exposed in the UI**; the stock firmware loses it.
- Key down/up: key usage or modifier/mouse button bits, the delay of the next
  event, and a kind bitmask. Key-up sets bit 7.

Limits:

- per macro: 15 packets × 25 data bytes = 375 bytes (125 three-byte actions);
- maximum delay 4095 ms;
- the firmware ignore/accept behavior for a duplicate sequence applies to macro
  packets too.

The macro button code uses `execMode` 1 (while held), 2 (repeat N times) or 4
(until any key), with the slot equal to the physical button number and button
16 using slot 12. The UI exposes the reference's 1/2/3 execute labels.

### Memory (IAP) channel

The IAP report `0xBF` is used only over the wired identity. A request payload
(after the report ID) is 135 bytes:

```text
[writeLen=0, readLen=1..128, cmd=0, 0, addrHigh, addrMid, addrLow, data...]
```

Reads set only the read length and address; `writeLen` and `cmd` are always
zero. The firmware executes an IAP command only when both length bytes are
zero, and this implementation never sends an IAP write or command. The reply
must echo the first 7 payload bytes; any mismatch is rejected.

Settings flash layout from the reference (wired only):

| Region | Address | Contents |
|---|---|---|
| config | `0x7C000` | 0x81 bytes of settings |
| macro slots | `0x7D000 + (slot−1)×0x200` for slots 1–8; `0x7B000 + (slot−9)×0x200` for slots 9–15 | 512 bytes each |
| optional zones signature | `0x41C00` | checked read-only; never written |

The config fields used by the decoder are buttons at `0x05..0x34`, current DPI
at `0x38`, DPI mask `0x39`, DPI X values at `0x3A`, DPI colours at `0x5A`,
polling at `0x72`, LOD at `0x73`, sensor toggles at `0x74`, sleep at `0x77`,
debounce at `0x78`, sensor type at `0x7A`, zones at `0x7B`, lighting at
`0x7C`, wake at `0x7F` and lighting-off at `0x80`.

The application reads the config and macro sectors twice and compares both
passes. It does not read Bluetooth pairing data. A read-only decode creates a
new local profile. It does not activate it or write anything to the mouse.

## Vendor behavior and limitations

- **Settings flash rewrite:** the reference documents that every accepted
  configuration command dirties a flash block and the main loop rewrites a
  sector. This application does not send command sequences at startup or on
  profile browsing. It writes only explicitly requested command groups and
  skips groups already recorded as acknowledged/read back.
- **No configuration read-back in the usual sense:** the protocol's
  configuration commands are write commands. Only the wired IAP channel reads
  the settings sectors.
- **Firmware updates:** a vendor updater erases settings and dongle pairing.
  This application never starts an updater or writes firmware. It does not
  repair pairing.
- **Optional zones firmware:** the zone split is a third-party patch. Stock
  firmware stores but ignores command 10. This application only detects the
  known signature during a wired memory read.
- **Cursor movement:** encoded in the reference for fixture equivalence, but
  rejected by `ValidateMacro` and absent from the UI because the firmware does
  not execute it correctly.

## Verification status

The encoder tests compare generated packets byte-for-byte with the reference
fixtures for keys, DPI, DPI colours, polling, LOD, power, sensor, lighting,
reset and macros. See [TEST_RESULTS.md](TEST_RESULTS.md). Physical verification
on the user's SM809 Pro is still required; see
[HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md).
