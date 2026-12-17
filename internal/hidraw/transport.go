//go:build linux

package hidraw

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Linux hidraw ioctls, computed for the 64-bit Linux ABI.
const (
	ioctlRead         = 2
	ioctlWrite        = 1
	hidIOCGetDescSize = 0x80044801
	hidIOCGetDesc     = 0x90044802
	hidIOCGetRawInfo  = 0x80084803
)

func hidIOC(dir, typ, nr, size uintptr) uintptr {
	return (dir << 30) | (size << 16) | (typ << 8) | nr
}

func featureSetRequest(n int) uintptr { return hidIOC(ioctlWrite|ioctlRead, 'H', 0x06, uintptr(n)) }
func featureGetRequest(n int) uintptr { return hidIOC(ioctlWrite|ioctlRead, 'H', 0x07, uintptr(n)) }
func inputGetRequest(n int) uintptr   { return hidIOC(ioctlWrite|ioctlRead, 'H', 0x0A, uintptr(n)) }

type rawInfo struct {
	BusType uint32
	Vendor  int16
	Product int16
}

type reportDescriptor struct {
	Size  uint32
	Value [4096]byte
}

// Info is the bus/vendor/product identity returned by HIDIOCGRAWINFO.
type Info struct {
	Bus uint16
	VID uint16
	PID uint16
}

// Handle is one open hidraw character device.
type Handle struct {
	file *os.File
	path string
}

// Open opens a hidraw node read-write. Feature report writes require this.
func Open(path string) (*Handle, error) {
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, classify(err)
	}
	return &Handle{file: f, path: path}, nil
}

// OpenRead opens a hidraw node read-only for read-only diagnostics.
func OpenRead(path string) (*Handle, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, classify(err)
	}
	return &Handle{file: f, path: path}, nil
}

// OpenInput opens a hidraw node for decoding the device's input-report
// stream. The node is non-blocking; ReadInput waits for reports with a
// context deadline. Feature ioctls are not used on this handle.
func OpenInput(path string) (*Handle, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, classify(err)
	}
	return &Handle{file: f, path: path}, nil
}

// Close closes the handle.
func (h *Handle) Close() error {
	if h == nil || h.file == nil {
		return nil
	}
	err := h.file.Close()
	h.file = nil
	return err
}

// Path is the node path this handle opened.
func (h *Handle) Path() string {
	if h == nil {
		return ""
	}
	return h.path
}

// Info reads the kernel's bus/vendor/product values from the same open file.
func (h *Handle) Info() (Info, error) {
	if h == nil || h.file == nil {
		return Info{}, ErrNotFound
	}
	var ri rawInfo
	if err := ioctl(h.file.Fd(), hidIOCGetRawInfo, unsafe.Pointer(&ri)); err != nil {
		return Info{}, classify(err)
	}
	return Info{Bus: uint16(ri.BusType), VID: uint16(ri.Vendor), PID: uint16(ri.Product)}, nil
}

// ReportDescriptor reads the HID report descriptor through the same open
// handle. This is the descriptor the gate uses immediately before a write.
func (h *Handle) ReportDescriptor() ([]byte, error) {
	if h == nil || h.file == nil {
		return nil, ErrNotFound
	}
	var size int32
	if err := ioctl(h.file.Fd(), hidIOCGetDescSize, unsafe.Pointer(&size)); err != nil {
		return nil, classify(err)
	}
	if size <= 0 || size > 4096 {
		return nil, fmt.Errorf("hidraw: report descriptor size %d is invalid", size)
	}
	var rd reportDescriptor
	// The kernel reads descriptor->size as the caller's buffer size and
	// rejects a value that does not match the device's descriptor size. A zero
	// size made earlier versions fail (or silently return zero bytes), which
	// closed the live compatibility gate on real hardware.
	rd.Size = uint32(size)
	if err := ioctl(h.file.Fd(), hidIOCGetDesc, unsafe.Pointer(&rd)); err != nil {
		return nil, classify(err)
	}
	n := int(rd.Size)
	if n <= 0 || n > len(rd.Value) {
		n = int(size)
	}
	if n > len(rd.Value) {
		n = len(rd.Value)
	}
	return append([]byte(nil), rd.Value[:n]...), nil
}

