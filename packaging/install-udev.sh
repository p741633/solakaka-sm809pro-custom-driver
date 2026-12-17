#!/bin/sh
# Install the USB and HIDRAW access rules for the SOLAKAKA SM809 Pro tri-mode
# mouse. Run with sudo. The GUI itself must run as the normal desktop user.
set -eu
umask 022

usage() {
    cat <<'MSG'
Usage: sudo install-udev.sh

Installs /etc/udev/rules.d/70-solakaka-sm809pro.rules with MODE="0666" rules
for the USB and HIDRAW nodes of these six identities:
  04f3:026e, 04f3:026f, 04f3:026d
  04f3:809e, 04f3:809f, 04f3:809d
The existing rule file is replaced atomically, so repeated runs do not add
duplicate rules. UDEV rules are reloaded and USB/HIDRAW devices are triggered.
MSG
}

case "${1:-}" in
    --help|-h)
        usage
        exit 0
        ;;
    "")
        ;;
    *)
        echo "Unknown argument: $1" >&2
        usage >&2
        exit 2
        ;;
esac

if [ "$(id -u)" -ne 0 ]; then
    echo "Run with sudo: sudo $0" >&2
    exit 1
fi

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
src="$here/udev/70-solakaka-sm809pro.rules"
rules_dir=/etc/udev/rules.d
dst="$rules_dir/70-solakaka-sm809pro.rules"

if [ ! -s "$src" ]; then
    echo "Error: rule file not found or empty: $src" >&2
    exit 1
fi

if ! install -d -m755 "$rules_dir"; then
    echo "Error: could not create $rules_dir." >&2
    exit 1
fi

# Install through a temporary file in the destination directory, then rename it
# over the old rule. A repeated run replaces the same file instead of appending,
# and an interrupted copy cannot leave a partial rule file in place.
tmp=$(mktemp "$rules_dir/.70-solakaka-sm809pro.rules.XXXXXX") || {
    echo "Error: could not create a temporary file in $rules_dir." >&2
    exit 1
}
trap 'rm -f "$tmp"' EXIT HUP INT TERM

if ! install -m644 "$src" "$tmp"; then
    echo "Error: could not copy $src into $rules_dir." >&2
    exit 1
fi
if ! mv -f "$tmp" "$dst"; then
    echo "Error: could not install $dst." >&2
    exit 1
fi
trap - EXIT HUP INT TERM

if ! cmp -s "$src" "$dst"; then
    echo "Error: installed rule file does not match $src." >&2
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

    if ! udevadm trigger --subsystem-match=hidraw; then
        echo "Warning: could not trigger hidraw devices. Unplug/reconnect the mouse." >&2
    fi
    if ! udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3; then
        echo "Warning: could not trigger 04f3 USB devices. Unplug/reconnect the mouse." >&2
    fi
else
    echo "Warning: udevadm not found; rules were installed but not reloaded." >&2
    echo "Reconnect the mouse, reboot, or reload udev manually." >&2
fi

cat <<'MSG'
Installed USB and HIDRAW MODE="0666" rules for SM809 Pro identities:
  04f3:026e (wired), 04f3:026f (2.4 GHz dongle), 04f3:026d (Bluetooth)
  04f3:809e (wired), 04f3:809f (2.4 GHz dongle), 04f3:809d (Bluetooth)

If the mouse is currently connected and access is still denied, unplug and
reconnect it so the rules are applied to its device nodes. For Bluetooth,
disconnect and reconnect the pairing.

Verify the permissions of the connected nodes (BBB/DDD and X depend on the
device):
  ls -l /dev/bus/usb/*/*
  ls -l /dev/hidraw*
Expected result: crw-rw-rw- for the matching nodes.
  test -r /dev/bus/usb/BBB/DDD && echo "USB Read: OK" || echo "USB Read: DENIED"
  test -w /dev/bus/usb/BBB/DDD && echo "USB Write: OK" || echo "USB Write: DENIED"
  test -r /dev/hidrawX && echo "HIDRAW Read: OK" || echo "HIDRAW Read: DENIED"
  test -w /dev/hidrawX && echo "HIDRAW Write: OK" || echo "HIDRAW Write: DENIED"

Do not run SOLAKAKA SM809 Pro Control with sudo; the rules grant the needed
node access to normal users.
MSG
