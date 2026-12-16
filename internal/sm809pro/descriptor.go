package sm809pro

import "fmt"

// ReportInfo is one report declared by a HID report descriptor. DataBytes
// excludes the report ID byte. Vendor reports the item while at least one
// enclosing collection has usage page 0x000A.
type ReportInfo struct {
	ID        int  `json:"id"`
	DataBytes int  `json:"dataBytes"`
	Vendor    bool `json:"vendor"`
}

// DescriptorInfo is the parsed subset of a HID report descriptor that the
// compatibility gate uses. It deliberately keeps the report IDs, sizes and
// vendor-collection evidence instead of comparing a hard-coded descriptor
// blob: USB transport variations (and the optional IAP collection) can change
// unrelated bytes while the configuration protocol stays the same.
type DescriptorInfo struct {
	Valid             bool               `json:"valid"`
	Error             string             `json:"error,omitempty"`
	VendorCollections int                `json:"vendorCollections"`
	InputReports      map[int]ReportInfo `json:"inputReports,omitempty"`
	OutputReports     map[int]ReportInfo `json:"outputReports,omitempty"`
	FeatureReports    map[int]ReportInfo `json:"featureReports,omitempty"`
}

type globalState struct {
	usagePage   uint32
	reportSize  uint32
	reportCount uint32
	reportID    uint32
}

// ParseDescriptor parses report descriptors enough to identify report IDs,
// their data sizes and vendor-page collections. It understands short and long
// items, Push/Pop and collection nesting. It is not a full HID descriptor
// validator.
func ParseDescriptor(raw []byte) DescriptorInfo {
	info := DescriptorInfo{
		Valid:          true,
		InputReports:   map[int]ReportInfo{},
		OutputReports:  map[int]ReportInfo{},
		FeatureReports: map[int]ReportInfo{},
	}
	g := globalState{}
	var stack []globalState
	// usagePageStack contains the usage page active when each collection began.
	var usagePageStack []uint32
	bits := map[byte]map[byte]int64{}
	vendorBits := map[byte]map[byte]bool{}
	addBits := func(kind byte, vendor bool) {
		if g.reportSize == 0 || g.reportCount == 0 {
			return
		}
		if bits[kind] == nil {
			bits[kind] = map[byte]int64{}
			vendorBits[kind] = map[byte]bool{}
		}
		id := byte(g.reportID)
		bits[kind][id] += int64(g.reportSize) * int64(g.reportCount)
		if vendor {
			vendorBits[kind][id] = true
		}
	}
	vendorAtDepth := func() bool {
		for _, p := range usagePageStack {
			if p == VendorUsagePage {
				return true
			}
		}
		return false
	}

	for off := 0; off < len(raw); {
		b := raw[off]
		if b == 0xFE { // long item: 0xFE, bDataSize, bLongItemTag, data...
			if off+3 > len(raw) {
				return descriptorError("truncated long item")
			}
			n := int(raw[off+1])
			if off+3+n > len(raw) {
				return descriptorError("truncated long item data")
			}
			off += 3 + n
			continue
		}
		size := int(b & 0x03)
		if size == 3 {
			size = 4
		}
		if off+1+size > len(raw) {
			return descriptorError(fmt.Sprintf("truncated item at offset %d", off))
		}
		data := raw[off+1 : off+1+size]
		typ := (b >> 2) & 0x03
		tag := b >> 4
		off += 1 + size

		var v uint32
		for i := size - 1; i >= 0; i-- {
			v = v<<8 | uint32(data[i])
		}

		switch typ {
		case 0: // Main
			switch tag {
			case 0x8: // Input
				addBits('I', vendorAtDepth())
			case 0x9: // Output
				addBits('O', vendorAtDepth())
			case 0xA: // Collection
				usagePageStack = append(usagePageStack, g.usagePage)
				if g.usagePage == VendorUsagePage {
					info.VendorCollections++
				}
			case 0xB: // Feature
				addBits('F', vendorAtDepth())
			case 0xC: // End Collection
				if len(usagePageStack) > 0 {
					usagePageStack = usagePageStack[:len(usagePageStack)-1]
				}
			}
		case 1: // Global
			switch tag {
			case 0x0:
				g.usagePage = v
			case 0x7:
				g.reportSize = v
			case 0x8:
				g.reportID = v
			case 0x9:
				g.reportCount = v
			case 0xA:
				stack = append(stack, g)
			case 0xB:
				if len(stack) > 0 {
					g = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
				}
			}
		}
	}

	fill := func(dst map[int]ReportInfo, kind byte) {
		for id, b := range bits[kind] {
			ri := ReportInfo{
				ID:        int(id),
				DataBytes: int((b + 7) / 8),
				Vendor:    vendorBits[kind][id],
			}
			dst[int(id)] = ri
		}
	}
	fill(info.InputReports, 'I')
	fill(info.OutputReports, 'O')
	fill(info.FeatureReports, 'F')
	return info
}

func descriptorError(msg string) DescriptorInfo {
	return DescriptorInfo{Valid: false, Error: msg}
}

// StatusInput returns the vendor input report 4 if present.
func (d DescriptorInfo) StatusInput() (ReportInfo, bool) {
	r, ok := d.InputReports[StatusInputReportID]
	return r, ok && r.Vendor
}

// StatusFeature returns the vendor feature report 5 if present.
func (d DescriptorInfo) StatusFeature() (ReportInfo, bool) {
	r, ok := d.FeatureReports[StatusFeatureReportID]
	return r, ok && r.Vendor
}

// CommandFeature returns the vendor feature report 6 if present.
func (d DescriptorInfo) CommandFeature() (ReportInfo, bool) {
	r, ok := d.FeatureReports[CommandReportID]
	return r, ok && r.Vendor
}

// IAPFeature returns feature report 0xBF if present.
func (d DescriptorInfo) IAPFeature() (ReportInfo, bool) {
	r, ok := d.FeatureReports[IAPReportID]
	return r, ok && r.Vendor
}

// ProtocolOK reports whether this descriptor contains the configuration
// protocol's three reports in the vendor collection with the sizes the
// reference protocol needs.
func (d DescriptorInfo) ProtocolOK() bool {
	if !d.Valid || d.VendorCollections == 0 {
		return false
	}
	in, ok := d.StatusInput()
	if !ok || in.DataBytes < 10 {
		return false
	}
	st, ok := d.StatusFeature()
	if !ok || st.DataBytes < 10 {
		return false
	}
	cmd, ok := d.CommandFeature()
	if !ok || cmd.DataBytes < CommandReportDataLen {
		return false
	}
	return true
}
