package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/platform"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
)

// applyRequest is the explicit write action. Groups are required for the
// generic endpoint; the legacy page-specific endpoints fill them in.
type applyRequest struct {
	ID          string   `json:"id"`
	Acknowledge bool     `json:"acknowledge"`
	Groups      []string `json:"groups"`
	Force       bool     `json:"force"`
}

func (s *Server) apply(r *http.Request) (any, error) {
	return s.applyWithGroups(r, nil)
}

func (s *Server) applyWithGroups(r *http.Request, forcedGroups []string) (any, error) {
	var req applyRequest
	if err := decodeJSON(r, &req); err != nil {
		return nil, err
	}
	if !req.Acknowledge {
		return nil, newStatusError(http.StatusBadRequest, "not-acknowledged",
			errors.New("the write was not confirmed; no packet was sent"))
	}
	if len(forcedGroups) > 0 {
		req.Groups = forcedGroups
	}
	if len(req.Groups) == 0 {
		// Preserve the original API's default: "profile/apply" without groups
		// meant the button mapping.
		req.Groups = []string{sm809pro.GroupKeys}
	}
	groups, err := sm809pro.NormaliseGroups(req.Groups)
	if err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-groups", err)
	}

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	snap := s.store.Snapshot()
	if snap.Settings.ActiveProfile != req.ID {
		return nil, newStatusError(http.StatusConflict, "not-active-profile",
			errors.New("activate the profile first; only the active profile can be written"))
	}
	profile, ok := s.store.Profile(req.ID)
	if !ok {
		return nil, store.ErrNotFound
	}
	cfg := profile.Config()
	if err := sm809pro.ValidateLocal(cfg); err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-config", err)
	}

	dev := s.manager.View()
	if dev.Selected == nil {
		return nil, newStatusError(http.StatusConflict, "no-selected-device", errors.New("select a mouse first; no packet was sent"))
	}
	if dev.WriteGate != "ready" && dev.WriteGate != "mock" {
		return nil, newStatusError(http.StatusConflict, "write-gate-closed",
			fmt.Errorf("write gate is closed (%s): %s", dev.WriteGate, dev.WriteGateDetail))
	}
	sensor, maxPolling := 0, 0
	if dev.Status != nil && dev.Status.Valid {
		sensor = dev.Status.Sensor
		maxPolling = dev.Status.MaxPollingCode
	}
	if err := validateGroupsForApply(cfg, groups, sensor, maxPolling); err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-config", err)
	}

	fp := dev.Selected.Fingerprint
	sigs := make(map[string]string, len(groups))
	var toSend, skipped []string
	rec, hasRec := s.journal.Lookup(fp)
	for _, k := range groups {
		sig, err := sm809pro.GroupSignature(k, cfg, sensor)
		if err != nil {
			return nil, newStatusError(http.StatusBadRequest, "invalid-config", err)
		}
		sigs[k] = sig
		if !req.Force && hasRec && rec.Groups[k].Signature == sig {
			skipped = append(skipped, k)
			continue
		}
		toSend = append(toSend, k)
	}
	if len(toSend) == 0 {
		source := "the app's acknowledged/read-back record"
		return ApplyResult{
			Feature: "profile", Outcome: "no-changes", State: OpNoChanges,
			Message: "No configuration packet was written: every requested group already matches " + source +
				". The app-side record is not a live device read. Use Force write to rewrite the mouse anyway.",
			ProfileID: profile.ID, ProfileName: profile.Name, DeviceID: fp,
			SkippedGroups: skipped, Mock: s.manager.IsMock(), CompletedAt: time.Now().UTC(),
		}, nil
	}
	unverified := unverifiedGroupsForMode(dev.Selected.Mode, toSend)

	// Local backups are made before any device I/O. The mouse has no general
	// "restore" operation, so these are the only recoverable pre-write state.
	if _, err := s.store.Backup("pre-device-write"); err != nil {
		return nil, newStatusError(http.StatusInternalServerError, "backup-failed",
			fmt.Errorf("could not back up local profiles before write: %w", err))
	}
	if _, err := s.journal.Backup(s.paths.BackupDir, "pre-device-write"); err != nil {
		return nil, newStatusError(http.StatusInternalServerError, "backup-failed",
			fmt.Errorf("could not back up the app-side write record before write: %w", err))
	}

	total, err := sm809pro.CountPackets(toSend, cfg, sensor)
	if err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-config", err)
	}
	if total <= 0 {
		return nil, newStatusError(http.StatusBadRequest, "nothing-to-send", errors.New("the selected groups produced no packets"))
	}
	first, err := s.store.ReserveSequences(total)
	if err != nil {
		return nil, newStatusError(http.StatusInternalServerError, "sequence-reserve-failed", err)
	}
	next := first
	seq := func() byte {
		v := next
		next = sm809pro.NextAfter(next)
		return byte(v)
	}
	built, err := sm809pro.BuildGroups(toSend, cfg, sensor, seq)
	if err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-config", err)
	}
	actual := 0
	cmdGroups := make([]device.CommandGroup, 0, len(built))
	for _, g := range built {
		actual += len(g.Packets)
		cmdGroups = append(cmdGroups, device.CommandGroup{Key: g.Key, Packets: g.Packets})
	}
	if actual != total {
		return nil, newStatusError(http.StatusInternalServerError, "sequence-mismatch",
			fmt.Errorf("internal sequence count mismatch: reserved %d, built %d; no packet was sent", total, actual))
	}

	meta, res, applyErr := s.manager.ApplyGroups(r.Context(), cmdGroups)
	mock := s.manager.IsMock()
	source := store.OutcomeAcknowledged
	if mock {
		source = store.OutcomeMock
	}

	// Persist only groups whose every packet was acknowledged. A failed group
	// keeps its previous record and its device state must be treated as
	// unknown.
	recordSaved := false
	if len(res.CompletedGroups) > 0 {
		completedSigs := map[string]string{}
		for _, k := range res.CompletedGroups {
			if sig, ok := sigs[k]; ok {
				completedSigs[k] = sig
			}
		}
		if len(completedSigs) > 0 {
			if err := s.journal.Merge(meta.DeviceID, profile.ID, profile.Name, source, completedSigs); err != nil {
				s.log.Error("device transfer succeeded but the app-side command record could not be saved", "error", err)
			} else {
				recordSaved = true
			}
		}
	}

	if applyErr != nil {
		message := buildPartialMessage(meta, res, toSend, applyErr)
		s.notifyWriteFailure(applyErr, mock)
		status := writeErrStatus(applyErr, len(res.CompletedGroups) > 0)
		return nil, newStatusError(status.code, status.id, errors.New(message))
	}

	completed := append([]string(nil), res.CompletedGroups...)
	if len(completed) == 0 {
		completed = append(completed, toSend...)
	}
	state := OpAcknowledged
	outcome := source
	message := fmt.Sprintf("Firmware acknowledged %d command group(s)%s. The app recorded those groups. Flash persistence and the physical effect were not independently verified.",
		len(completed), groupListSuffix(completed))
	if mock {
		state = OpMock
		message = fmt.Sprintf("Demo: simulated %d command group(s)%s. No HID hardware was addressed.", len(completed), groupListSuffix(completed))
	}
	if !recordSaved {
		message += " The app could not save its own command record; do not rely on the displayed sync state."
	}
	if len(skipped) > 0 {
		message += " Skipped as unchanged: " + groupList(skipped) + "."
	}
	if len(unverified) > 0 {
		message += " Sent through the shared 809x path without direct evidence on this connection: " +
			groupList(unverified) + "."
	}
	if !mock {
		go func() {
			if err := platform.Notify("SOLAKAKA SM809 Pro",
				fmt.Sprintf("Firmware acknowledged %d configuration group(s). Flash persistence was not independently verified.", len(completed)),
				false); err != nil {
				s.log.Warn("desktop notification failed", "error", err)
			}
		}()
	}
	return ApplyResult{
		Feature: "profile", Outcome: outcome, State: state, Message: message,
		ProfileID: profile.ID, ProfileName: profile.Name, DeviceID: meta.DeviceID,
		CompletedGroups: completed, SkippedGroups: skipped,
		UnverifiedGroups: unverified,
		RecordSaved:      recordSaved, Mock: mock, CompletedAt: time.Now().UTC(),
	}, nil
}

