package sm809pro

import (
	"errors"
	"fmt"
)

// Settings flash layout verified by reading the physical SM809 Pro through the
// wired-only IAP channel. The Windows application stores 18 buttons, and the
// lighting command's RGB colour is present in the config. The reference
// web-driver layout (16 buttons, 0x81-byte config, no lighting colour) does not
// match this firmware; see docs/USB_PROTOCOL.md.
const (
	ConfigAddr    = 0x7C000
	ConfigLen     = 0x87
	cfgKeys       = 0x05
	cfgDPICur     = 0x3B
	cfgDPIMask    = 0x3C
	cfgDPIX       = 0x3D
	cfgDPIY       = 0x4D
	cfgColors     = 0x5D
	cfgPoll       = 0x75
	cfgLOD        = 0x76
	cfgSensor     = 0x77
	cfgSleep      = 0x7A
	cfgDebounce   = 0x7B
	cfgReserved   = 0x7C
	cfgSensorType = 0x7D
	cfgZones      = 0x7E
	cfgLightRGB   = 0x7F
	cfgLight      = 0x82
	cfgLightBriSp = 0x83
	cfgLightDir   = 0x84
	cfgWake       = 0x85
	cfgLightOff   = 0x86

	MacroSlotLen = 0x200
)

// MacroSlotAddress returns the flash address of a button's macro slot. Button
// 16 uses slot 12, matching the keys packet and macro upload builders.
func MacroSlotAddress(button int) uint32 {
	slot := button
	if slot == 16 {
		slot = 12
	}
	i := uint32(slot - 1)
	if i < 8 {
		return 0x7D000 + i*MacroSlotLen
	}
	return 0x7B000 + (i-8)*MacroSlotLen
}

// MouseMemory is what a read operation collected from the settings flash.
// Macros is keyed by physical button number (1-based).
type MouseMemory struct {
	Config   []byte
	Macros   map[int][]byte
	Debounce int
	Zones    int
	ZonesFW  bool
}

// DecodeMacroEvents is the inverse of EncodeMacroEvents. Key events carry the
// delay announced by the following event; delay and cursor events carry their
// own delay.
func DecodeMacroEvents(raw []byte) ([]MacroEvent, error) {
	var out []MacroEvent
	next := -1
	for i := 0; i+3 <= len(raw); i += 3 {
		b0, b1, b2 := raw[i], raw[i+1], raw[i+2]
		if b0 == 0 && b1 == 0 && b2 == 0 {
			break // padding
		}
		if len(out) >= MacroMaxActions {
			return nil, errors.New("macro too long")
		}
		e := MacroEvent{Index: len(out)}
		hi := int(b0 & 0x0F)
		switch {
		case b0 == 0x40 || b0 == 0x41 || b0 == 0x50 || b0 == 0x51:
			e.Type = "cursorMove"
			e.Delay = int(b1)
			v := int(b2)
			switch b0 {
			case 0x40:
				e.Direction, e.Value = "left", (256-v)&255
			case 0x41:
				e.Direction, e.Value = "right", v
			case 0x50:
				e.Direction, e.Value = "up", (256-v)&255
			case 0x51:
				e.Direction, e.Value = "down", v
			}
			next = -1
		case b0&0x70 == 0:
			e.Type = "delay"
			e.Delay = hi<<8 | int(b1)
			if b2 != 0 || b0&0x80 != 0 {
				return nil, fmt.Errorf("bad delay event % X", raw[i:i+3])
			}
			next = -1
		default:
			e.Type = "keydown"
			if b0&0x80 != 0 {
				e.Type = "keyup"
			}
			if next >= 0 {
				e.Delay = next
			}
			bit := func(v byte) (int, bool) {
				for k := 0; k < 8; k++ {
					if v == 1<<k {
						return k, true
					}
				}
				return 0, false
			}
			switch b0 & 0x70 {
			case 0x30:
				e.Code = int(b2)
			case 0x20:
				k, ok := bit(b2)
				if !ok {
					return nil, fmt.Errorf("bad modifier % X", raw[i:i+3])
				}
				e.Code = 224 + k
			case 0x10:
				k, ok := bit(b2)
				if !ok || k > 4 {
					return nil, fmt.Errorf("bad mouse button % X", raw[i:i+3])
				}
				e.Code = 240 + k
			default:
				return nil, fmt.Errorf("unsupported macro event % X", raw[i:i+3])
			}
			next = hi<<8 | int(b1)
		}
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, errors.New("empty macro")
	}
	return out, nil
}

