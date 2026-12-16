# PID discrepancy: `04f3:026x` versus `04f3:809x`

## What is known

The reference project
[SM809-Control](https://github.com/maxim4ik163/SM809-Control) documents these
identities in its `README.md`, `docs/PROTOCOL.md` and `hid.go`:

| Mode | VID:PID |
|---|---|
| Wired | `04f3:026e` |
| 2.4 GHz dongle | `04f3:026f` |
| Bluetooth LE | `04f3:026d` |

The physical SM809 Pro used for this project reports:

| Mode | VID:PID |
|---|---|
| Wired | `04f3:809e` |
| 2.4 GHz dongle | `04f3:809f` |
| Bluetooth | `04f3:809d` |

The vendor (`04f3`, Elan Microelectronics), the mode ordering and the final
hex digit (`e` wired, `f` dongle, `d` Bluetooth) match. The high nibble of the
product ID differs. No public documentation was found that states why.

## What was investigated

The reference repository was read at source level, not just from its README:

- `protocol.go` and `commands.go` for packet encoders and command identifiers;
- `hid.go` for HID enumeration, feature reports, status reading and the
  command/ack channel;
- `engine.go` and `store.go` for which commands are sent, in what order, and
  how the app remembers what it sent;
- `battery.go`, `mousemem.go`, `flashdump.go` for status smoothing, memory
  layout and the wired-only IAP channel;
- `docs/PROTOCOL.md`, `docs/SOFT_BINDINGS.md` and the packet/flash fixtures in
  `testref/` and `testdata/`;
- `protocol_test.go`, `mousemem_test.go` and `engine_test.go` for how the
  reference proves its encoders.

The reference project does **not** mention `809e`, `809f`, `809d` or any
firmware-version difference between PID groups. Its HID code explicitly checks
the PID group it knows (`026e`, `026f`, `026d`).

**The environment where this build was produced had no SM809 Pro attached.**
Only a Holtek device from the original base application was present, and it is
not a target for this project. Therefore the physical USB device descriptors,
interface layouts, endpoint configuration and HID report descriptors of the
`809x` mouse could not be collected here.

## Answers to the hardware questions

1. **Do both PID groups use the same firmware and HID protocol?**
   Not proven. This is **strongly suspected** because of the shared vendor,
   matching mode order, the same final hex digit for each mode, and the reference's
   protocol using standard HID feature reports (not a vendor transport tied to
   a particular PID). The application treats the two groups separately in
   documentation and labels the `809x` group as unverified, but it does allow
   the same protocol through the strict gate. A physical descriptor and
   status probe match would be strong evidence; it is still needed.

2. **Do the USB device descriptors, HID descriptors, interface layouts, report
   IDs, endpoints and feature sizes match?**
   Not compared on physical hardware. The application displays exactly these
   details for every mode: USB interfaces and endpoints, each hidraw node,
   vendor usage-page collections, report sizes for input 4 / feature 5 /
   feature 6 / feature `0xBF`, access state and the raw HID report descriptor.
   A user can run `--diagnostics` in each connection mode and compare them. The
   structural gate requires the same input 4 and feature 5/6 sizes on both
   groups before either one can write.

3. **Do the three connection modes expose identical configuration
   capabilities?**
   For the reference protocol, yes for command writes: the vendor tools use
   feature report 6 for all three modes, and status report 5/input report 4
   for status. The one deliberate difference is settings-memory read: it uses
   the wired-only IAP report `0xBF`; the reference refuses it through the
   dongle because the dongle itself would answer, and Bluetooth does not
   expose that channel. Our mode matrix therefore marks Keys, DPI, polling,
   lighting, macros and battery as available on all three modes **after the
   gate**, and memory read as wired-only. On the physical `809x` group these
   claims are gated but not physically verified.

4. **Is the dongle a transparent HID transport for the command protocol?**
   The reference project's Windows implementation uses the command collection
   on the dongle's HID device for configuration writes and reports status over
   it, so the command path is treated as HID passthrough. It is not transparent
   for settings-memory IAP: the reference explicitly refuses `0xBF` through
   the dongle. Our Linux path uses the same feature reports and the same
   dongle refusal. Physical verification via the `809f` dongle is pending.

5. **Does Bluetooth support the same commands as wired and 2.4 GHz?**
   The reference uses command feature report 6 over Bluetooth and polls
   feature report 5 for status; it notes that input report 4 may be silent and
   that Bluetooth cannot use the Windows USB path for firmware/IAP work. Our
   application implements feature report 5 status polling on all modes, uses
   feature report 6 for writes when the gate passes, and refuses memory read
   over Bluetooth. Physical Bluetooth verification is pending.

6. **Are there firmware-version differences or hardware restrictions?**
   No firmware-version field is documented in the protocol. The app shows the
   USB device release (`bcdDevice`) and explicitly says that the firmware
   version is not exposed. No difference between `026x` and `809x` firmware was
   established. The known restrictions are layout-related: wired-only IAP
   memory read, optional lighting zones requiring a third-party patch, and the
   stock firmware losing cursor-move macro events.

## Gate implemented for both groups

The application does **not** infer compatibility from the VID alone. For a
device to be written:

1. its VID:PID must be in the six supported identities;
2. the HID bus must match the identity's mode (`0x0003` USB for wired/dongle,
   `0x0005` Bluetooth for BLE);
