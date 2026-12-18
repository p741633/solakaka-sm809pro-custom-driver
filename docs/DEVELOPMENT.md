# Development

## Layout

| Path | Responsibility |
|---|---|
| `cmd/solakaka-sm809pro` | CLI flags, startup wiring, GTK/WebKit window or `--serve`/`--diagnostics` modes |
| `internal/app` | Loopback server, token auth, API, state, apply workflow, diagnostics, KDE host settings |
| `internal/device` | Manager, backend interface, real hidraw backend, compatibility gate, mock backend |
| `internal/hidraw` | Linux hidraw enumeration, grouping, report-descriptor/access data and ioctl transport |
| `internal/sm809pro` | Protocol encoders, HID descriptor parser, status/battery/sensor handling, actions, command groups, macros, memory decode and IAP |
| `internal/store` | Atomic profiles, backups, export/import and app-side write journal |
| `internal/platform` | XDG paths, logging, lock, KDE/KWin, dialogs, notifications, udev check |
| `internal/usb` | Generic read-only USB sysfs topology (descriptors, interfaces, endpoints) |
| `internal/gui` | GTK window helpers |
| `web` | Embedded HTML/CSS/JS and the supplied mouse photograph |
| `tests` | Optional headless-browser smoke test |
| `packaging` | Arch PKGBUILD, desktop entry, icons, udev rule and install scripts |
| `docs` | Protocol, architecture, support, build/install, testing and verification docs |

## Toolchain

Use Go 1.27 or newer. On Arch Linux the `go` package tracks the latest stable
release; see [BUILD.md](BUILD.md) for the toolchain installation and the full
build requirements.

## Development commands

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
go test ./...
go vet ./...
go test ./internal/sm809pro -run TestEncodersMatchCapturedCommands -v
```

Optional browser smoke test (requires Firefox, geckodriver and Python 3):

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

The browser test starts the app in explicit `--mock` mode with temporary XDG
directories. It never addresses hardware.

## Running local modes

```bash
./solakaka-sm809pro --mock             # UI Demo mode, no hardware access
./solakaka-sm809pro --serve --mock     # local API + browser UI without native window
./solakaka-sm809pro --diagnostics      # read-only JSON (also works with --mock)
./solakaka-sm809pro --probe-status     # one read-only status read (input report 4)
./solakaka-sm809pro --debug-webview    # WebKit developer extras
```

For UI work, `--serve --mock` prints a tokenized loopback URL. The `--mock`
backend produces clear Demo labels; do not replace it with a silent fake of
real hardware evidence.

## Adding protocol work

Protocol knowledge belongs in `internal/sm809pro`. Keep it pure: no GTK, no
HTTP, no OS calls. Add an encoder, a deterministic `BuildGroup` case, a
`GroupSignature` path and tests against the Windows capture fixtures in
`testdata/usbpcap.json`. The separate `testdata/ref.json` fixtures describe the
web-driver reference and are retained only for macro commands that the
Windows captures do not contain. The supported power-down intervals and their
direct minute mapping are centralized in `internal/sm809pro`; do not duplicate
that list in JavaScript.

The 2.4 GHz receiver (`04f3:809f`) shares the feature-report-6 command and
input-report-4 status layout. Captures 67–71 are part of the same fixture and
are identified by their `targetPID`/`targetMode` fields. When a connection
mode gains or loses direct evidence, update `internal/sm809pro/evidence.go`;
the mode capability matrix and the apply warning use that evidence boundary
instead of assuming every shared group has been verified on every transport.
Historical vendor command-5 captures 70–73 are retained as evidence only; LOD
height is not implemented and no encoder or UI path may be added without
verified support for the sensor/application.

- The Linux transport lives in `internal/hidraw`; do not put feature-report
  bytes in the manager or UI.
- A new command must be added to a command group, validated, and included in
  the safety policy. Never add an arbitrary "send raw report" API.
- Configuration writes must go through the manager's live gate and the
  application's explicit Apply workflow. Never write from startup, scan,
  profile selection, status polling or a background timer.
- If a new command can erase or rewrite flash, treat it as high risk: add a
  separate explicit action, validation, confirmation and tests. Do not add
  firmware flashing.
- Cursor-move macros and other features known not to execute correctly should
  stay unexposed until the firmware is proven otherwise.
- Do not add an unconditional "compatible" result based only on a VID:PID
  match. The captured 18-button Windows layout is the implemented protocol;
  the protocol-variant gate keeps any identity without a matching
  implementation read-only until that implementation is verified.

## UI work

The UI is plain static assets; there is no build step and no Node dependency at
runtime. Keep the existing visual language, shared header and profile selector,
theme variables, focus behavior and no-clipped-text dropdown conventions.

- Static UI data that is not protocol truth (mouse marker positions, swatch
  colors, consumer-name labels) lives in `web/keys.js`.
- Protocol catalogs, sensor limits, defaults, mode support and action codes
  come from `/api/all` and `/api/state`; do not duplicate them in JS.
- The mouse marker positions are presentation only. Never derive button action
  ordering from them.
- Every user-visible string derived from device data is escaped with `esc()`.

## Store/schema changes

Increment `store.SchemaVersion` and add migration logic before changing the
persisted profile shape. Keep atomic writes, backups, sequence high-water and
safety validation. The store never imports a hardware package and never does
device I/O.

## Physical verification

Do not claim hardware verification from a mock or protocol-fixture test.
Follow [HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md) and
[HARDWARE_TESTING.md](HARDWARE_TESTING.md) and record results
with the categories requested by the project (Confirmed, Strongly suspected,
Implemented but not physically verified, Unsupported, Requires additional
investigation).
