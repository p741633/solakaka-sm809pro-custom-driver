# SOLAKAKA SM809 Pro — Linux Tri-Mode Control

A native Linux configuration application for the **SOLAKAKA SM809 Pro
Tri-Mode MMO gaming mouse** (Elan `04F3`, Beken BK3633 firmware). It is built
as `solakaka-sm809pro` and uses:

- a native **GTK 3 / WebKitGTK 4.1** window;
- embedded HTML/CSS/JavaScript assets served by a token-protected loopback
  HTTP API;
- a **Go** backend that talks to the mouse through Linux **hidraw**;
- a protocol reverse-engineered from 74 Windows **USBPcap** captures of the
  vendor Windows application (69 wired, 5 over the 2.4 GHz receiver) and
  verified on the physical wired mouse;
- local profiles, firmware macros, safety backups and an app-side write record;
- KDE/KWin pointer-setting integration, desktop notifications, KDE file
  dialogs, dark/light themes and an explicit `--mock` mode.

The application runs as a normal desktop user. It refuses to start as root,
never detaches kernel HID drivers, never uses libusb and never flashes
firmware.

| Keys — light theme | Keys — dark theme |
|---|---|
| ![Keys page, light theme](docs/screenshots/keys-light.png) | ![Keys page, dark theme](docs/screenshots/keys-dark.png) |

> The screenshots are from the explicit `--mock` development mode and show the
> intentional **Demo** badge. They are not photographs of a physical test run.
> The dark theme also has [Performance](docs/screenshots/performance-dark.png),
> [Lighting](docs/screenshots/lighting-dark.png) and
> [Device](docs/screenshots/device-dark.png) captures.

## Status and verification

**The physical wired `04f3:809e` mouse was attached for the 2026-12-17
hardware-verification session.** The following were exercised on that mouse
and read back from its flash:

- device detection, live HID descriptors and the compatibility gate;
- the pushed **input report 4** status stream;
- polling-rate write and read-back;
- 18-button mapping (a button-1 round-trip; all 17 button captures are
  byte-exact);
- DPI X/Y stage write and read-back;
- lighting mode 15 and RGB storage;
- power, wake, lighting-off-while-moving, angle snap, motion sync and ripple;
- a basic firmware macro upload, slot read-back and erase;
- the read-only wired IAP config read.

The six opt-in hardware round-trip tests passed in that session and restored
the mouse to its original configuration. They were not re-run after the LOD
removal and power-down dropdown change; the power-down mapping is covered
by USBPcap 02 and 35–41. See
[docs/HARDWARE_TESTING.md](docs/HARDWARE_TESTING.md) and
[docs/TEST_RESULTS.md](docs/TEST_RESULTS.md).

**Captured through the 2.4 GHz receiver, but not hardware-tested in this
environment:** `04f3:809f`. Captures 67–71 show the receiver using the same
32-byte feature-report-6 command envelope, checksum, sequence and
`GET_REPORT(6)` acknowledgement as the wired mouse, plus input-report-4 status.
The receiver was captured applying DPI (command 2, X and Y), polling (command
4) and lighting (command 6); its status changed after the polling and lighting
writes. Those three groups have direct 2.4 GHz capture evidence. Button
mapping and macros, DPI colours, power/wake, sensor options and factory reset
use the same shared encoders but have no receiver capture or receiver hardware
test, so their 2.4 GHz behaviour remains **unverified**.

**LOD height is not a feature of this application.** The PAW3311 LOD height
setting is not exposed here: there is no control, profile field, command group
or packet encoder for it. USBPcap files 70–73 contain vendor-application
command-5 writes and are retained as historical protocol evidence only; this
build does not send command 5.

**Out of scope:** Bluetooth (`04f3:809d`) configuration. The vendor software
does not support customization over Bluetooth; this application identifies the
identity but keeps the write gate closed and sends no configuration command
over Bluetooth.

**Not hardware-tested or captured:** Bluetooth, the visible LED effect,
physical key/media output, complex macro events, wireless flash persistence
and the factory-reset command through this application's UI.

