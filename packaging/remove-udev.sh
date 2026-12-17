#!/bin/sh
# Remove only the manually installed rule file. Package installations keep
# their rules under /usr/lib/udev/rules.d and must be removed with pacman.
set -eu
umask 022

usage() {
    cat <<'MSG'
Usage: sudo remove-udev.sh

Removes only /etc/udev/rules.d/70-solakaka-sm809pro.rules, reloads udev and
triggers USB/HIDRAW devices. Other udev rules and the package-managed copy
under /usr/lib/udev/rules.d are not touched.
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

dst=/etc/udev/rules.d/70-solakaka-sm809pro.rules
if [ -f "$dst" ]; then
    if ! rm -f "$dst"; then
        echo "Error: could not remove $dst." >&2
        exit 1
    fi
    echo "Removed $dst."
else
    echo "No manually installed rule at $dst."
fi

if command -v udevadm >/dev/null 2>&1; then
    if ! udevadm control --reload-rules; then
        echo "Warning: could not reload udev rules. Run: sudo udevadm control --reload-rules" >&2
    else
        echo "Reloaded udev rules."
    fi
    udevadm trigger --subsystem-match=hidraw || \
        echo "Warning: could not trigger hidraw devices." >&2
    udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3 || \
        echo "Warning: could not trigger 04f3 USB devices." >&2
else
    echo "Warning: udevadm not found; the rule file was removed but udev was not reloaded." >&2
fi

echo "The manual /etc rule, if present, has been removed. Package-managed rules under /usr/lib/udev/rules.d are not removed."
echo "Reconnect the mouse after removal if its permissions need to be reset."
