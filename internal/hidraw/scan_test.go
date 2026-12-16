package hidraw

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func addHIDNode(t *testing.T, sys, dev, node, hidDir, uevent, desc string) {
	t.Helper()
	writeFile(t, filepath.Join(hidDir, "uevent"), uevent)
	writeFile(t, filepath.Join(hidDir, "report_descriptor"), desc)
	classNode := filepath.Join(sys, "class", "hidraw", node)
	if err := os.MkdirAll(classNode, 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, hidDir, filepath.Join(classNode, "device"))
	writeFile(t, filepath.Join(dev, node), "")
}

func TestScanGroupsHIDCollectionsByUSBBusAndBluetoothIdentity(t *testing.T) {
	sys := t.TempDir()
	dev := t.TempDir()
	usb := filepath.Join(sys, "devices", "usb1", "1-1")
	writeFile(t, filepath.Join(usb, "idVendor"), "04f3\n")
	writeFile(t, filepath.Join(usb, "idProduct"), "809e\n")
	writeFile(t, filepath.Join(usb, "product"), "SM809Pro\n")
	writeFile(t, filepath.Join(usb, "manufacturer"), "Elan Microelectronics Corp.\n")
	writeFile(t, filepath.Join(usb, "serial"), "SN001\n")
	writeFile(t, filepath.Join(usb, "bcdDevice"), "0301\n")
	writeFile(t, filepath.Join(usb, "version"), "2.00\n")
	writeFile(t, filepath.Join(usb, "busnum"), "1\n")
	writeFile(t, filepath.Join(usb, "devnum"), "7\n")

	hid1 := filepath.Join(usb, "1-1:1.0", "0003:04F3:809E.0001")
	hid2 := filepath.Join(usb, "1-1:1.1", "0003:04F3:809E.0002")
	ue1 := "HID_ID=0003:000004F3:0000809E\nHID_NAME=SM809Pro\nHID_PHYS=usb-0000:00:14.0-1/input0\nHID_UNIQ=\n"
	ue2 := "HID_ID=0003:000004F3:0000809E\nHID_NAME=SM809Pro\nHID_PHYS=usb-0000:00:14.0-1/input1\nHID_UNIQ=\n"
	addHIDNode(t, sys, dev, "hidraw0", hid1, ue1, "descriptor-one")
	addHIDNode(t, sys, dev, "hidraw1", hid2, ue2, "descriptor-two")

	// A second, independent USB device.
	usb2 := filepath.Join(sys, "devices", "usb1", "1-2")
	writeFile(t, filepath.Join(usb2, "idVendor"), "04f3\n")
	writeFile(t, filepath.Join(usb2, "idProduct"), "809f\n")
	writeFile(t, filepath.Join(usb2, "product"), "SM809Pro Dongle\n")
	hid3 := filepath.Join(usb2, "1-2:1.0", "0003:04F3:809F.0001")
	ue3 := "HID_ID=0003:000004F3:0000809F\nHID_NAME=SM809Pro\nHID_PHYS=usb-0000:00:14.0-2/input0\n"
	addHIDNode(t, sys, dev, "hidraw2", hid3, ue3, "descriptor-three")

	// A Bluetooth HID device has no USB parent.
	bt := filepath.Join(sys, "devices", "virtual", "0005:04F3:809D.0001")
	hid4 := filepath.Join(bt, "hidraw")
	ue4 := "HID_ID=0005:000004F3:0000809D\nHID_NAME=SM809Pro\nHID_PHYS=bluetooth-aa:bb:cc:dd:ee:ff/input0\nHID_UNIQ=aa:bb:cc:dd:ee:ff\n"
	addHIDNode(t, sys, dev, "hidraw3", filepath.Join(hid4, "hidraw3"), ue4, "descriptor-four")

	sc := Scanner{SysRoot: sys, DevRoot: dev}
	devs, err := sc.Scan()
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 3 {
		t.Fatalf("got %d devices, want 3: %+v", len(devs), devs)
	}
	byPID := map[uint16]Device{}
	for _, d := range devs {
		byPID[d.PID] = d
	}
	if d := byPID[0x809E]; len(d.Nodes) != 2 || d.USBDeviceName() != "1-1" {
		t.Fatalf("wired grouping = %+v", d)
	}
	if d := byPID[0x809E]; d.ID != "usb-1-1-04f3-809e" || d.Serial != "SN001" {
		t.Fatalf("wired identity = %q serial %q", d.ID, d.Serial)
	}
	if d := byPID[0x809F]; d.ID != "usb-1-2-04f3-809f" {
		t.Fatalf("dongle identity = %q", d.ID)
	}
	if d := byPID[0x809D]; len(d.Nodes) != 1 || d.Bus != BusBluetooth {
		t.Fatalf("bluetooth = %+v", d)
	}
}

func (d Device) USBDeviceName() string { return d.USBSysfsName }

func TestParseHIDID(t *testing.T) {
	bus, vid, pid, err := parseHIDID("0003:000004F3:0000809E")
	if err != nil || bus != 3 || vid != 0x04f3 || pid != 0x809e {
		t.Fatalf("parse = %x %x %x %v", bus, vid, pid, err)
	}
	if _, _, _, err := parseHIDID("bad"); err == nil {
		t.Fatal("malformed HID_ID accepted")
	}
}

func TestAggregateAccess(t *testing.T) {
	a := AggregateAccess([]Node{
		{Path: "/dev/hidraw1", Access: Access{Exists: true, Readable: true}},
		{Path: "/dev/hidraw2", Access: Access{Exists: true, Readable: true, Writable: true}},
	})
	if !a.Exists || !a.Readable || !a.Writable {
		t.Fatalf("aggregate = %+v", a)
	}
}
