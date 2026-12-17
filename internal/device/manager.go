package device

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"solakaka-sm809pro/internal/sm809pro"
)

// Manager tracks present target devices, one selection, verification results
// and the latest filtered status. It never persists profiles and never writes
// during scanning or selection.
type Manager struct {
	backend Backend
	log     *slog.Logger

	mu        sync.RWMutex
	devices   []RawDevice
	compat    map[string]Compatibility
	status    map[string]sm809pro.Status
	filters   map[string]*sm809pro.StatusFilter
	selected  string
	lastScan  time.Time
	lastErr   string
	statusErr map[string]string

	scanMu sync.Mutex
	ioMu   sync.Mutex
}

// NewManager creates a manager. selected may be empty.
func NewManager(backend Backend, log *slog.Logger, selected string) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{
		backend: backend, log: log, selected: selected,
		compat: map[string]Compatibility{}, status: map[string]sm809pro.Status{},
		filters: map[string]*sm809pro.StatusFilter{}, statusErr: map[string]string{},
	}
}

// IsMock reports whether the backend is the explicit mock.
func (m *Manager) IsMock() bool { return m.backend.IsMock() }

// Run periodically rescans the HID nodes. It is the hotplug mechanism and
// performs only read-only operations.
func (m *Manager) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	_ = m.Rescan(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = m.Rescan(ctx)
		}
	}
}

// Rescan updates the device list, selection, compatibility cache and status.
func (m *Manager) Rescan(ctx context.Context) error {
	m.scanMu.Lock()
	defer m.scanMu.Unlock()

	list, err := m.backend.Scan()
	if err != nil {
		m.mu.Lock()
		m.lastErr = err.Error()
		m.lastScan = time.Now().UTC()
		m.mu.Unlock()
		m.log.Error("HID scan failed", "error", err)
		return err
	}

	m.mu.Lock()
	old := make(map[string]RawDevice, len(m.devices))
	for _, d := range m.devices {
		old[d.Fingerprint()] = d
	}
	nowFP := make(map[string]bool, len(list))
	for _, d := range list {
		nowFP[d.Fingerprint()] = true
		if _, ok := old[d.Fingerprint()]; !ok {
			m.log.Info("target HID device connected", "device", d.ID(), "vid", fmt.Sprintf("%04x", d.HID.VID), "pid", fmt.Sprintf("%04x", d.HID.PID), "mode", modeOf(d))
		}
	}
	for fp, d := range old {
		if !nowFP[fp] {
			m.log.Warn("target HID device disconnected", "device", d.ID())
			delete(m.compat, fp)
			delete(m.status, fp)
			delete(m.filters, fp)
			delete(m.statusErr, fp)
		}
	}
	m.devices = list
	m.lastScan = time.Now().UTC()
	m.lastErr = ""

	selectedPresent := false
	var selected *RawDevice
	for i := range list {
		if list[i].ID() == m.selected {
			selectedPresent = true
			selected = &list[i]
			break
		}
	}
	if !selectedPresent {
		switch len(list) {
		case 0:
			m.selected = ""
		case 1:
			prev := m.selected
			m.selected = list[0].ID()
			selected = &list[0]
			if prev != "" {
				m.log.Info("selected the only present target device", "device", m.selected)
			}
		default:
			// Several target devices: never guess. The UI asks the user.
			m.selected = ""
		}
	}
	needVerify := false
	if selected != nil {
		_, cached := m.compat[selected.Fingerprint()]
		needVerify = !cached
	}
	m.mu.Unlock()

	if selected == nil {
		return nil
	}
	fp := selected.Fingerprint()
	if needVerify {
		m.ioMu.Lock()
		ver := m.backend.Verify(ctx, *selected)
		m.ioMu.Unlock()
		m.storeVerification(*selected, ver)
		return nil
	}

	// Cached compatibility exists. Refresh only the read-only status.
	m.mu.RLock()
	compat := m.compat[fp]
	m.mu.RUnlock()
	if compat.State != "verified" && compat.State != "mock" {
		return nil
	}
	m.refreshStatus(ctx, *selected)
	return nil
}

