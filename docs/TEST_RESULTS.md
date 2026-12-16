# Test and build results

**Date:** 2026-12-16
**Host:** Arch Linux, x86_64 (kernel 7.3.8)
**Toolchain:** Go 1.27.5, gcc 16.2.1, GTK 3.24.52, WebKitGTK 2.54.5,
Firefox 162, geckodriver 0.37.1, makepkg 7.1.0

The module targets Go 1.27 (`go.mod`); the checks below were run with Go
1.27.5.

The physical hardware present during this work was a Holtek `04d9:a09f` mouse
from the original project. **No SOLAKAKA SM809 Pro was attached.** Therefore
there are no physical-hardware results here.

## Go tests

Command:

```bash
go test -count=1 ./...
```

Result: exit code 0.

```text
?   solakaka-sm809pro/cmd/solakaka-sm809pro  [no test files]
ok  solakaka-sm809pro/internal/app           0.031s
ok  solakaka-sm809pro/internal/device        0.004s
?   solakaka-sm809pro/internal/gui           [no test files]
ok  solakaka-sm809pro/internal/hidraw        0.005s
ok  solakaka-sm809pro/internal/platform      0.005s
ok  solakaka-sm809pro/internal/sm809pro      0.004s
ok  solakaka-sm809pro/internal/store         0.007s
ok  solakaka-sm809pro/internal/usb           0.003s
ok  solakaka-sm809pro/web                    0.005s
```

A race-enabled run also passed:

```bash
go test -race -count=1 ./...
```

Result: exit code 0 for every package.

The protocol test suite compares every available reference fixture packet
byte-for-byte (`TestEncodersMatchReference`), including the final sequence
counter state from the reference web driver.

## Static checks

```bash
gofmt -l cmd internal web
go mod tidy -diff
go mod verify
go vet ./...
node --check web/app.js
node --check web/keys.js
python3 -m py_compile tests/ui_smoke.py
sh -n packaging/build-package.sh packaging/install-udev.sh \
      packaging/install-user.sh packaging/remove-udev.sh
bash -n packaging/PKGBUILD
```

All completed with exit code 0 and no reported issues. `gofmt` reported no
files, `go mod tidy -diff` produced no diff, and `go mod verify` reported
`all modules verified`.

## Application build

```bash
go build -trimpath -buildvcs=false -o solakaka-sm809pro ./cmd/solakaka-sm809pro
./solakaka-sm809pro --version
```

Result:

```text
0.1.0
```

The executable built successfully (about 12 MiB). `go version -m` reports Go
1.27.5, and the binary links the system GTK 3 / WebKitGTK 4.1 libraries. It
refuses to start as root.

## GUI smoke test

Command:

```bash
GECKODRIVER=/path/to/geckodriver python3 tests/ui_smoke.py
```

Result:

```text
UI smoke test passed (mock mode; no hardware was addressed).
```

The committed smoke test uses the explicit mock backend and Firefox/WebDriver.
It checked the five navigation sections, the embedded local mouse photograph,
16 hotspots, the selected-button marker, macro creation/assignment, the locked
primary click, the dark-theme UI switch, local save, an explicit mock Apply, the
Device identity badge, the read-only status modal and no document-level
horizontal overflow at 820 × 720.

Additional UI checks and screenshots were captured against the mock backend and
are stored in [docs/screenshots](screenshots/). The screenshots show **Demo**
mode intentionally. They are not physical-device evidence.

## Native window smoke

The GTK 3 / WebKitGTK 4.1 window was launched as the normal user under a
virtual X server (`Xvfb`, 1280 × 900) with `--mock`. The process stayed alive
for the 20-second timeout (exit 124 from the timeout command, no crash) and the
logs showed the local UI server and WebKit X11 compatibility renderer. This
verifies native GTK/WebKit window creation; it does not exercise a real KDE
Plasma Wayland session or any physical mouse.

The host's default NVIDIA EGL stack crashed Xvfb itself in this environment, so
the Xvfb test used Mesa software rendering (`LIBGL_ALWAYS_SOFTWARE=1`,
`GALLIUM_DRIVER=llvmpipe`). This is a host/display detail, not an application
failure.

## Arch package

```bash
GOCACHE="$(pwd)/.gocache" ./packaging/build-package.sh
```

Result: `solakaka-sm809pro-0.1.0-1-x86_64.pkg.tar.zst` was built successfully
with Go 1.27.5; the PKGBUILD's `go>=1.27` build dependency was satisfied. The
package contains the binary, launcher, hicolor icons, udev rule, docs,
screenshots, README, licence notices and third-party licence files.

An initial `makepkg` attempt in the sandbox failed only because the home Go build
cache was on a read-only filesystem. Re-running with a writable `GOCACHE`
succeeded. This is an environment detail, not a project failure.

## Physical hardware

**Not performed.** The checks in
[HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md) remain the controlled plan
for the actual SM809 Pro. No claim of physical verification is made for
buttons, macros, DPI, polling, lighting, Bluetooth, the 2.4 GHz dongle,
battery readings, wired memory read or firmware-specific behavior.
