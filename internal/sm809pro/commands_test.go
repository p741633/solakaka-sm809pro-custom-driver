package sm809pro

import "testing"

func TestBuildKeysGroupIncludesMacroSequence(t *testing.T) {
	cfg := DefaultProfileConfig(0x11)
	cfg.Macros = []Macro{{
		ID: "m1", Name: "Macro", ExecuteType: 2, RepeatCount: 2,
		Events: []MacroEvent{
			{Type: "keydown", Code: 4, Delay: 0, Index: 0},
			{Type: "keyup", Code: 4, Delay: 50, Index: 1},
		},
	}}
	cfg.Buttons[0] = Button{Kind: KindMacro, MacroID: "m1"}
	zero := func() byte { return 0 }
	pkts, err := BuildGroup(GroupKeys, cfg, 0x11, zero)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkts) != 4 {
		t.Fatalf("keys group packets = %d, want 4 (two keys, erase, one macro packet)", len(pkts))
	}
	for i, p := range pkts {
		if _, err := WirePayload(p); err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
	}
	count, err := CountPackets([]string{GroupKeys}, cfg, 0x11)
	if err != nil || count != len(pkts) {
		t.Fatalf("count = %d, %v", count, err)
	}
}

func TestNormaliseGroupsExpandsPagesAndRejectsUnknown(t *testing.T) {
	groups, err := NormaliseGroups([]string{"performance"})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != len(PerformanceGroups) {
		t.Fatalf("groups = %v", groups)
	}
	if _, err := NormaliseGroups([]string{"bogus"}); err == nil {
		t.Fatal("unknown group accepted")
	}
	if got, err := NormaliseGroups([]string{"all"}); err != nil || len(got) != len(AllGroups) {
		t.Fatalf("all = %v, %v", got, err)
	}
}

func TestValidateRejectsMacroWithoutSelectedMacro(t *testing.T) {
	cfg := DefaultProfileConfig(0x11)
	cfg.Buttons[0] = Button{Kind: KindMacro}
	if err := ValidateLocal(cfg); err == nil {
		t.Fatal("macro action without a selected macro accepted")
	}
}

func TestProtectedClickedAreLocked(t *testing.T) {
	cfg := DefaultProfileConfig(0x11)
	cfg.Buttons[11] = Button{Kind: KindMouse, Code: [3]int{16, 8, 0}}
	if err := ValidateLocal(cfg); err == nil {
		t.Fatal("left click assignment accepted")
	}
}

func TestLODUsesOnlyTheCapturedPresets(t *testing.T) {
	if got := SupportedLODValues(); len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("supported LOD values = %v, want [1 2]", got)
	}
	for mm, want := range map[int]byte{1: 0x01, 2: 0x02} {
		if !ValidLOD(mm) {
			t.Errorf("LOD %d mm is rejected", mm)
		}
		got, ok := LODValue(mm)
		if !ok || got != want {
			t.Errorf("LOD %d mm value = %#x/%v, want %#x", mm, got, ok, want)
		}
	}
	if ValidLOD(3) || ValidLOD(0) || ValidLOD(0x0c) {
		t.Fatal("an unconfirmed LOD value is accepted")
	}
	if EncodeLOD(3, func() byte { return 9 }) != nil {
		t.Fatal("EncodeLOD produced a packet for an unconfirmed value")
	}
	cfg := DefaultProfileConfig(0x11)
	cfg.Performance.LOD = 3
	if _, err := BuildGroup(GroupLOD, cfg, 0x11, func() byte { return 9 }); err == nil {
		t.Fatal("BuildGroup encoded an unconfirmed LOD value")
	}
	if err := ValidateLocal(cfg); err == nil {
		t.Fatal("ValidateLocal accepted an unconfirmed LOD value")
	}
}

func TestDecodeLODMatchesTheCapturedValueMapping(t *testing.T) {
	for value, want := range map[byte]int{0x01: 1, 0x02: 2} {
		got, ok := DecodeLOD(value)
		if !ok || got != want {
			t.Errorf("DecodeLOD(%#x) = %d/%v, want %d/mm", value, got, ok, want)
		}
	}
	for _, value := range []byte{0x00, 0x03, 0x0c, 0x0e, 0xff} {
		if got, ok := DecodeLOD(value); ok {
			t.Errorf("DecodeLOD(%#x) = %d, want unknown", value, got)
		}
	}
	// The encode and decode tables must be exact inverses.
	for _, mm := range SupportedLODValues() {
		value, ok := LODValue(mm)
		if !ok {
			t.Fatalf("LODValue(%d) rejected", mm)
		}
		if got, ok := DecodeLOD(value); !ok || got != mm {
			t.Errorf("DecodeLOD(LODValue(%d)) = %d/%v, want %d/true", mm, got, ok, mm)
		}
	}
}

func TestResetIsKnownButNeverPartOfAProfileWrite(t *testing.T) {
	if !IsKnownGroup(GroupReset) {
		t.Fatal("reset group is not known to the transport")
	}
	for _, g := range AllGroups {
		if g == GroupReset {
			t.Fatal("reset group is part of AllGroups")
		}
	}
	if _, err := NormaliseGroups([]string{GroupReset}); err == nil {
		t.Fatal("profile group normalisation accepted the destructive reset group")
	}
	pkts, err := BuildGroup(GroupReset, DefaultProfileConfig(0x11), 0x11, func() byte { return 0x2a })
	if err != nil {
		t.Fatal(err)
	}
	if len(pkts) != 1 || string(pkts[0]) != string(EncodeReset(func() byte { return 0x2a })) {
		t.Fatalf("reset group = % x", pkts)
	}
}