3. a vendor HID collection (usage page `0x000A`) must exist;
4. vendor input report 4 must be at least 10 data bytes and vendor feature
   reports 5 (≥10) and 6 (≥31) must exist;
5. the selected command node must open read-write and its **live** report
   descriptor must expose feature report 6;
6. the status node must expose feature report 5;
7. a live, read-only `GET_FEATURE(5)` must return a plausible status report
   with a known sensor type;
8. the command node is re-opened/re-verified immediately before each write,
   and the live status must report the mouse online.

No write is made at startup, during scanning, during a verification, while
saving/selecting a profile, or while reading status. The current valid live
state is required.

The WriteGate state is shown in the Device page and is one of `ready`,
`mock`, `not-verified`, `verification-failed`, `permission-denied`,
`incompatible`, `status-pending`, `device-offline`, `disconnected`,
`device-disconnected` or `no-selection`. A `809x` device that fails
descriptor or probe checks is not written; it is shown as incompatible with the
failed checks.

## How to resolve the discrepancy on the physical mouse

Use the physical mouse with each connection mode separately:

1. Build/install the application and the udev rule.
2. Connect only the mode under test.
3. In **Device**, record the mode, PIDs, every HID node, report descriptor
   hex, report sizes, access state and compatibility checks.
4. Run `solakaka-sm809pro --diagnostics > diagnostics-<mode>.json` and
   `solakaka-sm809pro --probe-status > status-<mode>.json` before any write.
5. Compare the descriptors and report sizes with the reference's documented
   input 4 and feature 5/6 protocol and with the other modes.
6. Only after read-only checks pass a mode, apply one small explicit change
   (for example a lighting mode) and verify the result on the mouse. Reconnect
   and read the status again.
7. If a mode fails the gate, do not bypass it. Capture the exact descriptor
   and check output; it is evidence of a different firmware/protocol.

The full controlled procedure, including the wired-only memory read and the
expected evidence, is in
[HARDWARE_VERIFICATION.md](HARDWARE_VERIFICATION.md).

## What would settle the question

- the same `0x0A` vendor report layout (input 4, feature 5/6) and sizes on all
  three `809x` modes;
- a valid feature-5 status with a known sensor on each mode;
- successful acknowledged writes, and observed effects, on each mode;
- confirmation that the dongle answers feature 6 for the mouse command path
  but not a trustworthy memory read;
- confirmation that Bluetooth returns feature-5 status and acknowledges
  feature-report writes.

Until then the accurate label is **strongly suspected, gated, not physically
verified**, not "confirmed".
