# Testing

## What the automated tests cover

The ordinary Go tests require no physical hardware:

```bash
go test ./...
go vet ./...
```

### Protocol package — `internal/sm809pro`

- Capture regression tests (`usbpcap_test.go`) generated from every file in
  `usbpcap/`: 74 captures (69 wired, 5 through the 2.4 GHz receiver), 101
  report-6 SET requests, checksum validation, acknowledgement validation and
  all 159 status reports. The fixture also records each captured device and
  configuration descriptor so the tests can check that the receiver identity is
  `04f3:809f` with the same two-interface layout, and records any other HID
  class/vendor control request on the target. There are none in any capture,
  which is the evidence that the receiver has no separate initialization. It
  also summarizes every interrupt-IN report by endpoint and report ID, so the
  tests can prove that the historical wired command-5 captures 72/73 contain
  only interface-0 mouse reports and no input-report-4 status.
- Byte-for-byte encoder comparisons against the captures for reset, DPI X/Y
  (including the 100-DPI minimum), DPI colours, polling, lighting, power,
  sensor options and all 17 button captures (both 18-button packets).
- Byte-for-byte comparisons with captures 67–69 for the receiver's DPI X/Y,
  polling and lighting writes, plus its `GET_REPORT(6)`
  acknowledgements,
  input-report-4 status changes, target identity and configuration descriptor.
  The test also records that the receiver captures do not contain commands 1,
  3, 5, 7, 8, 15, 16 or 17. Captures 70–73 are retained as historical vendor
  command-5 evidence and have no production encoder to compare against.
- Every captured acknowledgement is parsed with the same strict 32-byte,
  report-ID-6, status-byte-1, zero-padding validator used by the sender.
  Malformed report IDs, lengths and payloads are rejected.
- Power-down option tests: exactly 20, 10, 8, 5, 4, 3, 2 and 1 minutes are
  accepted, unsupported values are rejected by validation and packet
  building, and all eight values are compared byte-for-byte with captures 02
  and 35–41. The flash read-back test normalizes an unsupported stored minute
  count to the closest offered option.
- Evidence-boundary tests: wired groups are all verified; the receiver lists
  exactly DPI, polling and lighting as capture-verified and keeps the other
  shared groups unverified; Bluetooth lists no verified groups.
- The real flash dump is decoded and checked for the 18-button layout, DPI,
  lighting, power, sensor, button and macro fields.
- The old reference fixtures are still asserted for the macro encoders that
  the Windows captures do not exercise.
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
  acknowledgements, memory-read restrictions, the protocol-variant gate and
  the mock backend's deliberate non-evidence. HID role selection is tested with
  synthetic descriptors, including split
  status/command nodes.
- `internal/platform`: udev rule recognition, the bundled rule's coverage of all
  three target IDs, XDG paths, instance lock and the KWin/kdialog/config integrations
  with faked command runners.
- `internal/usb`: a synthetic three-interface descriptor parser fixture (not a
  physical capture).

### Store and API

- `internal/store`: profile creation, validation, primary-button safety,
  CRUD/rename/duplicate/delete/import, macro round-trip, backups/restore,
  sequence high-water persistence, journal merge preserving other groups and
  schema-1 migration from 16 to 18 buttons and lighting mode 9 to mode 15.
  Schema-2 migration normalizes unsupported power-down intervals and drops the
  removed LOD field on the next save.
- `internal/app`: token auth, startup/read-only endpoints doing no writes,
  explicit acknowledgement, active-profile requirement, per-group selection,
  no-change skipping, forced writes, page aliases, invalid groups, closed write
  gates, partial group failures, mock memory-read refusal, mock OS settings
  refusal, the per-mode apply warning for groups without receiver capture,
  the power-down option catalog, rejection of the removed LOD group, and the
  factory-reset endpoint's explicit
  acknowledgement, standalone reset packet, record clearing and preservation of
  local profiles.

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
- the Performance page power down dropdown with exactly the eight supported
  intervals and labels, a working selection, and no LOD control;
- the Device page shows connection status and does not expose protocol
  diagnostics;
- no document-level horizontal overflow at 820 px.

It requires Firefox, geckodriver and Python 3; it does not require Selenium or
any non-stdlib Python package. It never opens hardware.

The screenshots in `docs/screenshots/` were regenerated against the mock
backend (`keys-light.png`, `keys-dark.png`, `performance-dark.png`,
`lighting-dark.png`, `device-dark.png`). They intentionally show the **Demo**
badge and are not physical-device evidence. `performance-dark.png` was
regenerated for the power down dropdown and removed LOD control. The old diagnostic mode-matrix
screenshot was removed because that panel is no longer part of the production
GUI.

## Test evidence

See [TEST_RESULTS.md](TEST_RESULTS.md) for the results from the build and test
environment used for this project, including the 2026-12-18 automated pass and
the historical 2026-12-17 wired-hardware round-trips.