// unverifiedGroupsForMode returns the selected groups that lack direct
// capture or hardware evidence on the connection mode. The groups are still
// sent through the shared 809x encoder; this list only narrows the claim
// attached to the acknowledgement.
func unverifiedGroupsForMode(mode string, groups []string) []string {
	verified := make(map[string]bool)
	for _, key := range sm809pro.VerifiedGroupsForMode(sm809pro.Mode(mode)) {
		verified[key] = true
	}
	var out []string
	for _, key := range groups {
		if !verified[key] {
			out = append(out, key)
		}
	}
	return out
}

// validateGroupsForApply checks only the constraints relevant to the groups
// being written. Local profile validation is still run as a baseline.
func validateGroupsForApply(cfg sm809pro.ProfileConfig, groups []string, sensor, maxPollingCode int) error {
	if err := sm809pro.ValidateLocal(cfg); err != nil {
		return err
	}
	for _, g := range groups {
		switch g {
		case sm809pro.GroupDPI:
			si, ok := sm809pro.Sensors[sensor]
			if !ok {
				return fmt.Errorf("sensor type 0x%02x is not known; DPI cannot be encoded safely", sensor)
			}
			for i := 0; i < cfg.Performance.DPI.StageCount; i++ {
				v := cfg.Performance.DPI.Stages[i]
				if v < si.Step*2 || v > si.MaxDPI || v%si.Step != 0 {
					return fmt.Errorf("DPI stage %d: %d is not valid for %s (allowed %d..%d in steps of %d)",
						i+1, v, si.Name, si.Step*2, si.MaxDPI, si.Step)
				}
			}
		case sm809pro.GroupPoll:
			allowed := sm809pro.SupportedPollingRates(maxPollingCode)
			found := false
			for _, hz := range allowed {
				if hz == cfg.Performance.PollingRateHz {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("polling rate %d Hz is not reported as supported on this connection", cfg.Performance.PollingRateHz)
			}
		}
	}
	return nil
}

func groupList(keys []string) string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if l := sm809pro.GroupLabels[k]; l != "" {
			out = append(out, l)
		} else {
			out = append(out, k)
		}
	}
	return strings.Join(out, ", ")
}

