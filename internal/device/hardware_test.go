//go:build hardware

// Hardware tests are opt-in and write to the physical mouse. Run them only
// with the SM809 Pro wired and with SM809PRO_HARDWARE_TEST=1. Each test reads
// the current configuration, changes one group, reads the flash back and
// restores the original value.
package device

import (
	"context"
	"os"
	"testing"
	"time"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
)

func hardwareManager(t *testing.T) (*Manager, context.Context, context.CancelFunc, sm809pro.Status) {
	t.Helper()
	if os.Getenv("SM809PRO_HARDWARE_TEST") != "1" {
		t.Skip("set SM809PRO_HARDWARE_TEST=1 to run physical SM809 Pro tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	backend := &RealBackend{}
	mgr := NewManager(backend, nil, "")
	if err := mgr.Rescan(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	v := mgr.View()
	if v.Selected == nil {
		cancel()
		t.Skip("no supported SM809 Pro is connected")
	}
	if v.WriteGate != "ready" {
		cancel()
		t.Fatalf("write gate = %q: %s", v.WriteGate, v.WriteGateDetail)
	}
	if v.Status == nil || !v.Status.Valid {
		cancel()
		t.Fatal("no valid live status")
	}
	return mgr, ctx, cancel, *v.Status
}

// hardwareSeq advances a sequence counter used only by the opt-in tests. The
// firmware ignores an immediately repeated sequence; a time-derived start makes
// repeated test runs very unlikely to begin with the previous command's value.
type hardwareSeq struct{ last int }

func newHardwareSeq() *hardwareSeq {
	return &hardwareSeq{last: int(time.Now().UnixNano()%200) + 20}
}

func (s *hardwareSeq) next() byte {
	s.last = sm809pro.NextAfter(s.last)
	return byte(s.last)
}

func waitPolling(t *testing.T, mgr *Manager, ctx context.Context, hz int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		st, _, err := mgr.ReadStatus(ctx)
		if err == nil && st.PollingHz == hz {
			return
		}
	}
	t.Fatalf("status did not report %d Hz before the deadline", hz)
}

func waitConfigByte(t *testing.T, mgr *Manager, ctx context.Context, offset int, want byte) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last []byte
	for time.Now().Before(deadline) {
		mem, err := mgr.ReadMemory(ctx)
		if err == nil && len(mem.Config) > offset {
			last = mem.Config
			if mem.Config[offset] == want {
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("config byte 0x%02x = % x, want %02x", offset, last, want)
}

func applyPoll(t *testing.T, mgr *Manager, ctx context.Context, seq *hardwareSeq, sensor, hz int) {
	t.Helper()
	cfg := sm809pro.DefaultProfileConfig(sensor)
	cfg.Performance.PollingRateHz = hz
	pkts, err := sm809pro.BuildGroup(sm809pro.GroupPoll, cfg, sensor, seq.next)
	if err != nil {
		t.Fatal(err)
	}
	_, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupPoll, Packets: pkts}})
	if err != nil {
		t.Fatalf("apply polling %d Hz: %v", hz, err)
	}
	if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupPoll {
		t.Fatalf("completed groups = %v", res.CompletedGroups)
	}
}

func TestHardwarePollingRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	sensor := st.Sensor
	originalHz := st.PollingHz
	originalCode, ok := sm809pro.PollingHzToCode(originalHz)
	if !ok {
		t.Fatalf("unsupported current polling rate %d", originalHz)
	}
	targetHz := 125
	if originalHz == targetHz {
		targetHz = 1000
	}
	targetCode, ok := sm809pro.PollingHzToCode(targetHz)
	if !ok {
		t.Fatalf("unsupported target polling rate %d", targetHz)
	}
	restore := true
	defer func() {
		if restore {
			rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer rcancel()
			applyPoll(t, mgr, rctx, seq, sensor, originalHz)
		}
	}()

	applyPoll(t, mgr, ctx, seq, sensor, targetHz)
	waitPolling(t, mgr, ctx, targetHz)
	// The flash update follows the acknowledged command within about a second.
	waitConfigByte(t, mgr, ctx, 0x75, byte(targetCode))

	applyPoll(t, mgr, ctx, seq, sensor, originalHz)
	restore = false
	waitPolling(t, mgr, ctx, originalHz)
	waitConfigByte(t, mgr, ctx, 0x75, byte(originalCode))
}

func TestHardwareKeyMappingRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	mem, err := mgr.ReadMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sm809pro.DecodeMouse(*mem, st.Sensor)
	if err != nil {
		t.Fatal(err)
	}
	original := decoded.Config.Buttons[0]
	// Button 1 is slot 7 of the key packet / flash order.
	const button1Offset = 0x05 + 3*7
	if got := mem.Config[button1Offset : button1Offset+3]; string(got) != string([]byte{byte(original.Code[0]), byte(original.Code[1]), byte(original.Code[2])}) {
		t.Fatalf("flash order assumption failed: button 1 bytes % x, decoded %v", got, original.Code)
	}
	cfg := decoded.Config.Clone()
	cfg.Buttons[0] = sm809pro.Button{Kind: sm809pro.KindKey, Code: [3]int{112, 0, 4}} // 'a'
	pkts, err := sm809pro.BuildGroup(sm809pro.GroupKeys, cfg, st.Sensor, seq.next)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkts) != 2 {
		t.Fatalf("keys group built %d packets, want 2", len(pkts))
	}
	restore := true
	defer func() {
		if restore {
			rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer rcancel()
			restoreCfg := decoded.Config.Clone()
			restoreCfg.Buttons[0] = original
			p, err := sm809pro.BuildGroup(sm809pro.GroupKeys, restoreCfg, st.Sensor, seq.next)
			if err != nil {
				t.Logf("restore build failed: %v", err)
				return
			}
			if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: sm809pro.GroupKeys, Packets: p}}); err != nil {
				t.Logf("restore apply failed: %v", err)
			}
		}
	}()

	if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupKeys, Packets: pkts}}); err != nil {
		t.Fatalf("apply key change: %v", err)
	} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupKeys {
		t.Fatalf("completed groups = %v", res.CompletedGroups)
	}
	waitConfigBytes(t, mgr, ctx, button1Offset, []byte{112, 0, 4})

	restoreCfg := decoded.Config.Clone()
	restoreCfg.Buttons[0] = original
	restorePkts, err := sm809pro.BuildGroup(sm809pro.GroupKeys, restoreCfg, st.Sensor, seq.next)
	if err != nil {
		t.Fatal(err)
	}
	if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupKeys, Packets: restorePkts}}); err != nil {
		t.Fatalf("restore key change: %v", err)
	} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupKeys {
		t.Fatalf("restore completed groups = %v", res.CompletedGroups)
	}
	restore = false
	waitConfigBytes(t, mgr, ctx, button1Offset, []byte{
		byte(original.Code[0]), byte(original.Code[1]), byte(original.Code[2]),
	})
}

func TestHardwareLightingRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	mem, err := mgr.ReadMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sm809pro.DecodeMouse(*mem, st.Sensor)
	if err != nil {
		t.Fatal(err)
	}
	original := decoded.Config.Lighting
	target := original
	target.Mode = sm809pro.LightingModeAlwaysOn
	target.Color = "#112233"
	target.BrightnessSpeed = 0x42
	target.Direction = 0x01

	apply := func(l sm809pro.LightingConfig) {
		t.Helper()
		cfg := decoded.Config.Clone()
		cfg.Lighting = l
		pkts, err := sm809pro.BuildGroup(sm809pro.GroupLight, cfg, st.Sensor, seq.next)
		if err != nil {
			t.Fatal(err)
		}
		if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupLight, Packets: pkts}}); err != nil {
			t.Fatalf("apply lighting %+v: %v", l, err)
		} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupLight {
			t.Fatalf("completed groups = %v", res.CompletedGroups)
		}
	}
	restore := func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer rcancel()
		if original.Mode != sm809pro.LightingModeAlwaysOn {
			mid := original
			mid.Mode = sm809pro.LightingModeAlwaysOn
			cfg := decoded.Config.Clone()
			cfg.Lighting = mid
			pkts, err := sm809pro.BuildGroup(sm809pro.GroupLight, cfg, st.Sensor, seq.next)
			if err != nil {
				t.Logf("restore colour build failed: %v", err)
				return
			}
			if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: sm809pro.GroupLight, Packets: pkts}}); err != nil {
				t.Logf("restore colour apply failed: %v", err)
				return
			}
		}
		cfg := decoded.Config.Clone()
		cfg.Lighting = original
		pkts, err := sm809pro.BuildGroup(sm809pro.GroupLight, cfg, st.Sensor, seq.next)
		if err != nil {
			t.Logf("restore lighting build failed: %v", err)
			return
		}
		if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: sm809pro.GroupLight, Packets: pkts}}); err != nil {
			t.Logf("restore lighting apply failed: %v", err)
		}
	}
	restoreNeeded := true
	defer func() {
		if restoreNeeded {
			restore()
		}
	}()

	apply(target)
	waitLightingMode(t, mgr, ctx, sm809pro.LightingModeAlwaysOn)
	waitConfigBytes(t, mgr, ctx, 0x7F, []byte{0x11, 0x22, 0x33, 0x0F, 0x42})

	restore()
	restoreNeeded = false
	waitLightingMode(t, mgr, ctx, original.Mode)
	waitConfigBytes(t, mgr, ctx, 0x7F, []byte{
		byte(mustHexByte(t, original.Color, 0)),
		byte(mustHexByte(t, original.Color, 2)),
		byte(mustHexByte(t, original.Color, 4)),
		byte(original.Mode),
		byte(original.BrightnessSpeed),
	})
}

func TestHardwareDPIRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	mem, err := mgr.ReadMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sm809pro.DecodeMouse(*mem, st.Sensor)
	if err != nil {
		t.Fatal(err)
	}
	original := decoded.Config.Performance.DPI
	target := original
	targetValue := 800
	if target.Stages[1] == targetValue {
		targetValue = 400
	}
	target.Stages[1] = targetValue
	apply := func(d sm809pro.DPI) {
		t.Helper()
		cfg := decoded.Config.Clone()
		cfg.Performance.DPI = d
		pkts, err := sm809pro.BuildGroup(sm809pro.GroupDPI, cfg, st.Sensor, seq.next)
		if err != nil {
			t.Fatal(err)
		}
		if len(pkts) != 2 {
			t.Fatalf("DPI group built %d packets, want 2", len(pkts))
		}
		if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupDPI, Packets: pkts}}); err != nil {
			t.Fatalf("apply DPI: %v", err)
		} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupDPI {
			t.Fatalf("completed groups = %v", res.CompletedGroups)
		}
	}
	restoreNeeded := true
	defer func() {
		if restoreNeeded {
			rctx, rcancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer rcancel()
			cfg := decoded.Config.Clone()
			cfg.Performance.DPI = original
			pkts, err := sm809pro.BuildGroup(sm809pro.GroupDPI, cfg, st.Sensor, seq.next)
			if err != nil {
				t.Logf("restore DPI build failed: %v", err)
				return
			}
			if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: sm809pro.GroupDPI, Packets: pkts}}); err != nil {
				t.Logf("restore DPI apply failed: %v", err)
			}
		}
	}()

	apply(target)
	code := targetValue/100 - 1
	// DPI X and Y are both stored; stage 2 is slot index 1.
	waitConfigBytes(t, mgr, ctx, 0x3D+2, []byte{byte(code), 0x00})
	waitConfigBytes(t, mgr, ctx, 0x4D+2, []byte{byte(code), 0x00})

	apply(original)
	restoreNeeded = false
	code = original.Stages[1]/100 - 1
	waitConfigBytes(t, mgr, ctx, 0x3D+2, []byte{byte(code), 0x00})
	waitConfigBytes(t, mgr, ctx, 0x4D+2, []byte{byte(code), 0x00})
}

func TestHardwarePowerAndSensorRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	mem, err := mgr.ReadMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sm809pro.DecodeMouse(*mem, st.Sensor)
	if err != nil {
		t.Fatal(err)
	}
	original := decoded.Config.Performance
	apply := func(key string, perf sm809pro.PerformanceConfig) {
		t.Helper()
		cfg := decoded.Config.Clone()
		cfg.Performance = perf
		pkts, err := sm809pro.BuildGroup(key, cfg, st.Sensor, seq.next)
		if err != nil {
			t.Fatal(err)
		}
		if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: key, Packets: pkts}}); err != nil {
			t.Fatalf("apply %s: %v", key, err)
		} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != key {
			t.Fatalf("completed groups = %v", res.CompletedGroups)
		}
	}
	restoreAll := func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer rcancel()
		for _, key := range []string{sm809pro.GroupPower, sm809pro.GroupSensor} {
			cfg := decoded.Config.Clone()
			cfg.Performance = original
			pkts, err := sm809pro.BuildGroup(key, cfg, st.Sensor, seq.next)
			if err != nil {
				t.Logf("restore %s build failed: %v", key, err)
				continue
			}
			if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: key, Packets: pkts}}); err != nil {
				t.Logf("restore %s apply failed: %v", key, err)
			}
		}
	}
	restoreNeeded := true
	defer func() {
		if restoreNeeded {
			restoreAll()
		}
	}()
	boolByte := func(b bool) byte {
		if b {
			return 1
		}
		return 0
	}

	targetPower := original
	targetPower.SleepMinutes = 10
	targetPower.MoveWakeup = false
	targetPower.MoveLightOff = false
	apply(sm809pro.GroupPower, targetPower)
	waitConfigBytes(t, mgr, ctx, 0x7A, []byte{10})
	waitConfigBytes(t, mgr, ctx, 0x85, []byte{0, 0})

	apply(sm809pro.GroupPower, original)
	waitConfigBytes(t, mgr, ctx, 0x7A, []byte{byte(original.SleepMinutes)})
	waitConfigBytes(t, mgr, ctx, 0x85, []byte{boolByte(original.MoveWakeup), boolByte(original.MoveLightOff)})

	targetSensor := original
	targetSensor.AngleSnap = true
	targetSensor.MotionSync = false
	targetSensor.Ripple = true
	apply(sm809pro.GroupSensor, targetSensor)
	waitConfigBytes(t, mgr, ctx, 0x77, []byte{1, 0, 1})

	apply(sm809pro.GroupSensor, original)
	restoreNeeded = false
	waitConfigBytes(t, mgr, ctx, 0x77, []byte{
		boolByte(original.AngleSnap), boolByte(original.MotionSync), boolByte(original.Ripple),
	})
}

