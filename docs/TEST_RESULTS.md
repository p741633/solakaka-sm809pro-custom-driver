# Test and build results

**Date:** 2026-12-17
**Host:** Arch Linux, x86_64 (kernel 7.3.9)
**Toolchain:** Go 1.27.5, gcc, GTK 3, WebKitGTK 4.1, Firefox 162.0.1,
geckodriver 0.37.1
**Hardware:** a physical SOLAKAKA SM809 Pro (`04f3:809e`, wired) was connected
for the hardware runs below.

## Go tests

```bash
go test -count=1 ./...
```

Result: exit code 0.

```text
?   solakaka-sm809pro/cmd/solakaka-sm809pro  [no test files]
ok  solakaka-sm809pro/internal/app           0.065s
ok  solakaka-sm809pro/internal/device        0.022s
?   solakaka-sm809pro/internal/gui           [no test files]
ok  solakaka-sm809pro/internal/hidraw        0.027s
ok  solakaka-sm809pro/internal/platform      0.032s
ok  solakaka-sm809pro/internal/sm809pro      0.027s
ok  solakaka-sm809pro/internal/store         0.035s
ok  solakaka-sm809pro/internal/usb           0.023s
ok  solakaka-sm809pro/web                    0.017s
```

A race-enabled run also passed:

```bash
go test -race -count=1 ./...
```

Result: exit code 0 for every package.

The protocol suite now includes:

- `TestUSBPcapFixtureIntegrity` — 74 captures (69 wired, 5 receiver), 101
  report-6 SET requests, all checksums match the production checksum
  function, all 101 acknowledgement reads are `06 01…`, all 159
  input-report-4 records parse, and the command list contains
  1/2/3/4/5/6/7/8/15 but not 9/10/16/17. Each capture also records the
  target device descriptor, configuration descriptor, connection mode and a
  summary of every interrupt-IN endpoint/report ID with its count.
- `TestWirelessCapturesIdentifyTheReceiver` — checks `04f3:809f`, the wireless
  mode, the USB bus, the same two-interface configuration descriptor as the
  wired mouse and that the wireless mode refuses the wired IAP read.
- `TestWirelessEncodersMatchCapturedCommands` — byte-for-byte comparisons for
  receiver DPI X/Y (capture 67), the lighting refresh (67), polling (68) and
  lighting mode 1 (69), plus LOD 1 mm (70) and 2 mm (71).
- `TestWiredLODCapturesMatchCommandFiveEncoder` — byte-for-byte comparisons
  for wired LOD 1 mm (72) and 2 mm (73), proof that the wired and receiver
  wires differ only in sequence/checksum, and that the wired captures contain
  no status response or other HID read request.
- `TestWirelessCaptureEvidenceScope` and
  `TestWirelessStatusReportsConfirmAppliedChanges` — the receiver captures
  contain only commands 2, 4, 5 and 6, their acknowledgements are `06 01…`, the
  status layout matches the wired one and the polling/lighting status fields
  change after the writes.
- `TestEncodersMatchCapturedCommands` — byte-for-byte comparisons for reset,
  DPI X/Y, the 100-DPI minimum, DPI colours, polling, three lighting cases,
  power (wake and sleep) and sensor options.
- `TestKeyPacketsMatchEveryButtonCapture` — walks all 17 button captures and
  compares both 9-action packets, verifying the 18-button order and defaults.
- `TestDecodePhysicalSM809ProConfig` — decodes the real flash dump, checks the
  DPI/lighting/power/sensor/button fields and builds every command group.
- `TestDecodeMouseRejectsUnknownStoredLOD` and
  `TestDecodeLODMatchesTheCapturedValueMapping` — the stored LOD byte 1/2 maps
  to 1/2 mm and any other stored value is rejected rather than defaulted.
- `TestParseCommandAckAcceptsCapturedShape`,
  `TestParseCommandAckRejectsUnexpectedResponses` and
  `TestSendCommandRejectsMalformedAcknowledgement` — the strict 32-byte
  acknowledgement parser rejects wrong report IDs, lengths, ack bytes and
  non-zero payloads.
- `TestSchema1ProfileMigratesTo18ButtonsAndCapturedLighting` — verifies that a
  schema-1 16-button profile with lighting mode 9 becomes an 18-button profile
  with mode 15/green, preserving existing buttons.
- `TestMacroAndUncapturedReferenceCommands` — keeps the reference fixtures for
  the macro encoders that the Windows captures do not exercise.
- `web` tests — the embedded UI has markers for buttons 1..18 and does not
  expose protocol diagnostics or reverse-engineering notes.

The old `TestEncodersMatchReference` reference-layout assertions for 16-button
keys, FF-padded DPI and mode-only lighting were replaced because the Windows
captures show a different layout. The reference fixture files are retained.

