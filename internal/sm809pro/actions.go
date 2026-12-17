package sm809pro

import (
	"fmt"
	"strings"
)

// Action kinds tell the UI how to render an editable assignment.
const (
	ActionKindFixed     = "fixed"
	ActionKindKeyboard  = "keyboard"
	ActionKindRapidFire = "rapidfire"
	ActionKindMacro     = "macro"
)

// Action is one assignable function. Code is the three-byte firmware code.
type Action struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Code     [3]int `json:"code"`
	Kind     string `json:"kind"`
	Evidence string `json:"evidence"`
}

// ActionGroup is a labelled group shown by the button editor.
type ActionGroup struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Items []Action `json:"items"`
}

const evidenceReference = "reverse-engineered vendor protocol"

const evidenceCapturedDefault = "inferred from the captured SM809 Pro default assignment for buttons 17/18"

// ActionGroups returns the reference web driver's button-action catalog plus
// the browser controls documented by the protocol. The keyboard group has one
// builder entry; the macro group is populated from the active profile.
func ActionGroups() []ActionGroup {
	fixed := func(id, label string, code [3]int) Action {
		return Action{ID: id, Label: label, Code: code, Kind: ActionKindFixed, Evidence: evidenceReference}
	}
	captured := func(id, label string, code [3]int) Action {
		return Action{ID: id, Label: label, Code: code, Kind: ActionKindFixed, Evidence: evidenceCapturedDefault}
	}
	return []ActionGroup{
		{
			ID: "mouse", Label: "Mouse",
			Items: []Action{
				fixed("left", "Left click", [3]int{16, 1, 0}),
				fixed("right", "Right click", [3]int{16, 2, 0}),
				fixed("middle", "Middle click", [3]int{16, 4, 0}),
				fixed("forward", "Forward", [3]int{16, 16, 0}),
				fixed("back", "Back", [3]int{16, 8, 0}),
				captured("wheel-up", "Wheel up", [3]int{16, 32, 0}),
				captured("wheel-down", "Wheel down", [3]int{16, 64, 0}),
			},
		},
		{
			ID: "keyboard", Label: "Keyboard",
			Items: []Action{
				{ID: "combination", Label: "Key or key combination…", Kind: ActionKindKeyboard, Evidence: evidenceReference},
				fixed("copy", "Copy (Ctrl+C)", [3]int{112, 1, 6}),
				fixed("paste", "Paste (Ctrl+V)", [3]int{112, 1, 25}),
				fixed("cut", "Cut (Ctrl+X)", [3]int{112, 1, 27}),
				fixed("select-all", "Select all (Ctrl+A)", [3]int{112, 1, 4}),
				fixed("new", "New (Ctrl+N)", [3]int{112, 1, 17}),
				fixed("save", "Save (Ctrl+S)", [3]int{112, 1, 22}),
				fixed("print", "Print (Ctrl+P)", [3]int{112, 1, 19}),
				fixed("explorer", "Explorer (Win+E)", [3]int{112, 8, 8}),
				fixed("undo", "Undo (Ctrl+Z)", [3]int{112, 1, 29}),
				fixed("desktop", "Show desktop (Win+D)", [3]int{112, 8, 7}),
			},
		},
		{
			ID: "media", Label: "Media",
			Items: []Action{
				fixed("media-player", "Media player", [3]int{128, 131, 1}),
				fixed("prev-track", "Previous track", [3]int{128, 182, 0}),
				fixed("next-track", "Next track", [3]int{128, 181, 0}),
				fixed("stop", "Stop", [3]int{128, 183, 0}),
				fixed("play-pause", "Play / pause", [3]int{128, 205, 0}),
				fixed("mute", "Mute", [3]int{128, 226, 0}),
				fixed("vol-up", "Volume +", [3]int{128, 233, 0}),
				fixed("vol-down", "Volume −", [3]int{128, 234, 0}),
				fixed("mail", "Mail", [3]int{128, 138, 1}),
				fixed("calculator", "Calculator", [3]int{128, 146, 1}),
				fixed("this-pc", "This PC", [3]int{128, 148, 1}),
				fixed("browser-search", "Browser: search", [3]int{128, 33, 2}),
				fixed("browser-home", "Browser: home", [3]int{128, 35, 2}),
				fixed("browser-back", "Browser: back", [3]int{128, 36, 2}),
				fixed("browser-forward", "Browser: forward", [3]int{128, 37, 2}),
				fixed("browser-stop", "Browser: stop", [3]int{128, 38, 2}),
				fixed("browser-refresh", "Browser: refresh", [3]int{128, 39, 2}),
				fixed("browser-favorites", "Browser: favorites", [3]int{128, 42, 2}),
			},
		},
		{
			ID: "dpi", Label: "DPI",
			Items: []Action{
				fixed("dpi-up", "DPI +", [3]int{64, 2, 0}),
				fixed("dpi-down", "DPI −", [3]int{64, 3, 0}),
				fixed("dpi-cycle", "DPI cycle", [3]int{64, 1, 0}),
			},
		},
		{
			ID: "dpilock", Label: "DPI lock", Items: dpiLockActions(),
		},
		{
			ID: "fire", Label: "Rapid fire",
			Items: []Action{
				{ID: "rapid-fire", Label: "Rapid fire…", Kind: ActionKindRapidFire, Evidence: evidenceReference},
				fixed("triple-shot", "Triple shot", [3]int{48, 50, 3}),
			},
		},
		{
			ID: "special", Label: "Special",
			Items: []Action{
				fixed("disabled", "Disable button", [3]int{96, 0, 0}),
				fixed("lighting-toggle", "Lighting on/off", [3]int{96, 4, 0}),
			},
		},
		{
			ID: "macro", Label: "Macro",
			Items: []Action{
				{ID: "macro", Label: "Macro…", Kind: ActionKindMacro, Evidence: evidenceReference},
			},
		},
	}
}

