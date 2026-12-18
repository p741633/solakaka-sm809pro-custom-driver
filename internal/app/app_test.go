package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/platform"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
)

type appEnv struct {
	srv     *Server
	st      *store.Store
	journal *store.Journal
	manager *device.Manager
	mock    *device.MockBackend
	stub    *stubBackend
}

func newMockEnv(t *testing.T) *appEnv {
	t.Helper()
	mock := &device.MockBackend{}
	env := newAppEnv(t, mock)
	env.mock = mock
	return env
}

func newStubEnv(t *testing.T) *appEnv {
	t.Helper()
	stub := &stubBackend{state: "verified", status: validStatus(true)}
	env := newAppEnv(t, stub)
	env.stub = stub
	return env
}

func newAppEnv(t *testing.T, backend device.Backend) *appEnv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config", "store.json"), filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatal(err)
	}
	journal, err := store.OpenJournal(filepath.Join(dir, "state", "last-written.json"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := device.NewManager(backend, log, "")
	if err := manager.Rescan(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv, err := NewServer(Options{
		Store: st, Journal: journal, Manager: manager,
		Paths:   platform.Paths{BackupDir: filepath.Join(dir, "backups"), ConfigDir: filepath.Join(dir, "config"), StateDir: filepath.Join(dir, "state")},
		Version: "test-version", Log: log,
		System: &platform.SystemInfo{AppVersion: "test-version", SessionType: "test"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close(context.Background()) })
	return &appEnv{srv: srv, st: st, journal: journal, manager: manager}
}

func (e *appEnv) request(method, path string, body any, token string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		r = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "/api/"+path, r)
	if token != "" {
		req.Header.Set("X-Token", token)
	}
	rec := httptest.NewRecorder()
	e.srv.handleAPI(rec, req)
	return rec
}

func (e *appEnv) post(path string, body any) *httptest.ResponseRecorder {
	return e.request(http.MethodPost, path, body, e.srv.token)
}
func (e *appEnv) get(path string) *httptest.ResponseRecorder {
	return e.request(http.MethodGet, path, nil, e.srv.token)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("cannot decode %q: %v", rec.Body.String(), err)
	}
	return out
}

func activeID(e *appEnv) string { return e.st.Snapshot().Settings.ActiveProfile }

func TestStartupReadOnlyEndpointsDoNotWrite(t *testing.T) {
	env := newMockEnv(t)
	for _, path := range []string{"all", "state", "diagnostics"} {
		rec := env.get(path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", path, rec.Code, rec.Body.String())
		}
	}
	if len(env.mock.Writes()) != 0 {
		t.Fatalf("startup/read-only API performed %d simulated writes", len(env.mock.Writes()))
	}
	all := decode[AllView](t, env.get("all"))
	if all.Version != "test-version" || len(all.Profiles) != 1 || len(all.Actions) == 0 {
		t.Fatalf("all view = %+v", all)
	}
	if all.State.Device.WriteGate != "mock" || !all.State.Mock {
		t.Fatalf("mock device state = %+v", all.State.Device)
	}
	if len(all.PhysicalButtons) != 18 {
		t.Fatalf("physical buttons = %d", len(all.PhysicalButtons))
	}
}

func TestAllViewExposesThePowerDownOptionsAndNoRemovedLODFeature(t *testing.T) {
	env := newMockEnv(t)
	rec := env.get("all")
	if rec.Code != http.StatusOK {
		t.Fatalf("all status = %d: %s", rec.Code, rec.Body.String())
	}
	all := decode[AllView](t, rec)
	want := []int{20, 10, 8, 5, 4, 3, 2, 1}
	if len(all.SleepOptions) != len(want) {
		t.Fatalf("sleep options = %v, want %v", all.SleepOptions, want)
	}
	for i := range want {
		if all.SleepOptions[i] != want[i] {
			t.Fatalf("sleep options = %v, want %v", all.SleepOptions, want)
		}
	}
	if all.PerformanceDefaults.SleepMinutes != 20 {
		t.Fatalf("default power down time = %d, want 20", all.PerformanceDefaults.SleepMinutes)
	}
	body := rec.Body.String()
	if strings.Contains(body, "lodValues") || strings.Contains(body, `"lod"`) {
		t.Fatalf("all view still exposes a LOD field: %s", body)
	}
	if strings.Contains(strings.ToLower(body), "lift-off distance") {
		t.Fatalf("all view still describes the removed LOD feature: %s", body)
	}

	// The removed group must be rejected before any backend write.
	rec = env.post("profile/apply", map[string]any{
		"id": activeID(env), "acknowledge": true, "groups": []string{"lod"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("removed LOD group apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "invalid-groups" {
		t.Fatalf("removed LOD group error code = %q", got.Code)
	}
	if len(env.mock.Writes()) != 0 {
		t.Fatal("a LOD group request reached the backend")
	}
}

func TestAPIRequiresToken(t *testing.T) {
	env := newMockEnv(t)
	if rec := env.request(http.MethodGet, "state", nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("status without token = %d", rec.Code)
	}
	if rec := env.request(http.MethodGet, "state", nil, "wrong"); rec.Code != http.StatusForbidden {
		t.Fatalf("status with wrong token = %d", rec.Code)
	}
}

func TestApplyRequiresExplicitAcknowledgementAndActiveProfile(t *testing.T) {
	env := newMockEnv(t)
	id := activeID(env)
	rec := env.post("profile/apply", map[string]any{"id": id, "acknowledge": false, "groups": []string{"keys"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unacknowledged apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "not-acknowledged" {
		t.Fatalf("error code = %q", got.Code)
	}
	if len(env.mock.Writes()) != 0 {
		t.Fatal("unacknowledged write reached the backend")
	}
	second, err := env.st.Create("Second")
	if err != nil {
		t.Fatal(err)
	}
	rec = env.post("profile/apply", map[string]any{"id": second.ID, "acknowledge": true, "groups": []string{"keys"}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("inactive apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "not-active-profile" {
		t.Fatalf("error code = %q", got.Code)
	}
	if len(env.mock.Writes()) != 0 {
		t.Fatal("inactive profile reached the backend")
	}
}

func TestApplyUsesExplicitGroupsAndSkipsRecordedGroups(t *testing.T) {
	env := newMockEnv(t)
	id := activeID(env)
	rec := env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"keys"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("apply status = %d: %s", rec.Code, rec.Body.String())
	}
	res := decode[ApplyResult](t, rec)
	if res.Outcome != store.OutcomeMock || !res.Mock || res.State != OpMock {
		t.Fatalf("result = %+v", res)
	}
	if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupKeys {
		t.Fatalf("completed groups = %v", res.CompletedGroups)
	}
	if len(env.mock.Writes()) != 1 || env.mock.Writes()[0].Group != sm809pro.GroupKeys {
		t.Fatalf("backend writes = %+v", env.mock.Writes())
	}
	// Request keys and lighting. Keys is already recorded and must be skipped.
	rec = env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"keys", "light"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("second apply status = %d: %s", rec.Code, rec.Body.String())
	}
	res = decode[ApplyResult](t, rec)
	if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupLight || len(res.SkippedGroups) != 1 || res.SkippedGroups[0] != sm809pro.GroupKeys {
		t.Fatalf("second result = %+v", res)
	}
	writes := env.mock.Writes()
	if len(writes) != 2 || writes[1].Group != sm809pro.GroupLight {
		t.Fatalf("writes = %+v", writes)
	}
	// Repeating with no changes must not write at all.
	rec = env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"keys", "light"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("no-change apply status = %d: %s", rec.Code, rec.Body.String())
	}
	res = decode[ApplyResult](t, rec)
	if res.State != OpNoChanges || !strings.Contains(strings.ToLower(res.Message), "no configuration packet") {
		t.Fatalf("no-change result = %+v", res)
	}
	if len(env.mock.Writes()) != 2 {
		t.Fatalf("unchanged groups were rewritten: %+v", env.mock.Writes())
	}
	// Force explicitly rewrites.
	rec = env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"light"}, "force": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("forced apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if len(env.mock.Writes()) != 3 {
		t.Fatalf("force did not resend: %+v", env.mock.Writes())
	}
	state := decode[StateView](t, env.get("state"))
	if !state.Sync.HasRecord || len(state.Sync.Groups) == 0 {
		t.Fatalf("sync state = %+v", state.Sync)
	}
	for _, g := range state.Sync.Groups {
		if g.Key == sm809pro.GroupLight && !g.Matches {
			t.Fatalf("light group did not match after forced apply: %+v", g)
		}
	}
}

func TestAliasEndpointsUseTheirFeatureGroups(t *testing.T) {
	env := newMockEnv(t)
	id := activeID(env)
	rec := env.post("profile/apply-lighting", map[string]any{"id": id, "acknowledge": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("lighting alias status = %d: %s", rec.Code, rec.Body.String())
	}
	res := decode[ApplyResult](t, rec)
	if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupLight {
		t.Fatalf("completed = %v", res.CompletedGroups)
	}
	rec = env.post("profile/apply-polling", map[string]any{"id": id, "acknowledge": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("polling alias status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[ApplyResult](t, rec).CompletedGroups; len(got) != 1 || got[0] != sm809pro.GroupPoll {
		t.Fatalf("completed = %v", got)
	}
}

func TestInvalidApplyGroupsAndMockMemoryRead(t *testing.T) {
	env := newMockEnv(t)
	id := activeID(env)
	rec := env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"not-a-group"}})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid group status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "invalid-groups" {
		t.Fatalf("code = %q", got.Code)
	}
	rec = env.post("device/read-memory", map[string]any{})
	if rec.Code != http.StatusConflict {
		t.Fatalf("mock memory read status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "mock-mode" {
		t.Fatalf("code = %q", got.Code)
	}
}

func TestProfileSaveAndActivateNeverWriteDevice(t *testing.T) {
	env := newMockEnv(t)
	p := env.st.Snapshot().Profiles[0]
	p.Name = "Edited locally"
	rec := env.post("profile/save", map[string]any{"profile": p})
	if rec.Code != http.StatusOK {
		t.Fatalf("save status = %d: %s", rec.Code, rec.Body.String())
	}
	rec = env.post("profile/activate", map[string]any{"id": p.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("activate status = %d: %s", rec.Code, rec.Body.String())
	}
	if len(env.mock.Writes()) != 0 {
		t.Fatal("local profile save/activation wrote the device")
	}
}

func TestOSSettingsDisabledInMockMode(t *testing.T) {
	env := newMockEnv(t)
	rec := env.get("os-settings")
	if rec.Code != http.StatusOK {
		t.Fatalf("os-settings status = %d: %s", rec.Code, rec.Body.String())
	}
	info := decode[platform.KWinInfo](t, rec)
	if info.Available {
		t.Fatal("mock mode offered real KDE pointer settings")
	}
	if rec := env.post("os-settings", map[string]any{"pointerAcceleration": 0.5}); rec.Code != http.StatusConflict {
		t.Fatalf("mock pointer write status = %d", rec.Code)
	}
}

func TestWriteGateClosedWhenMouseOffline(t *testing.T) {
	stub := &stubBackend{state: "verified", status: validStatus(false)}
	env := newAppEnv(t, stub)
	env.stub = stub
	id := activeID(env)
	rec := env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"light"}})
	if rec.Code != http.StatusConflict {
		t.Fatalf("offline apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "write-gate-closed" {
		t.Fatalf("code = %q", got.Code)
	}
	if stub.applyCalls != 0 {
		t.Fatal("closed write gate reached backend")
	}
}

func TestPartialGroupFailureRecordsOnlyCompletedGroups(t *testing.T) {
	stub := &stubBackend{state: "verified", status: validStatus(true)}
	stub.applyResult = device.ApplyResult{CompletedGroups: []string{sm809pro.GroupKeys}, FailedGroup: sm809pro.GroupLight, Err: errors.New("no acknowledgement")}
	env := newAppEnv(t, stub)
	env.stub = stub
	id := activeID(env)
	rec := env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"keys", "light"}})
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("partial apply status = %d: %s", rec.Code, rec.Body.String())
	}
	gerr := decode[errorResponse](t, rec)
	if gerr.Code != "write-partial" {
		t.Fatalf("code = %q", gerr.Code)
	}
	if !strings.Contains(gerr.Error, "failed") {
		t.Fatalf("error message = %q", gerr.Error)
	}
	fp := env.manager.SelectedFingerprint()
	record, ok := env.journal.Lookup(fp)
	if !ok {
		t.Fatal("partial result did not record the completed group")
	}
	if _, ok := record.Groups[sm809pro.GroupKeys]; !ok {
		t.Fatal("completed keys group missing from journal")
	}
	if _, ok := record.Groups[sm809pro.GroupLight]; ok {
		t.Fatal("failed group was recorded as complete")
	}
}

func TestWirelessApplyReportsGroupsWithoutReceiverEvidence(t *testing.T) {
	stub := &stubBackend{state: "verified", status: validStatus(true), pid: 0x809F}
	env := newAppEnv(t, stub)
	env.stub = stub
	id := activeID(env)

	// Lighting is one of the groups captured on the 04f3:809f receiver.
	rec := env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"light"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("wireless lighting apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[ApplyResult](t, rec).UnverifiedGroups; len(got) != 0 {
		t.Fatalf("captured wireless lighting group reported unverified: %v", got)
	}
	// Button mapping is implemented through the shared encoder but has no
	// receiver capture. The acknowledgement must carry that narrower claim.
	rec = env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"keys"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("wireless keys apply status = %d: %s", rec.Code, rec.Body.String())
	}
	res := decode[ApplyResult](t, rec)
	if len(res.UnverifiedGroups) != 1 || res.UnverifiedGroups[0] != sm809pro.GroupKeys {
		t.Fatalf("wireless keys unverified groups = %v", res.UnverifiedGroups)
	}
	if !strings.Contains(res.Message, "shared 809x path") {
		t.Fatalf("wireless apply message does not narrow the claim: %q", res.Message)
	}
	if stub.applyCalls != 2 {
		t.Fatalf("wireless backend apply calls = %d, want 2", stub.applyCalls)
	}

	// The wired identity has direct hardware evidence for the same group.
	wired := newStubEnv(t)
	rec = wired.post("profile/apply", map[string]any{"id": activeID(wired), "acknowledge": true, "groups": []string{"keys"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("wired keys apply status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[ApplyResult](t, rec).UnverifiedGroups; len(got) != 0 {
		t.Fatalf("wired keys reported unverified: %v", got)
	}
}

func TestCapabilitiesSeparateWirelessCaptureFromHardwareVerification(t *testing.T) {
	find := func(feature string) Capability {
		t.Helper()
		for _, cap := range Capabilities() {
			if cap.Feature == feature {
				return cap
			}
		}
		t.Fatalf("capability %q is missing", feature)
		return Capability{}
	}
	receiver := find("2.4 GHz 04f3:809f")
	if !receiver.ProtocolIdentified || !receiver.Implemented || receiver.HardwareVerified ||
		receiver.Status != CapCapturedWireless {
		t.Fatalf("receiver capability = %+v", receiver)
	}
	shared := find("2.4 GHz shared groups without receiver capture")
	if shared.ProtocolIdentified || !shared.Implemented || shared.HardwareVerified ||
		shared.Status != CapUnverifiedPath {
		t.Fatalf("shared-group capability = %+v", shared)
	}
	for _, capability := range Capabilities() {
		if strings.Contains(strings.ToLower(capability.Feature), "lift-off") ||
			strings.Contains(strings.ToLower(capability.Feature), "lod") {
			t.Fatalf("removed LOD feature is still exposed as a capability: %+v", capability)
		}
	}
	reset := find("Factory reset (command 15)")
	if !reset.ProtocolIdentified || !reset.Implemented || !reset.GUI || reset.HardwareVerified {
		t.Fatalf("factory-reset capability = %+v", reset)
	}
	bt := find("Bluetooth 04f3:809d (not configurable)")
	if bt.Implemented || bt.HardwareVerified || bt.Status != CapUnsupported {
		t.Fatalf("Bluetooth capability = %+v", bt)
	}
}

func TestFactoryResetRequiresAcknowledgementAndClearsOnlyDeviceRecord(t *testing.T) {
	env := newMockEnv(t)
	id := activeID(env)

	rec := env.post("device/factory-reset", map[string]any{"acknowledge": false})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unacknowledged reset status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := decode[errorResponse](t, rec); got.Code != "not-acknowledged" {
		t.Fatalf("reset error code = %q", got.Code)
	}
	if len(env.mock.Writes()) != 0 {
		t.Fatal("unacknowledged reset reached the backend")
	}

	// Build an app-side record, then reset. The local profile must survive
	// while the per-device record is cleared.
	rec = env.post("profile/apply", map[string]any{"id": id, "acknowledge": true, "groups": []string{"keys"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("pre-reset apply status = %d: %s", rec.Code, rec.Body.String())
	}
	fp := env.manager.SelectedFingerprint()
	if _, ok := env.journal.Lookup(fp); !ok {
		t.Fatal("precondition: no journal record after apply")
	}
	beforeProfiles := len(env.st.Snapshot().Profiles)
	rec = env.post("device/factory-reset", map[string]any{"acknowledge": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("reset status = %d: %s", rec.Code, rec.Body.String())
	}
	res := decode[FactoryResetResult](t, rec)
	if res.Feature != "factory-reset" || res.State != OpMock || !res.Mock || !res.JournalCleared ||
		!res.LocalProfilesKept || !res.StatusRefreshed || res.Status == nil {
		t.Fatalf("reset result = %+v", res)
	}
	if _, ok := env.journal.Lookup(fp); ok {
		t.Fatal("factory reset left a stale app-side record")
	}
	if got := len(env.st.Snapshot().Profiles); got != beforeProfiles {
		t.Fatalf("local profiles changed by device reset: %d -> %d", beforeProfiles, got)
	}
	writes := env.mock.Writes()
	if len(writes) != 2 || writes[0].Group != sm809pro.GroupKeys ||
		writes[1].Group != sm809pro.GroupReset || writes[1].Packets != 1 {
		t.Fatalf("backend writes = %+v", writes)
	}
	state := decode[StateView](t, env.get("state"))
	if state.Sync.HasRecord {
		t.Fatalf("sync still reports a record after reset: %+v", state.Sync)
	}
}

func validStatus(link bool) sm809pro.Status {
	return sm809pro.Status{
		Valid: true, ReportID: 5, Link: link,
		DPILevel: 1, PollingCode: 1, PollingHz: 1000,
		Battery: 80, BatteryValid: true, Charge: 0,
		LightingMode: 2, MaxPollingCode: 1, MaxPollingHz: 1000,
		Sensor: 0x11, SensorName: "PAW3311", SensorKnown: true,
		Updated: time.Now().UTC(),
	}
}

// stubBackend is a deterministic non-mock backend for API gate and partial
// transfer tests. It never invents command acks on its own.
type stubBackend struct {
	mu          sync.Mutex
	state       string
	status      sm809pro.Status
	pid         uint16
	applyResult device.ApplyResult
	applyCalls  int
}

func (s *stubBackend) IsMock() bool { return false }

func (s *stubBackend) Scan() ([]device.RawDevice, error) {
	pid := s.pid
	if pid == 0 {
		pid = 0x809E
	}
	return []device.RawDevice{{HID: hidraw.Device{
		ID: "stub-0", Fingerprint: "stub-0", Bus: hidraw.BusUSB,
		VID: sm809pro.VendorID, PID: pid, Product: "SM809Pro (stub)",
		Manufacturer: "Elan Microelectronics Corp.",
	}}}, nil
}

func (s *stubBackend) Verify(ctx context.Context, d device.RawDevice) device.Verification {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	return device.Verification{
		Compatibility: device.Compatibility{State: s.state, Detail: "stub verification", ProtocolSupported: true, CheckedAt: time.Now().UTC()},
		Status:        &st,
	}
}

func (s *stubBackend) ReadStatus(ctx context.Context, d device.RawDevice) (sm809pro.Status, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status, nil, nil
}

func (s *stubBackend) ApplyGroups(ctx context.Context, d device.RawDevice, groups []device.CommandGroup) device.ApplyResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applyCalls++
	return s.applyResult
}

func (s *stubBackend) ReadMemory(ctx context.Context, d device.RawDevice) (*sm809pro.MouseMemory, error) {
	return nil, errors.New("not implemented in stub")
}
