package sm809pro

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// config_7C000_sm809pro.bin was read from the physical SM809 Pro (wired IAP,
// read-only) after restoring its original settings. It uses the 18-button
// Windows-application layout, not the 16-button web-driver layout of the
// reference project.
func TestDecodePhysicalSM809ProConfig(t *testing.T) {
	cfg, err := os.ReadFile("testdata/flash/config_7C000_sm809pro.bin")
	if err != nil {
		t.Fatal(err)
	}
	mem := MouseMemory{Config: cfg[:ConfigLen], Macros: map[int][]byte{}}
	decoded, err := DecodeMouse(mem, 0x11)
	if err != nil {
		t.Fatal(err)
	}
	p := decoded.Config
	if p.Performance.DPI.StageCount != 6 {
		t.Fatalf("DPI stage count = %d", p.Performance.DPI.StageCount)
	}
	wantLevels := [6]int{1200, 1600, 2400, 3200, 6400, 16000}
	for i, v := range wantLevels {
		if p.Performance.DPI.Stages[i] != v {
			t.Errorf("DPI stage %d = %d, want %d", i+1, p.Performance.DPI.Stages[i], v)
		}
	}
	if p.Performance.DPI.ActiveStage != 2 {
		t.Errorf("active DPI stage = %d, want 2", p.Performance.DPI.ActiveStage)
	}
	if p.Performance.DPI.Colors != DefaultDPIColors {
		t.Errorf("DPI colours = %v", p.Performance.DPI.Colors)
	}
	if p.Performance.PollingRateHz != 500 || p.Performance.LOD != 2 ||
		p.Performance.AngleSnap || !p.Performance.MotionSync || p.Performance.Ripple ||
		p.Performance.SleepMinutes != 20 || !p.Performance.MoveWakeup || !p.Performance.MoveLightOff {
		t.Errorf("performance = %+v", p.Performance)
	}
	if p.Lighting.Mode != 2 || p.Lighting.Color != "#00ffff" ||
		p.Lighting.BrightnessSpeed != 0x33 || p.Lighting.Direction != 1 {
		t.Errorf("lighting = %+v", p.Lighting)
	}
	if decoded.Debounce != 2 {
		t.Errorf("debounce = %d", decoded.Debounce)
	}
	if len(p.Macros) != 0 {
		t.Errorf("unexpected macros: %d", len(p.Macros))
	}
	// The factory flash stores 50 ms x 2 for button 10 even though the
	// Windows application's own default in the key captures is 16 ms x 2.
	if p.Buttons[9].Code != [3]int{48, 50, 2} {
		t.Errorf("button 10 = %#v", p.Buttons[9])
	}
	if p.Buttons[0].Code != [3]int{112, 8, 7} {
		t.Errorf("button 1 = %#v", p.Buttons[0])
	}
	if p.Buttons[16].Code != [3]int{16, 32, 0} || p.Buttons[17].Code != [3]int{16, 64, 0} {
		t.Errorf("buttons 17/18 = %#v / %#v", p.Buttons[16], p.Buttons[17])
	}
	if err := ValidateLocal(p); err != nil {
		t.Fatalf("decoded profile does not validate: %v", err)
	}
	if err := ValidateForApply(p, 0x11, 1); err != nil {
		t.Fatalf("decoded profile does not validate for the device: %v", err)
	}
	for _, k := range AllGroups {
		if _, err := BuildGroup(k, p, 0x11, func() byte { return 1 }); err != nil {
			t.Errorf("build %s: %v", k, err)
		}
	}
	buttons, err := MacroButtonsInConfig(cfg[:ConfigLen])
	if err != nil {
		t.Fatal(err)
	}
	if len(buttons) != 0 {
		t.Errorf("unexpected macro buttons: %v", buttons)
	}
}

// The reference macro region is still useful evidence for the firmware macro
// event encoding, which the Windows key captures do not exercise.
func TestDecodeReferenceMacroSlot(t *testing.T) {
	raw, err := os.ReadFile("testdata/flash/macros_7D000.bin")
	if err != nil {
		t.Fatal(err)
	}
	const offset = 0xC00 // button 7, slot 7, 0x7DC00 - 0x7D000
	slot := raw[offset : offset+MacroSlotLen]
	events, err := DecodeMacroEvents(slot)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 28 {
		t.Fatalf("decoded %d events, want 28", len(events))
	}
	encoded := EncodeMacroEvents(Macro{Events: events})
	if len(encoded) > len(slot) {
		t.Fatalf("macro re-encode grew: %d > %d", len(encoded), len(slot))
	}
	if !bytes.Equal(encoded, slot[:len(encoded)]) {
		t.Fatalf("macro re-encode does not reproduce the stored event stream")
	}
}

func TestDecodeMouseRejectsBlankFlash(t *testing.T) {
	c := make([]byte, ConfigLen)
	for i := range c {
		c[i] = 0xFF
	}
	if _, err := DecodeMouse(MouseMemory{Config: c, Macros: map[int][]byte{}}, 0x11); err == nil {
		t.Fatal("blank flash accepted as a profile")
	}
}

// USBPcap 70-73 and the wired flash read-back agree that the LOD byte is 1 or
// 2. A stored value outside that set must not silently become the profile
// default (2 mm), because that would display a value the mouse did not report.
func TestDecodeMouseRejectsUnknownStoredLOD(t *testing.T) {
	cfg, err := os.ReadFile("testdata/flash/config_7C000_sm809pro.bin")
	if err != nil {
		t.Fatal(err)
	}
	base := append([]byte(nil), cfg[:ConfigLen]...)
	for _, tc := range []struct {
		value byte
		mm    int
	}{
		{1, 1},
		{2, 2},
	} {
		c := append([]byte(nil), base...)
		c[cfgLOD] = tc.value
		decoded, err := DecodeMouse(MouseMemory{Config: c, Macros: map[int][]byte{}}, 0x11)
		if err != nil {
			t.Fatalf("stored LOD %#x: %v", tc.value, err)
		}
		if decoded.Config.Performance.LOD != tc.mm {
			t.Errorf("stored LOD %#x decoded as %d mm, want %d", tc.value, decoded.Config.Performance.LOD, tc.mm)
		}
	}
	for _, value := range []byte{0x00, 0x03, 0xff} {
		c := append([]byte(nil), base...)
		c[cfgLOD] = value
		_, err := DecodeMouse(MouseMemory{Config: c, Macros: map[int][]byte{}}, 0x11)
		if err == nil {
			t.Errorf("stored LOD %#x accepted and defaulted", value)
			continue
		}
		if !strings.Contains(err.Error(), "lift-off distance") {
			t.Errorf("stored LOD %#x error = %v", value, err)
		}
	}
}

func TestLightingMigration(t *testing.T) {
	for _, c := range []struct {
		in       LightingConfig
		wantMode int
		wantCol  string
	}{
		{LightingConfig{Mode: 8}, 15, "#ff0000"},
		{LightingConfig{Mode: 9}, 15, "#00ff00"},
		{LightingConfig{Mode: 10}, 15, "#0000ff"},
		{LightingConfig{Mode: 2}, 2, "#00ffff"},
	} {
		got := MigrateLighting(c.in)
		if got.Mode != c.wantMode || got.Color != c.wantCol ||
			got.BrightnessSpeed != DefaultLightingBrightnessSpeed || got.Direction != DefaultLightingDirection {
			t.Errorf("MigrateLighting(%+v) = %+v", c.in, got)
		}
	}
}
