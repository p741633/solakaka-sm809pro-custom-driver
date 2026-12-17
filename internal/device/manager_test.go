package device

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
)

type fakeBackend struct {
	mu          sync.Mutex
	devices     []RawDevice
	verifyState string
	status      sm809pro.Status
	verifyCalls int
	statusCalls int
	applyCalls  int
	memoryCalls int
	applyResult ApplyResult
	memory      *sm809pro.MouseMemory
	iapAvail    bool
}

func (f *fakeBackend) IsMock() bool { return false }

func (f *fakeBackend) Scan() ([]RawDevice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]RawDevice(nil), f.devices...), nil
}

func (f *fakeBackend) Verify(ctx context.Context, d RawDevice) Verification {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verifyCalls++
	state := f.verifyState
	if state == "" {
		state = "verified"
	}
	st := f.status
	return Verification{
		Compatibility: Compatibility{
			State: state, Detail: "fake verification", CheckedAt: time.Now().UTC(),
			IAPAvailable: f.iapAvail, ProtocolSupported: true, CommandNode: "cmd", StatusNode: "status",
		},
		Status: &st,
	}
}

func (f *fakeBackend) ReadStatus(ctx context.Context, d RawDevice) (sm809pro.Status, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statusCalls++
	return f.status, nil, nil
}

func (f *fakeBackend) ApplyGroups(ctx context.Context, d RawDevice, groups []CommandGroup) ApplyResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applyCalls++
	return f.applyResult
}

func (f *fakeBackend) ReadMemory(ctx context.Context, d RawDevice) (*sm809pro.MouseMemory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.memoryCalls++
	if f.memory == nil {
		return nil, errors.New("no memory")
	}
	return f.memory, nil
}

func (f *fakeBackend) setDevices(devs ...RawDevice) {
	f.mu.Lock()
	f.devices = devs
	f.mu.Unlock()
}

func testStatus(link bool) sm809pro.Status {
	return sm809pro.Status{
		Valid: true, Link: link, DPILevel: 1, PollingCode: 1, PollingHz: 1000,
		Battery: 80, BatteryValid: true, Charge: 0, LightingMode: 2,
		MaxPollingCode: 1, MaxPollingHz: 1000, Sensor: 0x11, SensorName: "PAW3311", SensorKnown: true,
	}
}

func rawDevice(id string, pid uint16) RawDevice {
	return RawDevice{HID: hidraw.Device{
		ID: id, Fingerprint: id, Bus: hidraw.BusUSB, VID: sm809pro.VendorID, PID: pid,
		Product: "SM809Pro", Manufacturer: "Elan Microelectronics Corp.",
		Nodes:  []hidraw.Node{{Name: "cmd", Path: "cmd", Bus: hidraw.BusUSB, VID: sm809pro.VendorID, PID: pid}},
		Access: hidraw.Access{Node: "cmd", Exists: true, Readable: true, Writable: true},
	}}
}

func newTestManager(f *fakeBackend) *Manager {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewManager(f, log, "")
}

func TestRescanSelectsOneDeviceAndVerifiesWithoutWriting(t *testing.T) {
	f := &fakeBackend{status: testStatus(true)}
	f.setDevices(rawDevice("one", 0x809E))
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	v := m.View()
	if v.SelectedID != "one" || v.WriteGate != "ready" {
		t.Fatalf("view = selected %q gate %q (%s)", v.SelectedID, v.WriteGate, v.WriteGateDetail)
	}
	if f.verifyCalls != 1 || f.applyCalls != 0 || f.statusCalls != 0 {
		t.Fatalf("calls verify=%d status=%d apply=%d", f.verifyCalls, f.statusCalls, f.applyCalls)
	}
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.verifyCalls != 1 || f.statusCalls != 1 {
		t.Fatalf("second scan verify=%d status=%d", f.verifyCalls, f.statusCalls)
	}
	if f.applyCalls != 0 {
		t.Fatal("scanning wrote to the device")
	}
}

