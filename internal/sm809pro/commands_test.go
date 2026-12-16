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