// SetFeature sends one feature report. data is the report value after the
// report ID; the ID is prepended here. The length must match the report
// descriptor's declared payload size (the kernel rejects a mismatch).
func (h *Handle) SetFeature(reportID byte, data []byte) error {
	if h == nil || h.file == nil {
		return ErrNotFound
	}
	if len(data) == 0 {
		return errors.New("hidraw: empty feature payload")
	}
	buf := make([]byte, 1+len(data))
	buf[0] = reportID
	copy(buf[1:], data)
	if err := ioctl(h.file.Fd(), featureSetRequest(len(buf)), unsafe.Pointer(&buf[0])); err != nil {
		return classify(err)
	}
	return nil
}

// GetFeature reads one feature report and returns the full buffer including
// the report ID. dataLen is the payload size after the report ID.
func (h *Handle) GetFeature(reportID byte, dataLen int) ([]byte, error) {
	if h == nil || h.file == nil {
		return nil, ErrNotFound
	}
	if dataLen < 0 {
		return nil, errors.New("hidraw: negative feature length")
	}
	buf := make([]byte, 1+dataLen)
	buf[0] = reportID
	n, err := ioctlRet(h.file.Fd(), featureGetRequest(len(buf)), unsafe.Pointer(&buf[0]))
	if err != nil {
		return nil, classify(err)
	}
	if n > 0 && n < len(buf) {
		buf = buf[:n]
	}
	return buf, nil
}

// ReadInput waits for one interrupt-IN input report and returns the report
// including its report ID. The mouse pushes input report 4 (status) roughly
// every five seconds; callers should pass a context with a deadline. Reports
// for other IDs (the vendor interface also carries keyboard, consumer and
// system-control reports) are returned unchanged and filtered by the caller.
func (h *Handle) ReadInput(ctx context.Context) ([]byte, error) {
	if h == nil || h.file == nil {
		return nil, ErrNotFound
	}
	if err := syscall.SetNonblock(int(h.file.Fd()), true); err != nil {
		return nil, classify(err)
	}
	buf := make([]byte, 64)
	for {
		n, err := syscall.Read(int(h.file.Fd()), buf)
		if n > 0 {
			return append([]byte(nil), buf[:n]...), nil
		}
		if err == nil {
			return nil, ErrDisconnected
		}
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
			continue
		}
		return nil, classify(err)
	}
}

// GetInputReport requests one input report through HIDIOCGINPUT. Not every
// transport supports GET_INPUT; Bluetooth in particular may fail or block, so
// the application reads the input-report stream instead.
func (h *Handle) GetInputReport(reportID byte, dataLen int) ([]byte, error) {
	if h == nil || h.file == nil {
		return nil, ErrNotFound
	}
	if dataLen < 0 {
		return nil, errors.New("hidraw: negative input length")
	}
	buf := make([]byte, 1+dataLen)
	buf[0] = reportID
	n, err := ioctlRet(h.file.Fd(), inputGetRequest(len(buf)), unsafe.Pointer(&buf[0]))
	if err != nil {
		return nil, classify(err)
	}
	if n > 0 && n < len(buf) {
		buf = buf[:n]
	}
	return buf, nil
}

func ioctl(fd uintptr, request uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	runtime.KeepAlive(arg)
	if errno != 0 {
		return errno
	}
	return nil
}

func ioctlRet(fd uintptr, request uintptr, arg unsafe.Pointer) (int, error) {
	r, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	runtime.KeepAlive(arg)
	if errno != 0 {
		return 0, errno
	}
	return int(r), nil
}

func classify(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return fmt.Errorf("%w: %v", ErrPermission, err)
	case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ENODEV), errors.Is(err, syscall.ESHUTDOWN):
		return fmt.Errorf("%w: %v", ErrDisconnected, err)
	case errors.Is(err, syscall.EBUSY):
		return fmt.Errorf("%w: %v", ErrBusy, err)
	default:
		return err
	}
}

// access checks read or write access with the caller's real IDs.
func access(path string, read bool) error {
	mode := uint32(2) // W_OK
	if read {
		mode = 4 // R_OK
	}
	return syscall.Access(path, mode)
}