func dpiLockActions() []Action {
	out := make([]Action, 0, 11)
	for n := 1; n <= 11; n++ {
		dpi := (n + 1) * 100
		out = append(out, Action{
			ID:       fmt.Sprintf("dpi-lock-%d", dpi),
			Label:    fmt.Sprintf("DPI lock %d", dpi),
			Code:     [3]int{80, n, 0},
			Kind:     ActionKindFixed,
			Evidence: evidenceReference,
		})
	}
	return out
}

// PhysicalButton describes one physical button for the mouse overlay.
type PhysicalButton struct {
	Number   int    `json:"number"`
	Slot     int    `json:"slot"`
	Label    string `json:"label"`
	Locked   bool   `json:"locked"`
	LockedTo string `json:"lockedTo,omitempty"`
	Note     string `json:"note,omitempty"`
}

// PhysicalButtons returns the 18 protocol buttons the Windows application
// exposes. 12 and 13 are the primary clicks locked by this application.
func PhysicalButtons() []PhysicalButton {
	out := make([]PhysicalButton, 0, NumButtons)
	for n := 1; n <= NumButtons; n++ {
		pb := PhysicalButton{Number: n, Slot: n, Label: fmt.Sprintf("Button %d", n)}
		switch n {
		case 12:
			pb.Label = "Left click"
			pb.Locked = true
			pb.LockedTo = "Left click"
		case 13:
			pb.Label = "Right click"
			pb.Locked = true
			pb.LockedTo = "Right click"
		case 14:
			pb.Label = "Middle click"
		case 15:
			pb.Label = "DPI +"
		case 16:
			pb.Label = "DPI −"
		case 17:
			pb.Label = "Wheel up"
			pb.Note = "Button 17's captured default action is mouse bit 0x20; wheel-up is strongly inferred."
		case 18:
			pb.Label = "Wheel down"
			pb.Note = "Button 18's captured default action is mouse bit 0x40; wheel-down is strongly inferred."
		}
		out = append(out, pb)
	}
	return out
}