func modeOf(d RawDevice) string {
	if id, ok := sm809pro.LookupIdentity(d.HID.VID, d.HID.PID); ok {
		return id.Mode.Label()
	}
	return "unsupported"
}

func (m *Manager) storeVerification(d RawDevice, ver Verification) {
	fp := d.Fingerprint()
	m.mu.Lock()
	defer m.mu.Unlock()
	prev, had := m.compat[fp]
	m.compat[fp] = ver.Compatibility
	if ver.Status != nil && (ver.Compatibility.State == "verified" || ver.Compatibility.State == "mock") {
		f := m.filters[fp]
		if f == nil {
			f = &sm809pro.StatusFilter{}
			m.filters[fp] = f
		}
		m.status[fp] = f.Apply(*ver.Status, time.Now())
		delete(m.statusErr, fp)
	} else {
		delete(m.status, fp)
	}
	if !had || prev.State != ver.Compatibility.State {
		attrs := []any{"device", d.ID(), "state", ver.Compatibility.State}
		if ver.Compatibility.Detail != "" {
			attrs = append(attrs, "detail", ver.Compatibility.Detail)
		}
		if ver.Compatibility.State == "verified" {
			m.log.Info("device compatibility verification", attrs...)
		} else {
			m.log.Warn("device compatibility verification", attrs...)
		}
	}
}

func (m *Manager) refreshStatus(ctx context.Context, d RawDevice) {
	fp := d.Fingerprint()
	m.ioMu.Lock()
	st, raw, err := m.backend.ReadStatus(ctx, d)
	m.ioMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = raw
	if err != nil {
		m.statusErr[fp] = err.Error()
		// Do not let a stale valid status keep the write gate open.
		m.status[fp] = sm809pro.Status{Valid: false, Updated: time.Now()}
		return
	}
	f := m.filters[fp]
	if f == nil {
		f = &sm809pro.StatusFilter{}
		m.filters[fp] = f
	}
	m.status[fp] = f.Apply(st, time.Now())
	delete(m.statusErr, fp)
}

// Select chooses one present device and performs a read-only verification if
// it is not already cached.
func (m *Manager) Select(ctx context.Context, id string) error {
	m.scanMu.Lock()
	defer m.scanMu.Unlock()
	m.mu.Lock()
	var target *RawDevice
	for i := range m.devices {
		if m.devices[i].ID() == id {
			d := m.devices[i]
			target = &d
			break
		}
	}
	if target == nil {
		m.mu.Unlock()
		return fmt.Errorf("device %q is not present", id)
	}
	m.selected = id
	_, cached := m.compat[target.Fingerprint()]
	m.mu.Unlock()
	if !cached {
		m.ioMu.Lock()
		ver := m.backend.Verify(ctx, *target)
		m.ioMu.Unlock()
		m.storeVerification(*target, ver)
	}
	return nil
}

// VerifySelected forces a fresh read-only compatibility check.
func (m *Manager) VerifySelected(ctx context.Context) (Compatibility, error) {
	target, err := m.selectedDevice()
	if err != nil {
		return Compatibility{}, err
	}
	m.ioMu.Lock()
	ver := m.backend.Verify(ctx, target)
	m.ioMu.Unlock()
	m.storeVerification(target, ver)
	return ver.Compatibility, nil
}

