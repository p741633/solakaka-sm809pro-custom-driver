# Building

## Requirements

This is a Linux-only application. It uses cgo for GTK 3/WebKitGTK and a
vendored `webview_go` binding.

On Arch Linux:

```bash
sudo pacman -S --needed go gcc pkgconf gtk3 webkit2gtk-4.1 libnotify
```

Recommended runtime extras for full KDE integration:

```bash
sudo pacman -S --needed kdialog kconfig kde-cli-tools
```

The Go module is self-contained apart from the vendored binding. It requires
Go 1.27 or newer, as recorded by the `go` directive in `go.mod`. No
`toolchain` directive is set, so a newer Go release works without changing
the module file.

## Go toolchain on Arch Linux

The `go` package in the Arch repositories tracks the latest stable Go release.
Install or update it with:

```bash
sudo pacman -Syu go
go version   # expect go1.27.x or newer
```

The PKGBUILD declares `go>=1.27` as a build dependency. If the repositories do
not yet provide the required release, install the current Linux archive from
[go.dev/dl](https://go.dev/dl/) according to the
[official installation instructions](https://go.dev/doc/install). Do not use
beta, release-candidate or development builds.

## Fetch and build

```bash
cd solakaka-sm809pro-custom-driver
go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro
```

Equivalent package-oriented command:

```bash
CGO_ENABLED=1 go build -trimpath -buildvcs=false \
  -ldflags "-s -w -X main.version=0.1.0" \
  -o solakaka-sm809pro ./cmd/solakaka-sm809pro
```

The build compiles all packages under `./internal/*`, embeds `web/*` through
`embed`, links GTK 3 and WebKitGTK 4.1 through cgo, and writes the executable to
the path given by `-o`.

Verify:

```bash
./solakaka-sm809pro --version
./solakaka-sm809pro --help
ldd ./solakaka-sm809pro
```

The GUI must not be started with `sudo`. The udev rule is installed separately
with root privileges.

## Tests

```bash
go test ./...
go vet ./...
```

The protocol package's tests compare generated packets byte-for-byte with the
Windows USBPcap fixtures and need no hardware; the reference fixtures cover
only the macro commands that the captures do not exercise. The remaining tests
use fake backends or the explicit mock backend. No default test requires a
physical SM809 Pro.

Optional JavaScript syntax checks if Node is available:

```bash
node --check web/app.js
node --check web/keys.js
```

## Arch package

```bash
./packaging/build-package.sh
```

This creates a source archive, runs `makepkg` in a temporary directory and
writes the `solakaka-sm809pro-*.pkg.tar.*` package under `dist/`. The PKGBUILD
declares GTK 3, WebKitGTK 4.1 and libnotify as dependencies, installs the
binary, launcher, icons, udev rule, docs and licence notices.

The local package is intended for development. For a published package, replace
the local archive source in `packaging/PKGBUILD` with a tagged release URL and
pin its checksum.

## Per-user launcher

For a source checkout without installing a package:

```bash
./packaging/install-user.sh
```

If the binary is not in the current checkout root, set
`SM809PRO_BIN=/path/to/solakaka-sm809pro`. Remove the launcher/icons with:

```bash
./packaging/install-user.sh --uninstall
```

This does not install the udev rule.

## udev

Install the rule once:

```bash
sudo ./packaging/install-udev.sh
```

It installs `/etc/udev/rules.d/70-solakaka-sm809pro.rules`, reloads udev and
triggers hidraw/04f3 USB devices. Explicit USB and HIDRAW rules set
`MODE="0666"` for the matching nodes. The rule covers the three target
identities:

- `04f3:809e`, `04f3:809f`, `04f3:809d` (wired 809e has been hardware-tested;
  2.4 GHz 809f is covered by USBPcap 67–71 but not hardware-tested; Bluetooth
  809d is identified only, has no capture, and is not configurable).

See [INSTALLATION.md](INSTALLATION.md#verify-device-permissions) for the
permission verification commands.

## Notes

- The application refuses root.
- It never uses libusb, USBFS, kernel-driver detachment or firmware flashing.
- If the checkout was built for a non-Linux platform, the build is not
  supported: the code uses Linux hidraw ioctls and sysfs.
- The `webview_go` replacement points at `./third_party/webview_go`; keep the
  `third_party` directory with the source.
