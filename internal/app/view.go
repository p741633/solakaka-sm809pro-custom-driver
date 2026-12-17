package app

import (
	"time"

	"solakaka-sm809pro/internal/device"
	"solakaka-sm809pro/internal/platform"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/store"
)

// SyncGroup compares the active local profile with this app's own record of a
// group that was explicitly acknowledged by the firmware or read from the
// mouse. It is never a live device read.
type SyncGroup struct {
	Key        string    `json:"key"`
	Label      string    `json:"label"`
	Signature  string    `json:"signature,omitempty"`
	Recorded   bool      `json:"recorded"`
	Matches    bool      `json:"matches"`
	Source     string    `json:"source,omitempty"`
	RecordedAt time.Time `json:"recordedAt,omitempty"`
	Note       string    `json:"note,omitempty"`
}

// SyncState is the app-side, per-command-group comparison.
type SyncState struct {
	DeviceID  string      `json:"deviceId,omitempty"`
	HasRecord bool        `json:"hasRecord"`
	Groups    []SyncGroup `json:"groups"`
	Note      string      `json:"note"`
}

// StateView is the pollable application state.
type StateView struct {
	Version           string               `json:"version"`
	Platform          platform.SystemInfo  `json:"platform"`
	Device            device.View          `json:"device"`
	Udev              platform.UdevStatus  `json:"udev"`
	Capabilities      []Capability         `json:"capabilities"`
	ActiveProfile     string               `json:"activeProfile"`
	ActiveProfileName string               `json:"activeProfileName"`
	Theme             string               `json:"theme"`
	ReadbackSupported bool                 `json:"readbackSupported"`
	Mock              bool                 `json:"mock"`
	GeneratedAt       time.Time            `json:"generatedAt"`
	Sync              SyncState            `json:"sync"`
	Sensor            *sm809pro.SensorInfo `json:"sensor,omitempty"`
	SupportedPolling  []int                `json:"supportedPollingRates"`
}

// MacroLimits is the firmware's macro capacity exposed to the editor.
type MacroLimits struct {
	MaxActions int `json:"maxActions"`
	MaxData    int `json:"maxDataBytes"`
	MaxDelayMs int `json:"maxDelayMs"`
	MaxPackets int `json:"maxPackets"`
}

// AllView is returned by /api/all and contains everything the initial UI
// needs, including profiles, the action catalog and sensor defaults.
type AllView struct {
	Version         string                               `json:"version"`
	State           StateView                            `json:"state"`
	Profiles        []store.Profile                      `json:"profiles"`
	ActiveProfile   string                               `json:"activeProfile"`
	DefaultButtons  [sm809pro.NumButtons]sm809pro.Button `json:"defaultButtons"`
	Actions         []sm809pro.ActionGroup               `json:"actions"`
	Backups         []store.BackupInfo                   `json:"backups"`
	PhysicalButtons []sm809pro.PhysicalButton            `json:"physicalButtons"`

	PerformanceDefaults sm809pro.PerformanceConfig        `json:"performanceDefaults"`
	LightingDefaults    sm809pro.LightingConfig           `json:"lightingDefaults"`
	PollingRates        []int                             `json:"pollingRates"`
	LODValues           []int                             `json:"lodValues"`
	LightingModes       []sm809pro.LightingModeInfo       `json:"lightingModes"`
	KeyboardUsages      map[string][]sm809pro.ShortcutDef `json:"keyboardUsages"`
	GroupLabels         map[string]string                 `json:"groupLabels"`
	MacroLimits         MacroLimits                       `json:"macroLimits"`
}

// FactoryResetResult reports the one captured command-15 reset and whether
// the app's own per-device record could be invalidated. It never claims that
// local profiles were changed: they are host data and are left untouched.
type FactoryResetResult struct {
	Feature           string           `json:"feature"`
	Outcome           string           `json:"outcome"`
	State             string           `json:"state"`
	Message           string           `json:"message"`
	DeviceID          string           `json:"deviceId"`
	Mock              bool             `json:"mock"`
	JournalCleared    bool             `json:"journalCleared"`
	LocalProfilesKept bool             `json:"localProfilesKept"`
	StatusRefreshed   bool             `json:"statusRefreshed"`
	Status            *sm809pro.Status `json:"status,omitempty"`
}

// ApplyResult explicitly separates firmware acknowledgement from flash
// persistence and from any physical effect.
type ApplyResult struct {
	Feature         string   `json:"feature"`
	Outcome         string   `json:"outcome"`
	State           string   `json:"state"`
	Message         string   `json:"message"`
	ProfileID       string   `json:"profileId"`
	ProfileName     string   `json:"profileName"`
	DeviceID        string   `json:"deviceId"`
	CompletedGroups []string `json:"completedGroups,omitempty"`
	SkippedGroups   []string `json:"skippedGroups,omitempty"`
	// UnverifiedGroups lists the groups that were written through the shared
	// 809x command path but have no direct capture or hardware evidence on the
	// selected connection mode. The acknowledgement is still real; the scope
	// of the evidence is narrower. The 2.4 GHz receiver currently lists every
	// group except DPI, polling, LOD and lighting.
	UnverifiedGroups []string  `json:"unverifiedGroups,omitempty"`
	RecordSaved      bool      `json:"recordSaved"`
	Mock             bool      `json:"mock"`
	CompletedAt      time.Time `json:"completedAt"`
}

// Diagnostics is the exportable report. It never contains the API token.
type Diagnostics struct {
	GeneratedAt       time.Time           `json:"generatedAt"`
	Version           string              `json:"version"`
	System            platform.SystemInfo `json:"system"`
	Udev              platform.UdevStatus `json:"udev"`
	Device            device.View         `json:"device"`
	Capabilities      []Capability        `json:"capabilities"`
	Journal           []store.WriteRecord `json:"journal"`
	Backups           []store.BackupInfo  `json:"backups"`
	ReadbackSupported bool                `json:"readbackSupported"`
	SafetyNotes       []string            `json:"safetyNotes"`
}
