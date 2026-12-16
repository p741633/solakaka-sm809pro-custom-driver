package sm809pro

import "testing"

func testDescriptor(vendor bool, feature6Count int) []byte {
	usagePage := []byte{0x06, 0x0A, 0x00}
	if !vendor {
		usagePage = []byte{0x06, 0x01, 0x00}
	}
	d := append([]byte{}, usagePage...)
	d = append(d,
		0x09, 0x01, // Usage
		0xA1, 0x01, // Collection (Application)
		0x85, 0x04, // Report ID 4
		0x09, 0x01, 0x15, 0x00, 0x26, 0xFF, 0x00,
		0x75, 0x08, 0x95, 0x1F, // 8-bit, 31
		0x81, 0x02, // Input
		0x85, 0x05, // Report ID 5
		0x75, 0x08, 0x95, 0x1F,
		0xB1, 0x02, // Feature
		0x85, 0x06, // Report ID 6
		0x75, 0x08, 0x95, byte(feature6Count),
		0xB1, 0x02, // Feature
		0x85, 0xBF, // Report ID 0xBF
		0x75, 0x08, 0x95, 0x87, // 8-bit, 135
		0xB1, 0x02,
		0xC0,
	)
	return d
}

func TestParseDescriptorProtocol(t *testing.T) {
	info := ParseDescriptor(testDescriptor(true, 31))
	if !info.Valid {
		t.Fatalf("descriptor rejected: %s", info.Error)
	}
	if info.VendorCollections != 1 {
		t.Fatalf("vendor collections = %d", info.VendorCollections)
	}
	if !info.ProtocolOK() {
		t.Fatalf("protocol descriptor not accepted: %+v", info)
	}
	in, ok := info.StatusInput()
	if !ok || in.DataBytes != 31 || !in.Vendor {
		t.Fatalf("input 4 = %+v, %v", in, ok)
	}
	cmd, ok := info.CommandFeature()
	if !ok || cmd.DataBytes != 31 {
		t.Fatalf("feature 6 = %+v, %v", cmd, ok)
	}
	iap, ok := info.IAPFeature()
	if !ok || iap.DataBytes != 135 {
		t.Fatalf("feature BF = %+v, %v", iap, ok)
	}
}

func TestParseDescriptorRejectsNonVendorOrWrongCommandSize(t *testing.T) {
	if desc := ParseDescriptor(testDescriptor(false, 31)); desc.ProtocolOK() {
		t.Fatal("non-vendor descriptor accepted by protocol gate")
	}
	if desc := ParseDescriptor(testDescriptor(true, 30)); desc.ProtocolOK() {
		t.Fatal("feature-6 size 30 accepted by protocol gate")
	}
	desc := ParseDescriptor([]byte{0x06, 0x0A})
	if desc.Valid || desc.Error == "" {
		t.Fatalf("truncated descriptor accepted: %+v", desc)
	}
}

func TestParseDescriptorPushPop(t *testing.T) {
	// Vendor page, one collection with report 4, then Push/Pop around a
	// non-vendor switch must not lose the vendor stack.
	d := []byte{
		0x06, 0x0A, 0x00, 0xA1, 0x01,
		0x85, 0x04, 0x75, 0x08, 0x95, 0x1F, 0x81, 0x02,
		0xA4,                   // Push
		0x06, 0x01, 0x00, 0xB4, // switch page and Pop
		0x85, 0x05, 0x75, 0x08, 0x95, 0x1F, 0xB1, 0x02,
		0xC0,
	}
	info := ParseDescriptor(d)
	if !info.Valid {
		t.Fatal(info.Error)
	}
	if _, ok := info.StatusInput(); !ok {
		t.Fatal("vendor input report lost after Push/Pop")
	}
	if _, ok := info.StatusFeature(); !ok {
		t.Fatal("vendor feature report lost after Push/Pop")
	}
}
