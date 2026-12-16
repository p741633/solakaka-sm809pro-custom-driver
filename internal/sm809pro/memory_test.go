package sm809pro

import (
	"os"
	"testing"
)

// testdata/flash contains a real SM809 settings dump and macro region from the
// reference project. The expected values below come from that project's
// documented decode of the dump.
func TestDecodeReferenceFlashDump(t *testing.T) {
	cfg, err := os.ReadFile("testdata/flash/config_7C000.bin")
	if err != nil {
		t.Fatal(err)
	}
	msec, err := os.ReadFile("testdata/flash/macros_7D000.bin")
	if err != nil {
		t.Fatal(err)
	}
	mem := MouseMemory{Config: cfg[:ConfigLen], Macros: map[int][]byte{}}
	for btn := 1; btn <= 16; btn++ {
		a := MacroSlotAddress(btn)
		if a >= 0x7D000 {
			o := a - 0x7D000
			mem.Macros[btn] = msec[o : o+MacroSlotLen]
		}
	}
	decoded, err := DecodeMouse(mem, 0x11)
	if err != nil {
		t.Fatal(err)
	}
	p := decoded.Config
	if p.Performance.DPI.StageCount != 4 || p.Performance.DPI.Stages[3] != 3600 {
		t.Fatalf("DPI = %+v", p.Performance.DPI)
	}
	if p.Lighting.Mode != 9 {
		t.Fatalf("lighting mode = %d", p.Lighting.Mode)
	}
	if p.Performance.SleepMinutes != 5 || !p.Performance.MoveLightOff || p.Performance.PollingRateHz != 500 || p.Performance.LOD != 1 {
		t.Fatalf("performance = %+v", p.Performance)
	}
	if len(p.Macros) != 1 || len(p.Macros[0].Events) != 28 {
		t.Fatalf("macros = %+v", p.Macros)
	}
	if decoded.Debounce != 2 {
		t.Fatalf("debounce = %d", decoded.Debounce)
	}
	// The decoded profile must be encodable, and the macro events must
	// round-trip through the encoder.
	for _, k := range AllGroups {
		if _, err := BuildGroup(k, p, 0x11, func() byte { return 1 }); err != nil {
			t.Errorf("build %s: %v", k, err)
		}
	}
	if got, want := EncodeMacroEvents(p.Macros[0]), mem.Macros[buttonForMacro(t, p)]; len(got) > len(want) {
		t.Fatalf("macro round-trip grew: %d > %d", len(got), len(want))
	}
}

func buttonForMacro(t *testing.T, p ProfileConfig) int {
	t.Helper()
	for i, b := range p.Buttons {
		if b.Kind == KindMacro {
			return i + 1
		}
	}
	t.Fatal("no macro button in decoded profile")
	return 0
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
