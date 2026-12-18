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

func TestPowerDownTimeUsesOnlyTheCapturedOptions(t *testing.T) {
	want := []int{20, 10, 8, 5, 4, 3, 2, 1}
	got := SupportedSleepMinutes()
	if len(got) != len(want) {
		t.Fatalf("supported power down times = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("supported power down times = %v, want %v", got, want)
		}
	}
	// The returned slice must not alias package state.
	got[0] = 99
	if SupportedSleepMinutes()[0] != 20 {
		t.Fatal("supported power down time slice aliases package state")
	}
	for _, minutes := range want {
		if !ValidSleepMinutes(minutes) {
			t.Errorf("power down time %d minutes is rejected", minutes)
		}
		pkt := EncodePower(minutes, true, true, func() byte { return 9 })
		if pkt == nil {
			t.Fatalf("EncodePower(%d) returned nil", minutes)
		}
		if pkt[4] != byte(minutes) {
			t.Errorf("EncodePower(%d) body byte = %d, want the minute count", minutes, pkt[4])
		}
	}
	for _, minutes := range []int{0, 6, 7, 9, 11, 19, 21, 255} {
		if ValidSleepMinutes(minutes) {
			t.Errorf("unsupported power down time %d minutes is accepted", minutes)
		}
		if EncodePower(minutes, true, true, func() byte { return 9 }) != nil {
			t.Errorf("EncodePower encoded unsupported %d minutes", minutes)
		}
	}
	if DefaultSleepMinutes != 20 {
		t.Fatalf("default power down time = %d, want 20 (factory read-back)", DefaultSleepMinutes)
	}
	cfg := DefaultProfileConfig(0x11)
	cfg.Performance.SleepMinutes = 6
	if _, err := BuildGroup(GroupPower, cfg, 0x11, func() byte { return 9 }); err == nil {
		t.Fatal("BuildGroup encoded an unsupported power down time")
	}
	if err := ValidateLocal(cfg); err == nil {
		t.Fatal("ValidateLocal accepted an unsupported power down time")
	}
}

func TestNormalizeSleepMinutesMapsLegacyValues(t *testing.T) {
	for in, want := range map[int]int{
		20: 20, 10: 10, 8: 8, 5: 5, 4: 4, 3: 3, 2: 2, 1: 1,
		6: 5, 7: 8, 9: 10, 11: 10, 12: 10, 13: 10, 14: 10, 15: 20,
		16: 20, 19: 20, 21: 20, 0: 20, -1: 20, 255: 20,
	} {
		if got := NormalizeSleepMinutes(in); got != want {
			t.Errorf("NormalizeSleepMinutes(%d) = %d, want %d", in, got, want)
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
