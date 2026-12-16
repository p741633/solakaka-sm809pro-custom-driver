#!/bin/sh
# Install the hidraw access rules for the SOLAKAKA SM809 Pro tri-mode mouse.
# Run with sudo. The GUI itself must run as the normal desktop user.
set -eu

if [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ]; then
    echo "Usage: sudo $0"
    echo "Installs /etc/udev/rules.d/70-solakaka-sm809pro.rules with uaccess for"
    echo "the supported 04f3:026e/f/d and 04f3:809e/f/d hidraw nodes, then reloads udev."
    exit 0
fi

if [ "$(id -u)" -ne 0 ]; then
    echo "Run with sudo: sudo $0" >&2
    exit 1
fi

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
src="$here/udev/70-solakaka-sm809pro.rules"
dst=/etc/udev/rules.d/70-solakaka-sm809pro.rules
if [ ! -f "$src" ]; then
    echo "Rule file not found: $src" >&2
    exit 1
fi

if ! install -Dm644 "$src" "$dst"; then
    echo "Error: could not install $dst. Re-run with sudo." >&2
    exit 1
fi
echo "Installed $dst (mode 0644)."

if command -v udevadm >/dev/null 2>&1; then
    if ! udevadm control --reload-rules; then
        echo "Error: installed $dst, but udev rules could not be reloaded." >&2
        echo "Run: sudo udevadm control --reload-rules" >&2
        exit 1
    fi
    echo "Reloaded udev rules."
    udevadm trigger --subsystem-match=hidraw || \
        echo "Warning: could not trigger hidraw devices. Unplug/reconnect the mouse." >&2
    udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3 || \
        echo "Warning: could not trigger 04f3 USB devices. Unplug/reconnect the mouse." >&2
else
    echo "Warning: udevadm not found; rules were installed but not reloaded." >&2
    echo "Reconnect the mouse, reboot, or reload udev manually." >&2
fi

cat <<'MSG'
Installed hidraw uaccess rules for SM809 Pro identities:
  04f3:026e (wired), 04f3:026f (2.4 GHz dongle), 04f3:026d (Bluetooth)
  04f3:809e (wired), 04f3:809f (2.4 GHz dongle), 04f3:809d (Bluetooth)

If the mouse is currently connected and access is still denied, unplug and
reconnect it so the rules are applied to its device nodes. For Bluetooth,
disconnect and reconnect the pairing.
Do not run SOLAKAKA SM809 Pro Control with sudo; uaccess grants the active
local desktop session read/write access.
MSG
