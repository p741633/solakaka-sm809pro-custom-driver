package sm809pro

import (
	"testing"
	"time"
)

func TestStatusParseAndPollingOptions(t *testing.T) {
	raw := []byte{4, 1, 3, 2, 80, 0, 15, 0, 1, 0x11}
	st, err := ParseStatus(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Link || st.DPILevel != 3 || st.PollingHz != 500 || st.Battery != 80 || st.LightingMode != 15 || st.SensorName != "PAW3311" {
		t.Fatalf("parsed status = %+v", st)
	}
	if got := SupportedPollingRates(st.MaxPollingCode); len(got) != 4 || got[3] != 1000 {
		t.Fatalf("polling options = %v", got)
	}
}

func TestBatteryFilterSettlesAndSmooths(t *testing.T) {
	f := &StatusFilter{}
	now := time.Unix(1000, 0)
	base := func(b, charge int) Status {
		return Status{
			Valid: true, Link: true, DPILevel: 2, PollingCode: 1, PollingHz: 1000,
			Battery: b, BatteryValid: true, Charge: charge, LightingMode: 15,
			MaxPollingCode: 1, MaxPollingHz: 1000, Sensor: 0x11, SensorKnown: true,
		}
	}
	first := f.Apply(base(0, ChargeBattery), now)
	if first.BatteryValid {
		t.Fatal("start-up 0% reading was exposed as valid")
	}
	if !first.Link {
		t.Fatal("link state was lost while settling")
	}
	// Still settling at 10 s.
	s := f.Apply(base(70, ChargeBattery), now.Add(10*time.Second))
	if s.BatteryValid {
		t.Fatal("battery became valid before the settle window ended")
	}
	// Settled at 16 s: first non-settled value is seeded and shown.
	s = f.Apply(base(70, ChargeBattery), now.Add(16*time.Second))
	if !s.BatteryValid || s.Battery != 70 {
		t.Fatalf("settled battery = %d valid=%v", s.Battery, s.BatteryValid)
	}
	// A +10% jump on battery is against the expected direction: it must hold
	// for 30 minutes.
	if s = f.Apply(base(80, ChargeBattery), now.Add(17*time.Second)); s.Battery != 70 {
		t.Fatalf("unheld rise accepted: %d", s.Battery)
	}
	if s = f.Apply(base(80, ChargeBattery), now.Add(17*time.Second+30*time.Minute)); s.Battery != 80 {
		t.Fatalf("held rise not accepted: %d", s.Battery)
	}
	// A full charge state forces 100%.
	if s = f.Apply(base(90, ChargeFull), now.Add(18*time.Second+30*time.Minute)); s.Battery != 100 || s.Charge != ChargeFull {
		t.Fatalf("full charge = %d/%d", s.Battery, s.Charge)
	}
	// A link drop preserves the last known values.
	offline := base(10, ChargeBattery)
	offline.Link = false
	if s = f.Apply(offline, now.Add(19*time.Second+30*time.Minute)); s.Battery != 100 || s.Charge != ChargeFull {
		t.Fatalf("offline values overwritten: %+v", s)
	}
	// Reconnecting resets the settle timer but holds the last known value
	// instead of presenting the firmware's start-up glitch.
	if s = f.Apply(base(60, ChargeBattery), now.Add(20*time.Second+30*time.Minute)); !s.BatteryValid || s.Battery != 100 {
		t.Fatalf("reconnect battery = %d valid=%v", s.Battery, s.BatteryValid)
	}
}

func TestChargeLabel(t *testing.T) {
	if ChargeLabel(ChargeBattery) != "On battery" || ChargeLabel(ChargeCharging) != "Charging" || ChargeLabel(ChargeFull) != "Fully charged" || ChargeLabel(ChargeUnknown) != "Unknown" {
		t.Fatal("charge labels wrong")
	}
}