// ReadStatus forces one immediate read-only status poll and returns the raw
// bytes alongside the parsed result.
func (m *Manager) ReadStatus(ctx context.Context) (sm809pro.Status, []byte, error) {
	target, err := m.selectedDevice()
	if err != nil {
		return sm809pro.Status{}, nil, err
	}
	m.mu.RLock()
	compat := m.compat[target.Fingerprint()]
	m.mu.RUnlock()
	if compat.State != "verified" && compat.State != "mock" {
		return sm809pro.Status{}, nil, fmt.Errorf("the compatibility gate is not open (%s)", compat.State)
	}
	m.ioMu.Lock()
	st, raw, err := m.backend.ReadStatus(ctx, target)
	m.ioMu.Unlock()
	if err != nil {
		return st, raw, err
	}
	fp := target.Fingerprint()
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.filters[fp]
	if f == nil {
		f = &sm809pro.StatusFilter{}
		m.filters[fp] = f
	}
	m.status[fp] = f.Apply(st, time.Now())
	delete(m.statusErr, fp)
	return m.status[fp], raw, nil
}

func (m *Manager) selectedDevice() (RawDevice, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, d := range m.devices {
		if d.ID() == m.selected {
			return d, nil
		}
	}
	return RawDevice{}, errors.New("no selected target device")
}

// SelectedFingerprint returns the selected device's app-side identity.
func (m *Manager) SelectedFingerprint() string {
	d, err := m.selectedDevice()
	if err != nil {
		return ""
	}
	return d.Fingerprint()
}

// ApplyGroups sends prebuilt protocol groups after checking the cached gate.
// The backend re-verifies the live device and requires a live link before the
// first packet. The returned result may contain completed groups even when an
// error is returned; the application records only those groups.
func (m *Manager) ApplyGroups(ctx context.Context, groups []CommandGroup) (WriteRecordMeta, ApplyResult, error) {
	target, err := m.selectedDevice()
	if err != nil {
		return WriteRecordMeta{}, ApplyResult{}, errors.New("no selected mouse is connected; no packet was sent")
	}
	m.mu.RLock()
	compat := m.compat[target.Fingerprint()]
	status, hasStatus := m.status[target.Fingerprint()]
	m.mu.RUnlock()
	meta := WriteRecordMeta{DeviceID: target.Fingerprint(), Fingerprint: target.Fingerprint()}
	gate, detail := writeGate(compat, status, hasStatus, m.backend.IsMock())
	if gate != "ready" && gate != "mock" {
		return meta, ApplyResult{}, fmt.Errorf("write gate is closed (%s): %s", gate, detail)
	}
	if len(groups) == 0 {
		return meta, ApplyResult{}, errors.New("no command groups to send")
	}
	m.ioMu.Lock()
	res := m.backend.ApplyGroups(ctx, target, groups)
	m.ioMu.Unlock()
	if res.Err != nil {
		return meta, res, res.Err
	}
	return meta, res, nil
}

// ReadMemory performs an explicit, read-only settings-memory read. It is
// available only on the wired identity and only after verification.
func (m *Manager) ReadMemory(ctx context.Context) (*sm809pro.MouseMemory, error) {
	target, err := m.selectedDevice()
	if err != nil {
		return nil, errors.New("no selected mouse is connected")
	}
	id, ok := sm809pro.LookupIdentity(target.HID.VID, target.HID.PID)
	if !ok {
		return nil, errors.New("unsupported identity")
	}
	if !id.Mode.SupportsMemoryRead() {
		return nil, fmt.Errorf("settings memory can be read only over wired USB; this device is %s", id.Mode.Label())
	}
	m.mu.RLock()
	compat := m.compat[target.Fingerprint()]
	status, hasStatus := m.status[target.Fingerprint()]
	m.mu.RUnlock()
	if compat.State != "verified" && compat.State != "mock" {
		return nil, fmt.Errorf("the compatibility gate is not open (%s)", compat.State)
	}
	if !compat.IAPAvailable {
		return nil, errors.New("the read-only IAP feature report 0xBF is not available on this device")
	}
	if !compat.ProtocolSupported {
		return nil, errors.New("the settings-memory layout for this identity is not implemented in this build; use a wired 04f3:809x device")
	}
	if hasStatus && status.Valid && !status.Link {
		return nil, errors.New("the mouse reports itself offline; reconnect it before reading")
	}
	m.ioMu.Lock()
	defer m.ioMu.Unlock()
	return m.backend.ReadMemory(ctx, target)
}

