package sm809pro

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// HID bus numbers used in HID_ID. Linux HID device names use these values.
const (
	BusUSB       = 0x0003
	BusBluetooth = 0x0005
)

// Mode is the physical connection mode.
type Mode string

const (
	ModeWired     Mode = "wired"
	ModeWireless  Mode = "wireless24"
	ModeBluetooth Mode = "bluetooth"
)

// Label is the user-visible connection label.
func (m Mode) Label() string {
	switch m {
	case ModeWired:
		return "Wired USB"
	case ModeWireless:
		return "2.4 GHz Wireless"
	case ModeBluetooth:
		return "Bluetooth"
	default:
		return "Unknown"
	}
}

// SupportsMemoryRead reports whether the mode can carry the IAP (0xBF)
// read-only memory channel. The dongle answers that channel itself and
// Bluetooth has no such endpoint in the vendor protocol.
func (m Mode) SupportsMemoryRead() bool { return m == ModeWired }

// Identity is one known USB/HID identity. The reference repository documents
// the 0x026x group; the physical SM809 Pro used for this project reports the
// 0x809x group. Both are accepted only after the HID compatibility gate.
type Identity struct {
	VID    uint16 `json:"vid"`
	PID    uint16 `json:"pid"`
	Mode   Mode   `json:"mode"`
	Bus    uint16 `json:"bus"`
	Group  string `json:"pidGroup"` // reference-026x or reported-809x
	Source string `json:"source"`
}

// SupportedIdentities is the complete identity list. Matching PIDs are never
// sufficient to enable configuration writes; see DescriptorInfo.ProtocolOK and
// the live status probe in the device manager.
func SupportedIdentities() []Identity {
	return []Identity{
		{VID: VendorID, PID: 0x026E, Mode: ModeWired, Bus: BusUSB, Group: "026x", Source: "reference repository"},
		{VID: VendorID, PID: 0x026F, Mode: ModeWireless, Bus: BusUSB, Group: "026x", Source: "reference repository"},
		{VID: VendorID, PID: 0x026D, Mode: ModeBluetooth, Bus: BusBluetooth, Group: "026x", Source: "reference repository"},
		{VID: VendorID, PID: 0x809E, Mode: ModeWired, Bus: BusUSB, Group: "809x", Source: "physical SM809 Pro reported by the user"},
		{VID: VendorID, PID: 0x809F, Mode: ModeWireless, Bus: BusUSB, Group: "809x", Source: "physical SM809 Pro reported by the user"},
		{VID: VendorID, PID: 0x809D, Mode: ModeBluetooth, Bus: BusBluetooth, Group: "809x", Source: "physical SM809 Pro reported by the user"},
	}
}

// LookupIdentity finds an identity by VID/PID. The bus is checked separately
// so a mislabelled transport is rejected instead of silently accepted.
func LookupIdentity(vid, pid uint16) (Identity, bool) {
	for _, id := range SupportedIdentities() {
		if id.VID == vid && id.PID == pid {
			return id, true
		}
	}
	return Identity{}, false
}

// IdentityMatchesBus reports whether the HID bus is consistent with the mode.
func IdentityMatchesBus(id Identity, bus uint16) bool {
	return bus == id.Bus
}

// Button is one physical button assignment. For Kind=="macro", Code is
// derived from the referenced macro when packets are built; MacroID is the
// authoritative link. For all other kinds Code is the three protocol bytes.
type Button struct {
	Kind    string `json:"kind"`
	Code    [3]int `json:"code"`
	MacroID string `json:"macroId,omitempty"`
}

// Button kinds.
const (
	KindMouse   = "mouse"
	KindKey     = "key"
	KindMedia   = "media"
	KindDPI     = "dpi"
	KindDPILock = "dpilock"
	KindFire    = "fire"
	KindSpecial = "special"
	KindMacro   = "macro"
)

// DPI holds the stages that are sent to the mouse. Unused slots retain their
// storage but are padded by the encoder.
type DPI struct {
	StageCount  int       `json:"stageCount"`
	Stages      [8]int    `json:"stages"`
	Colors      [8]string `json:"colors"`
	ActiveStage int       `json:"activeStage"` // 1..StageCount
}