// USBPcap 70 and 71 captured the vendor application's command 5 through the
// 2.4 GHz receiver, and USBPcap 72 and 73 captured the same command on the
// wired mouse. This opt-in wired test sends that production encoding and
// checks that the firmware accepts it and stores the value at flash offset
// 0x76.
func TestHardwareLODRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	mem, err := mgr.ReadMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sm809pro.DecodeMouse(*mem, st.Sensor)
	if err != nil {
		t.Fatal(err)
	}
	original := decoded.Config.Performance.LOD
	target := 1
	if original == 1 {
		target = 2
	}
	apply := func(lod int) {
		t.Helper()
		cfg := decoded.Config.Clone()
		cfg.Performance.LOD = lod
		pkts, err := sm809pro.BuildGroup(sm809pro.GroupLOD, cfg, st.Sensor, seq.next)
		if err != nil {
			t.Fatal(err)
		}
		if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupLOD, Packets: pkts}}); err != nil {
			t.Fatalf("apply LOD: %v", err)
		} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupLOD {
			t.Fatalf("completed groups = %v", res.CompletedGroups)
		}
	}
	restoreNeeded := true
	defer func() {
		if restoreNeeded {
			rctx, rcancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer rcancel()
			cfg := decoded.Config.Clone()
			cfg.Performance.LOD = original
			pkts, err := sm809pro.BuildGroup(sm809pro.GroupLOD, cfg, st.Sensor, seq.next)
			if err != nil {
				t.Logf("restore LOD build failed: %v", err)
				return
			}
			if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: sm809pro.GroupLOD, Packets: pkts}}); err != nil {
				t.Logf("restore LOD apply failed: %v", err)
			}
		}
	}()
	apply(target)
	waitConfigBytes(t, mgr, ctx, 0x76, []byte{byte(target)})
	apply(original)
	restoreNeeded = false
	waitConfigBytes(t, mgr, ctx, 0x76, []byte{byte(original)})
}

