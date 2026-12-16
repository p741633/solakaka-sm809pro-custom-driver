package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeKWin struct {
	pointers    []string
	props       map[string]string // "event10.vendor" -> "u 1267"
	doubleClick string
	calls       []string
	emits       []string
	listErr     error
}

func newFakeKWin() *fakeKWin {
	f := &fakeKWin{
		pointers: []string{"event10", "event11"},
		props:    map[string]string{},
	}
	add := func(event, prop, value string) {
		f.props[event+"."+prop] = value
	}
	for _, event := range []string{"event10", "event11"} {
		add(event, "vendor", "u 1267")
		add(event, "product", "u 32926")
		add(event, "pointer", "b true")
		add(event, "name", `s "E-Signal USB Gaming Mouse"`)
		add(event, "supportsNaturalScroll", "b true")
		add(event, "naturalScroll", "b false")
		add(event, "scrollFactor", "d 1")
	}
	add("event10", "supportsPointerAcceleration", "b true")
	add("event10", "supportsPointerAccelerationProfileAdaptive", "b true")
	add("event10", "supportsPointerAccelerationProfileFlat", "b true")
	add("event10", "pointerAcceleration", "d 0")
	add("event10", "pointerAccelerationProfileAdaptive", "b true")
	add("event10", "pointerAccelerationProfileFlat", "b false")
	add("event11", "supportsPointerAcceleration", "b false")
	return f
}

