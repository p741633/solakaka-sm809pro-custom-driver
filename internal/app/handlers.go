package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
)

func (s *Server) dispatch(r *http.Request, path string) (any, error) {
	switch path {
	case "all":
		if err := method(r, "GET"); err != nil {
			return nil, err
		}
		return s.allView(), nil
	case "state":
		if err := method(r, "GET"); err != nil {
			return nil, err
		}
		return s.stateView(), nil
	case "diagnostics":
		if err := method(r, "GET"); err != nil {
			return nil, err
		}
		return s.diagnostics(), nil
	case "device/select":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.ID) == "" {
			return nil, fmt.Errorf("device id is required")
		}
		if err := s.manager.Select(r.Context(), req.ID); err != nil {
			return nil, newStatusError(http.StatusConflict, "device-not-present", err)
		}
		if err := s.store.SetSelectedDevice(req.ID); err != nil {
			s.log.Warn("cannot persist selected device", "error", err)
		}
		return s.stateView(), nil
	case "device/rescan":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		if err := s.manager.Rescan(r.Context()); err != nil {
			return nil, newStatusError(http.StatusInternalServerError, "scan-failed", err)
		}
		return s.stateView(), nil
	case "device/verify":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		if _, err := s.manager.VerifySelected(r.Context()); err != nil {
			return nil, newStatusError(http.StatusConflict, "no-selected-device", err)
		}
		return s.stateView(), nil
	case "device/read-status":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.readStatus(r)
	case "device/read-memory":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.readMemory(r)
	case "device/factory-reset":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.factoryReset(r)
	case "os-settings":
		switch r.Method {
		case http.MethodGet:
			return s.readOSSettings(r)
		case http.MethodPost:
			return s.applyOSSettings(r)
		default:
			return nil, newStatusError(http.StatusMethodNotAllowed, "method-not-allowed", fmt.Errorf("GET or POST required"))
		}
	case "profile/create":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		p, err := s.store.Create(req.Name)
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": p}, nil
	case "profile/save":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			Profile store.Profile `json:"profile"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		p, err := s.store.SaveProfile(req.Profile)
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": p}, nil
	case "profile/rename":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		p, err := s.store.Rename(req.ID, req.Name)
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": p}, nil
	case "profile/duplicate":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		p, err := s.store.Duplicate(req.ID, req.Name)
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": p}, nil
	case "profile/delete":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		if err := s.store.Delete(req.ID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "profile/reset":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		p, err := s.store.Reset(req.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": p}, nil
	case "profile/activate":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		if err := s.store.SetActive(req.ID); err != nil {
			return nil, err
		}
		return s.stateView(), nil
	case "profile/export":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			ID string `json:"id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		exp, err := s.store.Export(req.ID)
		if err != nil {
			return nil, err
		}
		raw, err := json.MarshalIndent(exp, "", "  ")
		if err != nil {
			return nil, err
		}
		raw = append(raw, '\n')
		return map[string]any{
			"filename": safeFilename(exp.Profile.Name) + ".sm809pro-profile.json",
			"content":  string(raw),
		}, nil
	case "profile/import":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			Text string `json:"text"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.Text) == "" {
			return nil, fmt.Errorf("empty import")
		}
		p, err := s.store.Import([]byte(req.Text))
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": p}, nil
	case "backups/restore":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		if _, err := s.store.RestoreBackup(req.Name); err != nil {
			return nil, err
		}
		return s.stateView(), nil
	case "profile/apply":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.apply(r)
	case "profile/apply-polling":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.applyWithGroups(r, []string{sm809pro.GroupPoll})
	case "profile/apply-dpi":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.applyWithGroups(r, []string{sm809pro.GroupDPI, sm809pro.GroupDPIColor})
	case "profile/apply-lighting":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		return s.applyWithGroups(r, []string{sm809pro.GroupLight})
	case "settings/theme":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			Theme string `json:"theme"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		if err := s.store.SetTheme(req.Theme); err != nil {
			return nil, err
		}
		return s.stateView(), nil
	case "client-error":
		if err := method(r, "POST"); err != nil {
			return nil, err
		}
		var req struct {
			Message string `json:"message"`
			Where   string `json:"where"`
		}
		if err := decodeJSON(r, &req); err != nil {
			return nil, err
		}
		msg := req.Message
		if len(msg) > 4000 {
			msg = msg[:4000]
		}
		s.log.Error("web UI error", "where", req.Where, "message", msg)
		return map[string]any{"ok": true}, nil
	default:
		return nil, newStatusError(404, "not-found", fmt.Errorf("unknown API path %q", path))
	}
}

func method(r *http.Request, want string) error {
	if r.Method != want {
		return newStatusError(405, "method-not-allowed", fmt.Errorf("%s required", want))
	}
	return nil
}

