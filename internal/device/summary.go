package device

import (
	"encoding/hex"
	"fmt"
	"strings"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
)

const identityNote = "The captured Windows-application protocol implemented by this build is the 18-button layout verified on the wired 04f3:809e. USBPcap 67-71 contain the 04f3:809f 2.4 GHz receiver and show the same feature-report-6 command and acknowledgement layout for DPI, polling, lift-off distance and lighting, plus input-report-4 status. USBPcap 72 and 73 capture the wired mouse's lift-off distance command; the wired and receiver writes use the same command-5 layout (1 mm and 2 mm), and neither has a LOD status field. The wired mouse's stored LOD is read from flash offset 0x76 through the IAP path; the receiver cannot read that flash. Those four groups are capture-verified on the receiver; the other shared groups have no receiver capture or hardware evidence. Bluetooth 04f3:809d is identified but not configurable: the vendor software has no Bluetooth customization and this application does not send configuration commands over Bluetooth."

func vendorName(vid uint16) string {
	if vid == sm809pro.VendorID {
		return "Elan Microelectronics Corp."
	}
	return ""
}

func summarize(raw RawDevice) DeviceSummary {
	h := raw.HID
	s := DeviceSummary{
		ID:            h.ID,
		Fingerprint:   h.Fingerprint,
		Bus:           int(h.Bus),
		USBDevice:     h.USBSysfsName,
		VID:           h.VID,
		PID:           h.PID,
		Manufacturer:  firstNonEmpty(h.Manufacturer, vendorName(h.VID)),
		Product:       firstNonEmpty(h.Product, "SM809Pro"),
		Serial:        h.Serial,
		Phys:          h.Phys,
		BCDDevice:     h.BCDDevice,
		BCDDeviceText: bcdText(h.BCDDevice),
		USBVersion:    h.USBVersion,
		Access:        summarizeAccess(h),
	}
	if id, ok := sm809pro.LookupIdentity(h.VID, h.PID); ok {
		s.Mode = string(id.Mode)
		s.ModeLabel = id.Mode.Label()
		s.IdentityGroup = id.Group
		s.IdentitySource = id.Source
		s.Supported = true
	} else {
		s.ModeLabel = "Unsupported"
	}
	if raw.USB != nil {
		u := raw.USB
		s.DescriptorErr = u.DescriptorError
		s.Speed = u.Speed
		s.MaxPowerMA = u.MaxPowerMA
		s.ConfigValue = u.ConfigValue
		s.Manufacturer = firstNonEmpty(u.Manufacturer, s.Manufacturer)
		s.Product = firstNonEmpty(u.Product, s.Product)
		s.Serial = firstNonEmpty(u.Serial, s.Serial)
		if u.BCDDevice != 0 {
			s.BCDDevice = u.BCDDevice
			s.BCDDeviceText = bcdText(u.BCDDevice)
		}
		s.USBVersion = firstNonEmpty(u.USBVersion, s.USBVersion)
		for _, in := range u.Interfaces {
			si := InterfaceSummary{
				Number: int(in.Number), Alternate: int(in.Alternate),
				Class: int(in.Class), SubClass: int(in.SubClass), Protocol: int(in.Protocol),
				Driver: in.Driver,
			}
			if in.HID != nil {
				si.HIDReportLength = int(in.HID.ReportLength)
				si.HIDBCD = bcdText(in.HID.BCD)
				si.HIDReportType = int(in.HID.ReportType)
			}
			for _, ep := range in.Endpoints {
				dir := "OUT"
				if ep.Address&0x80 != 0 {
					dir = "IN"
				}
				si.Endpoints = append(si.Endpoints, EndpointSummary{
					Address: fmt.Sprintf("0x%02x", ep.Address), Direction: dir,
					Type: endpointType(ep.Attributes), MaxPacket: int(ep.MaxPacketSize), Interval: int(ep.Interval),
				})
			}
			s.Interfaces = append(s.Interfaces, si)
		}
	}
	for _, n := range h.Nodes {
		ns := NodeSummary{
			Name: n.Name, Path: n.Path, HIDName: n.HIDName,
			Phys: n.Phys, Uniq: n.Uniq, USBDevice: n.USBDevice,
			Access: n.Access, DescriptorError: n.DescriptorError,
			ReportDescriptorHex:   spacedHex(n.ReportDescriptor),
			ReportDescriptorBytes: len(n.ReportDescriptor),
		}
		if n.DescriptorError == "" {
			info := sm809pro.ParseDescriptor(n.ReportDescriptor)
			ns.VendorCollections = info.VendorCollections
			if r, ok := info.InputReports[sm809pro.StatusInputReportID]; ok {
				ns.InputReport4Bytes = r.DataBytes
			}
			if r, ok := info.FeatureReports[sm809pro.StatusFeatureReportID]; ok {
				ns.FeatureReport5Bytes = r.DataBytes
			}
			if r, ok := info.FeatureReports[sm809pro.CommandReportID]; ok {
				ns.FeatureReport6Bytes = r.DataBytes
			}
			if r, ok := info.FeatureReports[sm809pro.IAPReportID]; ok {
				ns.FeatureIAPBytes = r.DataBytes
			}
		}
		s.Nodes = append(s.Nodes, ns)
	}
	return s
}

func summarizeAccess(h hidraw.Device) AccessInfo {
	return accessInfoFromNodes(h.Nodes)
}

func accessInfoFromNodes(nodes []hidraw.Node) AccessInfo {
	out := AccessInfo{}
	for _, n := range nodes {
		out.Nodes = append(out.Nodes, n.Access)
		if out.DeviceNode == "" {
			out.DeviceNode = n.Path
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
	return out
}

func spacedHex(raw []byte) string {
	out := make([]byte, 0, len(raw)*3)
	for i, b := range raw {
		if i > 0 {
			out = append(out, ' ')
		}
		out = append(out, hex.EncodeToString([]byte{b})...)
	}
	return string(out)
}

func bcdText(v uint16) string {
	if v == 0 {
		return ""
	}
	return fmt.Sprintf("%x.%02x", (v>>8)&0xff, v&0xff)
}

func endpointType(attributes uint8) string {
	switch attributes & 0x03 {
	case 0:
		return "control"
	case 1:
		return "isochronous"
	case 2:
		return "bulk"
	default:
		return "interrupt"
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