func TestMultipleDevicesAreNeverAutoSelected(t *testing.T) {
	f := &fakeBackend{status: testStatus(true)}
	f.setDevices(rawDevice("one", 0x809E), rawDevice("two", 0x809F))
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	v := m.View()
	if !v.Multiple || v.Selected != nil || v.WriteGate != "no-selection" {
		t.Fatalf("unexpected view: multiple=%v selected=%v gate=%q", v.Multiple, v.Selected, v.WriteGate)
	}
	if f.verifyCalls != 0 {
		t.Fatal("verified an unselected device")
	}
	if err := m.Select(context.Background(), "two"); err != nil {
		t.Fatal(err)
	}
	v = m.View()
	if v.SelectedID != "two" || v.WriteGate != "ready" {
		t.Fatalf("select failed: %+v", v)
	}
	if err := m.Select(context.Background(), "missing"); err == nil {
		t.Fatal("selected a device that was not present")
	}
}

func TestDisconnectAndReconnectInvalidateVerification(t *testing.T) {
	f := &fakeBackend{status: testStatus(true)}
	f.setDevices(rawDevice("one", 0x809E))
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.verifyCalls != 1 {
		t.Fatal("initial verification missing")
	}
	f.setDevices()
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); v.Present || v.Selected != nil {
		t.Fatalf("device still shown after disconnect: %+v", v)
	}
	f.setDevices(rawDevice("one", 0x809E))
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.verifyCalls != 2 {
		t.Fatalf("verification calls after reconnect = %d", f.verifyCalls)
	}
}

func TestWriteGateAndApplyGroups(t *testing.T) {
	f := &fakeBackend{status: testStatus(true)}
	f.setDevices(rawDevice("one", 0x809E))
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	// A closed gate must reject the transfer before the backend is called.
	f.mu.Lock()
	f.status = testStatus(false)
	f.mu.Unlock()
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); v.WriteGate != "device-offline" {
		t.Fatalf("gate = %q", v.WriteGate)
	}
	if _, _, err := m.ApplyGroups(context.Background(), []CommandGroup{{Key: "light", Packets: [][]byte{{}}}}); err == nil {
		t.Fatal("write was allowed with the gate closed")
	}
	if f.applyCalls != 0 {
		t.Fatal("closed gate reached the backend")
	}
	// Refresh to link=true and apply a group.
	f.mu.Lock()
	f.status = testStatus(true)
	f.mu.Unlock()
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.applyResult = ApplyResult{CompletedGroups: []string{"light"}}
	f.mu.Unlock()
	meta, res, err := m.ApplyGroups(context.Background(), []CommandGroup{{Key: "light", Packets: [][]byte{{}}}})
	if err != nil {
		t.Fatal(err)
	}
	if meta.DeviceID != "one" || len(res.CompletedGroups) != 1 || f.applyCalls != 1 {
		t.Fatalf("apply result = %+v meta=%+v calls=%d", res, meta, f.applyCalls)
	}
}

func TestPartialApplyResultIsReturned(t *testing.T) {
	f := &fakeBackend{status: testStatus(true)}
	f.setDevices(rawDevice("one", 0x809E))
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.applyResult = ApplyResult{CompletedGroups: []string{"keys"}, FailedGroup: "dpi", Err: errors.New("no ack")}
	f.mu.Unlock()
	_, res, err := m.ApplyGroups(context.Background(), []CommandGroup{{Key: "keys"}, {Key: "dpi"}})
	if err == nil {
		t.Fatal("partial failure was reported as success")
	}
	if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != "keys" || res.FailedGroup != "dpi" {
		t.Fatalf("partial result = %+v", res)
	}
}