func hidKeyName(usage int) string {
	switch {
	case usage >= 4 && usage <= 29:
		return string(rune('A' + usage - 4))
	case usage >= 30 && usage <= 38:
		return fmt.Sprintf("%d", usage-29)
	case usage == 39:
		return "0"
	}
	if name, ok := hidUsageNames[usage]; ok {
		return name
	}
	if usage >= 224 && usage <= 231 {
		mods := []string{"Ctrl", "Shift", "Alt", "Win"}
		side := "left"
		if usage >= 228 {
			side = "right"
		}
		return fmt.Sprintf("%s (%s)", mods[(usage-224)%4], side)
	}
	return fmt.Sprintf("Key %d", usage)
}

var hidUsageNames = map[int]string{
	40: "Enter", 41: "Esc", 42: "Backspace", 43: "Tab", 44: "Space", 45: "-", 46: "=",
	47: "[", 48: "]", 49: "\\", 51: ";", 52: "'", 53: "`", 54: ",", 55: ".", 56: "/",
	57: "Caps Lock", 58: "F1", 59: "F2", 60: "F3", 61: "F4", 62: "F5", 63: "F6",
	64: "F7", 65: "F8", 66: "F9", 67: "F10", 68: "F11", 69: "F12",
	70: "Print Screen", 71: "Scroll Lock", 72: "Pause", 73: "Insert", 74: "Home",
	75: "Page Up", 76: "Delete", 77: "End", 78: "Page Down",
	79: "Right", 80: "Left", 81: "Down", 82: "Up",
	83: "Num Lock", 84: "Num /", 85: "Num *", 86: "Num -", 87: "Num +", 88: "Num Enter",
	89: "Num 1", 90: "Num 2", 91: "Num 3", 92: "Num 4", 93: "Num 5", 94: "Num 6",
	95: "Num 7", 96: "Num 8", 97: "Num 9", 98: "Num 0", 99: "Num .", 100: "\\ (ISO)",
	101: "Menu", 104: "F13", 105: "F14", 106: "F15", 107: "F16", 108: "F17",
	109: "F18", 110: "F19", 111: "F20", 112: "F21", 113: "F22", 114: "F23",
	115: "F24", 127: "Mute", 128: "Volume +", 129: "Volume -",
	240: "Left click", 241: "Right click", 242: "Middle click", 243: "Back", 244: "Forward",
}

// ConsumerName returns the consumer-page name for a 16-bit usage.
func ConsumerName(usage int) string {
	if name, ok := consumerNames[usage]; ok {
		return name
	}
	return fmt.Sprintf("Consumer 0x%04X", usage)
}

var consumerNames = map[int]string{
	0x00B5: "Next track", 0x00B6: "Previous track", 0x00B7: "Stop",
	0x00CD: "Play / pause", 0x00E2: "Mute", 0x00E9: "Volume +", 0x00EA: "Volume -",
	0x0183: "Media player", 0x018A: "Mail", 0x0192: "Calculator", 0x0194: "This PC",
	0x0221: "Browser: search", 0x0223: "Browser: home", 0x0224: "Browser: back",
	0x0225: "Browser: forward", 0x0226: "Browser: stop", 0x0227: "Browser: refresh",
	0x022A: "Browser: favorites",
}

