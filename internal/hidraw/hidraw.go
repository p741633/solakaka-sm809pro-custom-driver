// Package hidraw enumerates Linux HID raw nodes and provides the small HID
// feature/input report transport used by the SM809 Pro protocol. It knows
// nothing about mouse commands.
package hidraw

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// HID bus numbers from the HID_ID uevent field.
const (
	BusUSB       = 0x0003
	BusBluetooth = 0x0005
)

// Access describes the current user's access to a hidraw node.
type Access struct {
	Node     string `json:"node"`
	Exists   bool   `json:"exists"`
	Readable bool   `json:"readable"`
	Writable bool   `json:"writable"`
	Error    string `json:"error,omitempty"`
}

// Node is one /dev/hidrawN device.
type Node struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	HIDName      string `json:"hidName"`
	Bus          uint16 `json:"bus"`
	VID          uint16 `json:"vid"`
	PID          uint16 `json:"pid"`
	Phys         string `json:"phys,omitempty"`
	Uniq         string `json:"uniq,omitempty"`
	SysfsDir     string `json:"sysfsDir"`
	USBPath      string `json:"usbPath,omitempty"`
	USBDevice    string `json:"usbDevice,omitempty"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Product      string `json:"product,omitempty"`
	Serial       string `json:"serial,omitempty"`
	BCDDevice    uint16 `json:"bcdDevice,omitempty"`
	USBVersion   string `json:"usbVersion,omitempty"`
	USBBusNum    int    `json:"usbBusNum,omitempty"`
	USBDevNum    int    `json:"usbDevNum,omitempty"`

	ReportDescriptor []byte `json:"-"`
	DescriptorError  string `json:"descriptorError,omitempty"`
	Access           Access `json:"access"`
}

// Device is a logical HID device: all hidraw nodes belonging to one USB
// device, or to one Bluetooth HID device. Grouping on the physical device is
// what prevents the Keys/Device UI from listing every HID collection as a
// separate mouse.
type Device struct {
	ID           string `json:"id"`
	Fingerprint  string `json:"fingerprint"`
	Bus          uint16 `json:"bus"`
	VID          uint16 `json:"vid"`
	PID          uint16 `json:"pid"`
	Product      string `json:"product"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Serial       string `json:"serial,omitempty"`
	Phys         string `json:"phys,omitempty"`
	BCDDevice    uint16 `json:"bcdDevice,omitempty"`
	USBVersion   string `json:"usbVersion,omitempty"`
	USBSysfsName string `json:"usbSysfsName,omitempty"`
	Nodes        []Node `json:"nodes"`
	Access       Access `json:"access"`
}

// Errors used by the transport. They wrap the platform errors so callers can
// classify them with errors.Is.
var (
	ErrPermission   = errors.New("insufficient permission to access the HID device")
	ErrNotFound     = errors.New("HID device is not present")
	ErrDisconnected = errors.New("HID device disconnected")
	ErrBusy         = errors.New("HID device is busy")
)

// AggregateAccess computes the union used for display. The protocol backend
// still checks access on each exact node it needs.
func AggregateAccess(nodes []Node) Access {
	out := Access{}
	for i, n := range nodes {
		if i == 0 || n.Path < out.Node {
			out.Node = n.Path
		}
		if n.Access.Exists {
			out.Exists = true
		}
		if n.Access.Readable {
			out.Readable = true
		}
		if n.Access.Writable {
			out.Writable = true
		}
		if out.Error == "" && n.Access.Error != "" {
			out.Error = n.Access.Error
		}
	}
	if out.Error == "" && !out.Exists {
		out.Error = "no accessible /dev/hidraw node"
	}
	return out
}

func accessFor(path string) Access {
	a := Access{Node: path}
	if _, err := os.Stat(path); err != nil {
		a.Error = err.Error()
		return a
	}
	a.Exists = true
	if err := access(path, true); err == nil {
		a.Readable = true
	}
	if err := access(path, false); err == nil {
		a.Writable = true
	}
	return a
}

func sortNodes(nodes []Node) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Name == nodes[j].Name {
			return nodes[i].Path < nodes[j].Path
		}
		return nodes[i].Name < nodes[j].Name
	})
}

// sanitizeID makes filesystem/topology text safe as part of a device ID.
func sanitizeID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == ':', r == '.', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func physicalBase(phys string) string {
	if i := strings.Index(phys, "/input"); i >= 0 {
		phys = phys[:i]
	}
	return strings.TrimSuffix(phys, "/")
}

func formatID(usb bool, topology string, vid, pid uint16) string {
	prefix := "usb"
	if !usb {
		prefix = "bt"
	}
	return fmt.Sprintf("%s-%s-%04x-%04x", prefix, sanitizeID(topology), vid, pid)
}