// readStatus performs an explicit read-only status acquisition (input report
// 4, with feature report 5 only as a validated fallback) and returns the raw
// bytes as evidence. It never opens a write path.
func (s *Server) readStatus(r *http.Request) (any, error) {
	dev := s.manager.View()
	if dev.Selected == nil {
		return nil, newStatusError(http.StatusConflict, "no-selected-device", errors.New("select a mouse first"))
	}
	status, raw, err := s.manager.ReadStatus(r.Context())
	if err != nil {
		return nil, newStatusError(http.StatusConflict, "status-read-failed", err)
	}
	return map[string]any{
		"deviceId": dev.Selected.Fingerprint,
		"mode":     dev.Selected.Mode,
		"reportId": status.ReportID,
		"length":   len(raw),
		"rawHex":   hex.EncodeToString(raw),
		"status":   status,
		"mock":     s.manager.IsMock(),
		"readAt":   time.Now().UTC(),
		"readOnly": true,
	}, nil
}

// readMemory performs the explicit read-only wired IAP settings read, decodes
// the result into a new local profile, and records the signatures as read from
// the mouse. It never activates the profile automatically.
func (s *Server) readMemory(r *http.Request) (any, error) {
	dev := s.manager.View()
	if dev.Selected == nil {
		return nil, newStatusError(http.StatusConflict, "no-selected-device", errors.New("select a mouse first"))
	}
	if s.manager.IsMock() {
		return nil, newStatusError(http.StatusConflict, "mock-mode", errors.New("mock mode does not invent memory contents"))
	}
	if dev.Selected.Mode != string(sm809pro.ModeWired) {
		why := "The 0xBF IAP read channel is available on the wired interface only."
		for _, mc := range dev.ModeCapabilities {
			if mc.Mode == dev.Selected.Mode && mc.MemoryReadWhy != "" {
				why = mc.MemoryReadWhy
			}
		}
		return nil, newStatusError(http.StatusConflict, "wired-required", errors.New(why))
	}
	if !dev.ReadbackSupported {
		return nil, newStatusError(http.StatusConflict, "readback-unavailable", errors.New("the IAP feature report 0xBF is not present on this device"))
	}
	if dev.Compatibility.State != "verified" {
		return nil, newStatusError(http.StatusConflict, "write-gate-closed", fmt.Errorf("the compatibility gate is not open (%s)", dev.Compatibility.State))
	}
	if dev.Status == nil || !dev.Status.Valid || !dev.Status.SensorKnown {
		return nil, newStatusError(http.StatusConflict, "status-pending", errors.New("a valid status report with a known sensor is required before reading the memory"))
	}
	mem, err := s.manager.ReadMemory(r.Context())
	if err != nil {
		return nil, newStatusError(http.StatusConflict, "memory-read-failed", err)
	}
	sensor := dev.Status.Sensor
	decoded, err := sm809pro.DecodeMouse(*mem, sensor)
	if err != nil {
		return nil, newStatusError(http.StatusUnprocessableEntity, "memory-decode-failed", err)
	}
	if err := sm809pro.ValidateLocal(decoded.Config); err != nil {
		return nil, newStatusError(http.StatusUnprocessableEntity, "memory-decode-failed",
			fmt.Errorf("the mouse memory decodes, but this app will not import it because it violates its safety validation: %w", err))
	}
	p, err := s.store.ImportProfile(store.Profile{
		Name: "From mouse", Buttons: decoded.Config.Buttons, Macros: decoded.Config.Macros,
		Performance: decoded.Config.Performance, Lighting: decoded.Config.Lighting,
	})
	if err != nil {
		return nil, newStatusError(http.StatusUnprocessableEntity, "profile-import-failed", err)
	}

	// The flash read is stronger evidence than an acknowledgement, so record
	// the group signatures with the read-back source for this device.
	sigs := map[string]string{}
	recorded := []string{}
	for _, k := range sm809pro.AllGroups {
		sig, err := sm809pro.GroupSignature(k, decoded.Config, sensor)
		if err != nil {
			continue
		}
		sigs[k] = sig
		recorded = append(recorded, k)
	}
	recordSaved := false
	if len(sigs) > 0 {
		if err := s.journal.Merge(dev.Selected.Fingerprint, p.ID, p.Name, store.OutcomeReadBack, sigs); err != nil {
			s.log.Error("memory read decoded but the app-side record could not be saved", "error", err)
		} else {
			recordSaved = true
		}
	}
	return map[string]any{
		"profile":        p,
		"macros":         len(decoded.Config.Macros),
		"debounce":       decoded.Debounce,
		"zones":          decoded.Zones,
		"zonesFirmware":  decoded.ZonesFW,
		"sensor":         sensor,
		"recordedGroups": recorded,
		"recordSaved":    recordSaved,
		"message":        "Read-only flash read completed and decoded into a new local profile. Nothing was activated or written to the mouse.",
	}, nil
}

func safeFilename(name string) string {
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	if out == "" {
		out = "profile"
	}
	if len(out) > 60 {
		out = out[:60]
	}
	return out
}
