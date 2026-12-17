# Feature support and verification

This is the feature-by-feature status of the Linux application. The packet
layout and offsets are documented in [USB_PROTOCOL.md](USB_PROTOCOL.md); the
capture inventory is in [USBPCAP_ANALYSIS.md](USBPCAP_ANALYSIS.md).

**Evidence** is one of:

- **Windows capture** — the operation appears in the supplied USBPcap files.
- **Hardware** — exercised on the physical wired SM809 Pro and read back.
- **Reference** — documented by the SM809-Control/web-driver reference, not
  present in the supplied Windows captures.
- **Host** — a Linux/KDE pointer setting, not mouse firmware.

`HW verified` means the operation was exercised on the physical wired
`04f3:809e` in this environment. "Stored" means the firmware saved the value
and the flash read-back matched; the physical effect (for example the visible
LED colour) was not observed by software.

## Summary

| Feature | Evidence | HW verified | Notes |
|---|---|---|---|
| Device detection and USB descriptors | Windows capture | Yes | 04f3:809e and 04f3:809f, two HID interfaces, same vendor report layout |
| Live compatibility gate | Capture + hardware | Yes | Live descriptor and input-report-4 status; feature 5 is not status |
| 18 button assignments | Windows capture | Yes (button 1 round-trip, all 17 captions byte-exact) | Left and right clicks locked by this app |
| Media, browser, key and modifier actions | Windows capture / reference | No physical output test | Action codes from the reference and captured button table |
| DPI stages, X/Y, active stage | Windows capture | Yes | PAW3311 minimum 100 DPI verified |
| DPI indicator colours | Windows capture | Yes | Full 8-colour palette |
| Polling rate | Windows capture | Yes | 125/250/500/1000 captured |
| Lift-off distance | Windows capture (wired and receiver) + hardware (wired) | Yes (wired) | Command 5 values 1/2 confirmed by USBPcap 70–73; receiver write not hardware-tested |
| Sleep, wake, lighting off while moving | Windows capture | Yes | 1–20 minutes |
| Angle snap, motion sync, ripple | Windows capture | Yes | |
| Lighting modes 0–7, mode 15 | Windows capture | Yes (stored) | Visible effect not observed by software |
| Lighting RGB colour | Windows capture | Yes (stored in mode 15) | Effects keep the stored colour |
| Lighting brightness/speed, direction | Windows capture (constant) | Stored, not exposed | Bytes preserved; no capture varies them |
| Firmware macros | Reference (not in captures) | Basic upload/read-back/erase | Buttons 1–16; buttons 17–18 not offered; cursor movement rejected |
| Local profiles and switching | Host | n/a | The mouse stores one configuration |
| Status, battery, charging, link | Windows capture | Yes | Input report 4 |
| Read-only settings memory | Hardware | Yes | Wired only; 0x87 config, 18 buttons |
| Factory reset (cmd 15) | Windows capture | Not hardware-tested through this UI | Single captured command; Device page clears the app-side record |
| Bluetooth configuration | Out of scope | No | Vendor software has no Bluetooth customization; identity is identified but write gate stays closed |
| Debounce (cmd 9), lighting zones (cmd 10) | Reference | Not exposed | |
| Firmware flashing / IAP writes | Reference | Not implemented | The app never writes flash |
| KDE pointer speed, scroll, double-click | Host | n/a | Not stored on the mouse |

## Keys