// PerformanceConfig contains the profile-level performance settings.
type PerformanceConfig struct {
	DPI           DPI  `json:"dpi"`
	PollingRateHz int  `json:"pollingRate"`
	LOD           int  `json:"lod"`
	SleepMinutes  int  `json:"sleepMinutes"`
	MoveWakeup    bool `json:"moveWakeup"`
	MoveLightOff  bool `json:"moveLightOff"`
	AngleSnap     bool `json:"angleSnap"`
	MotionSync    bool `json:"motionSync"`
	Ripple        bool `json:"ripple"`
}

// LightingConfig is the SM809 lighting mode. The SM809 scheme's modes do not
// carry brightness, speed or RGB values, so those fields do not exist here.
type LightingConfig struct {
	Mode int `json:"mode"`
}

// ProfileConfig is the protocol-level portion of a local profile.
type ProfileConfig struct {
	Buttons     [NumButtons]Button `json:"buttons"`
	Macros      []Macro            `json:"macros,omitempty"`
	Performance PerformanceConfig  `json:"performance"`
	Lighting    LightingConfig     `json:"lighting"`
}

// DefaultDPIColors is the vendor default eight-colour palette. The first six
// are the usual DPI-stage colours; the remaining entries are preserved storage.
var DefaultDPIColors = [8]string{"#ff0000", "#0000ff", "#00ff00", "#ffff00", "#00ffff", "#ff00ff", "#ff6b6b", "#4ecdc4"}

// DefaultButton returns the factory assignment of one button. The table is
// the SM809 web-driver default from the reference project.
func defaultButtonFactory(kind string, code [3]int) Button {
	return Button{Kind: kind, Code: code}
}

// DefaultButtons is the factory button table of the SM809.
func DefaultButtons() [NumButtons]Button {
	return [NumButtons]Button{
		defaultButtonFactory(KindKey, [3]int{112, 8, 7}),     // 1  Win+D
		defaultButtonFactory(KindKey, [3]int{112, 0, 31}),    // 2  "2"
		defaultButtonFactory(KindKey, [3]int{112, 0, 30}),    // 3  "1"
		defaultButtonFactory(KindMouse, [3]int{16, 16, 0}),   // 4  forward
		defaultButtonFactory(KindKey, [3]int{112, 0, 33}),    // 5  "4"
		defaultButtonFactory(KindKey, [3]int{112, 0, 32}),    // 6  "3"
		defaultButtonFactory(KindKey, [3]int{112, 0, 35}),    // 7  "6"
		defaultButtonFactory(KindKey, [3]int{112, 0, 34}),    // 8  "5"
		defaultButtonFactory(KindMouse, [3]int{16, 8, 0}),    // 9  back
		defaultButtonFactory(KindFire, [3]int{48, 16, 2}),    // 10 fire
		defaultButtonFactory(KindMedia, [3]int{128, 148, 1}), // 11 This PC
		defaultButtonFactory(KindMouse, [3]int{16, 1, 0}),    // 12 left click (locked)
		defaultButtonFactory(KindMouse, [3]int{16, 2, 0}),    // 13 right click (locked)
		defaultButtonFactory(KindMouse, [3]int{16, 4, 0}),    // 14 middle click
		defaultButtonFactory(KindDPI, [3]int{64, 2, 0}),      // 15 DPI+
		defaultButtonFactory(KindDPI, [3]int{64, 3, 0}),      // 16 DPI-
	}
}

// DefaultDPILevels returns the reference default stage list for a sensor.
func DefaultDPILevels(sensorType int) [8]int {
	if sensorType == 0 {
		sensorType = 0x11
	}
	si := SensorFor(sensorType)
	var out [8]int
	for i := range out {
		if i < len(si.Default) {
			out[i] = si.Default[i]
		} else {
			out[i] = si.Default[len(si.Default)-1]
		}
	}
	return out
}

// DefaultPerformanceConfig returns the vendor defaults for the given sensor.
func DefaultPerformanceConfig(sensorType int) PerformanceConfig {
	return PerformanceConfig{
		DPI: DPI{
			StageCount:  6,
			Stages:      DefaultDPILevels(sensorType),
			Colors:      DefaultDPIColors,
			ActiveStage: 2,
		},
		PollingRateHz: 1000,
		LOD:           2,
		SleepMinutes:  20,
		MoveWakeup:    true,
		MoveLightOff:  false,
		AngleSnap:     false,
		MotionSync:    true,
		Ripple:        false,
	}
}

// DefaultLightingConfig returns the vendor default lighting mode.
func DefaultLightingConfig() LightingConfig { return LightingConfig{Mode: 2} }