func groupListSuffix(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return ": " + groupList(keys)
}

func buildPartialMessage(meta device.WriteRecordMeta, res device.ApplyResult, requested []string, err error) string {
	var b strings.Builder
	if len(res.CompletedGroups) > 0 {
		fmt.Fprintf(&b, "Firmware acknowledged %s, but the next step failed", groupList(res.CompletedGroups))
	} else {
		b.WriteString("No command group was acknowledged")
	}
	if res.FailedGroup != "" {
		fmt.Fprintf(&b, " while writing %s", sm809pro.GroupLabels[res.FailedGroup])
	}
	fmt.Fprintf(&b, ": %v. The state of the failed group is unknown. Reconnect the mouse and apply the remaining groups again; the app recorded only the completed groups.", err)
	return b.String()
}

type writeStatus struct {
	code int
	id   string
}

func writeErrStatus(err error, partial bool) writeStatus {
	if partial {
		return writeStatus{http.StatusBadGateway, "write-partial"}
	}
	switch {
	case errors.Is(err, hidraw.ErrPermission):
		return writeStatus{http.StatusForbidden, "permission-denied"}
	case errors.Is(err, hidraw.ErrDisconnected), errors.Is(err, hidraw.ErrNotFound):
		return writeStatus{http.StatusConflict, "device-disconnected"}
	case errors.Is(err, hidraw.ErrBusy):
		return writeStatus{http.StatusConflict, "interface-busy"}
	case errors.Is(err, sm809pro.ErrNoAck):
		return writeStatus{http.StatusBadGateway, "not-acknowledged"}
	default:
		return writeStatus{http.StatusBadGateway, "write-not-sent"}
	}
}

func (s *Server) notifyWriteFailure(err error, mock bool) {
	if mock {
		return
	}
	body := "The configuration was not fully acknowledged by the mouse. Reconnect it and review the state before retrying."
	if errors.Is(err, sm809pro.ErrNoAck) {
		body = "The mouse did not acknowledge a command. The failed group's state is unknown."
	}
	go func() {
		if nerr := platform.Notify("SOLAKAKA SM809 Pro", body, true); nerr != nil {
			s.log.Warn("desktop notification failed", "error", nerr)
		}
	}()
}
