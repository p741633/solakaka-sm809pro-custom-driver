# Troubleshooting

## The mouse is not listed

The application deliberately lists only the supported SM809 Pro identities:

- `04f3:809e`, `04f3:809f`, `04f3:809d` (captured/reported 809x group; wired
  809e is hardware-verified, 2.4 GHz 809f is capture-verified for DPI, polling
  and lighting, and 809d has no capture and is not configurable).

Check the physical IDs and hidraw nodes:

```bash
lsusb
ls -l /sys/class/hidraw
for h in /sys/class/hidraw/hidraw*; do
  [ -e "$h/device/uevent" ] && grep -H -E 'HID_ID|HID_NAME|HID_PHYS' "$h/device/uevent"
done
```

The application groups all HID nodes of one USB/Bluetooth device into one
entry. If several supported devices are present, it asks you to choose rather
than guessing.

An old Holtek `04d9:a09f` mouse is not a target. The Holtek protocol and USBFS
path were removed from this project.

## Permission denied / no accessible USB or hidraw node

This usually means the udev rule did not apply to the current node:

```bash
sudo ./packaging/install-udev.sh
```

Then unplug/reconnect the mouse. You can force a USB and hidraw retrigger
manually:

```bash
sudo udevadm control --reload-rules
sudo udevadm trigger --subsystem-match=hidraw
sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3
```

Check both node types as the desktop user:

```bash
ls -l /dev/bus/usb/*/*
ls -l /dev/hidraw*
test -r /dev/hidrawX && echo "HIDRAW Read: OK" || echo "HIDRAW Read: DENIED"
test -w /dev/hidrawX && echo "HIDRAW Write: OK" || echo "HIDRAW Write: DENIED"
```