func (f *fakeKWin) run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if name == "kreadconfig6" {
		if f.doubleClick == "" {
			return []byte("\n"), nil
		}
		return []byte(f.doubleClick + "\n"), nil
	}
	if name == "kwriteconfig6" {
		f.doubleClick = args[len(args)-1]
		return nil, nil
	}
	if name != "busctl" {
		return nil, errors.New("unexpected command " + name)
	}
	if len(args) < 3 || args[0] != "--user" {
		return nil, errors.New("unexpected busctl invocation")
	}
	switch args[1] {
	case "call":
		if f.listErr != nil {
			return nil, f.listErr
		}
		if len(args) >= 6 && args[3] == kwinInputDeviceRoot && args[4] == kwinInputDeviceManager {
			quoted := make([]string, 0, len(f.pointers))
			for _, p := range f.pointers {
				quoted = append(quoted, `"`+p+`"`)
			}
			return []byte("as " + itoa(len(f.pointers)) + " " + strings.Join(quoted, " ") + "\n"), nil
		}
		return nil, errors.New("unexpected call")
	case "get-property":
		// args: --user get-property SERVICE PATH INTERFACE PROPERTY
		event := strings.TrimPrefix(args[3], kwinInputDevicePrefix)
		v, ok := f.props[event+"."+args[5]]
		if !ok {
			return nil, errors.New("no such property")
		}
		return []byte(v + "\n"), nil
	case "set-property":
		// args: --user set-property SERVICE PATH INTERFACE PROPERTY TYPE VALUE
		event := strings.TrimPrefix(args[3], kwinInputDevicePrefix)
		f.props[event+"."+args[5]] = args[6] + " " + args[7]
		return nil, nil
	case "emit":
		f.emits = append(f.emits, strings.Join(args[2:], " "))
		return nil, nil
	default:
		return nil, errors.New("unexpected busctl command")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func newTestKWin(f *fakeKWin) *KWin {
	return &KWin{
		Run:      f.run,
		LookPath: func(string) (string, error) { return "/usr/bin/fake", nil },
	}
}

func TestKWinReadSelectsTheAcceleratingTargetPointer(t *testing.T) {
	f := newFakeKWin()
	k := newTestKWin(f)
	info, err := k.Read(context.Background(), 0x04f3, 0x809e)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Available || info.Device == nil {
		t.Fatalf("not available: %+v", info)
	}
	if info.Device.SysName != "event10" {
		t.Fatalf("selected %q, want event10 (the pointer with acceleration support)", info.Device.SysName)
	}
	if info.Device.Vendor != 1267 || info.Device.Product != 32926 {
		t.Fatalf("wrong device identity: %+v", info.Device)
	}
	if !info.Device.SupportsPointerAcceleration || info.Device.ScrollFactor != 1 {
		t.Fatalf("wrong properties: %+v", info.Device)
	}
	if info.DoubleClick.IntervalMS != KWinDoubleClickDefault || info.DoubleClick.Explicit {
		t.Fatalf("double-click default = %+v", info.DoubleClick)
	}
	if !info.Tools.Busctl || !info.Tools.KReadConfig6 || !info.Tools.KWriteConfig {
		t.Fatalf("tools = %+v", info.Tools)
	}
	if len(info.ScrollFactors) == 0 {
		t.Fatal("scroll presets were not returned")
	}
}

func TestKWinReadDoesNotExposeUnrelatedPointers(t *testing.T) {
	f := newFakeKWin()
	f.props["event11.vendor"] = "u 3599"
	f.props["event11.product"] = "u 3"
	k := newTestKWin(f)
	info, err := k.Read(context.Background(), 0x04f3, 0x809e)
	if err != nil {
		t.Fatal(err)
	}
	if info.Device == nil || info.Device.SysName != "event10" {
		t.Fatalf("device = %+v", info.Device)
	}
}

func TestKWinReadReportsMultipleCandidatesInsteadOfGuessing(t *testing.T) {
	f := newFakeKWin()
	f.pointers = []string{"event10", "event12"}
	f.props["event12.vendor"] = "u 1267"
	f.props["event12.product"] = "u 32926"
	f.props["event12.pointer"] = "b true"
	f.props["event12.supportsPointerAcceleration"] = "b true"
	f.props["event12.name"] = `s "E-Signal USB Gaming Mouse" platform`
	k := newTestKWin(f)
	info, err := k.Read(context.Background(), 0x04f3, 0x809e)
	if err != nil {
		t.Fatal(err)
	}
	if info.Available || info.Device != nil || !info.Multiple {
		t.Fatalf("multiple devices were guessed at: %+v", info)
	}
	if len(info.CandidateSysNames) != 2 {
		t.Fatalf("candidate names = %v", info.CandidateSysNames)
	}
}

func TestKWinReadUnavailableIsNotAnError(t *testing.T) {
	f := newFakeKWin()
	f.listErr = errors.New("KWin is not running")
	k := newTestKWin(f)
	info, err := k.Read(context.Background(), 0x04f3, 0x809e)
	if err != nil {
		t.Fatalf("unavailable integration returned hard error: %v", err)
	}
	if info.Available || info.Device != nil {
		t.Fatalf("info = %+v", info)
	}
	if !strings.Contains(info.Reason, "not reachable") {
		t.Fatalf("reason = %q", info.Reason)
	}
}

func TestKWinApplyWritesVerifiesAndNotifies(t *testing.T) {
	f := newFakeKWin()
	k := newTestKWin(f)
	accel := 0.25
	adaptive := false
	scroll := 2.0
	natural := true
	doubleClick := 500
	info, applied, err := k.Apply(context.Background(), 0x04f3, 0x809e, KWinChange{
		PointerAcceleration:   &accel,
		AccelerationEnabled:   &adaptive,
		ScrollFactor:          &scroll,
		NaturalScroll:         &natural,
		DoubleClickIntervalMS: &doubleClick,
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Device == nil || info.Device.PointerAcceleration != 0.25 || info.Device.ScrollFactor != 2 || !info.Device.NaturalScroll {
		t.Fatalf("readback = %+v", info.Device)
	}
	if info.Device.PointerAccelerationProfileAdaptive || !info.Device.PointerAccelerationProfileFlat {
		t.Fatalf("acceleration profile was not disabled: %+v", info.Device)
	}
	if info.DoubleClick.IntervalMS != 500 || !info.DoubleClick.Explicit {
		t.Fatalf("double-click readback = %+v", info.DoubleClick)
	}
	for _, want := range []string{"pointerAcceleration", "pointerAccelerationProfileAdaptive", "pointerAccelerationProfileFlat", "scrollFactor", "naturalScroll", "DoubleClickInterval"} {
		found := false
		for _, got := range applied {
			if got == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("applied list %v is missing %q", applied, want)
		}
	}
	if len(f.emits) != 1 || !strings.Contains(f.emits[0], "notifyChange ii 3 0") {
		t.Fatalf("KGlobalSettings notification = %v", f.emits)
	}
	if f.doubleClick != "500" {
		t.Fatalf("kdeglobals double-click value = %q", f.doubleClick)
	}
}

func TestKWinApplyRejectsInvalidValuesBeforeWriting(t *testing.T) {
	cases := []struct {
		name   string
		change KWinChange
		want   string
	}{
		{name: "acceleration too high", change: KWinChange{PointerAcceleration: fp(2)}, want: "between"},
		{name: "scroll factor not a preset", change: KWinChange{ScrollFactor: fp(0.2)}, want: "preset"},
		{name: "double click too small", change: KWinChange{DoubleClickIntervalMS: ip(50)}, want: "between"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeKWin()
			k := newTestKWin(f)
			_, applied, err := k.Apply(context.Background(), 0x04f3, 0x809e, tc.change)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want text %q", err, tc.want)
			}
			if len(applied) != 0 {
				t.Fatalf("invalid request reported applied properties: %v", applied)
			}
			for _, call := range f.calls {
				if strings.Contains(call, "set-property") || strings.Contains(call, "kwriteconfig6") {
					t.Fatalf("invalid request wrote something: %s", call)
				}
			}
		})
	}
}

func TestKWinApplyNoOpReportsNothingApplied(t *testing.T) {
	f := newFakeKWin()
	k := newTestKWin(f)
	scroll := 1.0
	_, applied, err := k.Apply(context.Background(), 0x04f3, 0x809e, KWinChange{ScrollFactor: &scroll})
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("no-op reported applied = %v", applied)
	}
}

func TestKWinReadDoubleClickExplicitValue(t *testing.T) {
	f := newFakeKWin()
	f.doubleClick = "650"
	k := newTestKWin(f)
	dc := k.readDoubleClick(context.Background(), true)
	if !dc.Available || !dc.Explicit || dc.IntervalMS != 650 {
		t.Fatalf("double-click = %+v", dc)
	}
}

func fp(v float64) *float64 { return &v }
func ip(v int) *int         { return &v }
