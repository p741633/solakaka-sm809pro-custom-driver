package app

import (
	"time"

	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/platform"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
)

func sensorFromView(dev device.View) *sm809pro.SensorInfo {
	if dev.Status == nil || !dev.Status.Valid || !dev.Status.SensorKnown {
		return nil
	}
	si := sm809pro.SensorFor(dev.Status.Sensor)
	return &si
}

func supportedPollingRates(dev device.View) []int {
	maxRate := 1 // docs: logs the base 125..1000 range when no status is available
	if dev.Status != nil && dev.Status.Valid {
		maxRate = dev.Status.MaxPollingCode
	}
	return sm809pro.SupportedPollingRates(maxRate)
}

// stateView builds the pollable state. It performs no device I/O beyond what
// the device manager has already cached.
func (s *Server) stateView() StateView {
	dev := s.manager.View()
	snap := s.store.Snapshot()
	v := StateView{
		Version:           s.version,
		Platform:          s.system,
		Device:            dev,
		Udev:              platform.CheckUdev(),
		Capabilities:      Capabilities(),
		ReadbackSupported: dev.ReadbackSupported,
		Mock:              s.manager.IsMock(),
		Theme:             snap.Settings.Theme,
		GeneratedAt:       time.Now().UTC(),
		Sensor:            sensorFromView(dev),
		SupportedPolling:  supportedPollingRates(dev),
	}
	var active *store.Profile
	for i := range snap.Profiles {
		if snap.Profiles[i].ID == snap.Settings.ActiveProfile {
			p := snap.Profiles[i]
			active = &p
			break
		}
	}
	if active != nil {
		v.ActiveProfile = active.ID
		v.ActiveProfileName = active.Name
	}
	v.Sync = s.syncState(active, dev)
	return v
}

// syncState compares the active local profile with the app's own records of
// explicitly acknowledged group transfers or an explicit read from the mouse.
// It is never a live device read.
func (s *Server) syncState(active *store.Profile, dev device.View) SyncState {
	out := SyncState{Groups: []SyncGroup{}}
	if active == nil {
		out.Note = "No active local profile."
		return out
	}
	if dev.Selected == nil {
		out.Note = "No target device is selected; there is no app-side record to compare."
		return out
	}
	fp := dev.Selected.Fingerprint
	out.DeviceID = fp
	rec, has := s.journal.Lookup(fp)
	out.HasRecord = has
	sensor := 0
	if dev.Status != nil && dev.Status.Valid {
		sensor = dev.Status.Sensor
	}
	cfg := active.Config()
	for _, key := range sm809pro.AllGroups {
		g := SyncGroup{Key: key, Label: sm809pro.GroupLabels[key]}
		sig, err := sm809pro.GroupSignature(key, cfg, sensor)
		if err != nil {
			g.Note = err.Error()
		} else {
			g.Signature = sig
		}
		if has {
			if r, ok := rec.Groups[key]; ok {
				g.Recorded = true
				g.Source = r.Source
				g.RecordedAt = r.RecordedAt
				g.Matches = g.Signature != "" && g.Signature == r.Signature
			}
		}
		out.Groups = append(out.Groups, g)
	}
	switch {
	case !has:
		out.Note = "No acknowledged command groups have been recorded for this device. Apply writes are still explicit; nothing has been written automatically."
	case dev.Mock:
		out.Note = "Comparison uses the app's mock-mode records. Mock transfers are not hardware evidence."
	default:
		out.Note = "Comparison uses the app's records of firmware acknowledgements or an explicit read from the mouse. It is not a live device read."
	}
	return out
}

// allView builds the full initial browser state.
func (s *Server) allView() AllView {
	snap := s.store.Snapshot()
	backups, err := s.store.Backups()
	if err != nil {
		s.log.Warn("cannot list backups", "error", err)
	}
	state := s.stateView()
	sensorID := 0x11
	if state.Sensor != nil {
		sensorID = state.Sensor.ID
	}
	return AllView{
		Version:         s.version,
		State:           state,
		Profiles:        snap.Profiles,
		ActiveProfile:   snap.Settings.ActiveProfile,
		DefaultButtons:  sm809pro.DefaultButtons(),
		Actions:         sm809pro.ActionGroups(),
		Backups:         backups,
		PhysicalButtons: sm809pro.PhysicalButtons(),

		PerformanceDefaults: sm809pro.DefaultPerformanceConfig(sensorID),
		LightingDefaults:    sm809pro.DefaultLightingConfig(),
		PollingRates:        state.SupportedPolling,
		SleepOptions:        sm809pro.SupportedSleepMinutes(),
		LightingModes:       sm809pro.LightingModeList(),
		KeyboardUsages:      sm809pro.KeyboardUsages(),
		GroupLabels:         sm809pro.GroupLabels,
		MacroLimits: MacroLimits{
			MaxActions: sm809pro.MacroMaxActions,
			MaxData:    sm809pro.MacroMaxData,
			MaxDelayMs: sm809pro.MaxDelayMs,
			MaxPackets: 15,
		},
	}
}