// DecodedMouse is the protocol-level profile decoded from the settings flash.
type DecodedMouse struct {
	Config   ProfileConfig
	Debounce int
	Zones    int
	ZonesFW  bool
}

// DecodeMouse converts the raw settings sector and macro slots into a
// ProfileConfig. sensorType normally comes from the status report; zero means
// the value stored in the config sector is used.
func DecodeMouse(mem MouseMemory, sensorType int) (DecodedMouse, error) {
	c := mem.Config
	if len(c) < ConfigLen {
		return DecodedMouse{}, errors.New("mouse config sector is shorter than 0x87 bytes")
	}
	blank := true
	for _, b := range c[cfgKeys:ConfigLen] {
		if b != 0xFF {
			blank = false
			break
		}
	}
	if blank {
		return DecodedMouse{}, errors.New("the mouse memory holds no saved settings (factory state)")
	}
	if sensorType == 0 {
		sensorType = int(c[cfgSensorType])
	}
	si := SensorFor(sensorType)
	out := DecodedMouse{Debounce: int(c[cfgDebounce]), Zones: int(c[cfgZones]), ZonesFW: mem.ZonesFW}
	pc := DefaultProfileConfig(sensorType)
	pc.Macros = nil

	// The sector stores buttons in the same order as the keys packets.
	for k, idx := range dualPacketOrder {
		o := cfgKeys + 3*k
		code := [3]int{int(c[o]), int(c[o+1]), int(c[o+2])}
		if code == [3]int{255, 255, 255} {
			pc.Buttons[idx] = Button{Kind: KindSpecial, Code: [3]int{96, 0, 0}}
		} else {
			pc.Buttons[idx] = Button{Kind: KindForCode(code), Code: code}
		}
	}
	for i := range pc.Buttons {
		code := pc.Buttons[i].Code
		if code[0] != 144 {
			continue
		}
		if i+1 > 16 {
			return DecodedMouse{}, fmt.Errorf("button %d: hardware macro slots are not verified for buttons 17 and 18", i+1)
		}
		raw, ok := mem.Macros[i+1]
		if !ok {
			return DecodedMouse{}, fmt.Errorf("button %d uses a macro but its macro slot was not read", i+1)
		}
		events, err := DecodeMacroEvents(raw)
		if err != nil {
			return DecodedMouse{}, fmt.Errorf("button %d macro slot: %w", i+1, err)
		}
		exec, repeat := 1, 0
		switch code[1] >> 4 {
		case 2:
			exec, repeat = 2, code[2]
		case 4:
			exec = 3
		}
		if exec != 2 {
			repeat = 1
		}
		m := Macro{
			ID:          fmt.Sprintf("mouse-macro-%d", i+1),
			Name:        fmt.Sprintf("From mouse, button %d", i+1),
			ExecuteType: exec,
			RepeatCount: repeat,
			Events:      events,
		}
		pc.Macros = append(pc.Macros, m)
		pc.Buttons[i] = Button{Kind: KindMacro, Code: code, MacroID: m.ID}
	}

	// DPI table. The mask is authoritative for which stages are enabled; the
	// Windows application stores 0x0000 in disabled slots and 0x0000 is also
	// the code for the lowest DPI (one sensor step) in an enabled slot.
	mask := c[cfgDPIMask]
	pc.Performance.DPI.StageCount = 0
	for i := 0; i < DPIStorageSlots; i++ {
		if mask&(1<<i) != 0 {
			pc.Performance.DPI.StageCount = i + 1
		}
	}
	if pc.Performance.DPI.StageCount < 1 {
		pc.Performance.DPI.StageCount = 1
	}
	if pc.Performance.DPI.StageCount > MaxDPILevels {
		pc.Performance.DPI.StageCount = MaxDPILevels
	}
	for i := 0; i < DPIStorageSlots; i++ {
		if i >= pc.Performance.DPI.StageCount {
			pc.Performance.DPI.Stages[i] = si.Default[minInt(i, len(si.Default)-1)]
			continue
		}
		lo, hi := int(c[cfgDPIX+2*i]), int(c[cfgDPIX+2*i+1])
		if lo == 0xFF && hi == 0xFF {
			// Reference web-driver sentinel; keep the default.
			pc.Performance.DPI.Stages[i] = si.Default[minInt(i, len(si.Default)-1)]
			continue
		}
		v := ((int(hi)<<8 | int(lo)) + 1) * si.Step
		if v < si.MinDPI {
			v = si.MinDPI
		}
		if v > si.MaxDPI {
			v = si.MaxDPI
		}
		pc.Performance.DPI.Stages[i] = v
	}
	pc.Performance.DPI.ActiveStage = int(c[cfgDPICur]) + 1
	if pc.Performance.DPI.ActiveStage < 1 || pc.Performance.DPI.ActiveStage > pc.Performance.DPI.StageCount {
		pc.Performance.DPI.ActiveStage = 1
	}
	for i := 0; i < DPIStorageSlots; i++ {
		o := cfgColors + 3*i
		pc.Performance.DPI.Colors[i] = fmt.Sprintf("#%02x%02x%02x", c[o], c[o+1], c[o+2])
	}

	// Performance.
	if hz, ok := PollingCodeToHz(int(c[cfgPoll])); ok {
		pc.Performance.PollingRateHz = hz
	}
	if lod, ok := DecodeLOD(c[cfgLOD]); ok {
		pc.Performance.LOD = lod
	} else {
		return DecodedMouse{}, fmt.Errorf(
			"stored lift-off distance byte 0x%02x at flash offset 0x%02x has no confirmed command-5 mapping; supported values are %v mm",
			c[cfgLOD], cfgLOD, SupportedLODValues())
	}
	pc.Performance.AngleSnap = c[cfgSensor] == 1
	pc.Performance.MotionSync = c[cfgSensor+1] == 1
	pc.Performance.Ripple = c[cfgSensor+2] == 1
	if c[cfgSleep] >= 1 && c[cfgSleep] <= 20 {
		pc.Performance.SleepMinutes = int(c[cfgSleep])
	}
	pc.Performance.MoveWakeup = c[cfgWake] == 1
	pc.Performance.MoveLightOff = c[cfgLightOff] == 1
	if ValidLightingMode(int(c[cfgLight])) {
		pc.Lighting.Mode = int(c[cfgLight])
	}
	pc.Lighting.Color = fmt.Sprintf("#%02x%02x%02x", c[cfgLightRGB], c[cfgLightRGB+1], c[cfgLightRGB+2])
	pc.Lighting.BrightnessSpeed = int(c[cfgLightBriSp])
	pc.Lighting.Direction = int(c[cfgLightDir])
	out.Config = pc
	return out, nil
}

// MacroButtonsInConfig lists the physical buttons whose stored action is a
// macro (first code byte 0x90). The settings sector stores buttons in the keys
// packet order. A short config sector returns an error.
func MacroButtonsInConfig(cfg []byte) ([]int, error) {
	if len(cfg) < ConfigLen {
		return nil, errors.New("mouse config sector is shorter than 0x87 bytes")
	}
	var out []int
	for k, idx := range dualPacketOrder {
		o := cfgKeys + 3*k
		if idx+1 <= 16 && cfg[o] == 144 {
			out = append(out, idx+1)
		}
	}
	return out, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
