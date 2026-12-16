package app

// Capability is one row of the user-visible feature matrix. Protocol,
// implementation and physical verification are deliberately separate.
type Capability struct {
	Feature            string `json:"feature"`
	GUI                bool   `json:"gui"`
	ProtocolIdentified bool   `json:"protocolIdentified"`
	Implemented        bool   `json:"implemented"`
	HardwareVerified   bool   `json:"hardwareVerified"`
	Status             string `json:"status"`
	Note               string `json:"note"`
}

const (
	CapProtocolFixtures       = "Protocol and packet fixtures confirmed; not physically verified on this host"
	CapImplementedNotVerified = "Implemented but not physically verified"
	CapStronglySuspected      = "Strongly suspected; gated, not physically verified"
	CapReferenceOnly          = "Reference hardware evidence; not tested on this Linux host"
	CapReadOnlyWired          = "Read-only operation implemented for wired mode; not physically verified"
	CapUnsupported            = "Unsupported or intentionally not exposed"
	CapHostSetting            = "Host-level setting; not mouse firmware"
)

// Capabilities is the honest feature matrix for this build. No SM809 Pro
// hardware was attached to the environment where this build and its tests were
// produced; successful protocol fixtures and mock tests are not physical
// verification.
func Capabilities() []Capability {
	return []Capability{
		{
			Feature: "Reference PID-group protocol (04f3:026e/f/d)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapReferenceOnly,
			Note:   "The reference project and its packet fixtures establish the packet encoders on the 0x026x PID group. This Linux implementation ports those encoders and status layout, but this build has not exercised a physical 0x026x mouse.",
		},
		{
			Feature: "Reported physical PID group (04f3:809e/f/d)", GUI: true,
			ProtocolIdentified: false, Implemented: true, HardwareVerified: false,
			Status: CapStronglySuspected,
			Note:   "These are the PIDs reported by the physical SM809 Pro for this project. The suffix mapping and vendor identity are consistent, but the reference repository does not document them. The application accepts them only when the report descriptor and a live read-only feature-report 5 probe match; matching VID:PID alone does not unlock writes.",
		},
		{
			Feature: "HID compatibility gate", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "Requires a supported identity, matching HID bus, vendor usage page 0x000A, input report 4, feature reports 5 and 6 with protocol sizes, a live command descriptor, and a plausible read-only feature-report 5 response. The command node is re-verified on the same open handle before every write.",
		},
		{
			Feature: "Button mapping (16 buttons)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "Ports the two key packets and the vendor packet order. The physical 12 (left) and 13 (right) clicks are locked for safety. Known reference fixture encoders are byte-exact; no physical button effect was tested here.",
		},
		{
			Feature: "Hardware macros", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "Supports keyboard/mouse key down/up events and delays, the 15-packet/375-byte macro limit and execute/repeat modes. Cursor movement is intentionally rejected: the reference project confirmed the stock firmware loses it.",
		},
		{
			Feature: "DPI stages and sensor limits", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "Uses the sensor type from the read-only status report and the vendor sensor table for step, limits and defaults. The device's actual sensor, not a hard-coded PAW3311 assumption, gates the DPI values. No physical write was exercised here.",
		},
		{
			Feature: "Polling rate", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "Uses the vendor polling code map and the max-rate field from the status report to decide which rates are offered. No physical polling measurement was made.",
		},
		{
			Feature: "Lighting modes 0–10", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "The SM809 lighting scheme carries only the mode, not brightness/speed/RGB. The UI exposes only controls the protocol actually sends. The optional patched-firmware lighting-zone commands are not exposed.",
		},
		{
			Feature: "Battery and connection status", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapImplementedNotVerified,
			Note:   "Polls read-only feature report 5, validates the layout, applies the reference project's 15-second settle and battery smoothing, and shows only valid readings. It is not tested on this physical mouse here.",
		},
		{
			Feature: "Settings memory read (wired only)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapReadOnlyWired,
			Note:   "Sends only zero-write-length, zero-command IAP requests through feature report 0xBF, reads the config and macro sectors twice for consistency, and decodes a local profile. It refuses the dongle and Bluetooth because the dongle would answer the IAP channel itself.",
		},
		{
			Feature: "Factory reset (protocol command 15)", GUI: false,
			ProtocolIdentified: true, Implemented: false, HardwareVerified: false,
			Status: CapUnsupported,
			Note:   "The command is documented by the reference, but the current Linux workflow does not expose it. Local profile reset is a different operation and never touches the mouse.",
		},
		{
			Feature: "Firmware flashing / bootloader", GUI: false,
			ProtocolIdentified: true, Implemented: false, HardwareVerified: false,
			Status: CapUnsupported,
			Note:   "This application never flashes firmware, never enters the bootloader and never sends an IAP write command. Firmware reads outside the settings region are limited to read-only zone-patch detection.",
		},
		{
			Feature: "Lighting zones (stock vs patched firmware)", GUI: false,
			ProtocolIdentified: true, Implemented: false, HardwareVerified: false,
			Status: CapUnsupported,
			Note:   "Stock firmware stores but ignores command 10; the reference's zone split needs an optional firmware patch that this application does not create or flash. The app only reports whether the known patch signature was found in a read-only wired check.",
		},
		{
			Feature: "KDE/KWin pointer settings", GUI: true,
			ProtocolIdentified: false, Implemented: true, HardwareVerified: false,
			Status: CapHostSetting,
			Note:   "These are host settings, not mouse firmware. They are read back from KWin/KConfig and are not stored in mouse profiles.",
		},
	}
}
