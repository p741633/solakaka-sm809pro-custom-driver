# Testing

## What the automated tests cover

The repository tests are ordinary Go tests and require no physical hardware:

```bash
go test ./...
go vet ./...
```

### Protocol package — `internal/sm809pro`

- Packet encoders byte-for-byte against the reference fixtures:
  keys, 16-button keys, DPI X/Y, DPI colours, polling, LOD, power, sensor,
  lighting, reset, macro erase and macro upload (including the 32-byte macro
  buffer that the transport truncates to 31 payload bytes).
- `protocol_test.go` also checks the rolling sequence end state from the
  reference web driver.
- HID report-descriptor parsing: vendor collection detection, Push/Pop, report
  sizes, the protocol gate, and rejection of malformed/non-vendor/wrong-size
  descriptors.
- Status parsing and implausible-report rejection.
- Battery 15-second settle, jitter smoothing, charge states and smoothing after
  reconnect.
- Command-group building and signature/count logic.
- Button/macro validation, locked primary clicks, unknown groups.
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
  acknowledgements, memory-read mode restrictions and the mock backend's
  deliberate non-evidence. HID role selection is tested with synthetic
  descriptors, including split status/command nodes.
- `internal/platform`: udev rule recognition, the bundled rule's coverage of all
  six IDs, XDG paths, instance lock and the KWin/kdialog/config integrations
  with faked command runners.
- `internal/usb`: a synthetic three-interface descriptor parser fixture (not a
  physical capture).

### Store and API

- `internal/store`: profile creation, validation, primary-button safety,
  CRUD/rename/duplicate/delete/import, macro round-trip, backups/restore,
  sequence high-water persistence, and journal merge preserving other groups.
- `internal/app`: token auth, startup/read-only endpoints doing no writes,
  explicit acknowledgement, active-profile requirement, per-group selection,
  no-change skipping, forced writes, page aliases, invalid groups, closed write
  gates, partial group failures, mock memory-read refusal and mock OS settings
  refusal.

### Embedded UI

`web/embed_test.go` checks that:

- the new local mouse photograph (JPEG + transparent PNG) is embedded and no
  remote/superseded image is referenced;
- the five navigation sections and the global profile selector remain;
- the Keys page uses the local photograph and has markers for physical buttons
  1–16;
- macro management exists and cursor movement is not exposed;
- old Holtek IDs do not leak into the assets.

## Reproducible browser smoke test

The repository includes an optional headless-browser smoke test:

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

The script starts the application in `--serve --mock` with temporary XDG
directories, starts geckodriver/Firefox headless, and checks the five nav
sections, the embedded mouse photograph, 16 hotspots, a selected-button
marker, macro creation/assignment, the locked primary button, the dark-theme
settings path, local save plus an explicit mock Apply, the Device identity
badge, the read-only status modal and absence of document-level horizontal
overflow at 820 px. It requires Firefox, geckodriver and Python 3; it does not
require Selenium or any non-stdlib Python package. It never opens hardware.

## Browser/UI checks performed

In addition to the Go tests, the running mock server was exercised in headless
Firefox (162) through WebDriver/geckodriver:

- all five sections (Profiles, Keys, Performance, Lighting, Device) render;
- the Keys page displays the embedded SM809 Pro photograph, selection marker,
  physical button grid and category editor;
- selecting a physical button updates the marker, summary and editor;
- moving to Keys, creating a macro, saving the profile and clicking **Apply to
  mouse** in mock mode completed the simulated transfer and updated the UI;
- locked button 12 displays the lock panel instead of an editable assignment;
- the Device page renders the connection mode, battery/charge facts, gate
  checks, mode matrix, read-only status action and full-profile action;
- opening Settings and switching between Light and Dark applies immediately and
  survives page reloads (server setting + localStorage);
- the light and dark Keys pages, the Performance page and the Device page were
  captured (see `docs/screenshots/`);
- a 820 × 720 viewport had no document-level horizontal overflow
  (`scrollWidth == innerWidth`).

These are browser-behaviour tests against the **mock** backend. They do not
verify a physical mouse, a physical button effect, a battery reading or a flash
write. No physical SM809 Pro was available.

The documentation screenshots show the **Demo** badge for this reason.

## Physical testing

The controlled physical procedure and the required read-only-first evidence
are in [HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md). Physical test
results must be recorded separately from the mock/automated results.

## Test evidence

See [TEST_RESULTS.md](TEST_RESULTS.md) for the results from the build and test
environment used for this project.
