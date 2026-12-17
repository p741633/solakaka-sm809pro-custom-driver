package sm809pro

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
)

// Command group keys. A group is a set of packets that must be written as one
// logical configuration change for diff/ledger purposes.
const (
	GroupKeys     = "keys"
	GroupDPI      = "dpi"
	GroupDPIColor = "dpiColors"
	GroupPoll     = "poll"
	GroupLOD      = "lod"
	GroupPower    = "power"
	GroupSensor   = "sensor"
	GroupLight    = "light"
	// GroupReset is the firmware factory reset (command 15). It is deliberately
	// not part of AllGroups or any page shortcut: it is a destructive,
	// standalone operation, never part of "write entire profile".
	GroupReset = "reset"
)

// AllGroups is the canonical send order. It is also the list used by the
// "write entire profile" action.
var AllGroups = []string{GroupKeys, GroupDPI, GroupDPIColor, GroupPoll, GroupLOD, GroupPower, GroupSensor, GroupLight}

// PerformanceGroups is the group set edited on the Performance page.
var PerformanceGroups = []string{GroupDPI, GroupDPIColor, GroupPoll, GroupLOD, GroupPower, GroupSensor}

// GroupLabels are UI labels for the command groups.
var GroupLabels = map[string]string{
	GroupKeys:     "Button mapping and macros",
	GroupDPI:      "DPI stages and active stage",
	GroupDPIColor: "DPI stage colors",
	GroupPoll:     "Polling rate",
	GroupLOD:      "Lift-off distance",
	GroupPower:    "Power and movement",
	GroupSensor:   "Sensor options",
	GroupLight:    "Lighting",
	GroupReset:    "Factory reset",
}

// IsKnownGroup reports whether key is a command group accepted by the
// transport. Reset is known but is kept out of AllGroups so profile writes
// can never include it.
func IsKnownGroup(key string) bool {
	if key == GroupReset {
		return true
	}
	for _, k := range AllGroups {
		if k == key {
			return true
		}
	}
	return false
}

// PacketGroup is a built group ready for the transport.
type PacketGroup struct {
	Key     string
	Packets [][]byte
}

// BuildGroup builds the packets for one command group. seq must advance once
// per packet; the caller must reserve enough sequences for the exact group
// count before using real sequence values.
func BuildGroup(key string, pc ProfileConfig, sensorType int, seq func() byte) ([][]byte, error) {
	switch key {
	case GroupKeys:
		codes, assigned, err := ResolveButtons(pc)
		if err != nil {
			return nil, err
		}
		pkts := EncodeKeys(codes, seq)
		if len(assigned) > 0 {
			pkts = append(pkts, EncodeMacroErase(seq))
			btns := make([]int, 0, len(assigned))
			for b := range assigned {
				btns = append(btns, b)
			}
			sort.Ints(btns)
			for _, b := range btns {
				pkts = append(pkts, EncodeMacroUpload(b, assigned[b], seq)...)
			}
		}
		return pkts, nil
	case GroupDPI:
		if _, ok := Sensors[sensorType]; !ok {
			return nil, fmt.Errorf("sensor type 0x%02x is not known; refusing to encode DPI", sensorType)
		}
		levels := make([]int, 0, DPIStorageSlots)
		for _, v := range pc.Performance.DPI.Stages {
			levels = append(levels, v)
		}
		cur := pc.Performance.DPI.ActiveStage - 1
		if cur < 0 {
			cur = 0
		}
		return [][]byte{
			EncodeDPI(2, levels, pc.Performance.DPI.StageCount, cur, sensorType, seq),
			EncodeDPI(18, levels, pc.Performance.DPI.StageCount, cur, sensorType, seq),
		}, nil
	case GroupDPIColor:
		var colors [8]uint32
		for i, s := range pc.Performance.DPI.Colors {
			c, err := ParseColor(s)
			if err != nil {
				return nil, fmt.Errorf("DPI color %d: %w", i+1, err)
			}
			colors[i] = c
		}
		return [][]byte{EncodeDPIColors(colors, seq)}, nil
	case GroupPoll:
		code, ok := PollingHzToCode(pc.Performance.PollingRateHz)
		if !ok {
			return nil, fmt.Errorf("polling rate %d Hz has no protocol code", pc.Performance.PollingRateHz)
		}
		return [][]byte{EncodePollRate(code, seq)}, nil
	case GroupLOD:
		if !ValidLOD(pc.Performance.LOD) {
			return nil, fmt.Errorf("lift-off distance %d mm has no captured command-5 encoding; supported values are %v", pc.Performance.LOD, SupportedLODValues())
		}
		packet := EncodeLOD(pc.Performance.LOD, seq)
		if packet == nil {
			return nil, fmt.Errorf("lift-off distance %d mm has no captured command-5 encoding", pc.Performance.LOD)
		}
		return [][]byte{packet}, nil
	case GroupPower:
		if pc.Performance.SleepMinutes < 1 || pc.Performance.SleepMinutes > 20 {
			return nil, errors.New("sleep time must be 1..20 minutes")
		}
		return [][]byte{EncodePower(pc.Performance.SleepMinutes, pc.Performance.MoveWakeup, pc.Performance.MoveLightOff, seq)}, nil
	case GroupSensor:
		return [][]byte{EncodeSensor(pc.Performance.AngleSnap, pc.Performance.MotionSync, pc.Performance.Ripple, seq)}, nil
	case GroupLight:
		if !ValidLightingMode(pc.Lighting.Mode) {
			return nil, fmt.Errorf("lighting mode %d is not one of the firmware modes 0..7 or 15", pc.Lighting.Mode)
		}
		color, err := ParseColor(pc.Lighting.Color)
		if err != nil {
			return nil, fmt.Errorf("lighting colour: %w", err)
		}
		return [][]byte{EncodeLighting(pc.Lighting.Mode, color, byte(pc.Lighting.BrightnessSpeed), byte(pc.Lighting.Direction), seq)}, nil
	case GroupReset:
		packet := EncodeReset(seq)
		if packet == nil {
			return nil, errors.New("factory reset packet could not be encoded")
		}
		return [][]byte{packet}, nil
	default:
		return nil, fmt.Errorf("unknown command group %q", key)
	}
}

