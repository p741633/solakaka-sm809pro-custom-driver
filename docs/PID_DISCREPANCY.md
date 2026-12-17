# PID groups: `04f3:026x` and `04f3:809x`

## What is now known

The supplied USBPcap captures all target **`04f3:809e`** (wired), `bcdDevice`
`0x0109`, product string `SM809Pro`. The live device also reports the two HID
interfaces and the report layout documented in
[USB_PROTOCOL.md](USB_PROTOCOL.md). The wired 809e path was exercised on the
physical mouse with the tests in [HARDWARE_TESTING.md](HARDWARE_TESTING.md).

The user-reported wireless identities are `04f3:809f` (2.4 GHz) and
`04f3:809d` (Bluetooth). They share the `809x` suffix pattern but were not
available for capture or hardware testing in this environment.

The SM809-Control reference project documents a different PID group:
`04f3:026e` (wired), `04f3:026f` (2.4 GHz) and `04f3:026d` (Bluetooth). Its
published protocol (and the old fixtures in this repository) uses:

- 16 buttons, with the second key packet containing seven actions plus six
  `FF` bytes;
- `FF` padding in several commands and `FFFF` for unused DPI slots;
- lighting modes 0–10 with no RGB field;
- status through input report 4 and a feature-report-5 poll;
- a 0x81-byte config sector with 16 buttons and no lighting colour.

The Windows USBPcap captures contradict all of those points for the physical
809e: 18 buttons, zero padding, RGB lighting with modes 0–7 and 15, input
report 4 as the only observed status source, and a 0x87-byte config sector with
18 buttons and RGB. The two tools (vendor Windows application and vendor web
driver) evidently do not use the same packet layout.

## Consequences in this build

- The `809x` identities are the supported group. The captured 18-button packet
  layout is implemented for all three mode labels, but only wired 809e has
  been verified.
- The `026x` identities remain in the identity table so a device can be
  discovered and its status read. **Their write gate stays closed** and their
  settings memory is not decoded with the 809x layout. The verification record
  carries `protocolSupported: false` and the detailed reason.
- The capability matrix marks the 026x web-driver layout as not implemented.
- If an 026x device is to be supported later, the Windows application must be
  captured on it. Either it uses the same 18-button layout as 809e (in which
  case the protocol gate can be opened for that identity after verification) or
  it uses the 16-button web-driver layout (in which case a separate encoder and
  memory decoder must be added).

## Why this is not simply a PID rename

Both groups share Elan VID `04f3` and the mode suffixes (`e` wired, `f`
2.4 GHz, `d` Bluetooth), and the reported 809x device has the same report
descriptor shape and vendor usage page as the reference documentation. That
made the equivalence plausible in the earlier build. The captures now show
that the **packet layout differs** even though the HID report layout is
similar. VID:PID alone is not enough; the live descriptor gate and the
implementation variant must agree.

## Gate behaviour

| Identity | Detection and status | Writes | Settings memory |
|---|---|---|---|
| `04f3:809e` wired | Verified on hardware | Allowed after live gate | Allowed, read-only IAP |
| `04f3:809f` 2.4 GHz | Same code path; assumed | Same path; not tested | Refused (dongle answers IAP) |
| `04f3:809d` Bluetooth | Same code path; assumed | Same path; not tested | Refused (no IAP) |
| `04f3:026x` | Detected for diagnostics | Closed (`protocol-unsupported`) | Not decoded with 809x layout |

The gate still requires a matching bus and the live HID report layout. The
descriptor gate is not a substitute for the protocol-variant check.

## Open questions

- Does the Windows application on an 026x device use the 18-button/RGB layout
  or the old 16-button layout?
- Do 809f and 809d use the same status source and acknowledgement as 809e?
- Are the reported 809f/809d PIDs present on the same firmware family as the
  captured 809e, or do they need their own variant?
