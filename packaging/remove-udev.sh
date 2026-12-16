#!/bin/sh
# Remove the manually installed uaccess rule. Package installations keep their
# rules under /usr/lib/udev/rules.d and must be removed with pacman.
set -eu

if [ "${1:-}" = "--help" ] || [ "${1:-}" = "-h" ]; then
    echo "Usage: sudo $0"
    echo "Removes /etc/udev/rules.d/70-solakaka-sm809pro.rules and reloads udev."
    exit 0
fi

if [ "$(id -u)" -ne 0 ]; then
    echo "Run with sudo: sudo $0" >&2
    exit 1
fi

dst=/etc/udev/rules.d/70-solakaka-sm809pro.rules
if [ -f "$dst" ]; then
    rm -f "$dst"
else
    echo "No manually installed rule at $dst."
fi

if command -v udevadm >/dev/null 2>&1; then
    udevadm control --reload-rules
    udevadm trigger --subsystem-match=hidraw || true
    udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3 || true
fi

echo "The /etc rules were removed. Package-managed rules under /usr/lib/udev/rules.d, if present, are not removed."
echo "Reconnect the mouse after removal if its permissions need to be reset."