// GroupSignature is a deterministic digest of the packets for a group. The
// sequence values are zeroed for the signature; real sequence values change
// only packet metadata, not the configuration being compared.
func GroupSignature(key string, pc ProfileConfig, sensorType int) (string, error) {
	zero := func() byte { return 0 }
	pkts, err := BuildGroup(key, pc, sensorType, zero)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = h.Write([]byte(key))
	_, _ = h.Write([]byte{0})
	for _, p := range pkts {
		// Use the wire payload so the 32-byte macro encoder artifact does not
		// change the signature relative to what is actually sent.
		wire, err := WirePayload(p)
		if err != nil {
			return "", err
		}
		_, _ = h.Write(wire)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CountPackets returns the number of packets for the selected groups. It
// builds them with a dummy sequence, so it is deterministic and sends nothing.
func CountPackets(keys []string, pc ProfileConfig, sensorType int) (int, error) {
	zero := func() byte { return 0 }
	total := 0
	for _, k := range keys {
		pkts, err := BuildGroup(k, pc, sensorType, zero)
		if err != nil {
			return 0, err
		}
		total += len(pkts)
	}
	return total, nil
}

// BuildGroups builds all selected groups with one advancing sequence function.
func BuildGroups(keys []string, pc ProfileConfig, sensorType int, seq func() byte) ([]PacketGroup, error) {
	out := make([]PacketGroup, 0, len(keys))
	for _, k := range keys {
		pkts, err := BuildGroup(k, pc, sensorType, seq)
		if err != nil {
			return nil, err
		}
		out = append(out, PacketGroup{Key: k, Packets: pkts})
	}
	return out, nil
}

// PageGroups maps an API page/action name to its command groups. "all" is an
// explicit full-profile write, not a page shortcut.
var PageGroups = map[string][]string{
	"keys":        {GroupKeys},
	"performance": PerformanceGroups,
	"lighting":    {GroupLight},
	"all":         AllGroups,
}

// NormaliseGroups validates an API-provided group list and expands a known
// page alias. It does not allow unknown groups.
func NormaliseGroups(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, errors.New("no command groups selected")
	}
	var out []string
	seen := map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	known := map[string]bool{}
	for _, k := range AllGroups {
		known[k] = true
	}
	for _, k := range in {
		if groups, ok := PageGroups[k]; ok {
			for _, g := range groups {
				add(g)
			}
			continue
		}
		if !known[k] {
			return nil, fmt.Errorf("unknown command group %q", k)
		}
		add(k)
	}
	return out, nil
}