// View returns a copy of the safe display state.
func (m *Manager) View() View {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v := View{
		Present:          len(m.devices) > 0,
		Multiple:         len(m.devices) > 1,
		SelectedID:       m.selected,
		LastScan:         m.lastScan,
		LastError:        m.lastErr,
		Mock:             m.backend.IsMock(),
		IdentityNote:     identityNote,
		ModeCapabilities: ModeCapabilities(),
	}
	v.Multiple = v.Multiple && len(m.devices) > 1
	for _, d := range m.devices {
		s := summarize(d)
		if s.ID == m.selected {
			// The device-level access display prefers the command node once
			// verification has identified it.
			if c := m.compat[d.Fingerprint()]; c.CommandNode != "" {
				for _, n := range s.Nodes {
					if n.Path == c.CommandNode {
						a := n.Access
						s.Access = AccessInfo{DeviceNode: a.Node, Exists: a.Exists, Readable: a.Readable, Writable: a.Writable, Error: a.Error}
						break
					}
				}
			}
			sel := s
			v.Selected = &sel
			v.Access = sel.Access
		}
		v.Devices = append(v.Devices, s)
	}
	if v.Selected == nil {
		v.SelectedID = ""
	}
	if fp := func() string {
		for _, d := range m.devices {
			if d.ID() == m.selected {
				return d.Fingerprint()
			}
		}
		return ""
	}(); fp != "" {
		v.Compatibility = m.compat[fp]
		if v.Compatibility.State == "" {
			v.Compatibility.State = "not-verified"
			v.Compatibility.Detail = "the selected device has not been verified yet"
			v.Compatibility.Checks = []Check{}
		}
		if st, ok := m.status[fp]; ok {
			copy := st
			v.Status = &copy
		}
		v.StatusError = m.statusErr[fp]
		v.WriteGate, v.WriteGateDetail = writeGate(v.Compatibility, valueOrZero(v.Status), v.Status != nil, m.backend.IsMock())
		if v.Selected != nil {
			id, ok := sm809pro.LookupIdentity(v.Selected.VID, v.Selected.PID)
			v.ReadbackSupported = ok && id.Mode.SupportsMemoryRead() && v.Compatibility.IAPAvailable && v.Compatibility.ProtocolSupported
			v.Selected.Access = v.Access
		}
	} else {
		v.Compatibility = Compatibility{State: "not-verified", Detail: "no target device is selected", Checks: []Check{}, CheckedAt: time.Now().UTC()}
		v.WriteGate = "no-selection"
		if !v.Present {
			v.WriteGate = "device-disconnected"
			v.WriteGateDetail = "no target HID device is present"
		} else {
			v.WriteGateDetail = "more than one target device is present; choose one"
		}
	}
	return v
}

func valueOrZero(p *sm809pro.Status) sm809pro.Status {
	if p == nil {
		return sm809pro.Status{}
	}
	return *p
}

func writeGate(compat Compatibility, status sm809pro.Status, hasStatus bool, mock bool) (string, string) {
	if mock {
		return "mock", "mock backend: no hardware is being accessed"
	}
	if compat.State == "mock" {
		return "mock", compat.Detail
	}
	switch compat.State {
	case "verified":
		if !compat.ProtocolSupported {
			return "protocol-unsupported", compat.ProtocolDetail
		}
		if !hasStatus || !status.Valid {
			return "status-pending", "a valid status report is required before configuration can be written"
		}
		if !status.Link {
			return "device-offline", "the device reports link=0: the mouse is offline behind the dongle or sleeping"
		}
		return "ready", ""
	case "permission-denied":
		return "permission-denied", compat.Detail
	case "incompatible":
		return "incompatible", compat.Detail
	case "disconnected":
		return "device-disconnected", compat.Detail
	case "verification-failed":
		return "verification-failed", compat.Detail
	case "not-verified", "":
		return "not-verified", "the mouse has not been verified"
	default:
		return "not-verified", compat.Detail
	}
}
