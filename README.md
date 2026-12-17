# SOLAKAKA SM809 Pro — Linux Tri-Mode Control

A native Linux desktop configuration application for the **SOLAKAKA SM809 Pro
Tri-Mode MMO gaming mouse** (Elan `04F3`, Beken BK3633 firmware). It is built
as `solakaka-sm809pro` and uses:

- a native **GTK 3 / WebKitGTK 4.1** window;
- embedded HTML/CSS/JavaScript assets served by a token-protected loopback
  HTTP API;
- a **Go** backend that talks to the mouse through Linux **hidraw**;
- a protocol implementation ported from the reverse-engineered
  [SM809-Control](https://github.com/maxim4ik163/SM809-Control) reference;
- local profiles, macros, safety backups and an app-side write record;
- KDE/KWin pointer-setting integration, desktop notifications, KDE file
  dialogs, dark/light themes and an explicit `--mock` mode.

The application runs as a normal desktop user. It refuses to start as root,
never detaches kernel HID drivers, never uses libusb and never flashes
firmware.

| Keys — light theme | Keys — dark theme |
|---|---|
| ![Keys page, light theme](docs/screenshots/keys-light.png) | ![Keys page, dark theme](docs/screenshots/keys-dark.png) |

> The screenshots were captured in the explicit `--mock` development mode, so
> they show the intentional **Demo** badge. They are not photographs of a
> physical test run.

## Status and verification

**Physical hardware was not attached to the environment where this build and
its automated tests were produced.** Protocol fixtures, mock tests and
headless-browser UI tests pass, but they are not a substitute for physical
verification. The application therefore reports verification honestly:

- Packet encoders are byte-for-byte tested against the reference project's
  fixtures (`internal/sm809pro/testdata/ref.json`).
- The reference PID group `04F3:026E/026F/026D` is documented by the reference
  project. Its protocol evidence is strong; it has not been re-tested on a
  physical mouse in this Linux build.
- The physical SM809 Pro used for this project reports `04F3:809E/809F/809D`.
  This group is **strongly suspected** to use the same protocol because of the
  shared vendor and matching wired/dongle/Bluetooth suffix mapping, but the
  reference repository does not document it. The application accepts it only
  through a strict HID-descriptor and live read-only status gate.
- Configuration writes are not enabled by VID:PID alone. A supported
  identity, matching transport bus, vendor HID collection, report sizes for
  input 4 and feature reports 5/6, a live command descriptor and a plausible
  read-only status report are all required.

See [docs/PID_DISCREPANCY.md](docs/PID_DISCREPANCY.md) for the detailed
investigation and the remaining hardware questions, and
[docs/HARDWARE_SUPPORT.md](docs/HARDWARE_SUPPORT.md) for the feature matrix.

## Supported USB identities

| Connection mode | Reference PID | Reported physical PID | HID transport | Memory read |
|---|---|---|---|---|
| Wired USB | `04f3:026e` | `04f3:809e` | USB HID raw | Yes (read-only IAP) |
| 2.4 GHz Wireless | `04f3:026f` | `04f3:809f` | USB HID raw (dongle) | No — the dongle would answer 0xBF itself |
| Bluetooth | `04f3:026d` | `04f3:809d` | Bluetooth HID raw | No — wired-only IAP channel |

The UI labels are **Wired USB**, **2.4 GHz Wireless** and **Bluetooth**. The
application groups all HID interfaces belonging to one USB/Bluetooth device so
one physical mouse is not listed several times. If several target devices are
present, it asks the user to choose instead of guessing.

## Features

### Device management and status

- Automatic tri-mode detection from the HID identity and bus.
- Read-only compatibility gate with per-check evidence.
- Automatic disconnection/reconnection handling and mode switching.
- Read-only status polling through feature report 5. The display shows the
  connection mode, link state, DPI level, polling rate, sensor, lighting mode,
  battery percentage, charging state and full-charge state.
- The reference project's 15-second link settle and battery smoothing; a
  missing or transient reading is never shown as a real percentage.
- Multiple connected target devices are never auto-configured.

### Keys and buttons

- All 16 physical buttons, with the actual SM809 Pro side-panel and top-button
  layout mapped onto the supplied mouse photograph.
- The verified reference action catalog: mouse buttons, keyboard keys and
  modifier combinations, media and browser controls, DPI controls, DPI lock,
  rapid fire, lighting toggle, disabled buttons and hardware macros.
- The primary Left Click (button 12) and Right Click (button 13) are locked by
  the application's safety validation.
- The exact two-packet vendor key order (nine buttons, then seven) is
  implemented in `internal/sm809pro`.
- Per-button labels come from the protocol action codes, not from position.

### Hardware macros

- Create, edit, delete, and assign macros to buttons.
- Keyboard/mouse key-down and key-up events, delays, execute-while-held,
  repeat-N-times and until-any-key modes.
- The firmware limits (15 packets × 25 bytes, 125 actions, delays up to
  4095 ms) are enforced.
- Cursor movement is deliberately not exposed. The reference project
  confirmed the stock firmware loses those events.

### DPI and performance

- Up to six DPI stages and an active stage.
- Eight DPI-stage colours (the stage-colour command sends the full palette).
- Sensor type is read from the mouse; step size, minimum, maximum and default
  stages come from the vendor sensor table. PAW3311 limits are not applied to
  every sensor.
- Hardware polling rates are offered only when the status report's max-rate
  field supports them.
- Lift-off distance (1/2 mm), angle snap, motion sync, ripple control, wake on
  movement, lighting-off-while-moving and sleep time.

### Lighting

- The eleven SM809 lighting modes (Off plus modes 1–10) and no controls that
  have no effect in this lighting scheme.
- DPI indicator colours are separate performance controls.
- Optional lighting-zone writes are not exposed: stock firmware stores but
  ignores command 10, and the reference zone split needs an optional firmware
  patch that this application does not create or flash.

### Read-only mouse memory

- The wired-only IAP channel (feature report `0xBF`) is used only with
  zero write length and command 0, with read-only requests.
- The settings and macro sectors are read twice and compared. A successful read
  creates a new local profile; it does not activate it.
- The dongle and Bluetooth are refused for memory reads.
- Optional lighting-zone firmware presence is detected read-only. No firmware
  update, bootloader entry or IAP write is implemented.

### Profiles, storage and API

- Profiles store buttons, macros, DPI, polling/sensor settings and lighting.
  The project uses its own `solakaka-sm809pro` XDG paths and does not migrate
  or import profiles from the original Holtek application.
- Create, rename, duplicate, delete, reset, import/export, activate and backup
  restore. Profile switching is local and never writes the mouse.
- Atomic JSON store with full-store backups.
- An app-side journal records the last acknowledged command groups per device.
  Unchanged groups are skipped; the journal is not a live read or a flash
  persistence proof.
- Token-protected loopback API, single-instance lock and structured logs.

### Linux integration

- udev rules granting read/write access (`MODE="0666"`) to the USB device
  nodes and HIDRAW nodes for all six target HID identities.
- GTK/WebKit window, KDE/KWin pointer settings, KDE dialogs and notifications.
- System/macOS/Windows pointer concepts are not introduced; no Windows-only
  dependency and no Wine.
- App icon and desktop entry for Arch packaging.

## Not exposed

- Firmware flashing, bootloader entry and IAP write/erase operations.
- Factory reset (protocol command 15).
- Hardware lighting-zone writes (command 10).
- Hidden key-debounce command 9.
- Cursor movement in macros.
- Onboard-profile switching; this application manages local profiles.

## Build and install

Requirements on Arch Linux:

```bash
sudo pacman -S --needed go gcc pkgconf gtk3 webkit2gtk-4.1 libnotify kdialog kconfig
```

Arch's `go` package tracks the latest stable Go release. This project requires
**Go 1.27 or newer**; see [docs/BUILD.md](docs/BUILD.md) for the toolchain
setup and the complete build details.

Build:

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
```

Install the udev rule once (system operation; the GUI itself must not run as
root), then reconnect the mouse. The installer writes explicit USB and HIDRAW
`MODE="0666"` rules for the six supported `04f3` identities, reloads udev and
triggers both subsystems:

```bash
sudo ./packaging/install-udev.sh
```

The [installation guide](docs/INSTALLATION.md#verify-device-permissions)
explains how to check the permissions of the connected USB and HIDRAW nodes.

Run:

```bash
./solakaka-sm809pro
```

More detail: [docs/BUILD.md](docs/BUILD.md) and
[docs/INSTALLATION.md](docs/INSTALLATION.md). The Arch package can be built
with `./packaging/build-package.sh`.

## Command line

```text
./solakaka-sm809pro                  # native desktop window
./solakaka-sm809pro --mock           # explicit demo mode; no hardware access
./solakaka-sm809pro --serve          # local UI without a native window
./solakaka-sm809pro --diagnostics    # read-only JSON report
./solakaka-sm809pro --probe-status   # one read-only feature-report 5 poll
./solakaka-sm809pro --version
```

`--diagnostics` prints device nodes, parsed report sizes, raw report
descriptors, USB topology, compatibility checks, the capability matrix, the
udev check and the app-side journal. It does not include the API token and
sends no configuration packet.

## Safety model

- No configuration write at startup, during scanning, during verification,
  during profile saving, or when selecting a profile.
- The UI save action is local. **Apply to mouse** is the explicit write action.
  Its requests require `acknowledge: true`.
- Before every write the backend re-scans the HID devices and re-verifies the
  live descriptor, identity and link state on the open handle.
- Local profile and journal backups are made before a device write.
- A group is recorded only after every packet in it received the firmware's
  acknowledgement (feature report 6, byte 1 == 1). A group failure leaves the
  previous record untouched and is reported as an unknown device state.
- Retries resend the identical packet with the identical sequence number. The
  firmware ignores a duplicate immediately previous sequence, making that retry
  safe. A failed `SET_REPORT` does not read a possibly stale acknowledgement.
- The write result says **firmware acknowledged**; it never claims that flash
  persistence or the physical effect was verified.
- Sequence numbers are 1–255, numbered with the same `1..255` rolling rule as
  the reference, and the high-water mark is persisted before sending.
- The application refuses to run as root and never detaches kernel drivers.

## Testing

```bash
go test ./...
go vet ./...

# Optional, requires Firefox + geckodriver on PATH:
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

The protocol suite compares generated packets byte-for-byte with the
reference fixtures. The Linux HID tests cover enumeration, grouping, access and
role selection. The store tests cover profiles, macros, sequences, backups and
the journal. API tests cover authentication, explicit acknowledgement, active
profiles, group selection, diff skipping, forced writes, closed write gates and
partial acknowledgements. The UI was exercised with headless Firefox/WebDriver.
See [docs/TESTING.md](docs/TESTING.md) and
[docs/TEST_RESULTS.md](docs/TEST_RESULTS.md).

Open protocol/verification questions and a controlled physical test plan are in
[docs/HARDWARE_VERIFICATION.md](docs/HARDWARE_VERIFICATION.md).

## Documentation

- [Architecture](docs/ARCHITECTURE.md)
- [Protocol](docs/PROTOCOL.md)
- [PID discrepancy investigation](docs/PID_DISCREPANCY.md)
- [Hardware and feature support](docs/HARDWARE_SUPPORT.md)
- [Build](docs/BUILD.md)
- [Installation and udev](docs/INSTALLATION.md)
- [Troubleshooting](docs/TROUBLESHOOTING.md)
- [Testing](docs/TESTING.md)
- [Test results](docs/TEST_RESULTS.md)
- [Physical verification plan](docs/HARDWARE_VERIFICATION.md)
- [KDE Plasma / Wayland integration](docs/KDE_WAYLAND.md)
- [Development](docs/DEVELOPMENT.md)

## Licence and attribution

This project is MIT licensed. The protocol implementation and packet fixtures
are derived from the MIT-licensed
[SM809-Control](https://github.com/maxim4ik163/SM809-Control) project. The
Linux application architecture and GTK/WebKitGTK integration started from the
user's base
[solakaka-sm809-custom-driver](https://github.com/p741633/solakaka-sm809-custom-driver)
project; its Holtek protocol implementation and documentation are not part of
this build. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[LICENSE](LICENSE).
