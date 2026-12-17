# Hardware verification plan and status

## Current status

The physical wired SOLAKAKA SM809 Pro (`04f3:809e`, `bcdDevice` `0x0109`) was
connected to the build environment and verified. The verification details are
in [HARDWARE_TESTING.md](HARDWARE_TESTING.md). In summary:

- The live compatibility gate verified the real report descriptors and the
  pushed input report 4.
- Seven opt-in hardware tests passed: polling, button mapping, lighting,
  DPI, power/sensor, LOD and a basic firmware macro. Each test read the flash
  back and restored the original value.
- The read-only IAP channel was used to map and verify the 0x87-byte,
  18-button configuration layout.

The 2.4 GHz dongle (`04f3:809f`) and Bluetooth (`04f3:809d`) were **not**
available for hardware testing. The dongle's protocol is covered by USBPcap
67–71 (same feature-6 command/acknowledgement and input-4 status; DPI, polling,
LOD and lighting writes), but no write through it was performed by this
application and its flash persistence remains unverified. Bluetooth
configuration is out of scope, has no capture or hardware evidence, and the
write gate stays closed; it is not part of the hardware verification plan.

The wired LOD writes are now also present in USBPcap 72 and 73. Those captures
contain no status record and no HID read request; the wired LOD value is read
only from the settings flash at `0x76`, which the LOD hardware round-trip above
already exercises. The wireless LOD write remains write-only for this
application because the receiver cannot read the settings flash.

## Before connecting or writing

1. Build the application (or install the package).
2. Install the udev rule and reconnect the mouse:
   ```bash
   sudo ./packaging/install-udev.sh
   ```
3. Confirm the node permissions as the normal desktop user:
   ```bash
   ls -l /dev/bus/usb/*/*
   ls -l /dev/hidraw*
   ```
4. Run the GUI as the normal desktop user. Do not use sudo.
5. Make a local store backup. The app also creates one before every write.
6. For the first pass, use a simple test profile. The app locks the primary
   Left and Right clicks. Do not flash firmware; there is no firmware update
   function.

## Read-only pass

```bash
./solakaka-sm809pro --diagnostics
./solakaka-sm809pro --probe-status
```

`--diagnostics` prints the device, nodes, report sizes, raw descriptors, USB
topology, compatibility checks and capability matrix without sending a
configuration packet. `--probe-status` reads one live status from input report
4; it sends no SET_REPORT.

Record for each mode tested:

- visible mode label and VID:PID;
- HID nodes and access state;
- vendor collection count;
- report sizes for input 4, feature 5, feature 6 and `0xBF`;
- compatibility state and write gate;
- battery, charge, link, sensor, DPI level, polling and lighting values.

## Automated hardware round-trips

```bash
SM809PRO_HARDWARE_TEST=1 go test -tags hardware ./internal/device \
  -run TestHardware -v -count=1
```

The seven tests listed in [HARDWARE_TESTING.md](HARDWARE_TESTING.md) write the
mouse, read the flash back and restore the original value. The macro test
erases the macro area; it skips when the mouse already contains firmware
macros.

## Remaining physical checks

The following cannot be proven by read-back and need a person observing the
mouse:

1. Every lighting mode and every always-on colour visually.
2. A reassigned button producing its keyboard/media/mouse action.
3. The physical DPI feel and the DPI indicator colours.
4. A macro's real key output, repeat modes and a delay event.
5. Persistence after unplug/reconnect and after a host restart.
6. The 2.4 GHz dongle: detection, link, status, a write acknowledgement and
   persistence. Captures 67–71 cover the command path for DPI, polling, LOD
   and lighting but are not a hardware test of this application. The wired
   LOD command is now capture-verified in 72/73 and was hardware-tested on the
   cable; the receiver LOD write still needs its own hardware test.
7. The factory-reset UI action: the command is capture-verified, but the new
   Device-page flow has not been exercised on hardware.

For each mode, repeat the read-only pass, then apply one small group at a time
from the GUI. Record the mode, gate, status before/after, the applied group,
the UI result and the visible effect. Do not press buttons repeatedly while a
flash write is in progress.

## Recording results

Use one of these labels:

- **Confirmed** — observed successfully on the physical SM809 Pro, with the
  evidence recorded.
- **Strongly suspected** — evidence is consistent but not directly observed.
- **Implemented but not physically verified** — no successful physical test
  exists.
- **Unsupported** — intentionally absent or refused.
- **Requires additional investigation** — conflicting or insufficient
  evidence.

Do not merge mock-mode results into the physical record. The mock backend
deliberately does not claim hardware access.

## Stop conditions

Stop and do not force writes if:

- the HID descriptor gate fails;
- the live input-report-4 status is implausible or the sensor is unknown;
- the link is offline;
- a group fails and the previous record/source is unclear;
- a command is not acknowledged or times out;
- the mode changes unexpectedly;
- the mouse begins behaving unexpectedly.

The application never exposes firmware flashing, bootloader entry, debounce or
lighting-zone writes. Factory reset and configuration writes require an open
write gate and explicit confirmation. A failed gate is evidence to investigate,
not an obstacle to bypass.
