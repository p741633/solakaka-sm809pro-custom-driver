# Installation

## From source

Building requires Go 1.27 or newer together with the GTK 3/WebKitGTK 4.1
build packages. See [BUILD.md](BUILD.md) for the Arch Linux toolchain
instructions and the complete dependency list.

Build first (see [BUILD.md](BUILD.md)):

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
```

Install the udev rule once:

```bash
sudo ./packaging/install-udev.sh
```

The installer writes `/etc/udev/rules.d/70-solakaka-sm809pro.rules`, creating
the destination directory if needed. It replaces that file atomically, so
repeated runs never append duplicate rules. It then reloads the udev rules and
triggers both the `hidraw` subsystem and 04f3 USB devices. The installed file
contains explicit rules for both the USB device nodes and the HIDRAW nodes,
setting `MODE="0666"` on the matching nodes for these identities:

| Mode | VID:PID |
|---|---|
| Wired USB | `04f3:809e` (verified) |
| 2.4 GHz dongle | `04f3:809f` |
| Bluetooth | `04f3:809d` (identified but not configurable) |

Unplug and reconnect the mouse after installing or changing the rule. Bluetooth
configuration is out of scope; the rule only lets the application identify a
paired device and explain that the write gate is closed.

### Verify device permissions

With the mouse connected, list the USB and HIDRAW device nodes:

```bash
ls -l /dev/bus/usb/*/*
ls -l /dev/hidraw*
```

The matching nodes should show permissions equivalent to `crw-rw-rw-`. The
bus, device and hidraw numbers depend on the connected mode, so use the actual
paths shown by `ls` in the checks below (replace `BBB/DDD` and `X`):

```bash
test -r /dev/bus/usb/BBB/DDD && echo "USB Read: OK" || echo "USB Read: DENIED"
test -w /dev/bus/usb/BBB/DDD && echo "USB Write: OK" || echo "USB Write: DENIED"

test -r /dev/hidrawX && echo "HIDRAW Read: OK" || echo "HIDRAW Read: DENIED"
test -w /dev/hidrawX && echo "HIDRAW Write: OK" || echo "HIDRAW Write: DENIED"
```

Run these checks as the normal desktop user, not with `sudo`, because that is
the context in which the GUI runs. The rules grant access to exactly the three
listed VID/PID pairs; they do not add a vendor-wide rule. Static checks in this
repository validate the rule file and installer, but physical device access
must be verified on a machine with the mouse attached.

Then run as your normal desktop user:

```bash
./solakaka-sm809pro
```

The application **refuses to run as root**. Root is only for the udev installer
and package management.

## Arch package

```bash
./packaging/build-package.sh
sudo pacman -U dist/solakaka-sm809pro-*.pkg.tar.*
```

The package installs:

- `/usr/bin/solakaka-sm809pro`
- `/usr/share/applications/solakaka-sm809pro.desktop`
- hicolor icons
- `/usr/lib/udev/rules.d/70-solakaka-sm809pro.rules`
- README, docs, licence and third-party notices

After installing or upgrading, unplug/reconnect the mouse so the new node modes
are applied. The package install hook attempts to reload and trigger udev; the
following commands do the same manually. Run the GUI as a normal user. If the
udev rule was installed while the mouse was connected, it may be necessary to
run:

```bash
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=hidraw
sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3
```

For Bluetooth, reconnect the pairing if you only need the device to be
identified; it is not configurable over Bluetooth.

## Per-user launcher

For a source checkout:

```bash
./packaging/install-user.sh
```

or, if the binary is elsewhere:

```bash
SM809PRO_BIN=/path/to/solakaka-sm809pro ./packaging/install-user.sh
```

Remove it with:

```bash
./packaging/install-user.sh --uninstall
```

The launcher is a convenience; it does not install the udev rule.

## Running and flags

```text
./solakaka-sm809pro                  # native GTK/WebKitGTK window
./solakaka-sm809pro --mock           # explicit demo; no hardware access
./solakaka-sm809pro --serve          # loopback UI without native window
./solakaka-sm809pro --diagnostics    # read-only JSON diagnostic report
./solakaka-sm809pro --probe-status   # one read-only status read (input report 4)
./solakaka-sm809pro --version
./solakaka-sm809pro --help
```

The environment variable `SM809PRO_MOCK=1` also enables the mock backend. The
old variable `SM809_MOCK=1` is accepted as a compatibility alias. The mock
mode clearly shows **Demo**.

Use `--serve` if you want to inspect the token-protected local UI in a separate
browser. The URL is printed with its one-time token.

## Data paths

The application follows XDG base directories with app ID
`solakaka-sm809pro`:

| Data | Path |
|---|---|
| Store | `${XDG_CONFIG_HOME:-~/.config}/solakaka-sm809pro/store.json` |
| Backups | `${XDG_DATA_HOME:-~/.local/share}/solakaka-sm809pro/backups/` |
| Journal | `${XDG_STATE_HOME:-~/.local/state}/solakaka-sm809pro/last-written.json` |
| Logs | same state directory: `app.log`, `errors.log` |
| Lock | `${XDG_RUNTIME_DIR:-...}/solakaka-sm809pro.lock` with state-directory fallback |

This is a separate application with its own `solakaka-sm809pro` XDG paths. It
does not read or migrate profiles from the original Holtek application; the
old profile format used different button codes and a different protocol.

Profile switching and local saves do not send configuration commands. Device
writes happen only through **Apply to mouse** or **Write entire profile** on the
Device page, after explicit confirmation where required.

## Updating

From a source checkout:

```bash
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
sudo ./packaging/install-udev.sh
```

From the package:

```bash
./packaging/build-package.sh
sudo pacman -U dist/solakaka-sm809pro-*.pkg.tar.*
```

Local profiles, backups and the app-side write journal are preserved. The
mouse's flash settings are not touched by an application update.

## Uninstalling

For a package:

```bash
sudo pacman -Rns solakaka-sm809pro
```

For a manual rule installation:

```bash
sudo ./packaging/remove-udev.sh
```

For the per-user launcher:

```bash
./packaging/install-user.sh --uninstall
```

Application data under the XDG paths above is not deleted automatically.

## Permissions troubleshooting

If the Device page reports `permission-denied`:

1. confirm the udev rule is installed and contains the mouse's current PID;
2. reload udev and trigger both hidraw and 04f3 USB devices;
3. unplug/reconnect the mouse (for Bluetooth identification, reconnect the
   pairing; configuration remains unavailable);
4. check `/dev/bus/usb/*/*` and `/dev/hidraw*` for `crw-rw-rw-` as the desktop
   user (see [Verify device permissions](#verify-device-permissions)), and
   verify the user is not running the GUI via `sudo`.

The application never detaches kernel drivers or invokes `sudo` itself. See
[TROUBLESHOOTING.md](TROUBLESHOOTING.md).
