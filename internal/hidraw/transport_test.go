//go:build linux

package hidraw

import (
	"testing"
	"unsafe"
)

func TestHIDRawIOCtrlConstants(t *testing.T) {
	if got := featureSetRequest(32); got != 0xc0204806 {
		t.Fatalf("HIDIOCSFEATURE(32) = %#x", got)
	}
	if got := featureGetRequest(32); got != 0xc0204807 {
		t.Fatalf("HIDIOCGFEATURE(32) = %#x", got)
	}
	if got := featureGetRequest(136); got != 0xc0884807 {
		t.Fatalf("HIDIOCGFEATURE(136) = %#x", got)
	}
	if got := inputGetRequest(32); got != 0xc020480a {
		t.Fatalf("HIDIOCGINPUT(32) = %#x", got)
	}
	if hidIOCGetDescSize != 0x80044801 || hidIOCGetDesc != 0x90044802 || hidIOCGetRawInfo != 0x80084803 {
		t.Fatal("fixed hidraw ioctl constants changed")
	}
}

func TestHIDRawStructSizes(t *testing.T) {
	if unsafe.Sizeof(rawInfo{}) != 8 {
		t.Fatalf("rawInfo size = %d, want 8", unsafe.Sizeof(rawInfo{}))
	}
	if unsafe.Sizeof(reportDescriptor{}) != 4100 {
		t.Fatalf("reportDescriptor size = %d, want 4100", unsafe.Sizeof(reportDescriptor{}))
	}
}
