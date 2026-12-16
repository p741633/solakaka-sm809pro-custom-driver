package usb

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestReadHIDReportDescriptorFromKernelHIDDevice(t *testing.T) {
	root := t.TempDir()
	iface := filepath.Join(root, "2-3.1:1.0")
	hid := filepath.Join(iface, "0003:04F3:809E.0009")
	if err := os.MkdirAll(hid, 0o700); err != nil {
		t.Fatal(err)
	}
	want := []byte{0x05, 0x01, 0x09, 0x02, 0xa1, 0x01}
	if err := os.WriteFile(filepath.Join(hid, "report_descriptor"), want, 0o600); err != nil {
		t.Fatal(err)
	}
	got := readHIDReportDescriptor(iface)
	if !bytes.Equal(got, want) {
		t.Fatalf("descriptor = %x, want %x", got, want)
	}
}

func TestReadHIDReportDescriptorWithoutDriverIsNil(t *testing.T) {
	root := t.TempDir()
	iface := filepath.Join(root, "2-3.1:1.2")
	if err := os.MkdirAll(iface, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := readHIDReportDescriptor(iface); got != nil {
		t.Fatalf("interface without a HID child returned %x", got)
	}
}
