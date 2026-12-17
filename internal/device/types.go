package device

import (
	"fmt"
	"time"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/usb"
)

// RawDevice pairs the grouped hidraw device with its read-only USB topology
// (when it is a USB device). The HID group is the unit the protocol talks to.
type RawDevice struct {
	HID hidraw.Device
	USB *usb.Device
}

// ID is the stable app-side device ID.
func (d RawDevice) ID() string { return d.HID.ID }

// Fingerprint is the app-side identity used by selection and write records.
func (d RawDevice) Fingerprint() string { return d.HID.Fingerprint }

// NodeSummary is the safe display view of one hidraw node.
type NodeSummary struct {
	Name                  string        `json:"name"`
	Path                  string        `json:"path"`
	HIDName               string        `json:"hidName"`
	Phys                  string        `json:"phys,omitempty"`
	Uniq                  string        `json:"uniq,omitempty"`
	USBDevice             string        `json:"usbDevice,omitempty"`
	Access                hidraw.Access `json:"access"`
	DescriptorError       string        `json:"descriptorError,omitempty"`
	ReportDescriptorHex   string        `json:"reportDescriptorHex,omitempty"`
	ReportDescriptorBytes int           `json:"reportDescriptorBytes,omitempty"`
	VendorCollections     int           `json:"vendorCollections,omitempty"`
	InputReport4Bytes     int           `json:"inputReport4Bytes,omitempty"`
	FeatureReport5Bytes   int           `json:"featureReport5Bytes,omitempty"`
	FeatureReport6Bytes   int           `json:"featureReport6Bytes,omitempty"`
	FeatureIAPBytes       int           `json:"featureIAPBytes,omitempty"`
}

// InterfaceSummary and EndpointSummary are the read-only USB topology view.
type InterfaceSummary struct {
	Number          int               `json:"number"`
	Alternate       int               `json:"alternate"`
	Class           int               `json:"class"`
	SubClass        int               `json:"subClass"`
	Protocol        int               `json:"protocol"`
	Driver          string            `json:"driver"`
	HIDReportLength int               `json:"hidReportLength"`
	HIDBCD          string            `json:"hidBCD,omitempty"`
	HIDReportType   int               `json:"hidReportType,omitempty"`
	Endpoints       []EndpointSummary `json:"endpoints"`
}

// EndpointSummary is one USB endpoint.
type EndpointSummary struct {
	Address   string `json:"address"`
	Direction string `json:"direction"`
	Type      string `json:"type"`
	MaxPacket int    `json:"maxPacket"`
	Interval  int    `json:"interval"`
}

// AccessInfo is the current user's access to the selected device nodes. For a
// combined HID device the command node's access is shown first.
type AccessInfo struct {
	DeviceNode string          `json:"deviceNode"`
	Exists     bool            `json:"exists"`
	Readable   bool            `json:"readable"`
	Writable   bool            `json:"writable"`
	Error      string          `json:"error,omitempty"`
	Nodes      []hidraw.Access `json:"nodes,omitempty"`
}

// Check is one compatibility-gate check.
type Check struct {
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail"`
	Blocking bool   `json:"blocking"`
}

// Compatibility is the result of the descriptor and read-only protocol
// verification. It is not evidence that a configuration write succeeded.
type Compatibility struct {
	State               string    `json:"state"`
	Detail              string    `json:"detail"`
	Checks              []Check   `json:"checks"`
	ReportDescriptorHex string    `json:"reportDescriptorHex,omitempty"`
	CommandNode         string    `json:"commandNode,omitempty"`
	StatusNode          string    `json:"statusNode,omitempty"`
	InputNode           string    `json:"inputNode,omitempty"`
	IAPNode             string    `json:"iapNode,omitempty"`
	IAPAvailable        bool      `json:"iapAvailable"`
	ProtocolSupported   bool      `json:"protocolSupported"`
	ProtocolDetail      string    `json:"protocolDetail,omitempty"`
	CheckedAt           time.Time `json:"checkedAt"`
}

// Verification additionally carries the status returned by the same
// read-only feature-report probe used by the gate.
type Verification struct {
	Compatibility Compatibility
	Status        *sm809pro.Status
	RawStatus     []byte
}

// DeviceSummary is one logical target device.
type DeviceSummary struct {
	ID             string             `json:"id"`
	Fingerprint    string             `json:"fingerprint"`
	Bus            int                `json:"bus"`
	USBDevice      string             `json:"usbDevice,omitempty"`
	VID            uint16             `json:"vid"`
	PID            uint16             `json:"pid"`
	Mode           string             `json:"mode"`
	ModeLabel      string             `json:"modeLabel"`
	IdentityGroup  string             `json:"identityGroup,omitempty"`
	IdentitySource string             `json:"identitySource,omitempty"`
	Supported      bool               `json:"supportedIdentity"`
	Manufacturer   string             `json:"manufacturer"`
	Product        string             `json:"product"`
	Serial         string             `json:"serial,omitempty"`
	Phys           string             `json:"phys,omitempty"`
	BCDDevice      uint16             `json:"bcdDevice,omitempty"`
	BCDDeviceText  string             `json:"bcdDeviceText,omitempty"`
	USBVersion     string             `json:"usbVersion,omitempty"`
	Speed          string             `json:"speed,omitempty"`
	MaxPowerMA     int                `json:"maxPowerMA,omitempty"`
	ConfigValue    int                `json:"configValue,omitempty"`
	DescriptorErr  string             `json:"descriptorError,omitempty"`
	Access         AccessInfo         `json:"access"`
	Nodes          []NodeSummary      `json:"nodes"`
	Interfaces     []InterfaceSummary `json:"interfaces,omitempty"`
}