Packet encoders are compared byte-for-byte with the Windows captures
(`internal/sm809pro/testdata/usbpcap.json`, generated from every file in
`usbpcap/`). The 74 captures contain 101 report-6 writes with valid checksums
and 101 successful acknowledgements: 94 on the wired mouse and 7 on the 2.4 GHz
receiver. Four of those writes are historical vendor command-5 traffic that
this build does not implement. The protocol is documented in
[docs/USB_PROTOCOL.md](docs/USB_PROTOCOL.md) and
[docs/USBPCAP_ANALYSIS.md](docs/USBPCAP_ANALYSIS.md).

## Supported USB identities

| Connection mode | PID | HID transport | Status |
|---|---|---|---|
| Wired USB | `04f3:809e` | USB HID raw | Captured and hardware-verified |
| 2.4 GHz Wireless | `04f3:809f` | USB HID raw (dongle) | DPI, polling and lighting captured in 67–69; not hardware-tested |
| Bluetooth | `04f3:809d` | Bluetooth HID raw | Identified only; configuration is out of scope and the write gate stays closed |

The UI labels are **Wired USB**, **2.4 GHz Wireless** and **Bluetooth**. All
HID interfaces of one USB/Bluetooth device are grouped so one physical mouse
is not listed several times. If several target devices are present, the
application asks the user to choose instead of guessing. Only wired USB and
the 2.4 GHz receiver can be configured.

## Features

### Device management and status

- Automatic detection from the HID identity and bus. Bluetooth is recognized
  but not configurable.
- Read-only compatibility gate with a live report descriptor and a live
  status report.
- The status is read from **input report 4** pushed by the mouse. Feature
  report 5 is optional and only used if its bytes parse as a status; on the
  physical wired mouse it returns a firmware string, not status.
- The display shows connection mode, link state, DPI level, polling rate,
  sensor, lighting mode, battery percentage, charging state and full-charge
  state.
- The reference project's 15-second link settle and battery smoothing; a
  missing or transient reading is never shown as a real percentage.
- Multiple connected target devices are never auto-configured.
- Disconnection, reconnection, permission errors, busy interfaces and status
  timeouts are handled and reported.
- **Restore factory defaults** sends the single captured command 15, requires
  explicit confirmation, clears the app-side record for that device, refreshes
  status and leaves local profiles untouched. It is available only while the
  write gate is open. A wired read can then load the restored configuration
  into a new local profile.

### Keys and buttons

- **18 protocol buttons**, matching the Windows application: two 9-action
  packets in the captured order. Buttons 17 and 18 are real assignments, not
  padding.
- The captured factory button table is implemented; the mouse photograph has
  markers for all 18 buttons.
- The action catalog includes mouse buttons, keyboard keys and modifier
  combinations, media and browser controls, DPI controls, DPI lock, rapid
  fire, lighting toggle, disabled buttons and firmware macros.
- Mouse bits 32 and 64 are the captured defaults of buttons 17 and 18 and are
  exposed as Wheel up / Wheel down (strongly inferred; the Windows labels were
  not captured).
- The primary Left Click (button 12) and Right Click (button 13) are locked by
  this application's safety validation. The Windows application permits
  reassigning the right button; this Linux build keeps both locked.
- Hardware macros have their own slot mapping; buttons 17 and 18 are not
  offered macro assignments because no slot mapping was verified for them.
- Per-button labels come from the protocol action codes, not from position.

### Hardware macros

- Create, edit, delete, and assign macros to buttons 1–16.
- Keyboard/mouse key-down and key-up events, delays, execute-while-held,
  repeat-N-times and until-any-key modes.
- Firmware limits: 15 packets × 25 bytes, 125 actions, delays up to 4095 ms.
- Cursor movement is deliberately not exposed. The reference project confirmed
  the stock firmware loses those events.
- The supplied Windows captures contain no macro operation; the layout comes
  from the reference project. A basic keyboard macro upload, read-back and
  erase were verified on the physical mouse. Complex event types, repeat modes
  and the button-16 slot were not individually tested.
