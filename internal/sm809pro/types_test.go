package sm809pro

import "testing"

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
		if id.VID != VendorID || id.Group != "809x" || !id.ProtocolSupported() {
			t.Errorf("unexpected identity %+v", id)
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
