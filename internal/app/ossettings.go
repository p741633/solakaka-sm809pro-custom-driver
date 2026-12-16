package app

import (
	"errors"
	"fmt"
	"net/http"

	"solakaka-sm809pro/internal/platform"
)

// kwinTarget returns the selected device's USB/HID identity. KWin must be
// asked about that exact pointer; the app never guesses among several mice.
func (s *Server) kwinTarget() (uint16, uint16, error) {
	dev := s.manager.View()
	if dev.Selected == nil {
		return 0, 0, errors.New("no target mouse is selected")
	}
	return dev.Selected.VID, dev.Selected.PID, nil
}

// readOSSettings returns KDE/KWin host settings for the selected pointer.
// These are deliberately separate from the mouse firmware capability matrix.
func (s *Server) readOSSettings(r *http.Request) (any, error) {
	if s.manager.IsMock() {
		return platform.KWinInfo{
			Available: false,
			Reason:    "mock mode is active; OS pointer settings are disabled so a simulated device cannot change the real desktop",
			Note:      "OS settings are a KDE/KWin host feature, not mouse firmware.",
		}, nil
	}
	vid, pid, err := s.kwinTarget()
	if err != nil {
		return platform.KWinInfo{
			Available: false,
			Reason:    err.Error(),
			Note:      "Select a connected SM809 Pro first. OS settings are a KDE/KWin host feature, not mouse firmware.",
		}, nil
	}
	info, err := s.kwin.Read(r.Context(), vid, pid)
	if err != nil {
		return nil, newStatusError(http.StatusBadGateway, "os-settings-unavailable", err)
	}
	return info, nil
}

// applyOSSettings validates and writes KDE/KWin settings. Every changed
// property is read back by the KWin integration before success is reported.
func (s *Server) applyOSSettings(r *http.Request) (any, error) {
	var change platform.KWinChange
	if err := decodeJSON(r, &change); err != nil {
		return nil, err
	}
	if err := change.Validate(); err != nil {
		return nil, newStatusError(http.StatusBadRequest, "invalid-os-setting", err)
	}
	if s.manager.IsMock() {
		return nil, newStatusError(http.StatusConflict, "mock-mode", errors.New("mock mode is active; no real desktop setting was changed"))
	}
	vid, pid, err := s.kwinTarget()
	if err != nil {
		return nil, newStatusError(http.StatusConflict, "no-selected-device", err)
	}
	after, applied, err := s.kwin.Apply(r.Context(), vid, pid, change)
	if err != nil {
		s.log.Warn("KDE OS setting change failed", "appliedBeforeFailure", applied, "error", err)
		return nil, newStatusError(http.StatusBadGateway, "os-settings-failed",
			fmt.Errorf("%v (properties changed before the failure: %v)", err, applied))
	}
	state := OpSuccess
	message := "KDE/KWin settings applied and read back. These are host pointer settings, not mouse firmware."
	if len(applied) == 0 {
		state = OpIdle
		message = "No OS setting changed: the requested values already matched. These are host pointer settings, not mouse firmware."
	}
	s.log.Info("KDE OS settings applied", "state", state, "applied", applied)
	return map[string]any{
		"state":    state,
		"message":  message,
		"applied":  applied,
		"settings": after,
	}, nil
}
