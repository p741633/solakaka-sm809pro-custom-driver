//go:build linux

package usb

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const sysfsUSBDevices = "/sys/bus/usb/devices"

// Enumerator reads sysfs. Root is injectable for tests.
type Enumerator struct {
	Root string
}

// NewEnumerator returns the production sysfs enumerator.
func NewEnumerator() Enumerator {
	return Enumerator{Root: sysfsUSBDevices}
}

// Device is one enumerated USB device with parsed descriptors and the
// kernel driver bound to each interface (if any).
type Device struct {
	SysfsName       string
	Bus             int
	Dev             int
	Node            string
	VID             uint16
	PID             uint16
	BCDDevice       uint16
	USBVersion      string
	Manufacturer    string
	Product         string
	Serial          string
	Speed           string
	MaxPowerMA      int
	ConfigValue     int
	Interfaces      []Interface
	DescriptorError string
}

// Scan lists USB devices under the enumerator root.
func (e Enumerator) Scan() ([]Device, error) {
	root := e.Root
	if root == "" {
		root = sysfsUSBDevices
	}
	matches, err := filepath.Glob(filepath.Join(root, "*", "idVendor"))
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(matches))
	for _, idPath := range matches {
		dir := filepath.Dir(idPath)
		name := filepath.Base(dir)
		vid, ok := readHex16(filepath.Join(dir, "idVendor"))
		if !ok {
			continue
		}
		pid, ok := readHex16(filepath.Join(dir, "idProduct"))
		if !ok {
			continue
		}
		bus, _ := strconv.Atoi(readTrim(filepath.Join(dir, "busnum")))
		dev, _ := strconv.Atoi(readTrim(filepath.Join(dir, "devnum")))
		d := Device{
			SysfsName:    name,
			Bus:          bus,
			Dev:          dev,
			VID:          vid,
			PID:          pid,
			Manufacturer: readTrim(filepath.Join(dir, "manufacturer")),
			Product:      readTrim(filepath.Join(dir, "product")),
			Serial:       readTrim(filepath.Join(dir, "serial")),
			Speed:        readTrim(filepath.Join(dir, "speed")),
		}
		if bus > 0 && dev > 0 {
			d.Node = fmt.Sprintf("/dev/bus/usb/%03d/%03d", bus, dev)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "descriptors"))
		if err != nil {
			d.DescriptorError = err.Error()
			out = append(out, d)
			continue
		}
		desc, err := ParseDescriptors(raw)
		if err != nil {
			d.DescriptorError = err.Error()
			// Fill USB IDs from sysfs even if the descriptor parse failed.
			out = append(out, d)
			continue
		}
		d.VID = desc.Device.VID
		d.PID = desc.Device.PID
		d.BCDDevice = desc.Device.BCDDevice
		d.USBVersion = bcdString(desc.Device.USBVersion)
		cfg := desc.Configs[0]
		for _, c := range desc.Configs {
			if c.Value == 1 {
				cfg = c
				break
			}
		}
		d.ConfigValue = int(cfg.Value)
		d.MaxPowerMA = cfg.MaxPowerMilliA
		d.Interfaces = append([]Interface(nil), cfg.Interfaces...)
		for i := range d.Interfaces {
			ifaceDir := filepath.Join(dir, fmt.Sprintf("%s:1.%d", name, d.Interfaces[i].Number))
			d.Interfaces[i].Driver = driverName(filepath.Join(ifaceDir, "driver"))
			d.Interfaces[i].ReportDescriptor = readHIDReportDescriptor(ifaceDir)
		}
		out = append(out, d)
	}
	return out, nil
}

// readHIDReportDescriptor returns the HID report descriptor cached by the
// kernel for a HID interface. The HID core stores it under the HID device
// child of the USB interface. Interfaces without a bound HID driver (the
// target's interface 2) have no such child and yield nil. This is a read-only
// sysfs operation; it never opens the USB device node.
func readHIDReportDescriptor(ifaceDir string) []byte {
	matches, err := filepath.Glob(filepath.Join(ifaceDir, "*", "report_descriptor"))
	if err != nil {
		return nil
	}
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err == nil && len(raw) > 0 {
			return raw
		}
	}
	return nil
}

// Interface returns the interface with the given number, preferring
// alternate setting 0. It returns false if no such interface exists.
func (d Device) Interface(number uint8) (Interface, bool) {
	var found Interface
	ok := false
	for _, i := range d.Interfaces {
		if i.Number != number {
			continue
		}
		if i.Alternate == 0 {
			return i, true
		}
		if !ok {
			found, ok = i, true
		}
	}
	return found, ok
}

// Fingerprint is a stable-as-possible identifier for app-side write records.
// It includes the sysfs topology, VID/PID and device release. There is no
// serial number on the target, so moving the mouse to another USB port
// intentionally produces a new record rather than reusing another device's
// state.
func (d Device) Fingerprint() string {
	return fmt.Sprintf("%s|%04x:%04x|%04x", d.SysfsName, d.VID, d.PID, d.BCDDevice)
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readHex16(path string) (uint16, bool) {
	s := readTrim(path)
	s = strings.TrimPrefix(s, "0x")
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(v), true
}

func driverName(link string) string {
	target, err := os.Readlink(link)
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

func bcdString(v uint16) string {
	return fmt.Sprintf("%x.%02x", (v>>8)&0xff, v&0xff)
}
