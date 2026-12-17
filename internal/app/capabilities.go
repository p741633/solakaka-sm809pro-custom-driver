package app

// Capability is one row of the feature matrix. Protocol identification,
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
	CapVerifiedWired     = "Verified on the physical wired SM809 Pro (04f3:809e)"
	CapCapturedWireless  = "Verified from USBPcap 67-71 on the 04f3:809f receiver; not hardware-tested"
	CapVerifiedStored    = "Verified on hardware: state stored and read back; physical effect not observed"
	CapPartiallyVerified = "Partially verified on the physical wired SM809 Pro"
	CapUnverifiedPath    = "No capture or hardware test for this connection path"
	CapReferenceOnly     = "Reference-project evidence only; not present in the supplied Windows captures"
	CapUnsupported       = "Unsupported or intentionally not exposed"
	CapHostSetting       = "Host-level setting; not mouse firmware"
)

// Capabilities is the feature matrix for this build. The wired 04f3:809e path
// was verified in this environment against the supplied USBPcap captures and
// the physical mouse. Other connection paths are explicitly marked as
// unverified.
func Capabilities() []Capability {
	return []Capability{
		{
			Feature: "Wired 04f3:809e protocol (Windows-application captures)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "69 wired USBPcap files containing 94 report-6 SET_REPORT writes were decoded. The captures define the 18-button key layout, DPI, polling, lighting (modes 0-7 and 15 plus RGB), power, sensor options, the command-5 lift-off distance write (72/73) and the input-report-4 status stream. Every captured checksum matches the production encoder; the hardware tests read the flash back after each write.",
		},
		{
			Feature: "2.4 GHz 04f3:809f", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: CapCapturedWireless,
			Note:   "USBPcap 67-71 contain the 04f3:809f receiver. They show the same 32-byte feature-report-6 SET_REPORT, the same checksum and sequence, the same GET_REPORT(6) acknowledgement and the same input-report-4 status as the wired mouse. The receiver was configured for DPI (command 2, X and Y), polling (command 4), lift-off distance (command 5) and lighting (command 6), and its status changed after the polling and lighting writes. No receiver capture shows keys, macros, DPI colours, power, sensor or reset writes. Memory read is disabled over the dongle because the dongle itself answers the IAP channel.",
		},
		{
			Feature: "2.4 GHz shared groups without receiver capture", GUI: true,
			ProtocolIdentified: false, Implemented: true, HardwareVerified: false,
			Status: CapUnverifiedPath,
			Note:   "Button mapping and macros, DPI colours, power/wake, sensor options and factory reset use the same verified 809x command envelope and production encoders, but no 04f3:809f capture was supplied for them and no receiver hardware test exists. They remain available through the shared path after the live gate; treat their 2.4 GHz behaviour as unverified.",
		},
		{
			Feature: "Bluetooth 04f3:809d (not configurable)", GUI: true,
			ProtocolIdentified: false, Implemented: false, HardwareVerified: false,
			Status: CapUnsupported,
			Note:   "The vendor software does not support mouse customization over Bluetooth, and no Bluetooth capture exists. The identity is listed only so a paired mouse can be recognized; the write gate stays closed and no configuration command is sent over Bluetooth. Use wired USB or the 2.4 GHz receiver.",
		},
		{
			Feature: "HID compatibility gate", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "Requires a supported identity and bus, vendor collections, input report 4, command feature report 6, a live command descriptor and a live parsed input-report-4 status. Feature report 5 is optional: on the physical SM809 Pro it returns a firmware string, not a status record. Every write re-verifies the live descriptor and status.",
		},
		{
			Feature: "Button mapping (18 buttons)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "Both 9-action packets match all 17 button-assignment captures byte for byte. Buttons 17 and 18 are real assignments, not padding. A hardware round-trip changed button 1 and restored it with flash read-back. The app keeps the primary left and right clicks locked as a safety choice; the Windows application permits reassigning the right button.",
		},
		{
			Feature: "Hardware macros", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapPartiallyVerified,
			Note:   "No macro operation appears in the supplied Windows captures; commands 16/17 and the slot map come from the reference project. A keyboard macro was uploaded, read back from flash and erased on the physical mouse. Complex event types, repeat modes and the button-16 slot mapping were not individually exercised. Macro slots for buttons 17 and 18 are not verified and are not offered. Cursor movement is rejected because the stock firmware loses it.",
		},
		{
			Feature: "DPI stages and sensor limits", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "The Windows capture accepts 100 DPI on the PAW3311; the encoder can represent it as code 0. A hardware round-trip changed a stage and read the X and Y tables back. Other sensors keep conservative reference minimums.",
		},
		{
			Feature: "Polling rate", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "The 125/250/500/1000 Hz codes were captured. A hardware round-trip changed the rate and restored it, with live status and flash read-back.",
		},
		{
			Feature: "Lighting modes 0-7 and 15 with colour", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedStored,
			Note:   "Captures show mode, RGB, an opaque brightness/speed byte (0x42) and an opaque direction byte (0x01). Mode 15 is Always on. A hardware round-trip stored a mode-15 colour and brightness/speed and restored the original. Brightness, speed and direction are preserved but not exposed because no capture varies them. The reference web-driver modes 8/9/10 are migrated to mode 15.",
		},
		{
			Feature: "Power, wake and sensor options", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedStored,
			Note:   "Sleep time, wake on movement, lighting-off-while-moving, angle snap, motion sync and ripple match the captures byte for byte. A hardware round-trip stored and restored them.",
		},
		{
			Feature: "Lift-off distance (LOD)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedStored,
			Note:   "USBPcap 70-73 show the vendor application changing 2 mm to 1 mm and back through the 04f3:809f receiver (70/71) and the wired 04f3:809e mouse (72/73). Both use one command-5 feature-report-6 write and the standard GET_REPORT(6) acknowledgement. The captured body is 0x01 for 1 mm and 0x02 for 2 mm, padded with 0xFF; only these two values are supported. No status field carries LOD and no capture contains a LOD read request. On wired USB the stored value is read from flash offset 0x76 through the IAP path; the receiver cannot read the settings flash, so LOD is write-only there. The 2.4 GHz write is capture-verified but not hardware-tested.",
		},
		{
			Feature: "Battery and connection status", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "The captured input report 4 decodes connection, DPI level, polling code, battery, charge, lighting mode, maximum polling code and sensor. Feature report 5 returns a firmware string on this firmware and is used only when it parses as a status. The reference settle and battery-smoothing rules are retained.",
		},
		{
			Feature: "Settings memory read (wired only)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: true,
			Status: CapVerifiedWired,
			Note:   "The actual config sector was read through the read-only IAP channel and decoded with the 18-button 0x87-byte layout. The hardware round-trips use this read-back. Macro-slot reading was exercised for button 1; the optional lighting-zone patch detection was not exercised.",
		},
		{
			Feature: "Factory reset (command 15)", GUI: true,
			ProtocolIdentified: true, Implemented: true, HardwareVerified: false,
			Status: "Implemented from USBPcap 01 and 66; not hardware-tested through this application",
			Note:   "USBPcap 01 and 66 show one command-15 write with body 0xFF, then the standard acknowledgement. The next input-report-4 status shows the factory state: active DPI level 1, polling code 2 (500 Hz) and lighting mode 2. No extra initialization follows the reset. The application sends only the captured single packet, clears its per-device record so stale sync claims are not kept, refreshes status, and leaves local profiles untouched. On wired USB the restored configuration can be read back with the read-only IAP path.",
		},
		{
			Feature: "Firmware flashing / bootloader", GUI: false,
			ProtocolIdentified: true, Implemented: false, HardwareVerified: false,
			Status: CapUnsupported,
			Note:   "This application never flashes firmware, never enters the bootloader and never sends an IAP write or erase command.",
		},
		{
			Feature: "Lighting zones (stock vs patched firmware)", GUI: false,
			ProtocolIdentified: true, Implemented: false, HardwareVerified: false,
			Status: CapUnsupported,
			Note:   "Stock firmware stores but ignores command 10; the reference's zone split needs an optional firmware patch that this application does not create or flash.",
		},
		{
			Feature: "Local profiles and profile switching", GUI: true,
			ProtocolIdentified: false, Implemented: true, HardwareVerified: false,
			Status: CapHostSetting,
			Note:   "Profiles are local. The mouse stores one configuration; the captures contain no onboard-profile switching or onboarding command. Selecting a local profile never writes the mouse. Schema-1 profiles are migrated from 16 to 18 buttons and lighting modes 8/9/10 to mode 15.",
		},
		{
			Feature: "KDE/KWin pointer settings", GUI: true,
			ProtocolIdentified: false, Implemented: true, HardwareVerified: false,
			Status: CapHostSetting,
			Note:   "These are host settings, not mouse firmware. They are read back from KWin/KConfig and are not stored in mouse profiles.",
		},
	}
}
