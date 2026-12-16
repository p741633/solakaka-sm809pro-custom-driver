//go:build linux

// Package usb provides read-only sysfs enumeration and a small Linux USBFS
// transport. It knows nothing about mouse configuration commands.
package usb

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	descDevice        = 0x01
	descConfig        = 0x02
	descInterface     = 0x04
	descEndpoint      = 0x05
	descHID           = 0x21
	descHIDReport     = 0x22
	descEndpointClass = 0x0b
)

// DeviceDescriptor is the USB device descriptor.
type DeviceDescriptor struct {
	USBVersion   uint16
	Class        uint8
	SubClass     uint8
	Protocol     uint8
	MaxPacket0   uint8
	VID          uint16
	PID          uint16
	BCDDevice    uint16
	Manufacturer uint8
	Product      uint8
	Serial       uint8
	NumConfigs   uint8
}

// Endpoint is one standard endpoint descriptor.
type Endpoint struct {
	Address       uint8
	Attributes    uint8
	MaxPacketSize uint16
	Interval      uint8
}

// HIDDescriptor is the HID class-specific descriptor that follows an
// interface descriptor.
type HIDDescriptor struct {
	BCD            uint16
	Country        uint8
	NumDescriptors uint8
	ReportType     uint8
	ReportLength   uint16
}

// Interface is one alternate setting. Endpoints and the HID descriptor are
// attached to the interface descriptor they followed.
type Interface struct {
	Number       uint8
	Alternate    uint8
	Class        uint8
	SubClass     uint8
	Protocol     uint8
	NumEndpoints uint8
	Endpoints    []Endpoint
	HID          *HIDDescriptor
	Driver       string
	// ReportDescriptor is the HID report descriptor read from the kernel's
	// HID device under this USB interface's sysfs directory. It is populated
	// only when a HID driver is bound (interfaces 0 and 1 on the target).
	// Interface 2 has no input endpoint and no kernel driver, so the kernel
	// has no HID device and no sysfs report descriptor for it; its descriptor
	// can only be read through a USB control transfer after claiming it.
	ReportDescriptor []byte
}

// ConfigDescriptor is one USB configuration.
type ConfigDescriptor struct {
	Value          uint8
	NumInterfaces  uint8
	Attributes     uint8
	MaxPowerMilliA int
	Interfaces     []Interface
}

// Descriptors is the decoded subset of the sysfs /descriptors file used by
// the application.
type Descriptors struct {
	Device  DeviceDescriptor
	Configs []ConfigDescriptor
}

// ParseDescriptors parses the raw device + configuration descriptor blob from
// /sys/bus/usb/devices/<name>/descriptors.
func ParseDescriptors(raw []byte) (Descriptors, error) {
	var out Descriptors
	off := 0
	sawDevice := false
	var currentConfig *ConfigDescriptor
	var currentInterface *Interface
	for off+2 <= len(raw) {
		length := int(raw[off])
		typ := raw[off+1]
		if length < 2 {
			return out, fmt.Errorf("usb: invalid descriptor length %d at offset %d", length, off)
		}
		if off+length > len(raw) {
			return out, fmt.Errorf("usb: truncated descriptor type 0x%02x at offset %d", typ, off)
		}
		d := raw[off : off+length]
		switch typ {
		case descDevice:
			if length < 18 {
				return out, fmt.Errorf("usb: short device descriptor")
			}
			out.Device = DeviceDescriptor{
				USBVersion:   binary.LittleEndian.Uint16(d[2:4]),
				Class:        d[4],
				SubClass:     d[5],
				Protocol:     d[6],
				MaxPacket0:   d[7],
				VID:          binary.LittleEndian.Uint16(d[8:10]),
				PID:          binary.LittleEndian.Uint16(d[10:12]),
				BCDDevice:    binary.LittleEndian.Uint16(d[12:14]),
				Manufacturer: d[14],
				Product:      d[15],
				Serial:       d[16],
				NumConfigs:   d[17],
			}
			sawDevice = true
		case descConfig:
			if length < 9 {
				return out, fmt.Errorf("usb: short configuration descriptor")
			}
			c := ConfigDescriptor{
				NumInterfaces:  d[4],
				Value:          d[5],
				Attributes:     d[7],
				MaxPowerMilliA: int(d[8]) * 2,
			}
			out.Configs = append(out.Configs, c)
			currentConfig = &out.Configs[len(out.Configs)-1]
			currentInterface = nil
		case descInterface:
			if currentConfig == nil {
				return out, errors.New("usb: interface descriptor before configuration")
			}
			if length < 9 {
				return out, errors.New("usb: short interface descriptor")
			}
			i := Interface{
				Number:       d[2],
				Alternate:    d[3],
				NumEndpoints: d[4],
				Class:        d[5],
				SubClass:     d[6],
				Protocol:     d[7],
			}
			currentConfig.Interfaces = append(currentConfig.Interfaces, i)
			currentInterface = &currentConfig.Interfaces[len(currentConfig.Interfaces)-1]
		case descEndpoint:
			if currentInterface == nil {
				return out, errors.New("usb: endpoint descriptor before interface")
			}
			if length < 7 {
				return out, errors.New("usb: short endpoint descriptor")
			}
			currentInterface.Endpoints = append(currentInterface.Endpoints, Endpoint{
				Address:       d[2],
				Attributes:    d[3],
				MaxPacketSize: binary.LittleEndian.Uint16(d[4:6]),
				Interval:      d[6],
			})
		case descHID:
			if currentInterface == nil {
				// A HID descriptor is only meaningful inside an interface.
				break
			}
			if length < 9 {
				return out, errors.New("usb: short HID descriptor")
			}
			h := &HIDDescriptor{
				BCD:            binary.LittleEndian.Uint16(d[2:4]),
				Country:        d[4],
				NumDescriptors: d[5],
				ReportType:     d[6],
				ReportLength:   binary.LittleEndian.Uint16(d[7:9]),
			}
			currentInterface.HID = h
		}
		off += length
	}
	if !sawDevice {
		return out, errors.New("usb: no device descriptor found")
	}
	if len(out.Configs) == 0 {
		return out, errors.New("usb: no configuration descriptor found")
	}
	return out, nil
}

// ReportLength returns the HID report-descriptor length declared for an
// interface's first HID descriptor.
func (i Interface) ReportLength() int {
	if i.HID == nil {
		return 0
	}
	return int(i.HID.ReportLength)
}

// HasEndpointIn reports whether the interface has any IN endpoint.
func (i Interface) HasEndpointIn() bool {
	for _, e := range i.Endpoints {
		if e.Address&0x80 != 0 {
			return true
		}
	}
	return false
}

// HasEndpointOut reports whether the interface has an OUT endpoint.
func (i Interface) HasEndpointOut() bool {
	for _, e := range i.Endpoints {
		if e.Address&0x80 == 0 {
			return true
		}
	}
	return false
}
