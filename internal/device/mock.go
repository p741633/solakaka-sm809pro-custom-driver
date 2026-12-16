package device

import (
	"context"
	"errors"
	"sync"
	"time"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
)

// MockBackend is selected only by the explicit --mock flag or SM809_MOCK=1.
// It never claims to be hardware and the UI marks every operation as mock.
// Battery numbers and memory contents are deliberately not invented.
type MockBackend struct {
	mu     sync.Mutex
	writes []MockWrite
}

// MockWrite is one simulated group transfer.
type MockWrite struct {
	Group   string
	Packets int
	At      time.Time
}

func (m *MockBackend) IsMock() bool { return true }

// Scan returns one explicitly synthetic device identity.
func (m *MockBackend) Scan() ([]RawDevice, error) {
	n := hidraw.Node{
		Name: "mock", Path: "mock", HIDName: "SM809Pro (mock device)",
		Bus: hidraw.BusUSB, VID: sm809pro.VendorID, PID: 0x809E,
		Product: "SM809Pro (mock device)", Manufacturer: "Demo only", Serial: "MOCK",
		ReportDescriptor: mockDescriptor(),
		Access:           hidraw.Access{Node: "mock", Exists: true, Readable: true, Writable: true},
	}
	h := hidraw.Device{
		ID: "mock-0", Fingerprint: "mock-0", Bus: hidraw.BusUSB,
		VID: sm809pro.VendorID, PID: 0x809E, Product: "SM809Pro (mock device)",
		Manufacturer: "Demo only", Serial: "MOCK", Nodes: []hidraw.Node{n},
		Access: n.Access,
	}
	return []RawDevice{{HID: h}}, nil
}

func (m *MockBackend) Verify(ctx context.Context, d RawDevice) Verification {
	if err := ctx.Err(); err != nil {
		return Verification{Compatibility: Compatibility{State: "error", Detail: err.Error(), CheckedAt: time.Now().UTC()}}
	}
	st := mockStatus()
	checks := []Check{
		{Name: "Explicit mock mode", OK: true, Detail: "no hidraw node, USB device or mouse was opened; no packet was sent", Blocking: true},
		{Name: "Simulated compatibility", OK: true, Detail: "the UI must clearly mark this as demo; mock results are not hardware evidence", Blocking: true},
	}
	return Verification{
		Compatibility: Compatibility{
			State: "mock", Detail: "mock device: no hardware was accessed and no protocol evidence is claimed",
			Checks: checks, CheckedAt: time.Now().UTC(),
			CommandNode: "mock", StatusNode: "mock", InputNode: "mock",
		},
		Status: &st,
	}
}

func mockStatus() sm809pro.Status {
	return sm809pro.Status{
		Valid: true, ReportID: 5, Link: true,
		DPILevel: 1, PollingCode: 1, PollingHz: 1000,
		BatteryValid: false, Battery: 0, Charge: sm809pro.ChargeUnknown,
		LightingMode: 2, MaxPollingCode: 1, MaxPollingHz: 1000,
		Sensor: 0x11, SensorName: "PAW3311", SensorKnown: true,
		Updated: time.Now().UTC(),
	}
}

func (m *MockBackend) ReadStatus(ctx context.Context, d RawDevice) (sm809pro.Status, []byte, error) {
	if err := ctx.Err(); err != nil {
		return sm809pro.Status{}, nil, err
	}
	return mockStatus(), nil, nil
}

// ApplyGroups records simulated group transfers. It never builds or sends a
// real HID packet.
func (m *MockBackend) ApplyGroups(ctx context.Context, d RawDevice, groups []CommandGroup) ApplyResult {
	if err := ctx.Err(); err != nil {
		return ApplyResult{Err: err}
	}
	known := map[string]bool{}
	for _, k := range sm809pro.AllGroups {
		known[k] = true
	}
	var completed []string
	for _, g := range groups {
		if !known[g.Key] {
			return ApplyResult{CompletedGroups: completed, FailedGroup: g.Key, Err: errors.New("unknown command group")}
		}
		m.mu.Lock()
		m.writes = append(m.writes, MockWrite{Group: g.Key, Packets: len(g.Packets), At: time.Now().UTC()})
		m.mu.Unlock()
		completed = append(completed, g.Key)
	}
	return ApplyResult{CompletedGroups: completed}
}

// ReadMemory never invents flash contents. The read-only IAP path is
// unavailable in mock mode.
func (m *MockBackend) ReadMemory(ctx context.Context, d RawDevice) (*sm809pro.MouseMemory, error) {
	return nil, errors.New("mock mode: memory read is unavailable because no hardware is present; no data was invented")
}

// Writes returns a copy of the simulated transfer log for tests.
func (m *MockBackend) Writes() []MockWrite {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MockWrite(nil), m.writes...)
}

// mockDescriptor is a small HID report descriptor with the same report IDs
// and sizes as the protocol, for the mock device's UI details only.
func mockDescriptor() []byte {
	return []byte{
		0x06, 0x0A, 0x00, 0x09, 0x01, 0xA1, 0x01,
		0x85, 0x04, 0x75, 0x08, 0x95, 0x1F, 0x81, 0x02,
		0x85, 0x05, 0x75, 0x08, 0x95, 0x1F, 0xB1, 0x02,
		0x85, 0x06, 0x75, 0x08, 0x95, 0x1F, 0xB1, 0x02,
		0x85, 0xBF, 0x75, 0x08, 0x95, 0x87, 0xB1, 0x02,
		0xC0,
	}
}
