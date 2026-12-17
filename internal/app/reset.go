package app

import (
	"errors"
	"fmt"
	"net/http"

	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
)

// factoryResetRequest mirrors the explicit acknowledgement required by the
// normal apply endpoint. A reset is destructive, so it is never implicit.
type factoryResetRequest struct {
	Acknowledge bool `json:"acknowledge"`
}

// factoryReset sends the one command-15 packet captured in USBPcap 01 and 66.
// The vendor application writes no additional initialization command and the
// next input-report-4 status shows the factory defaults. Local profiles are
// host data and are left untouched; the app's per-device record is cleared
// because every previously acknowledged group may no longer describe the
// mouse.
func (s *Server) factoryReset(r *http.Request) (any, error) {
	var req factoryResetRequest
	if err := decodeJSON(r, &req); err != nil {
		return nil, err
	}
	if !req.Acknowledge {
		return nil, newStatusError(http.StatusBadRequest, "not-acknowledged",
			errors.New("the factory reset was not confirmed; no packet was sent"))
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	dev := s.manager.View()
	if dev.Selected == nil {
		return nil, newStatusError(http.StatusConflict, "no-selected-device",
			errors.New("select a mouse first; no packet was sent"))
	}
	if dev.WriteGate != "ready" && dev.WriteGate != "mock" {
		return nil, newStatusError(http.StatusConflict, "write-gate-closed",
			fmt.Errorf("write gate is closed (%s): %s", dev.WriteGate, dev.WriteGateDetail))
	}
	if dev.Selected.Mode == string(sm809pro.ModeBluetooth) {
		return nil, newStatusError(http.StatusConflict, "write-gate-closed",
			errors.New("configuration over Bluetooth is out of scope; use wired USB or the 2.4 GHz receiver"))
	}
	fp := dev.Selected.Fingerprint

	// Keep the same pre-write safety net as the normal apply path. The local
	// profiles are not altered by a mouse reset, but their backup makes the
	// operation recoverable and the journal backup preserves the old record.
	if _, err := s.store.Backup("pre-factory-reset"); err != nil {
		return nil, newStatusError(http.StatusInternalServerError, "backup-failed",
			fmt.Errorf("could not back up local profiles before reset: %w", err))
	}
	if _, err := s.journal.Backup(s.paths.BackupDir, "pre-factory-reset"); err != nil {
		return nil, newStatusError(http.StatusInternalServerError, "backup-failed",
			fmt.Errorf("could not back up the app-side write record before reset: %w", err))
	}

	first, err := s.store.ReserveSequences(1)
	if err != nil {
		return nil, newStatusError(http.StatusInternalServerError, "sequence-reserve-failed", err)
	}
	next := first
	seq := func() byte {
		v := next
		next = sm809pro.NextAfter(next)
		return byte(v)
	}
	sensor := 0
	if dev.Status != nil && dev.Status.Valid {
		sensor = dev.Status.Sensor
	}
	pkts, err := sm809pro.BuildGroup(sm809pro.GroupReset, sm809pro.DefaultProfileConfig(sensor), sensor, seq)
	if err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-config", err)
	}
	if len(pkts) != 1 {
		return nil, newStatusError(http.StatusInternalServerError, "nothing-to-send",
			fmt.Errorf("the factory-reset group built %d packets, want 1; no packet was sent", len(pkts)))
	}

	meta, _, applyErr := s.manager.ApplyGroups(r.Context(), []device.CommandGroup{
		{Key: sm809pro.GroupReset, Packets: pkts},
	})
	mock := s.manager.IsMock()

	// Once the command has been attempted, the old app-side record may be
	// stale even when the acknowledgement failed. Clear it instead of
	// presenting an old "matches" state.
	cleared := false
	if meta.DeviceID != "" {
		if cerr := s.journal.Clear(meta.DeviceID); cerr != nil {
			s.log.Error("factory reset attempted but the app-side record could not be cleared", "error", cerr)
		} else {
			cleared = true
		}
	} else {
		meta.DeviceID = fp
	}

	if applyErr != nil {
		status := writeErrStatus(applyErr, false)
		s.notifyWriteFailure(applyErr, mock)
		msg := fmt.Sprintf("Factory reset was not confirmed: %v. The mouse may or may not have restored its factory defaults. The application cleared its per-device record and does not assume the previous configuration is still stored.", applyErr)
		return nil, newStatusError(status.code, status.id, errors.New(msg))
	}

	// Refresh the status that the UI displays. A failure here does not make
	// the acknowledged reset a failure; it only leaves the next push report.
	statusRefreshed := false
	var after *sm809pro.Status
	if st, _, serr := s.manager.ReadStatus(r.Context()); serr == nil {
		statusRefreshed = true
		after = &st
	} else if !mock {
		s.log.Warn("factory reset acknowledged but the status refresh failed", "error", serr)
	}

	outcome := store.OutcomeAcknowledged
	state := OpAcknowledged
	message := "Firmware acknowledged the factory-reset command (one command-15 packet). The mouse is treated as restored to its factory configuration. The application cleared its per-device record; local profiles were not changed. On wired USB, use Read settings from mouse to load and confirm the restored configuration."
	if mock {
		outcome = store.OutcomeMock
		state = OpMock
		message = "Demo: simulated a factory-reset transfer. No HID hardware was addressed and no memory contents were changed."
	}
	return FactoryResetResult{
		Feature: "factory-reset", Outcome: outcome, State: state, Message: message,
		DeviceID: meta.DeviceID, Mock: mock, JournalCleared: cleared,
		LocalProfilesKept: true, StatusRefreshed: statusRefreshed, Status: after,
	}, nil
}