Expected permissions for the matching nodes are `crw-rw-rw-`. Replace `X`
with the actual hidraw number. See
[INSTALLATION.md](INSTALLATION.md#verify-device-permissions) for the full USB
and HIDRAW read/write checks.

Do not run the GUI with sudo. It refuses root by design. Check the **Device**
page's per-node access details.

If a rule exists but does not cover the current PID, update it. The bundled rule
covers all three supported identities.

## Compatibility gate fails

The detailed compatibility checks are printed by `--diagnostics`; the Device
page shows the current gate state. Common causes:

- **Incompatible**: no vendor usage-page collection, or the required input 4 /
  feature 6 sizes are absent. This is a deliberate refusal to write a
  non-matching HID device.
- **Permission denied**: see above.
- **Verification failed**: the live input-report-4 status did not return a
  plausible record with a known sensor. Reconnect and click **Verify
  communication**. A report-layout change requires protocol investigation; do
  not force a write.
- **Status pending**: no valid status has arrived yet. The mouse pushes one
  about every five seconds; wait or click **Refresh**. Feature report 5 on the
  wired device returns a firmware string, not status.
- **Mouse offline**: the dongle reports link 0. Wake/reconnect the mouse.
- **Not verified / verification failed**: verify again after reconnecting.

A PID match alone is never enough. For the `809x` group, the report descriptor
and status probe are the verification evidence.

## Bluetooth

- Bluetooth customization is **not supported** and intentionally out of
  scope. The vendor software does not configure the mouse over Bluetooth, and
  no Bluetooth capture or hardware test exists.
- The application identifies `04f3:809d` over the Bluetooth HID bus so it can
  list the device, but it keeps the write gate at `protocol-unsupported` and
  never sends a configuration command over Bluetooth.
- Settings-memory read is unavailable over Bluetooth. This is intentional.
- Use wired USB or the 2.4 GHz receiver to configure the mouse. A Bluetooth
  connection that simply does not appear as configurable is expected.

## 2.4 GHz dongle problems

- The dongle and mouse are separate in the sense that the dongle must have the
  mouse paired/online. A link of 0 closes the write gate.
- `04f3:809f` was captured in USBPcap 67–71. The receiver uses the same
  feature-6 command/acknowledgement and input-report-4 status path as the wired
  mouse. DPI, polling and lighting writes were observed through it. The
  historical vendor command-5 captures in 70–73 are not an application
  feature.
- Button mapping and macros, DPI colours, power/wake, sensor options and
  factory reset use the same shared encoders but have no receiver capture or
  receiver
  hardware test. A successful apply result names these groups as not directly
  verified on the connection; treat their 2.4 GHz behaviour as unverified.
- **Read from mouse** is intentionally unavailable over the dongle. The
  reference project established that the dongle itself answers IAP `0xBF`.
- Use the USB cable for memory reads.
- If the mouse is sleeping, wake it and wait for the next status poll.

## Battery shows an em dash

The firmware sends misleading battery values for the first seconds after a link
comes up. The app suppresses those values, keeps a previous stable value if it
has one, and shows an em dash when no trustworthy reading exists yet. It also
filters the 10% step jitter documented by the reference. Wait about 15 seconds
after connecting. A charging cable may be required if the mouse is off.

## DPI cannot be edited

The DPI limits depend on the live sensor type. Connect and verify a mouse
first. If no sensor is known, the UI disables DPI editing instead of assuming
PAW3311. If a value is invalid for the reported sensor, the row is marked and
the server rejects it on apply.

The reference allows values from `2 × sensor step` to the sensor maximum in
step increments.

## A polling rate is not offered

Only rates supported by the connected firmware are offered. For example, a
status report with max-rate code `1` exposes 125, 250, 500 and 1000 Hz. A saved
profile with a rate the current connection does not report is shown as
unsupported and rejected on apply. Connect the matching mode or choose an
offered rate.

## Power down time has only eight choices

This is intentional. The dropdown offers exactly 20, 10, 8, 5, 4, 3, 2 and 1
minutes, the intervals present in the supplied USBPcap evidence. The device
stores the selected number of minutes directly; it is not an enumerated code
and arbitrary values are rejected by the backend. A profile imported from an
older build with another value is migrated to the closest offered interval.

## LOD height is not available

LOD height is not a supported setting of this application. There is no LOD
control, profile field, command group or packet encoder. USBPcap 70–73 contain
historical vendor-application command-5 traffic, but this build does not send
command 5. Do not add or inject an LOD command manually.

## Apply says “no configuration packet was written”

The requested groups already match the app's own record of acknowledged writes
or a read from the mouse. This is the diff protection. If the mouse was changed
by another tool or reset, use **Write entire profile** on the Device page, which
explicitly forces all groups. The local journal is not a live device read.

## The write failed or was only partially acknowledged

- `not-acknowledged`: the firmware did not return the documented acknowledgment
  after three attempts. The command's effect may be unknown.
- `write-partial`: at least one group was acknowledged, then a later group
  failed. The app records only completed groups. Reconnect and apply the
  remaining groups again.
- `device-disconnected` / `permission-denied`: fix the connection/access and
  retry.
- A failed `SET_REPORT` does not consume a previous acknowledgement; the sender
  treats it as a failure.

A successful acknowledgement is **not** proof that the flash sector was
rewritten or that the physical effect was observed. Re-read status, rely on
the reference's known behavior, and test physically where possible.

## Memory read fails

- It requires the wired `04f3:809e` identity; the dongle is refused, and
  Bluetooth is not a configuration path.
- The live compatibility gate must be verified and the IAP feature report
  `0xBF` must be present.
- The mouse must report online.
- A decoded profile that violates the app's primary-button safety rule or
  contains unsupported macro events (for example cursor movement) is rejected
  rather than silently changed.
- Factory-default flash is rejected as “no saved settings”.
- The read operation never writes flash; a failure does not mean a firmware
  update is needed.

## OS pointer settings unavailable

These are KDE/KWin host settings, not mouse firmware:

- In mock mode they are disabled intentionally.
- Without a selected device the app cannot identify the KWin pointer.
- On non-Plasma/non-Wayland sessions the KWin D-Bus API may not be reachable or
  may not expose the selected VID:PID. Use KDE System Settings or run the
  application in a Plasma Wayland session.

## Mock mode is active

The header and Device page show **Demo**. Mock mode did not open a hardware
node. Exit and start without `--mock`/`SM809PRO_MOCK`. Mock writes, battery and
records are not hardware evidence.

## The app will not start

- If it reports that it refuses to run as root, run it as the desktop user.
- If another instance is running, use the existing window or close it first.
- If no native window can be created, try `--serve` to see the local API/UI, or
  check the Wayland/X11 session.
- See the log files under the state directory (`app.log`, `errors.log`).

## The build fails with an old Go toolchain

`go build` must use Go 1.27 or newer. If it reports that `go.mod` requires a
newer Go version, update the toolchain. On Arch Linux the `go` package tracks
the latest stable release:

```bash
sudo pacman -Syu go
go version
```

See [BUILD.md](BUILD.md) for the toolchain instructions and full build
requirements.

## Reporting a hardware problem

Capture read-only evidence first:

```bash
solakaka-sm809pro --diagnostics > sm809pro-diagnostics.json
solakaka-sm809pro --probe-status > sm809pro-status.json
```

The diagnostic report contains the device nodes, access state, report sizes,
raw report descriptors, USB topology, the compatibility checks and the app-side
journal. It does not contain the API token.

Do not bypass a closed gate by forcing writes. The expected verification stages
and evidence are described in
[HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md).
