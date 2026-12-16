package device

import (
	"testing"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
)

func testHIDDescriptor(feature6Count byte) []byte {
	return []byte{
		0x06, 0x0A, 0x00, 0x09, 0x01, 0xA1, 0x01,
		0x85, 0x04, 0x75, 0x08, 0x95, 0x1F, 0x81, 0x02,
		0x85, 0x05, 0x75, 0x08, 0x95, 0x1F, 0xB1, 0x02,
		0x85, 0x06, 0x75, 0x08, 0x95, feature6Count, 0xB1, 0x02,
		0x85, 0xBF, 0x75, 0x08, 0x95, 0x87, 0xB1, 0x02,
		0xC0,
	}
}

func rawWithDescriptors(descs ...[]byte) RawDevice {
	d := RawDevice{HID: hidraw.Device{ID: "test", Fingerprint: "test", Bus: hidraw.BusUSB, VID: sm809pro.VendorID, PID: 0x809E}}
	for i, desc := range descs {
		d.HID.Nodes = append(d.HID.Nodes, hidraw.Node{Name: "hidraw" + string(rune('0'+i)), Path: "/dev/hidraw" + string(rune('0'+i)), Bus: hidraw.BusUSB, VID: sm809pro.VendorID, PID: 0x809E, ReportDescriptor: desc})
	}
	return d
}

func TestFindRolesSelectsCommandNodeWithStatusFeature(t *testing.T) {
	roles := findRoles(rawWithDescriptors(testHIDDescriptor(31)))
	if !roles.hasCommand || !roles.hasStatus || !roles.hasInput || !roles.hasIAP {
		t.Fatalf("roles = %+v", roles)
	}
	if roles.command.Path != "/dev/hidraw0" || roles.status.Path != "/dev/hidraw0" {
		t.Fatalf("command/status = %q/%q", roles.command.Path, roles.status.Path)
	}
}

func TestFindRolesHandlesSplitStatusAndCommandNodes(t *testing.T) {
	// Node 0 has only input 4 and status feature 5, node 1 has feature 6.
	desc0 := []byte{
		0x06, 0x0A, 0x00, 0xA1, 0x01,
		0x85, 0x04, 0x75, 0x08, 0x95, 0x1F, 0x81, 0x02,
		0x85, 0x05, 0x75, 0x08, 0x95, 0x1F, 0xB1, 0x02,
		0xC0,
	}
	desc1 := []byte{
		0x06, 0x0A, 0x00, 0xA1, 0x01,
		0x85, 0x06, 0x75, 0x08, 0x95, 0x1F, 0xB1, 0x02,
		0xC0,
	}
	roles := findRoles(rawWithDescriptors(desc0, desc1))
	if !roles.hasCommand || !roles.hasStatus || !roles.hasInput {
		t.Fatalf("roles = %+v", roles)
	}
	if roles.command.Path != "/dev/hidraw1" || roles.status.Path != "/dev/hidraw0" {
		t.Fatalf("split roles command/status = %q/%q", roles.command.Path, roles.status.Path)
	}
}

func TestFindRolesRejectsWrongFeatureSize(t *testing.T) {
	roles := findRoles(rawWithDescriptors(testHIDDescriptor(30)))
	if roles.hasCommand {
		t.Fatal("feature report 6 with 30 bytes was accepted as the command channel")
	}
}