// ModeCapability is one row of the per-connection capability matrix.
type ModeCapability struct {
	Mode          string `json:"mode"`
	Label         string `json:"label"`
	KeyMapping    bool   `json:"keyMapping"`
	DPI           bool   `json:"dpi"`
	PollingRate   bool   `json:"pollingRate"`
	Lighting      bool   `json:"lighting"`
	Macros        bool   `json:"macros"`
	Battery       bool   `json:"battery"`
	MemoryRead    bool   `json:"memoryRead"`
	MemoryReadWhy string `json:"memoryReadWhy,omitempty"`
	// VerifiedGroups lists command groups with direct capture or hardware
	// evidence on this mode. The booleans above report the shared code path;
	// these lists are the confidence boundary. In particular the 2.4 GHz
	// receiver has USBPcap evidence for DPI, polling, LOD and lighting only.
	VerifiedGroups   []string `json:"verifiedGroups"`
	UnverifiedGroups []string `json:"unverifiedGroups"`
}

// ModeCapabilities returns the connection-mode matrix. Configuration is
// implemented for wired USB and the 2.4 GHz receiver only. Bluetooth is
// identified but deliberately not configurable: the vendor software has no
// Bluetooth customization and no Bluetooth capture or hardware evidence
// exists. Memory read is wired-only.
func ModeCapabilities() []ModeCapability {
	return []ModeCapability{
		{Mode: string(sm809pro.ModeWired), Label: sm809pro.ModeWired.Label(), KeyMapping: true, DPI: true, PollingRate: true, Lighting: true, Macros: true, Battery: true, MemoryRead: true,
			VerifiedGroups: sm809pro.VerifiedGroupsForMode(sm809pro.ModeWired), UnverifiedGroups: sm809pro.UnverifiedGroupsForMode(sm809pro.ModeWired)},
		{Mode: string(sm809pro.ModeWireless), Label: sm809pro.ModeWireless.Label(), KeyMapping: true, DPI: true, PollingRate: true, Lighting: true, Macros: true, Battery: true, MemoryRead: false, MemoryReadWhy: "Reading the mouse's settings flash uses the IAP report 0xBF. Through the 2.4 GHz dongle the dongle itself would answer, so the app refuses this operation and asks for the wired cable.",
			VerifiedGroups: sm809pro.VerifiedGroupsForMode(sm809pro.ModeWireless), UnverifiedGroups: sm809pro.UnverifiedGroupsForMode(sm809pro.ModeWireless)},
		{Mode: string(sm809pro.ModeBluetooth), Label: sm809pro.ModeBluetooth.Label(), KeyMapping: false, DPI: false, PollingRate: false, Lighting: false, Macros: false, Battery: false, MemoryRead: false, MemoryReadWhy: "Configuration over Bluetooth is out of scope: the vendor software does not support it, there is no Bluetooth capture, and this application does not send configuration commands over Bluetooth.",
			VerifiedGroups: sm809pro.VerifiedGroupsForMode(sm809pro.ModeBluetooth), UnverifiedGroups: sm809pro.UnverifiedGroupsForMode(sm809pro.ModeBluetooth)},
	}
}

// View is the device section of the application state.
type View struct {
	Present           bool             `json:"present"`
	Multiple          bool             `json:"multiple"`
	SelectedID        string           `json:"selectedId"`
	Selected          *DeviceSummary   `json:"selected"`
	Devices           []DeviceSummary  `json:"devices"`
	Access            AccessInfo       `json:"access"`
	Compatibility     Compatibility    `json:"compatibility"`
	Status            *sm809pro.Status `json:"status,omitempty"`
	StatusError       string           `json:"statusError,omitempty"`
	LastScan          time.Time        `json:"lastScan"`
	LastError         string           `json:"lastError,omitempty"`
	Mock              bool             `json:"mock"`
	ReadbackSupported bool             `json:"readbackSupported"`
	WriteGate         string           `json:"writeGate"`
	WriteGateDetail   string           `json:"writeGateDetail"`
	IdentityNote      string           `json:"identityNote"`
	ModeCapabilities  []ModeCapability `json:"modeCapabilities"`
}

// WriteRecordMeta identifies the device a transfer targeted.
type WriteRecordMeta struct {
	DeviceID    string
	Fingerprint string
}

// CommandGroup is a built protocol group ready to send.
type CommandGroup struct {
	Key     string
	Packets [][]byte
}

// ApplyResult is returned by the transport. Completed groups are those whose
// every packet received a firmware acknowledgement. On failure, FailedGroup
// names the group whose state must be treated as unknown.
type ApplyResult struct {
	CompletedGroups []string
	FailedGroup     string
	Err             error
}

// GroupError attaches a group key to an error.
type GroupError struct {
	Group string
	Err   error
}

func (e *GroupError) Error() string { return fmt.Sprintf("%s: %v", e.Group, e.Err) }
func (e *GroupError) Unwrap() error { return e.Err }