// DefaultProfileConfig returns a complete default profile.
func DefaultProfileConfig(sensorType int) ProfileConfig {
	return ProfileConfig{
		Buttons:     DefaultButtons(),
		Macros:      nil,
		Performance: DefaultPerformanceConfig(sensorType),
		Lighting:    DefaultLightingConfig(),
	}
}

// Clone returns a deep copy of a profile configuration.
func (p ProfileConfig) Clone() ProfileConfig {
	out := p
	out.Macros = make([]Macro, len(p.Macros))
	for i, m := range p.Macros {
		out.Macros[i] = m
		out.Macros[i].Events = append([]MacroEvent(nil), m.Events...)
	}
	return out
}

// ProtectedButtonNumbers are the physical primary buttons whose assignment is
// locked for safety. The reference app locks only the main left click; this
// application retains the original application's stricter safety convention
// and locks both primary clicks.
var ProtectedButtonNumbers = map[int]string{12: "Left click", 13: "Right click"}

// ProtectedButtonCodes are the exact codes those buttons must retain.
var ProtectedButtonCodes = map[int][3]int{
	12: {16, 1, 0},
	13: {16, 2, 0},
}

// KindForCode derives the action kind from the first protocol byte.
func KindForCode(code [3]int) string {
	switch code[0] {
	case 16:
		return KindMouse
	case 48:
		return KindFire
	case 64:
		return KindDPI
	case 80:
		return KindDPILock
	case 96:
		return KindSpecial
	case 112:
		return KindKey
	case 128:
		return KindMedia
	case 144:
		return KindMacro
	default:
		return KindSpecial
	}
}

// ResolveButtons converts the 16 physical assignments to wire codes and returns
// the macros that must be uploaded per physical button.
func ResolveButtons(pc ProfileConfig) ([NumButtons]KeyCode, map[int]Macro, error) {
	var codes [NumButtons]KeyCode
	assigned := map[int]Macro{}
	macroByID := map[string]Macro{}
	for _, m := range pc.Macros {
		if m.ID != "" {
			macroByID[m.ID] = m
		}
	}
	for i, b := range pc.Buttons {
		if b.Kind == KindMacro {
			m, ok := macroByID[b.MacroID]
			if !ok {
				return codes, nil, fmt.Errorf("button %d: macro %q was not found", i+1, b.MacroID)
			}
			if err := ValidateMacro(m); err != nil {
				return codes, nil, fmt.Errorf("button %d: %w", i+1, err)
			}
			codes[i] = MacroButtonCode(i+1, m.ExecuteType, m.RepeatCount)
			assigned[i+1] = m
			continue
		}
		if b.Code[0] < 0 || b.Code[0] > 255 || b.Code[1] < 0 || b.Code[1] > 255 || b.Code[2] < 0 || b.Code[2] > 255 {
			return codes, nil, fmt.Errorf("button %d: code bytes must be 0..255", i+1)
		}
		if b.Code == [3]int{} {
			codes[i] = Unassigned
			continue
		}
		codes[i] = KeyCode{byte(b.Code[0]), byte(b.Code[1]), byte(b.Code[2])}
	}
	return codes, assigned, nil
}

// ValidateMacroSet validates every macro and checks IDs, names and uniqueness.
func ValidateMacroSet(macros []Macro) error {
	seen := map[string]bool{}
	for i, m := range macros {
		if strings.TrimSpace(m.ID) == "" {
			return fmt.Errorf("macro %d has no ID", i+1)
		}
		if seen[m.ID] {
			return fmt.Errorf("duplicate macro ID %q", m.ID)
		}
		seen[m.ID] = true
		if strings.TrimSpace(m.Name) == "" {
			return fmt.Errorf("macro %d has no name", i+1)
		}
		if err := ValidateMacro(m); err != nil {
			return fmt.Errorf("macro %q: %w", m.Name, err)
		}
	}
	return nil
}

