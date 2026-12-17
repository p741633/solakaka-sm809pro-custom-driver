# Physical verification plan

## Status of this build

No SM809 Pro was attached to the build/test environment. The only mouse
present was a Holtek `04d9:a09f`, which is not a target of this project.
Consequently every hardware row below is **not physically verified** by this
build; the protocol/automated results are documented separately in
[TEST_RESULTS.md](TEST_RESULTS.md).

The reference project provides strong protocol evidence for the `026x` PID
group (on Windows). The user's physical hardware reports the `809x` group; the
equivalence of those identities is **strongly suspected**, but must be
confirmed on the actual mouse. The application enforces the same descriptor
and live-status gate for both groups.

## Before connecting or writing

1. Build the application (or install the package).
2. Install the udev rule and reconnect the mouse:
   ```bash
   sudo ./packaging/install-udev.sh
   ```
3. Verify that the connected mode's USB and HIDRAW nodes have permissions
   equivalent to `crw-rw-rw-`:
   ```bash
   ls -l /dev/bus/usb/*/*
   ls -l /dev/hidraw*
   ```
   Run the read/write checks from
   [INSTALLATION.md](INSTALLATION.md#verify-device-permissions) as the normal
   desktop user and record the result for each connection mode. These checks
   have not been performed by this build because no target hardware was
   attached.
4. Run the GUI as the normal desktop user. Do not use sudo.
5. Confirm that the mouse has a recent local backup:
   the app creates a full-store backup before every device write.
6. Do not update/flash firmware at any point. This application has no firmware
   update function.
7. For the first pass, use a simple test profile and avoid assigning the
   primary Left/Right clicks (they are locked).

## Read-only pass — every connection mode

Repeat the following for **each** mode independently, with the other modes
disconnected:

### 1. Detect the mode and collect evidence

On the Device page record:

- the visible mode label (Wired USB / 2.4 GHz Wireless / Bluetooth);
- the VID:PID, product, serial/MAC, USB device release;
- all HID nodes and their access state;
- the vendor usage-page collection count;
- report sizes for input 4, feature 5, feature 6 and feature `0xBF`;
- the compatibility checks and WriteGate;
- the battery, charge state, link, sensor, DPI level and polling values.

Then run the read-only commands:

```bash
./solakaka-sm809pro --diagnostics > diagnostics-<mode>.json
./solakaka-sm809pro --probe-status > status-<mode>.json
```

`--diagnostics` and `--probe-status` do not send report 6. Keep the JSON files
as evidence. The diagnostic report includes the raw report descriptor hex for
each HID node and the USB interface/endpoint topology.

Suggested files:

```text
diagnostics-wired.json
diagnostics-dongle.json
diagnostics-bluetooth.json
status-wired.json
status-dongle.json
status-bluetooth.json
```

### 2. Confirm the PID discrepancy

Compare the three diagnostic files:

- the HID report descriptor and report sizes for input 4/feature 5/feature 6;
- the USB interface layout and endpoints (USB modes only; Bluetooth has no USB
  topology);
- the status sensor type and polling options;
- the feature reports exposed by each mode.

Expected if the groups are protocol-equivalent: the same vendor report layout,
the same feature sizes, and a plausible feature-5 status with a known sensor in
all three modes. A mismatch means the `809x` group must not be treated as
equivalent; do not bypass the gate.

### 3. Verify status and battery behavior

- Trigger a status poll in each mode.
- Observe whether the link field is 0 or 1; a dongle can be connected while the
  mouse is off.
- Wait at least 15 seconds after connecting before judging battery percentage.
- If possible, test charging and fully charged states.
- Battery readings are firmware-reported and smoothed. A dash means the app has
  no trustworthy reading yet; this is not a failure.
- Check that no 0% or bogus reading is shown as a real value during the first
  seconds after reconnect.

### 4. Verify read-only memory access (wired only)

With the cable connected and the gate verified:

1. Click **Read from mouse (read-only)** on the Device page, or use the API.
2. Confirm that a new local profile appears and that no profile was activated
   automatically.
3. Compare the decoded buttons/DPI/lighting/polling/macros with what was
   configured on the mouse (if known).
4. Repeat with the 2.4 GHz dongle and Bluetooth connected and confirm the
   action is refused with a wired-only explanation.
5. Record the reported debounce, lighting-zone byte and whether the optional
   zones firmware signature was found.

Before writing anything, also verify that **Write entire profile** is not
triggered by this read-only pass.

## Write pass — after read-only evidence

Only after the read-only pass succeeds for a mode, and preferably starting with
the wired cable, test one small explicit change at a time. Each is an explicit
**Apply to mouse** action. Watch for the firmware acknowledgement and then
observe the physical result. Reconnect between steps.

Suggested order:

1. **Lighting**: change mode (for example Colorful streaming → Red), apply the
   lighting group, observe the mouse; then restore the previous mode.
2. **Polling**: change between two offered rates, apply, observe; restore.
3. **DPI**: change one valid stage value (within the reported sensor limits and
   step), apply, observe the DPI change; restore.
4. **Buttons**: map a harmless spare physical button to a simple keyboard key,
   apply, test the key, then reset/restore. Do not remap buttons 12/13; they are
   locked by validation. Testing macro execution should follow key testing.
5. **Macros**: create a short keyboard macro (for example keydown/keyup A),
   assign it to an unlocked physical button, save, apply, test it. Delete the
   macro afterward and re-apply the button mapping.
6. **Sensor/power**: test one toggle (for example angle snap or LOD), if
   observable; restore.
7. **Battery**: record charging/full state behavior if observed.
8. **Report-only commands**: if testing the wired memory read again after a
   write, wait for the firmware to finish its flash write before reading. Do
   not press buttons repeatedly while flash writes are in progress.

For each group, note:

- completed UI result (firmware acknowledged / no changes / partial);
- whether the mouse visibly changed;
- whether a disconnect/reconnect was needed;
- whether the app correctly skipped an unchanged group on a repeated apply;
- any flash-writing side effect observed.

Never assume that an acknowledgement proves a flash write. The journal's
source field and the UI wording are intentionally limited to “firmware
acknowledged” or “read from mouse”.

## Mode-specific expectations

| Test | Wired USB | 2.4 GHz Wireless | Bluetooth |
|---|---|---|---|
| Gate/status/keys/DPI/polling/lighting/macros | Expected to work after gate | Expected to work after gate | Expected to work after gate |
| Battery/charge | Yes | Yes | Yes via feature report 5 |
| Settings-memory read | Expected (read-only IAP) | Must be refused | Must be refused |
| `0xBF` presence | Expected on the wired interface | May be absent; do not read | Do not read |
| Firmware flashing | Never | Never | Never |

These are expectations, not confirmed hardware results.

## Recording results

Use one of these states for each item, as requested by the project:

- **Confirmed** — observed successfully on the physical SM809 Pro, with the
  evidence recorded.
- **Strongly suspected** — evidence is consistent but not directly observed.
- **Implemented but not physically verified** — the current state of this build
  unless a physical test changes it.
- **Unsupported** — intentionally absent or refused.
- **Requires additional investigation** — conflicting/insufficient evidence.

Record the mode, VID:PID, HID report-descriptor evidence, gate result, status
before/after, group applied, app result and observed mouse effect. Do not merge
mock results into the physical record.

## Stop conditions

Stop and do not force writes if:

- the device fails the HID descriptor gate;
- the live feature-5 status is implausible or the sensor is unknown;
- the link is offline;
- a group fails and the previous record/source is unclear;
- a command is NAKed or times out;
- the mode changes unexpectedly;
- the mouse begins behaving unexpectedly.

The application never exposes firmware flashing, bootloader entry, factory
reset, debounce or lighting-zone writes for this reason. A failed gate is
evidence to investigate, not an obstacle to bypass.
