# Testing

## What the automated tests cover

The ordinary Go tests require no physical hardware:

```bash
go test ./...
go vet ./...
```

### Protocol package — `internal/sm809pro`

- Capture regression tests (`usbpcap_test.go`) generated from every file in
  `usbpcap/`: 67 captures, 92 report-6 SET requests, checksum validation,
  acknowledgement validation and all 147 status reports.
- Byte-for-byte encoder comparisons against the captures for reset, DPI X/Y
  (including the 100-DPI minimum), DPI colours, polling, lighting, power,
  sensor options and all 17 button captures (both 18-button packets).
- The real flash dump is decoded and checked for the 18-button layout, DPI,
  lighting, power, sensor, button and macro fields.
- The old reference fixtures are still asserted for the macro and LOD
  encoders that the Windows captures do not exercise.
- HID report-descriptor parsing: vendor collection detection, Push/Pop, report
  sizes, protocol gate, malformed/non-vendor/wrong-size descriptors.
- Status parsing and implausible-report rejection, including mode 15.
- Battery 15-second settle, jitter smoothing, charge states and smoothing after
  reconnect.
- Command-group building and signature/count logic.
- Button/macro validation, locked primary clicks, unknown groups, macro
  restrictions for buttons 17/18.
- Macro event encoding, limits, cursor-move rejection.
- IAP request safety (write length 0, command 0), response echo checks and
  sequence reservation.
- Feature-report send/ack/retry behaviour, including that a failed SET_REPORT
  does not use a stale acknowledgement.

### Linux HID and device layer

- `internal/hidraw`: fake sysfs trees for USB grouping, Bluetooth physical
  grouping, report descriptor reads, identity parsing and aggregate access.
- `internal/device`: selection policy, multiple-device safety, disconnect /
  reconnect invalidation, mode switching, closed write gates, partial
  acknowledgements, memory-read restrictions, the protocol-variant gate for the
  reference 026x group and the mock backend's deliberate non-evidence. HID role
  selection is tested with synthetic descriptors, including split
  status/command nodes.
- `internal/platform`: udev rule recognition, the bundled rule's coverage of all
  six IDs, XDG paths, instance lock and the KWin/kdialog/config integrations
  with faked command runners.
- `internal/usb`: a synthetic three-interface descriptor parser fixture (not a
  physical capture).

### Store and API

- `internal/store`: profile creation, validation, primary-button safety,
  CRUD/rename/duplicate/delete/import, macro round-trip, backups/restore,
  sequence high-water persistence, journal merge preserving other groups and
  schema-1 migration from 16 to 18 buttons and lighting mode 9 to mode 15.
- `internal/app`: token auth, startup/read-only endpoints doing no writes,
  explicit acknowledgement, active-profile requirement, per-group selection,
  no-change skipping, forced writes, page aliases, invalid groups, closed write
  gates, partial group failures, mock memory-read refusal and mock OS settings
  refusal.

### Embedded UI

`web/embed_test.go` checks that:

- the local mouse photograph (JPEG + transparent PNG) is embedded and no
  remote/superseded image is referenced;
- the five navigation sections and the global profile selector remain;
- the Keys page uses the local photograph and has markers for physical buttons
  1–18;
- macro management exists and cursor movement is not exposed;
- old Holtek IDs do not leak into the assets;
- the production UI does not expose protocol diagnostics or
  reverse-engineering notes ("feature report", "report descriptor",
  "compatibility gate", "PID group", "IAP", "0xBF", "reverse-engineer",
  "reference protocol", "No physical SM809 Pro was attached").

## Hardware tests

The opt-in hardware suite is documented in
[HARDWARE_TESTING.md](HARDWARE_TESTING.md):

```bash
SM809PRO_HARDWARE_TEST=1 go test -tags hardware ./internal/device \
  -run TestHardware -v -count=1
```

It writes the mouse, reads the flash back and restores the original values.
The macro test erases the macro area and skips if firmware macros are present.

## Reproducible browser smoke test

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

The script starts the application in `--serve --mock` with temporary XDG
directories, starts geckodriver/Firefox headless, and checks:

- the five navigation sections;
- the embedded mouse photograph and 18 hotspot markers and button tiles;
- macro creation and assignment on button 1;
- the locked primary button;
- the dark-theme settings path, local save and an explicit mock Apply;
- the Device page shows connection status and does not expose protocol
  diagnostics;
- no document-level horizontal overflow at 820 px.

It requires Firefox, geckodriver and Python 3; it does not require Selenium or
any non-stdlib Python package. It never opens hardware.

The screenshots in `docs/screenshots/` were regenerated against the mock
backend (`keys-light.png`, `keys-dark.png`, `performance-dark.png`,
`lighting-dark.png`, `device-dark.png`). They intentionally show the **Demo**
badge and are not physical-device evidence. The old diagnostic mode-matrix
screenshot was removed because that panel is no longer part of the production
GUI.

## Test evidence

See [TEST_RESULTS.md](TEST_RESULTS.md) for the results from the build and test
environment used for this project, including the 2026-12-17 wired-hardware
round-trips.
