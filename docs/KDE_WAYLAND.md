# KDE Plasma and Wayland integration

## What is native

- The window is a GTK 3 / WebKitGTK 4.1 window created by the Go process. There
  is no Wine, WebView2, browser tab or Windows runtime.
- The UI is served by the token-protected loopback HTTP API with embedded
  assets.
- The process runs as the normal desktop user and uses a single-instance lock.
- Wayland is the primary path; X11/XWayland is supported as a secondary path.

The KDE integration code is preserved from the original Linux application and
retargeted to the SM809 Pro. It is automated-tested with a fake KWin bus/config
implementation in the base project's platform tests. **It was not exercised on
a real KDE Plasma session in the environment where this build and its tests
were produced**; do not read the platform tests as a Plasma integration test.

## Wayland-first behavior

- No X11 global hooks, `xdotool`, `wmctrl` or X11-only window properties are
  used.
- Hardware button/macro actions are stored in the mouse firmware and execute
  without this application once written.
- The window uses the native Wayland backend whenever a usable Wayland socket
  is present.
- The application does not force `GDK_BACKEND=x11`.

## X11/XWayland companion workaround

Some drivers produce a blank WebKitGTK surface when its DMABUF renderer is used
under X11/XWayland. Before WebKit starts, the application checks for a usable
Wayland socket. If none exists, or the session explicitly uses X11, it sets
`WEBKIT_DISABLE_DMABUF_RENDERER=1`. A working Wayland session is left
untouched. This is the same compatibility path as the base application.

## Theme

The page follows the system color scheme (`prefers-color-scheme`) in
**Match system** mode. Explicit **Dark** and **Light** settings are also
offered. The preference is stored in the local application store and mirrored
to browser localStorage for the initial paint. The titlebar follows the KDE
theme; the page surface uses the same compact visual language as the base
application.

## Integration points

| Integration | Implementation |
|---|---|
| Launcher | `packaging/solakaka-sm809pro.desktop` |
| Icons | hicolor PNGs 16–256 px installed by the package |
| Notifications | `notify-send -a "SOLAKAKA SM809 Pro"` for completed/partial/failed writes; best-effort and not part of the device result |
| File dialogs | `kdialog --getsavefilename` / `--getopenfilename` when available, with browser download/upload fallback |
| KWin pointer settings | KWin `org.kde.KWin.InputDevice` D-Bus properties for the selected pointer: pointer acceleration, acceleration profile, scroll factor, natural scroll; each changed value is read back |
| KDE double-click interval | `kdeglobals [KDE] DoubleClickInterval` via `kreadconfig6`/`kwriteconfig6` and the KWin/KGlobalSettings notification used by the KDE KCM |
| Single instance | `flock` under `$XDG_RUNTIME_DIR` with state-directory fallback |
| Window class | `StartupWMClass=Solakaka-sm809pro` |

The KWin API is queried with the selected mouse's current VID:PID (for example
`04f3:809e` on the wired connection or `04f3:809f` through the 2.4 GHz
receiver), not with the old Holtek identity. Bluetooth is identified but not
configurable, so it is not a normal pointer-configuration path. If KWin
exposes more than one matching pointer and cannot identify a
unique one, the app refuses to guess. If the pointer mode changes, the next
read uses the new mode's VID:PID.

## Host pointer settings versus mouse firmware

The Performance page separates two levels:

- **Mouse firmware**: DPI stages/colours, polling rate, lift-off distance,
  sensor options and power settings. These are local profile values and are
  sent only by **Apply to mouse**.
- **KDE/KWin host settings**: pointer acceleration, scroll factor, natural
  scrolling and the global double-click interval. These live in KDE
  configuration and persist in the desktop, not on the mouse.

Firmware acknowledgements are not claimed as proof of KWin changes. KWin
changes are read back from KWin/KConfig. The global double-click interval is
desktop-wide, not per-mouse.

The application does not invent firmware commands for host settings. OS
pointer access is disabled in `--mock` mode so a demo session cannot change
the real desktop.

## Permissions and session

The bundled udev rule sets `MODE="0666"` on the specific USB device nodes and
HIDRAW nodes of the three supported identities, so the normal desktop user can
open them without the GUI invoking `sudo`. The rules match only those exact
VID/PID pairs and do not add a vendor-wide rule. See
[INSTALLATION.md](INSTALLATION.md#verify-device-permissions) for the permission
checks, [INSTALLATION.md](INSTALLATION.md) for the commands, and
[`packaging/udev/70-solakaka-sm809pro.rules`](../packaging/udev/70-solakaka-sm809pro.rules).

The GUI refuses to run as root. The udev rule is installed separately with
root privileges. If the desktop user's access is denied, the Device page
reports `permission-denied` and the per-node access state.

## What is intentionally absent

- Tray icon, background daemon and autostart.
- Automatic profile switching by foreground program.
- Windows-only software buttons, text typing, program launch, on-screen
  display and battery widgets from the vendor Windows utility.
- GNOME-only components; the app uses GTK/WebKit libraries with
  KDE/freedesktop desktop integration where implemented.

## Security boundaries

- API on `127.0.0.1` only with a random 128-bit token supplied in the initial
  webview URL; the token is not logged.
- No arbitrary raw-report API.
- Configuration writes require the explicit UI action and
  `acknowledge: true`; no automatic write at startup, scan, profile browse,
  profile select or status poll.
- The device gate requires the HID descriptor and live status on every write.
- Memory reads are read-only, wired-only and use only zero-write-length IAP
  requests.
- Firmware flashing and bootloader entry are not implemented. Factory reset
  is implemented as an explicit, confirmed Device-page action. Bluetooth
  configuration is out of scope.