- Macros are stored and executed by the mouse firmware. The application does
  not intercept or replay input on the host.

### DPI and performance

- Up to six DPI stages and an active stage. The device's captured 18-button
  layout has eight storage slots; unused slots are sent as zero.
- Eight DPI-stage colours.
- Sensor type, step, limits and defaults are read from the live status and the
  vendor sensor table. The Windows application accepts **100 DPI** on the
  PAW3311; this build uses that minimum for the PAW3311 and conservative
  reference minimums for other sensors.
- Hardware polling rates are offered only when the status report's max-rate
  field supports them.
- Power down time is a fixed dropdown with exactly the verified options 20, 10,
  8, 5, 4, 3, 2 and 1 minutes, in that order (default 20). Command 7 carries
  the selected interval directly as a minute count, not as an enumerated code;
  USBPcap 02 and 35–41 exercise all eight values. The same command carries wake
  on movement and lighting-off-while-moving.
- Angle snap, motion sync and ripple control.
- Mouse movement speed, scroll speed and double-click speed are KDE pointer
  settings on the host, not mouse firmware.

### Lighting

- The captured lighting modes: Off, Twinkling stars, Colorful streaming,
  Seven-color stretch, Seven-color flashing, Colorful breathing, Explosion
  flash, Colorful coverage, and **Always on** (mode 15).
- The Always-on RGB colour is stored by the mouse and read back. Effect modes
  keep the last stored colour.
- The opaque brightness/speed and direction bytes sent by the Windows
  application are preserved but not exposed as controls, because no capture
  varies them. The factory values differ slightly from the captured
  application defaults; both are documented.
- DPI indicator colours are separate performance controls.
- Optional lighting-zone writes are not exposed: stock firmware stores but
  ignores command 10, and the reference zone split needs a firmware patch that
  this application does not create or flash.

### Read-only mouse memory

- The wired-only IAP channel (feature report `0xBF`) is used only with zero
  write length and command 0.
- The settings sector is read twice and compared. The captured layout is
  **0x87 meaningful bytes** with 18 buttons and lighting RGB, not the 0x81-byte
  16-button layout of the web-driver reference.
- The settings and macro slots are decoded; the optional lighting-zone patch
  signature is checked read-only. A successful read creates a new local
  profile; it does not activate it.
- The dongle is refused for memory reads. Bluetooth is not configurable at all.
- No firmware update, bootloader entry or IAP write is implemented.

### Profiles, storage and API

- Profiles store buttons, macros, DPI, polling/sensor settings, power and
  lighting. The project uses its own `solakaka-sm809pro` XDG paths.
- Create, rename, duplicate, delete, reset, import/export, activate and backup
  restore. Profile switching is local and never writes the mouse.
- Schema-1 profiles are migrated from 16 to 18 buttons; old lighting modes
  8/9/10 become mode 15 with the corresponding colour.
- Atomic JSON store with full-store backups.
- An app-side journal records acknowledged command groups per device.
  Unchanged groups are skipped; the journal is not a live read or a flash
  persistence proof. A factory reset clears that device's record because the
  old signatures no longer describe the mouse.
- Token-protected loopback API, single-instance lock and structured logs.
- The production GUI does not display protocol diagnostics or reverse
  engineering notes; those are available through `--diagnostics` and logs.

### Linux integration

- udev rules granting read/write access (`MODE="0666"`) to the USB device
  nodes and HIDRAW nodes for all three target identities.
- GTK/WebKit window, KDE/KWin pointer settings, KDE dialogs and notifications.
- App icon and desktop entry for Arch packaging.

## Not exposed

- LOD height. The application has no LOD control, field, command group or
  packet encoder and never sends command 5.
- Firmware flashing, bootloader entry and IAP write/erase operations.
- Hardware lighting-zone writes (command 10).
- Hidden key-debounce command 9.
- Cursor movement in macros.
- Onboard-profile switching; this application manages local profiles.
- Bluetooth configuration. Only wired USB and the 2.4 GHz receiver are
  supported connection paths.

