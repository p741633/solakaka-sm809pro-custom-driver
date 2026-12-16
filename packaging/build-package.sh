#!/bin/sh
# Build a local Arch Linux package from this source tree.
#
# This creates a source archive from the checkout, then runs makepkg in a
# temporary directory. It does not upload the package and does not install it.
# For a published AUR release, replace the local archive source with a tagged
# release URL and pin its checksum in PKGBUILD.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
pkgbuild="$root/packaging/PKGBUILD"
[ -f "$pkgbuild" ] || { echo "Missing $pkgbuild" >&2; exit 1; }
command -v makepkg >/dev/null 2>&1 || { echo "makepkg is required (Arch Linux pacman package)." >&2; exit 1; }

pkgver=$(sed -n 's/^pkgver=//p' "$pkgbuild" | head -n1)
pkgname=$(sed -n 's/^pkgname=//p' "$pkgbuild" | head -n1)
[ -n "$pkgver" ] && [ -n "$pkgname" ] || { echo "Cannot read pkgname/pkgver from PKGBUILD." >&2; exit 1; }

builddir=$(mktemp -d "${TMPDIR:-/tmp}/$pkgname-pkg.XXXXXX")
trap 'rm -rf "$builddir"' EXIT
srcdir="$builddir/$pkgname-$pkgver"
mkdir -p "$srcdir"
tar -C "$root" \
    --exclude='./.git' --exclude='./.refs' --exclude='./.toolchain' \
    --exclude='./.scratch' --exclude='./.venv' --exclude='./.gocache' \
    --exclude='./.run' --exclude='./.base-upstream' --exclude='./.ref-upstream' \
    --exclude='./dist' --exclude='./solakaka-sm809pro' --exclude='*.pkg.tar.*' \
    -cf - . | tar -C "$srcdir" -xf -
tar -C "$builddir" -czf "$builddir/$pkgname-$pkgver.tar.gz" "$pkgname-$pkgver"
cp "$pkgbuild" "$builddir/PKGBUILD"
cp "$root/packaging/$pkgname.install" "$builddir/$pkgname.install"

mkdir -p "$root/dist"
( cd "$builddir" && makepkg -f )
cp "$builddir"/*.pkg.tar.* "$root/dist/" 2>/dev/null || true

echo "Package built. Results:"
find "$builddir" -maxdepth 1 -type f -name '*.pkg.tar.*' -printf '  %f\n'
echo "Copied packages to $root/dist (if present)."