- **18 logical buttons.** The captured Windows application writes two 9-action
  packets. Button order and the captured factory table are in
  [USB_PROTOCOL.md](USB_PROTOCOL.md#captured-factory-button-table).
- **Stored in the mouse.** The blueprints are in the config at `0x05–0x3A`;
  button assignments work without the application. The mouse does not store
  onboard profiles.
- **Actions:** mouse buttons, keyboard keys and modifier combinations, media
  and browser consumer controls, DPI cycle/+/− and DPI lock, rapid fire,
  lighting toggle, disable, and firmware macros.
- **Mouse bits 32 and 64** are the captured defaults of buttons 17 and 18 and
  are exposed as "Wheel up"/"Wheel down". The labels are strongly inferred;
  the Windows application labels were not captured.
- **Button 13 (right click) is captured being reassigned** by the Windows
  application. This application retains its stricter safety convention and
  locks both primary clicks (12 and 13). The function "Right click" is still
  available as an action on other buttons.
- **Button 12 (left click) is locked** in this application. The Windows capture
  did not reassign it.
- **Profile-specific keys:** local profiles can hold different button tables.
  Switching local profiles does not write the mouse; pressing Apply sends the
  selected profile's button group.

## Performance

- **DPI stages:** 1 to 6 enabled stages, up to eight storage slots, X and Y
  tables sent in two command-2 packets. The driver reads the sensor type from
  the status report and validates values against the vendor sensor table.
- **PAW3311 limits:** 100–24000 DPI in steps of 100. The 100-DPI minimum was
  captured (`07-dpi[2]-24000[max]-to-100[min].pcapng`) and the encoder uses
  code 0. Other sensors use the conservative reference minimums.
- **Active stage:** captured by changing the DPI level; the status report's
  DPI level is used to display the live active stage.
- **DPI indicator colours:** eight RGB values sent as command 3; the captured
  factory palette is documented in [USB_PROTOCOL.md](USB_PROTOCOL.md#53-command-3--dpi-indicator-colours).
- **Polling rate:** captured 125/250/500/1000 Hz codes. The status report's
  maximum-rate field gates the offered rates. Higher reference codes
  (2000/4000/8000 Hz) are offered only when the status reports a supporting
  maximum code.
- **Sleep:** 1–20 minutes (command 7). The Windows captures cover the full
  range; the factory value is 20.
- **Wake on movement:** command 7, factory value on.
- **Lighting off while moving:** command 7, factory value on.
- **Angle snap, motion sync, ripple control:** command 8; the three captured
  toggles match.
- **Lift-off distance:** 1 or 2 mm via command 5. USBPcap 70 and 71 captured
  the vendor application sending `01` for 1 mm and `02` for 2 mm through the
  2.4 GHz receiver, and USBPcap 72 and 73 captured the same change on the
  wired mouse. The encoder is unchanged from the reference layout and was
  verified on the physical wired mouse, where flash offset `0x76` changed and
  was read back. The receiver write is capture-verified only. No status field
  carries LOD and no capture contains a LOD read: the wired value is read from
  flash through the IAP path, and the receiver cannot read that flash.
- **Key response time/debounce:** command 9 is documented by the reference and
  is not exposed. The app cannot verify safe debounce values on this firmware.
- **Mouse movement speed, scroll speed, double-click speed:** these are KDE
  pointer settings on the host (see the Performance page). They are not mouse
  firmware and are not stored in profiles.

## Lighting

- **Modes:** 0 off, 1 twinkling stars, 2 colorful streaming, 3 seven-colour
  stretch, 4 seven-colour flashing, 5 colorful breathing, 6 explosion flash,
  7 colorful coverage, and 15 Always on. Mode 15 is confirmed by the status
  report and flash read-back.
- **Colour:** the RGB always-on colour is stored in the config and sent with
  every command 6. The firmware updates the colour only in mode 15; effect
  modes keep the last stored colour. The default stored colour is aqua
  (`#00ffff`).
- **Brightness/speed and direction:** the captured application sends a
  constant `0x42` and `0x01`. The factory config contains `0x33` and `0x01`.
  The bytes are preserved in the profile and sent with every lighting write.
  They are not exposed as controls because no supplied capture varies them and
  the visible effect was not observed.
- **On/off:** mode 0 is off. The `lighting off while moving` power setting is
  part of command 7.
- **Per-profile lighting:** local profiles hold their own lighting mode and
  colour; the mouse stores one active lighting configuration.
- **Zones:** the stock firmware ignores command 10. The application does not
  expose per-zone writes and does not flash firmware.

## Profiles

- Profiles are local application data. The mouse stores one configuration;
  switching a local profile never writes the mouse.
- Create, rename, duplicate, delete, reset, import/export, activate and backup
  restore are implemented.
- **Persistence:** a local save writes only the app's JSON store. The mouse is
  changed only by the explicit Apply action. The application's write journal
  records acknowledged groups; it is not a live read.
- **Schema migration:** schema-1 stores with 16 buttons are migrated to 18
  buttons; lighting modes 8/9/10 (the old web-driver red/green/blue aliases)
  are converted to mode 15 with the corresponding colour. Existing local
  button assignments are preserved.
- **Hardware profiles:** no onboard profile create/switch/delete command is
  present in the captures or the reference command table. The mouse's flash
  contains one active configuration.

## Macros

- **Firmware macros:** keyboard/mouse key down/up events, delays, while-held,
  repeat-N-times and until-any-key modes. Limits: 15 packets × 25 bytes = 375
  bytes / 125 three-byte events, delay up to 4095 ms.
- The supplied Windows captures contain no macro operation. The packet layout,
  slot mapping and event encoding come from the reference project.
- **Hardware verification:** a keyboard macro was uploaded to button 1, read
  back from flash at `0x7D000`, the button code was verified, and the macro
  area was erased again. This confirms the basic upload/erase path. Complex
  event types, repeat modes and the button-16 slot-12 mapping were not
  individually tested.
- **Buttons 17 and 18:** macro slots are not verified and the application does
  not offer macro assignment on them.
- **Cursor movement:** encoded by the reference but rejected by this
  application; the stock firmware does not execute it correctly.
- **Host-side macros:** not implemented. The captured device stores and
  executes firmware macros; the application does not intercept input or
  execute macros on the host.

## Status, battery and connection

- The mouse pushes **input report 4**; the Windows application consumes it and
  does not call GET_FEATURE(5). Parsed fields: link, DPI level, polling code,
  battery, charge, lighting mode, maximum polling code and sensor.
- **Feature report 5** returns `05 31 30 31 30 01 01 00...` (ASCII `"1010"`) on
  the physical wired mouse and fails the status parser. It is tried only as a
  validated fallback.
- The 15-second link settle and battery smoothing from the reference are
  retained. Missing or transient readings are shown as an unavailable value,
  not as a real percentage.
- **Connection modes:** wired 809e is hardware-verified. The 2.4 GHz 809f
  receiver is captured in USBPcap 67–71: it uses the same feature-report-6
  command/acknowledgement and input-report-4 status layout, and DPI, polling,
  LOD and lighting writes were observed through it. Other shared groups have
  no receiver capture or hardware test. Bluetooth 809d is identified only and
  is not configurable; the vendor software does not support Bluetooth
  customization. Memory read is wired-only. The wired LOD captures 72 and 73
  confirm the same command-5 layout on the cable and contain no status record.

## 2.4 GHz receiver

- **Identity and layout:** `04f3:809f`, USB, `bcdDevice` `0x0109`. The captured
  device and configuration descriptors match the wired mouse: two HID
  interfaces, interface 1 vendor reports, endpoints `0x81`/`0x82`, report
  descriptor lengths 73/189.
- **Transport:** control `SET_REPORT` to feature report 6 (`wIndex=1`, 32
  bytes), `GET_REPORT(6)` acknowledgement `06 01 ...`, and input report 4 from
  endpoint `0x82`. No receiver-specific initialization, handshake or commit
  command appears in the captures.
- **Captured writes:** DPI command 2 X and Y (capture 67), polling command 4
  (capture 68), lighting command 6 twice (captures 67 and 69), and LOD command
  5 for 1 mm and 2 mm (captures 70 and 71). The status record reflects the new
  polling code and lighting mode; LOD is not reported in status.
- **Shared but unverified on the receiver:** button mapping and macros, DPI
  colours, power/wake, sensor options and factory reset use the same verified
  encoders
  and command envelope. The application reports these as lacking direct
  receiver evidence in the apply result.
- **Not available:** the wired IAP settings read (`0xBF`) remains refused.
  No receiver hardware test has been performed.

## Read-only settings memory

- The wired-only IAP report `0xBF` is used with zero write length and zero
  command. Reads are done twice and compared.
- The config sector at `0x7C000` is decoded with the captured 18-button,
  0x87-byte layout. The macro slot for each button whose stored action is a
  macro is read. The optional lighting-zone firmware signature is checked
  read-only (not exercised on the supplied hardware).
- A successful read creates a new local profile and never activates or writes
  the mouse.

## Not exposed

- Firmware flashing, bootloader entry, IAP write/erase.
- Hidden debounce (command 9) and lighting zones (command 10).
- Cursor movement in macros.
- Onboard-profile switching (the mouse has one active configuration).
- Host-side macro execution.
- Bluetooth configuration. Only wired USB and the 2.4 GHz receiver are
  supported connection paths.

## Remaining verification and captures

- 2.4 GHz receiver: keys, macros, DPI colours, power, sensor and reset writes,
  hardware link behaviour, whether the IAP channel appears, and whether the
  captured LOD write persists in flash.
- Visual LED effect for each lighting mode and colour.
- Physical output of reassigned keys/media actions and a button-17/18 action.
- Complex macro events, repeat modes, a delay event and the button-16 slot.
- Lighting brightness/speed and direction changes in the Windows application.
- Windows operations that may exist only in the vendor software for profiles
  or macros.
