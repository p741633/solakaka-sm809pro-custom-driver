package sm809pro

import (
	"strings"
	"testing"
)

func TestSupportedIdentitiesAreTheRetained809xGroup(t *testing.T) {
	identities := SupportedIdentities()
	if len(identities) != 3 {
		t.Fatalf("supported identities = %d, want 3", len(identities))
	}
	want := map[uint16]Mode{
		0x809E: ModeWired,
		0x809F: ModeWireless,
		0x809D: ModeBluetooth,
	}
	for _, id := range identities {
		if id.VID != VendorID || id.Group != "809x" {
			t.Errorf("unexpected identity %+v", id)
		}
		if id.Mode == ModeBluetooth {
			if id.ProtocolSupported() {
				t.Errorf("Bluetooth identity claims a configuration protocol: %+v", id)
			}
		} else if !id.ProtocolSupported() {
			t.Errorf("supported identity has no protocol: %+v", id)
		}
		if mode, ok := want[id.PID]; !ok || id.Mode != mode {
			t.Errorf("identity %04x mode = %q, want %q", id.PID, id.Mode, want[id.PID])
		}
		delete(want, id.PID)
	}
	if len(want) != 0 {
		t.Errorf("missing identities: %v", want)
	}
}

func TestModeEvidenceSeparatesWirelessCapturesFromSharedGroups(t *testing.T) {
	if got := VerifiedGroupsForMode(ModeWireless); len(got) != 4 ||
		got[0] != GroupDPI || got[1] != GroupPoll || got[2] != GroupLOD || got[3] != GroupLight {
		t.Fatalf("wireless verified groups = %v", got)
	}
	for _, group := range []string{GroupKeys, GroupDPIColor, GroupPower, GroupSensor} {
		if GroupEvidenceForMode(ModeWireless, group) != "" {
			t.Errorf("wireless group %s claims evidence", group)
		}
	}
	if GroupEvidenceForMode(ModeWireless, GroupDPI) == "" ||
		GroupEvidenceForMode(ModeWireless, GroupPoll) == "" ||
		GroupEvidenceForMode(ModeWireless, GroupLOD) == "" ||
		GroupEvidenceForMode(ModeWireless, GroupLight) == "" {
		t.Error("captured wireless group lost its evidence source")
	}
	if got := VerifiedGroupsForMode(ModeBluetooth); len(got) != 0 {
		t.Errorf("Bluetooth verified groups = %v, want none", got)
	}
	if got := UnverifiedGroupsForMode(ModeBluetooth); len(got) != len(AllGroups) {
		t.Errorf("Bluetooth unverified groups = %v", got)
	}
	if got := GroupEvidenceForMode(ModeWired, GroupLOD); !strings.Contains(got, "72 and 73") {
		t.Errorf("wired LOD evidence = %q, want the wired captures 72/73", got)
	}
	if got := GroupEvidenceForMode(ModeWireless, GroupLOD); !strings.Contains(got, "70 and 71") {
		t.Errorf("wireless LOD evidence = %q, want the receiver captures 70/71", got)
	}
	// The returned slices must not alias the package-level tables.
	got := VerifiedGroupsForMode(ModeWireless)
	got[0] = "mutated"
	if VerifiedGroupsForMode(ModeWireless)[0] != GroupDPI {
		t.Error("wireless verified group slice aliases package state")
	}
}