func readHardwareIAP(t *testing.T, mgr *Manager, ctx context.Context, addr uint32, n int) []byte {
	t.Helper()
	d, err := mgr.selectedDevice()
	if err != nil {
		t.Fatal(err)
	}
	roles := findRoles(d)
	if !roles.hasIAP {
		t.Fatal("IAP node is not available")
	}
	h, err := hidraw.Open(roles.iap.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	var out []byte
	for off := 0; off < n; off += sm809pro.IAPReadChunk {
		chunk := n - off
		if chunk > sm809pro.IAPReadChunk {
			chunk = sm809pro.IAPReadChunk
		}
		b, err := sm809pro.ReadIAP(ctx, h, addr+uint32(off), chunk, sm809pro.IAPDelay)
		if err != nil {
			t.Fatalf("IAP read 0x%X: %v", addr+uint32(off), err)
		}
		out = append(out, b...)
	}
	return out
}

// The supplied Windows captures contain no macro operation. This opt-in test
// checks the reference-derived firmware macro path: keys command (button code
// 144), erase command 17 and upload command 16. It reads the macro slot back and
// restores the original key and an erased macro area.
func TestHardwareMacroRoundTrip(t *testing.T) {
	mgr, ctx, cancel, st := hardwareManager(t)
	defer cancel()
	seq := newHardwareSeq()
	mem, err := mgr.ReadMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sm809pro.DecodeMouse(*mem, st.Sensor)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Config.Macros) != 0 {
		t.Skip("this test erases the firmware macro area; run it only when no firmware macros are stored")
	}
	m := sm809pro.Macro{
		ID: "hardware-test", Name: "Hardware test", ExecuteType: 1,
		Events: []sm809pro.MacroEvent{
			{Index: 0, Type: "keydown", Code: 4, Delay: 0},
			{Index: 1, Type: "keyup", Code: 4, Delay: 0},
		},
	}
	if err := sm809pro.ValidateMacro(m); err != nil {
		t.Fatal(err)
	}
	cfg := decoded.Config.Clone()
	cfg.Buttons[0] = sm809pro.Button{Kind: sm809pro.KindMacro, MacroID: m.ID}
	cfg.Macros = []sm809pro.Macro{m}
	pkts, err := sm809pro.BuildGroup(sm809pro.GroupKeys, cfg, st.Sensor, seq.next)
	if err != nil {
		t.Fatal(err)
	}
	if len(pkts) != 4 {
		t.Fatalf("macro keys group built %d packets, want 4 (two key + erase + one macro)", len(pkts))
	}
	restore := func() {
		rctx, rcancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer rcancel()
		codes, _, err := sm809pro.ResolveButtons(decoded.Config)
		if err != nil {
			t.Logf("restore resolve failed: %v", err)
			return
		}
		restorePkts := sm809pro.EncodeKeys(codes, seq.next)
		restorePkts = append(restorePkts, sm809pro.EncodeMacroErase(seq.next))
		if _, _, err := mgr.ApplyGroups(rctx, []CommandGroup{{Key: sm809pro.GroupKeys, Packets: restorePkts}}); err != nil {
			t.Logf("restore key+erase failed: %v", err)
		}
	}
	restoreNeeded := true
	defer func() {
		if restoreNeeded {
			restore()
		}
	}()

	if _, res, err := mgr.ApplyGroups(ctx, []CommandGroup{{Key: sm809pro.GroupKeys, Packets: pkts}}); err != nil {
		t.Fatalf("apply macro: %v", err)
	} else if len(res.CompletedGroups) != 1 || res.CompletedGroups[0] != sm809pro.GroupKeys {
		t.Fatalf("completed groups = %v", res.CompletedGroups)
	}
	// Button 1 is slot 7 in the key packet/flash order.
	waitConfigBytes(t, mgr, ctx, 0x05+3*7, []byte{144, 0x11, 0})
	want := sm809pro.EncodeMacroEvents(m)
	deadline := time.Now().Add(10 * time.Second)
	for {
		mm, err := mgr.ReadMemory(ctx)
		if err == nil && len(mm.Macros[1]) >= len(want) && string(mm.Macros[1][:len(want)]) == string(want) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("macro slot was not read back; want % X", want)
		}
		time.Sleep(300 * time.Millisecond)
	}

	restore()
	restoreNeeded = false
	orig := decoded.Config.Buttons[0].Code
	waitConfigBytes(t, mgr, ctx, 0x05+3*7, []byte{byte(orig[0]), byte(orig[1]), byte(orig[2])})
	deadline = time.Now().Add(10 * time.Second)
	for {
		slot := readHardwareIAP(t, mgr, ctx, 0x7D000, 16)
		erased := true
		for _, b := range slot {
			if b != 0xFF {
				erased = false
				break
			}
		}
		if erased {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("macro slot after restore = % X, want erased 0xFF", slot)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func mustHexByte(t *testing.T, color string, offset int) int {
	t.Helper()
	if len(color) != 7 || color[0] != '#' {
		t.Fatalf("invalid colour %q", color)
	}
	v := 0
	for _, c := range color[1+offset : 3+offset] {
		v <<= 4
		switch {
		case c >= '0' && c <= '9':
			v |= int(c - '0')
		case c >= 'a' && c <= 'f':
			v |= int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v |= int(c-'A') + 10
		default:
			t.Fatalf("invalid colour %q", color)
		}
	}
	return v
}

func waitLightingMode(t *testing.T, mgr *Manager, ctx context.Context, mode int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		st, _, err := mgr.ReadStatus(ctx)
		if err == nil && st.LightingMode == mode {
			return
		}
	}
	t.Fatalf("status did not report lighting mode %d before the deadline", mode)
}

func waitConfigBytes(t *testing.T, mgr *Manager, ctx context.Context, offset int, want []byte) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last []byte
	for time.Now().Before(deadline) {
		mem, err := mgr.ReadMemory(ctx)
		if err == nil && len(mem.Config) >= offset+len(want) {
			last = mem.Config[offset : offset+len(want)]
			if string(last) == string(want) {
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatalf("config bytes at 0x%02x = % x, want % x", offset, last, want)
}

// Compile-time guard: the hardware tests use the same read-only memory path
// as the application.
var _ = sm809pro.ConfigAddr