The USBPcap 72/73 analysis pass added the wired LOD, strict acknowledgement and
LOD-decoder tests above. Those automated tests ran without hardware access.
The seven physical round-trip results below are from the earlier wired session
and were not repeated for this pass; in particular, the tightened
acknowledgement validator has not yet been exercised on a physical mouse. The
optional browser smoke test was not run in this pass because geckodriver was
not available; `node --check web/app.js` passed.

## Hardware tests

```bash
SM809PRO_HARDWARE_TEST=1 go test -tags hardware ./internal/device \
  -run TestHardware -v -count=1
```

Result: all seven tests passed (2026-12-17).

```text
--- PASS: TestHardwarePollingRoundTrip (0.96s)
--- PASS: TestHardwareKeyMappingRoundTrip (1.69s)
--- PASS: TestHardwareLightingRoundTrip (1.71s)
--- PASS: TestHardwareDPIRoundTrip (2.15s)
--- PASS: TestHardwarePowerAndSensorRoundTrip (2.45s)
--- PASS: TestHardwareLODRoundTrip (1.37s)
--- PASS: TestHardwareMacroRoundTrip (2.70s)
```

The tests write one setting, wait for the flash, read the flash through the
wired IAP channel and restore the original value. After the whole suite the
first 0x90 bytes of the config sector matched the pre-test fixture exactly and
the live status was back to the factory values (DPI level 2, 500 Hz, battery
100%, lighting mode 2). The macro test additionally confirmed the uploaded
event bytes at `0x7D000` and the erasure of the slot afterwards.

Read-only checks:

```text
./solakaka-sm809pro --diagnostics
  compatibility state: verified
  write gate: ready
  input report 4: sensor 0x11 (PAW3311), polling 500 Hz
./solakaka-sm809pro --probe-status
  reportID: 4, sensor PAW3311, pollingHz: 500, readOnly: true
```

## Static checks

```bash
gofmt -l cmd internal web
go vet ./...
node --check web/app.js
node --check web/keys.js
python3 -m py_compile tests/ui_smoke.py tools/usbpcap_extract.py
sh -n packaging/build-package.sh packaging/install-udev.sh \
      packaging/install-user.sh packaging/remove-udev.sh
bash -n packaging/PKGBUILD
```

All completed with exit code 0. `gofmt -l` printed no Go files.

## Application build

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
```

Result: build succeeded. The binary refuses to run as root and reports the
version with `--version`.

## GUI smoke test

```bash
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

Result:

```text
UI smoke test passed (mock mode; no hardware was addressed).
```

The updated smoke test checked:

- the five navigation sections;
- the embedded mouse photo and all 18 hotspot markers and button tiles;
- macro creation and assignment on button 1 (allowed);
- the locked primary button;
- the theme switch, local save and explicit mock Apply;
- the Device page showing connection status and **not** exposing protocol
  diagnostics;
- no document-level horizontal overflow at 820 × 720.

The test runs against the explicit mock backend and is not physical-hardware
evidence.

## Native window and packaging

The native GTK/WebKit window smoke and the Arch package build were not re-run
in this session. They were previously checked as described in this file's
history; the current changes are backend/UI text and device-logic changes that
the Go, capture, hardware and headless-browser tests cover. Rebuild the Arch
package with `./packaging/build-package.sh` when releasing.

## Physical hardware results

The wired `04f3:809e` results are:

| Feature | Result |
|---|---|
| Device detection, descriptors, compatibility gate | Verified |
| Live status input report 4 | Verified |
| Polling rate write and read-back | Verified |
| Button mapping (button 1 round-trip; all 17 captures byte-exact) | Verified |
| Lighting mode 15 and RGB storage | Verified (stored/read back; visible effect not observed) |
| DPI X/Y stage write and read-back | Verified |
| Power, wake, lighting-off-while-moving | Verified (stored/read back) |
| Angle snap, motion sync, ripple | Verified (stored/read back) |
| Lift-off distance | Verified on wired hardware (stored/read back); wired and receiver writes captured in 72/73 and 70/71 |
| Firmware macro upload, read-back and erase | Verified for a basic keyboard macro |
| Read-only config read and 0x87 layout | Verified |

Not available for hardware testing: the 2.4 GHz dongle, Bluetooth, the visible
LED output, the physical key/media output, complex macro events and the
wireless persistence paths. The receiver's command protocol is covered by
USBPcap 67–71 and the wired LOD command by 72/73, but no receiver write was
performed by this application. The
factory-reset UI flow is covered by capture and mock/serve tests, not hardware.
Bluetooth configuration is out of scope. See
[HARDWARE_TESTING.md](HARDWARE_TESTING.md#what-still-needs-physical-observation).
