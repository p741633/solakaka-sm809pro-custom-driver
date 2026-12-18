# Architecture

This project is a Linux port/extension of the original
`solakaka-sm809` Linux application architecture, with a new protocol backend
for the SM809 Pro Tri-Mode mouse. No Holtek protocol code, commands, cipher or
device ID is present in the active path.

## Shape of the application

One Go process combines:

- a native **GTK 3 / WebKitGTK 4.1** window;
- an embedded single-page UI served over a token-protected loopback HTTP API;
- a device manager that enumerates Linux hidraw nodes and groups them by
  physical USB/Bluetooth device;
- a SM809 Pro protocol package that owns report IDs, command encoders,
  checksums, sequences, macro encoding and settings-memory layout;
- a versioned atomic local profile store, backup system and app-side write
  journal;
- KDE/KWin host integration, notifications, diagnostics and an explicit mock
  backend.

```text
WebKitGTK window (web/)
        |
        |  HTTP 127.0.0.1:<ephemeral>/?t=<token>
        v
internal/app (Server, API, state, apply, diagnostics, KDE settings)
        |
        +--> internal/store       profiles, backups, journal, sequence high-water
        +--> internal/device      Manager, Backend, RealBackend/MockBackend
        +--> internal/hidraw      sysfs enumeration, /dev/hidraw feature I/O
        +--> internal/sm809pro    HID reports, descriptors, command encoders,
        |                          keys/DPI/lighting/macros/status/memory
        +--> internal/usb         generic read-only USB sysfs topology
        +--> internal/platform    paths, logs, KWin, dialogs, lock, udev check
        v
/dev/hidrawN (USB cable, 2.4 GHz dongle or Bluetooth HID)
```

The protocol package is independent of the GUI and API. The HID transport
package is independent of mouse commands. The device manager is the policy
layer that decides whether a device is selected, verified and writable.

## Process startup

`cmd/solakaka-sm809pro/main.go`:

1. refuses to run as root;
2. parses flags and applies the X11/XWayland WebKit DMABUF workaround when a
   usable Wayland socket is absent;
3. resolves XDG paths, creates user-private directories and opens the logger;
4. chooses `RealBackend` unless `--mock` / `SM809PRO_MOCK=1` is used;
5. acquires the single-instance lock;
6. opens the profile store and journal;
7. constructs the device manager and performs an initial **read-only** scan
   (verification reads the live report descriptors and the pushed input
   report 4; it never sends report 6);
8. handles `--probe-status` or the read-only `--diagnostics` JSON report;
9. starts the loopback server and the periodic scan loop;
10. opens the native window, or waits for Ctrl-C with `--serve`.

Startup never calls a configuration encoder, `ApplyGroups` or an IAP write.

## Device enumeration and grouping

`internal/hidraw/scan.go` reads `/sys/class/hidraw`. For each node it reads:

- `HID_ID=bus:vid:pid`;
- `HID_NAME`, `HID_PHYS`, `HID_UNIQ`;
- `device/report_descriptor`;
- the USB device parent's product/manufacturer/serial/release fields, when
  present;
- the current user's read/write access with `faccessat`.

Nodes are grouped:

- USB nodes by USB device (`USBSysfsName`), so all HID interfaces of one mouse
  are one UI entry;
- Bluetooth/other HID nodes by the physical HID base (`HID_PHYS` / `HID_UNIQ`).

The stable device ID uses the topology plus VID:PID. The fingerprint additionally
includes serial/MAC and release so a different mouse at the same USB port does
not inherit another device's app-side records. `RealBackend.Scan` filters to
the three supported SM809 Pro identities and attaches read-only USB topology
from `internal/usb`.

## Compatibility gate

The gate has two layers.

**Descriptor/structure layer** (`internal/sm809pro/descriptor.go`):

- parse HID short/long items, Push/Pop, collection usage-page stack;
- sum Input/Output/Feature bits per report ID;
- mark reports inside a collection on usage page `0x000A`;
- require vendor input 4 (≥10 data bytes) and vendor feature 6 (≥31);
  feature 5 is optional because it is not a status record on the captured
  firmware.

**Live layer** (`internal/device/backend.go`):

- identity and HID bus must match the PID's mode;
- open the command node read-write and read its **live** report descriptor;
- open the input node, verify its live report descriptor and wait for the
  pushed input report 4 (seven-second bound);
- try feature report 5 only as a validated fallback; on the physical SM809
  Pro it returns a firmware string and is rejected;
- parse a plausible status (link 0/1, DPI 0..7, known polling code, battery
  0..100, charge 0..2, lighting 0..7 or 15, known sensor);
- record a detailed `Compatibility` with checks, node paths and descriptor
  evidence.

`WriteGate` is computed from the cached compatibility and latest filtered
status:

- `protocol-unsupported` when the verified device's packet layout is not
  implemented;
- `ready` only if verified, the packet layout is implemented and link is true;
- `device-offline` if link is false;
- `status-pending` if no valid status is available;
- `permission-denied`, `incompatible`, `verification-failed`, or
  `device-disconnected` for the corresponding failure.