func TestReadMemoryRequiresWiredMode(t *testing.T) {
	f := &fakeBackend{status: testStatus(true), iapAvail: true}
	f.setDevices(rawDevice("one", 0x809F)) // 2.4 GHz dongle identity
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.ReadMemory(context.Background()); err == nil {
		t.Fatal("memory read allowed over the dongle")
	}
	if f.memoryCalls != 0 {
		t.Fatal("memory backend reached over the dongle")
	}
	// Wired identity reaches the backend.
	f.setDevices(rawDevice("wired", 0x809E))
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.memory = &sm809pro.MouseMemory{Config: make([]byte, sm809pro.ConfigLen), Macros: map[int][]byte{}}
	f.mu.Unlock()
	if _, err := m.ReadMemory(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.memoryCalls != 1 {
		t.Fatalf("memory calls = %d", f.memoryCalls)
	}
}

func TestMockBackendNeverReportsHardwareEvidence(t *testing.T) {
	backend := &MockBackend{}
	m := NewManager(backend, slog.New(slog.NewTextHandler(io.Discard, nil)), "")
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	v := m.View()
	if !v.Mock || v.Selected == nil || v.WriteGate != "mock" {
		t.Fatalf("mock view = %+v", v)
	}
	if v.Status == nil || v.Status.BatteryValid {
		t.Fatalf("mock invented a battery reading: %+v", v.Status)
	}
	if v.ReadbackSupported {
		t.Fatal("mock claimed a readback capability")
	}
	_, res, err := m.ApplyGroups(context.Background(), []CommandGroup{{Key: "light"}})
	if err != nil || len(res.CompletedGroups) != 1 {
		t.Fatalf("mock apply = %+v, %v", res, err)
	}
	if len(backend.Writes()) != 1 {
		t.Fatal("mock did not record the simulated transfer")
	}
	if _, err := m.ReadMemory(context.Background()); err == nil {
		t.Fatal("mock memory read should be unavailable")
	}
}

func TestModeSwitchReselectsTheNewSingleConnection(t *testing.T) {
	f := &fakeBackend{status: testStatus(true)}
	f.setDevices(rawDevice("wired", 0x809E))
	m := newTestManager(f)
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); v.SelectedID != "wired" || v.Selected.ModeLabel != "Wired USB" {
		t.Fatalf("wired view = %+v", v.Selected)
	}
	// The cable is removed and the 2.4 GHz dongle is the only target present.
	f.setDevices(rawDevice("dongle", 0x809F))
	if err := m.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	v := m.View()
	if v.SelectedID != "dongle" || v.Selected == nil || v.Selected.ModeLabel != "2.4 GHz Wireless" {
		t.Fatalf("dongle view = %+v", v.Selected)
	}
	if f.verifyCalls != 2 || f.applyCalls != 0 {
		t.Fatalf("calls after switch: verify=%d apply=%d", f.verifyCalls, f.applyCalls)
	}
}

func TestProtocolVariantGateKeepsReference026xReadOnly(t *testing.T) {
	ref, ok := sm809pro.LookupIdentity(sm809pro.VendorID, 0x026E)
	if !ok || ref.ProtocolSupported() {
		t.Fatalf("reference 026e identity = %+v, supported=%v", ref, ref.ProtocolSupported())
	}
	phys, ok := sm809pro.LookupIdentity(sm809pro.VendorID, 0x809E)
	if !ok || !phys.ProtocolSupported() {
		t.Fatalf("physical 809e identity = %+v, supported=%v", phys, phys.ProtocolSupported())
	}
	st := sm809pro.Status{Valid: true, Link: true}
	gate, detail := writeGate(Compatibility{
		State: "verified", ProtocolSupported: false,
		ProtocolDetail: "reference 16-button layout is not implemented",
	}, st, true, false)
	if gate != "protocol-unsupported" || detail == "" {
		t.Fatalf("reference gate = %q (%q)", gate, detail)
	}
	gate, _ = writeGate(Compatibility{State: "verified", ProtocolSupported: true}, st, true, false)
	if gate != "ready" {
		t.Fatalf("supported gate = %q", gate)
	}
}