func mouseActionName(bits int) string {
	if bits == 0 {
		return "No mouse button"
	}
	names := map[int]string{
		1: "Left click", 2: "Right click", 4: "Middle click", 8: "Back", 16: "Forward",
		32: "Wheel up", 64: "Wheel down",
	}
	if n, ok := names[bits]; ok {
		return n
	}
	var parts []string
	for _, v := range []int{1, 2, 4, 8, 16, 32, 64} {
		if bits&v != 0 {
			parts = append(parts, names[v])
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Mouse action 0x%02X", bits)
	}
	return strings.Join(parts, "+")
}

// ButtonLabel returns the human-readable action of a button.
func ButtonLabel(b Button, macros []Macro) string {
	if b.Code == [3]int{255, 255, 255} && b.Kind != KindMacro {
		return "Unassigned"
	}
	if b.Kind == KindMacro {
		for _, m := range macros {
			if m.ID == b.MacroID {
				return "Macro: " + m.Name
			}
		}
		return "Macro (not selected)"
	}
	c := b.Code
	switch c[0] {
	case 16:
		return mouseActionName(c[1])
	case 48:
		if c[2] == 0 {
			return fmt.Sprintf("Rapid fire (%d ms, while held)", c[1])
		}
		return fmt.Sprintf("Rapid fire (%d ms, %d clicks)", c[1], c[2])
	case 64:
		switch c[1] {
		case 1:
			return "DPI cycle"
		case 2:
			return "DPI +"
		case 3:
			return "DPI -"
		}
	case 80:
		return fmt.Sprintf("DPI lock %d", (c[1]+1)*100)
	case 96:
		switch c[1] {
		case 0:
			return "Disabled"
		case 4:
			return "Lighting on/off"
		}
	case 112:
		parts := []string{}
		if c[1]&1 != 0 {
			parts = append(parts, "Ctrl")
		}
		if c[1]&2 != 0 {
			parts = append(parts, "Shift")
		}
		if c[1]&4 != 0 {
			parts = append(parts, "Alt")
		}
		if c[1]&8 != 0 {
			parts = append(parts, "Win")
		}
		parts = append(parts, hidKeyName(c[2]))
		return strings.Join(parts, "+")
	case 128:
		return ConsumerName(c[1] | c[2]<<8)
	case 144:
		return "Macro (not selected)"
	}
	return fmt.Sprintf("Unsupported action (%02X %02X %02X)", c[0], c[1], c[2])
}

// ShortcutDef is one keyboard usage for the combo picker.
type ShortcutDef struct {
	Usage int    `json:"usage"`
	Name  string `json:"name"`
}

// KeyboardUsages returns the supported single-key usages grouped by category.
func KeyboardUsages() map[string][]ShortcutDef {
	return map[string][]ShortcutDef{
		"Letters": defs(4, 29),
		"Digits":  append(defs(30, 38), ShortcutDef{39, "0"}),
		"Navigation": {
			{40, "Enter"}, {41, "Esc"}, {42, "Backspace"}, {43, "Tab"}, {44, "Space"},
			{73, "Insert"}, {74, "Home"}, {75, "Page Up"}, {76, "Delete"}, {77, "End"}, {78, "Page Down"},
			{79, "Right"}, {80, "Left"}, {81, "Down"}, {82, "Up"}, {57, "Caps Lock"},
		},
		"Function": {
			{58, "F1"}, {59, "F2"}, {60, "F3"}, {61, "F4"}, {62, "F5"}, {63, "F6"},
			{64, "F7"}, {65, "F8"}, {66, "F9"}, {67, "F10"}, {68, "F11"}, {69, "F12"},
			{104, "F13"}, {105, "F14"}, {106, "F15"}, {107, "F16"}, {108, "F17"},
			{109, "F18"}, {110, "F19"}, {111, "F20"}, {112, "F21"}, {113, "F22"},
			{114, "F23"}, {115, "F24"},
		},
		"Symbols": {{45, "-"}, {46, "="}, {47, "["}, {48, "]"}, {49, "\\"}, {51, ";"}, {52, "'"}, {53, "`"}, {54, ","}, {55, "."}, {56, "/"}},
	}
}

func defs(start, end int) []ShortcutDef {
	out := make([]ShortcutDef, 0, end-start+1)
	for u := start; u <= end; u++ {
		out = append(out, ShortcutDef{Usage: u, Name: hidKeyName(u)})
	}
	return out
}