The live layer is repeated inside `ApplyGroups` on the same open handle
immediately before the first configuration packet. Linux HID drivers are never
detached.

## Transport

`internal/hidraw/transport.go` uses Linux hidraw ioctls:

| Operation | ioctl |
|---|---|
| Identity | `HIDIOCGRAWINFO` |
| Report descriptor | `HIDIOCGRDESCSIZE`, `HIDIOCGRDESC` |
| Feature send | `HIDIOCSFEATURE(length)` |
| Feature read | `HIDIOCGFEATURE(length)` |
| Input read | `HIDIOCGINPUT(length)` (implemented but returns `EPIPE` on the SM809 Pro) |
| Input stream | non-blocking `read()` on the vendor-interface node |

The feature buffer always includes the report ID at byte 0. The command channel
uses report ID 6, 31 data bytes. IAP uses report ID `0xBF`, 135 data bytes.
Errors are classified as permission, disconnected, busy or generic. No USBFS
transport is used; the old application's USBFS helper was removed.

## Protocol package

`internal/sm809pro` contains no OS or GUI code:

- `protocol.go` — report constants, sensor table, packet encoders, checksum,
  macro events/limits, sequence utilities;
- `descriptor.go` — pure HID report-descriptor parser;
- `status.go` — status parsing, polling options, lighting modes, charge labels,
  status/battery filtering;
- `commands.go` — grouping of packets into logical command groups, signatures
  and page definitions;
- `memory.go` — settings-flash layout, macro-event decoder, mouse-memory
  decoder;
- `iap.go` — read-only IAP request/response handling;
- `sender.go` — the feature-report-6 send/acknowledge/retry loop and the
  strict captured 32-byte acknowledgement validator;
- `evidence.go` — per-mode evidence boundary: wired groups are hardware
  verified, the 2.4 GHz receiver has USBPcap evidence for DPI, polling and
  lighting, and the
  remaining shared groups are reported as unverified;
- `actions.go` and `types.go` — button/task catalog, labels, defaults,
  validation and profile configuration types.

The capture regression tests use
`internal/sm809pro/testdata/usbpcap.json` (generated from every USBPcap file,
now 69 wired and 5 receiver captures) and compare the production encoders byte
for byte, including the 32-byte macro encoder buffers that the transport
truncates to 31 payload bytes. The receiver captures also confirm the target
identity, the two-interface configuration descriptor, the feature-6
acknowledgement and the input-report-4 status changes. The old
`testdata/ref.json` reference fixtures are retained only for the macro
encoders that the Windows captures do not exercise. Historical vendor
command-5 captures 70–73 are retained as evidence but have no production
encoder or UI path.

The 2.4 GHz receiver (04f3:809f) uses the same wire format and therefore the
same transport, encoder and sender path. It has no separate initialization
packet in the captures. The differences are capability-level: the IAP read
channel is wired-only, and command groups without receiver captures are marked
unverified in the capability matrix and in the apply result.

Bluetooth (04f3:809d) is identified so the UI can show the device, but it is
not a configuration path. The vendor software does not support mouse
customization over Bluetooth, no Bluetooth capture exists, and the write gate
is kept closed. No Bluetooth-specific encoder or transport is implemented.

## Device manager

`internal/device/manager.go` owns:

- the present device list and one selection;
- verification cache and filtered status cache;
- a `StatusFilter` per fingerprint (15-second settle, battery smoother);
- the single internal I/O mutex that prevents status polling from interleaving
  with a command sequence;
- selection, verify, status refresh, apply and memory-read operations.

Selection policy:

- one target present → auto-select;
- multiple targets → never guess; require explicit selection;
- selected device disappears and one remains → select the new one and
  re-verify;
- a cached failure is not a reusable success; it keeps the gate closed until
  the user clicks Verify or the device reconnects.

The manager never persists profiles and never writes at scan/selection time.

## Application API and apply workflow

`internal/app` is the loopback server and state machine.

`profile/apply` requires:

- an authenticated request;
- `acknowledge: true`;
- the active profile ID;
- a non-empty group list (or a legacy page alias).

The apply flow:

1. validate the local profile configuration;
2. check the selected device and `WriteGate`;
3. validate each requested group against the live sensor type and reported
   polling support;
4. build deterministic group signatures and compare with the app-side journal;
5. skip unchanged groups unless `force` is requested;
6. build the packets, count them, make local store/journal backups and reserve
   sequence numbers;
7. call the manager, which re-verifies the live device and link, then sends
   only the selected groups;
8. record only fully acknowledged groups in the journal;
9. return `firmware-acknowledged`, `no-changes`, `mock` or a structured
   failure.

Partial failures return `write-partial`. Completed groups remain recorded;
the failed group is left unrecorded and the device state is described as
unknown. `force: true` is used only by the explicit “Write entire profile”
action.

A group signature is the SHA-256 of the actual wire payloads with sequence
numbers zeroed. It identifies the configuration being diffed, not the sequence
metadata.

## Factory reset flow

`device/factory-reset` is a standalone, explicit action:

1. require `acknowledge: true` and an open write gate;
2. back up local profiles and the app-side journal;
3. reserve one sequence and build `GroupReset` (command 15 only, never part of
   `AllGroups` or "write entire profile");
4. send the one packet and require its acknowledgement;
5. clear the device's journal record, because no previous signature describes
   the reset mouse anymore;
6. refresh the status and return a result that states local profiles were not
   changed.

A failed attempt also clears the record, since the mouse may or may not have
applied the reset. The Device page exposes the action behind a confirmation and
says that a wired read can load the restored configuration into a new local
profile.

## Profiles, store, journal and sequences

`internal/store`:

- atomic `store.json` with schema version 3 and migrations from schemas 1 and
  2;
- one local `Profile` with buttons, macros, performance and lighting;
- create/rename/duplicate/delete/reset/export/import/activate;
- backups with pruning (30 full-store backups);
- primary-button safety validation;
- `LastSequence` high-water mark.

Sequence rule: next = `last % 255 + 1`, 1..255. A write reserves its total packet
count before sending. The high-water mark is persisted. Backup restore keeps
the current operational sequence rather than rolling it back.

`internal/store/journal.go` records per device/group signatures with source
(`firmware-acknowledged`, `read-from-mouse`, `mock-transfer-simulated`). It is
app-side evidence only. The state API and diagnostics expose the comparison;
it is not a live read. The production Device page does not show the raw
journal table. `Journal.Clear` removes one device's record after a factory
reset.

## Read-only memory flow

`device/read-memory`:

1. requires a selected, verified, wired device with IAP report `0xBF`;
2. opens the IAP node, verifies its live descriptor, and sends only zero-write
   length/zero-command read requests;
3. reads the config (0x87 bytes) and each used macro slot twice, comparing the
   passes;
4. optionally checks the known optional zones-patch signature at `0x41C00`;
5. decodes the result into a `ProfileConfig`;
6. validates it with the same safety rules and creates a new local profile
   named “From mouse” (unique suffix if needed);
7. records the read group signatures as `read-from-mouse`;
8. does not activate the profile.

Turning the dongle channel into an IAP read is deliberately blocked. Bluetooth
is not configurable at all.

## UI

`web/index.html`, `web/app.js`, `web/keys.js` and `web/style.css` are embedded
with Go's `embed` package and served only by the local server.

The layout preserves the original application's profile selector, five-section
navigation (Profiles, Keys, Performance, Lighting, Device), compact dark/light
surfaces, cards, modals, responsive behavior and KDE pointer panel. New
features:

- Keys page mouse photograph (`web/assets/sm809pro.png`, a transparent
  derivative of the supplied `web/assets/sm809pro.jpg`) with physical marker
  positions for buttons 1..18;
- editing panels for fixed actions, keyboard combinations, rapid fire and
  macros;
- macro manager/editor;
- DPI controls bound to the server-reported sensor limits;
- a Device page for normal users with connection status, battery, read-only
  settings read and full-profile write actions. Protocol diagnostics and the
  capability matrix are available through `--diagnostics`, not the production
  GUI;
- explicit rendering of unavailable/demo states.

The photo markers are presentation data only. The protocol numbering and
button action mapping come from the server and never depend on image position.

## KDE integration

The original KDE/KWin integration was preserved and retargeted:

- `internal/platform/kwin.go` reads/writes KWin's input-device D-Bus
  properties for the selected pointer and KDE's global double-click interval;
- `internal/platform/filedialog.go` uses `kdialog` when available;
- `internal/platform/notify.go` uses `notify-send -a "SOLAKAKA SM809 Pro"`;
- theme follows the system color scheme and can be overridden;
- single-instance lock uses XDG runtime directory;
- no tray, daemon or autostart is introduced.

KWin reads are performed for the selected device's VID:PID; the app does not
guess among multiple pointers. See [KDE_WAYLAND.md](KDE_WAYLAND.md).

## Security and safety boundaries

- API binds only to `127.0.0.1`; a random 128-bit token is required and is not
  logged.
- No raw USB command console or arbitrary report sender is exposed.
- Write actions require the explicit UI action and `acknowledge: true`.
- No startup/scan/profile-selection configuration writes.
- KWin is host-level, not firmware; it is not marked as a mouse capability.
- The application refuses root and never invokes `sudo`.
- It never flashes firmware, never enters a bootloader and never sends an IAP
  write.

## Mock mode

`--mock` / `SM809PRO_MOCK=1` uses `device.MockBackend`. It reports a synthetic
wired device and simulated command completions, clearly labelled Demo. It does
not open a hidraw node, does not invent memory contents, and does not produce
KDE pointer reads/writes. Mock results are never physical evidence.

## Relationship to the original Linux application

The process model, local API/authentication, profile/backup/journal approach,
GTK/WebKitGTK shell, KDE integration, X11 WebKit workaround, packaging and
several UI conventions were retained. The Holtek `04d9:a09f` protocol package
and all of its capture docs/assets were removed. The new protocol, device IDs,
HID transport (hidraw rather than USBFS), HID report-descriptor gate and
SM809-specific feature/status/memory modules are new.