## Build and install

Requirements on Arch Linux:

```bash
sudo pacman -S --needed go gcc pkgconf gtk3 webkit2gtk-4.1 libnotify kdialog kconfig
```

Arch's `go` package tracks the latest stable Go release. This project requires
**Go 1.27 or newer**; see [docs/BUILD.md](docs/BUILD.md) for the toolchain
setup and complete build details.

Build:

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
```

Install the udev rule once (system operation; the GUI itself must not run as
root), then reconnect the mouse. The installer writes explicit USB and HIDRAW
`MODE="0666"` rules for the three supported `04f3` identities, reloads udev and
triggers both subsystems:

```bash
sudo ./packaging/install-udev.sh
```

See [docs/INSTALLATION.md](docs/INSTALLATION.md#verify-device-permissions).

Run:

```bash
./solakaka-sm809pro
```

The Arch package can be built with `./packaging/build-package.sh`.

## Command line

```text
./solakaka-sm809pro                  # native desktop window
./solakaka-sm809pro --mock           # explicit demo mode; no hardware access
./solakaka-sm809pro --serve          # local UI without a native window
./solakaka-sm809pro --diagnostics    # read-only JSON report
./solakaka-sm809pro --probe-status   # one read-only status read (input report 4)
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
  live descriptor, identity and link state.
- Local profile and journal backups are made before a device write.
- A group is recorded only after every packet in it received the firmware's
  acknowledgement (feature report 6, byte 1 == 1). A failed group leaves the
  previous record untouched and is reported as an unknown device state.
- Retries resend the identical packet with the identical sequence number. The
  firmware ignores a duplicate immediately previous sequence, making that
  retry safe. A failed `SET_REPORT` does not read a possibly stale
  acknowledgement.
- The write result says the mouse confirmed the settings; it never claims that
  flash persistence or the physical effect was verified by the write operation.
  The hardware tests read the flash back separately.
- Sequence numbers are 1–255, numbered with the same rolling rule as the
  captures, and the high-water mark is persisted before sending.
- The application refuses to run as root and never detaches kernel drivers.

## Testing

```bash
go test ./...
go vet ./...

# Opt-in physical tests; they write the mouse and restore it:
SM809PRO_HARDWARE_TEST=1 go test -tags hardware ./internal/device \
  -run TestHardware -v -count=1

# Optional, requires Firefox + geckodriver on PATH:
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

The protocol suite compares generated packets byte-for-byte with the Windows
captures. The Linux HID tests cover enumeration, grouping, access and role
selection. The store tests cover profiles, macros, sequences, backups,
migration and the journal. API tests cover authentication, explicit
acknowledgement, active profiles, group selection, diff skipping, forced
writes, closed write gates and partial acknowledgements. The hardware suite
is documented in [docs/HARDWARE_TESTING.md](docs/HARDWARE_TESTING.md). The UI
was exercised with headless Firefox/WebDriver in mock mode. See
[docs/TESTING.md](docs/TESTING.md) and [docs/TEST_RESULTS.md](docs/TEST_RESULTS.md).

## Documentation

- [Captured USB protocol](docs/USB_PROTOCOL.md)
- [USBPcap analysis](docs/USBPCAP_ANALYSIS.md)
- [Feature support](docs/FEATURE_SUPPORT.md)
- [Hardware testing and results](docs/HARDWARE_TESTING.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Reference protocol note](docs/PROTOCOL.md)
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

This project is MIT licensed. The packet-layout knowledge is derived from the
supplied Windows USBPcap captures and, for commands the captures do not
exercise, from the MIT-licensed
[SM809-Control](https://github.com/maxim4ik163/SM809-Control) project. The
Linux application architecture and GTK/WebKitGTK integration started from the
user's base
[solakaka-sm809-custom-driver](https://github.com/p741633/solakaka-sm809-custom-driver)
project; its Holtek protocol implementation and documentation are not part of
this build. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[LICENSE](LICENSE).
