#!/bin/sh
# Install a per-user desktop launcher and hicolor icons for a source checkout.
# This does not install the udev rule (that needs root) and does not install
# the binary system-wide. Run it as your normal desktop user.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
data="${XDG_DATA_HOME:-$HOME/.local/share}"
appdir="$data/applications"
desktop="$appdir/solakaka-sm809pro.desktop"
icons="$data/icons/hicolor"

if [ "${1:-}" = "--uninstall" ]; then
    rm -f "$desktop"
    for s in 16 22 24 32 48 64 128 256; do
        rm -f "$icons/${s}x${s}/apps/solakaka-sm809pro.png"
    done
    command -v kbuildsycoca6 >/dev/null 2>&1 && kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
    echo "Removed the per-user SOLAKAKA SM809 Pro Control launcher and icons."
    echo "The udev rule and system package are unchanged."
    exit 0
fi

bin="${SM809PRO_BIN:-${SM809_BIN:-}}"
if [ -z "$bin" ] && [ -x "$root/solakaka-sm809pro" ]; then
    bin="$root/solakaka-sm809pro"
fi
if [ -z "$bin" ] && command -v solakaka-sm809pro >/dev/null 2>&1; then
    bin=$(command -v solakaka-sm809pro)
fi
if [ -z "$bin" ]; then
    echo "No solakaka-sm809pro binary found. Build it first:" >&2
    echo "  go build -o solakaka-sm809pro ./cmd/solakaka-sm809pro" >&2
    echo "Or set SM809PRO_BIN=/path/to/solakaka-sm809pro." >&2
    exit 1
fi

mkdir -p "$appdir"
for s in 16 22 24 32 48 64 128 256; do
    src="$root/packaging/icons/hicolor/${s}x${s}/apps/solakaka-sm809pro.png"
    dst="$icons/${s}x${s}/apps/solakaka-sm809pro.png"
    if [ -f "$src" ]; then
        mkdir -p "$(dirname "$dst")"
        install -m644 "$src" "$dst"
    fi
done

escaped=$(printf '%s' "$bin" | sed 's/\\/\\\\/g; s/"/\\"/g')
sed "s|^Exec=.*|Exec=\"$escaped\"|" "$root/packaging/solakaka-sm809pro.desktop" > "$desktop"
chmod 644 "$desktop"

if command -v kbuildsycoca6 >/dev/null 2>&1; then
    kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
fi
echo "Installed per-user launcher: $desktop"
echo "Application icons: $icons"
echo "This is a source-checkout launcher. For a system package use the PKGBUILD."