// ValidateLocal validates a profile without a known sensor. Per-sensor DPI
// limits and the device's reported polling-rate options are checked by
// ValidateForApply before any packet is built.
func ValidateLocal(pc ProfileConfig) error {
	if err := ValidateMacroSet(pc.Macros); err != nil {
		return err
	}
	macros := map[string]bool{}
	for _, m := range pc.Macros {
		macros[m.ID] = true
	}
	for i, b := range pc.Buttons {
		n := i + 1
		if required, ok := ProtectedButtonCodes[n]; ok {
			if b.Kind == KindMacro || b.Code != required {
				return fmt.Errorf("button %d is locked to %s and cannot be reassigned", n, ProtectedButtonNumbers[n])
			}
		}
		for _, v := range b.Code {
			if v < 0 || v > 255 {
				return fmt.Errorf("button %d: code bytes must be 0..255", n)
			}
		}
		if b.Kind == KindMacro {
			if b.MacroID == "" || !macros[b.MacroID] {
				return fmt.Errorf("button %d: select an existing macro", n)
			}
		}
		if b.Kind != KindMacro && b.Code[0] == 144 {
			return fmt.Errorf("button %d: macro code requires a selected macro", n)
		}
		if b.Kind == "" {
			if b.Code == [3]int{} {
				return fmt.Errorf("button %d: empty action", n)
			}
		}
	}
	if pc.Lighting.Mode < 0 || pc.Lighting.Mode > 10 {
		return fmt.Errorf("lighting mode %d is outside 0..10", pc.Lighting.Mode)
	}
	return validatePerformanceBasic(pc.Performance)
}

func validatePerformanceBasic(p PerformanceConfig) error {
	if p.DPI.StageCount < 1 || p.DPI.StageCount > MaxDPILevels {
		return fmt.Errorf("DPI stage count must be 1..%d", MaxDPILevels)
	}
	for i := 0; i < p.DPI.StageCount; i++ {
		v := p.DPI.Stages[i]
		if v < 100 || v > 30000 || v%50 != 0 {
			return fmt.Errorf("DPI stage %d: %d is outside the protocol's supported range", i+1, v)
		}
	}
	if p.DPI.ActiveStage < 1 || p.DPI.ActiveStage > p.DPI.StageCount {
		return fmt.Errorf("active DPI stage must be 1..%d", p.DPI.StageCount)
	}
	for i, c := range p.DPI.Colors {
		if _, err := ParseColor(c); err != nil {
			return fmt.Errorf("DPI color %d: %w", i+1, err)
		}
	}
	if _, ok := PollingHzToCode(p.PollingRateHz); !ok {
		return fmt.Errorf("polling rate %d Hz is not supported by the protocol", p.PollingRateHz)
	}
	if p.LOD != 1 && p.LOD != 2 {
		return errors.New("lift-off distance must be 1 or 2 mm")
	}
	if p.SleepMinutes < 1 || p.SleepMinutes > 20 {
		return errors.New("sleep time must be 1..20 minutes")
	}
	return nil
}

// ValidateForApply validates the per-sensor and per-device constraints that
// can only be checked while a verified mouse is selected.
func ValidateForApply(pc ProfileConfig, sensorType, maxPollingCode int) error {
	if err := ValidateLocal(pc); err != nil {
		return err
	}
	if pc.Lighting.Mode < 0 || pc.Lighting.Mode > 10 {
		return fmt.Errorf("lighting mode %d is outside 0..10", pc.Lighting.Mode)
	}
	si, ok := Sensors[sensorType]
	if !ok {
		return fmt.Errorf("sensor type 0x%02x is not in the vendor table; DPI cannot be encoded safely", sensorType)
	}
	for i := 0; i < pc.Performance.DPI.StageCount; i++ {
		v := pc.Performance.DPI.Stages[i]
		if v < si.Step*2 || v > si.MaxDPI || v%si.Step != 0 {
			return fmt.Errorf("DPI stage %d: %d is not valid for %s (allowed %d..%d in steps of %d)", i+1, v, si.Name, si.Step*2, si.MaxDPI, si.Step)
		}
	}
	allowed := SupportedPollingRates(maxPollingCode)
	found := false
	for _, hz := range allowed {
		if hz == pc.Performance.PollingRateHz {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("polling rate %d Hz is not reported as supported on this connection", pc.Performance.PollingRateHz)
	}
	return nil
}

// ParseColor parses #rrggbb or rrggbb into 0xRRGGBB.
func ParseColor(s string) (uint32, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, fmt.Errorf("color %q must be #rrggbb", s)
	}
	var v uint32
	for _, c := range s {
		v <<= 4
		switch {
		case c >= '0' && c <= '9':
			v |= uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v |= uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v |= uint32(c-'A') + 10
		default:
			return 0, fmt.Errorf("color %q has an invalid digit", s)
		}
	}
	return v, nil
}

// SortedMacroIDs returns macro IDs in a stable order.
func SortedMacroIDs(macros []Macro) []string {
	ids := make([]string, 0, len(macros))
	for _, m := range macros {
		ids = append(ids, m.ID)
	}
	sort.Strings(ids)
	return ids
}
