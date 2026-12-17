// Package sm809pro is the reverse-engineered protocol implementation for the
// SOLAKAKA SM809 Pro (Elan VID 0x04F3, Beken BK3633 firmware).
//
// It is independent of the desktop UI, the local HTTP API and the Linux HID
// transport. The packet encoders are a byte-for-byte port of the reference
// project (maxim4ik163/SM809-Control) and the vendor web driver it mirrors.
package sm809pro

import (
	"errors"
	"fmt"
	"sort"
)

const (
	VendorID = 0x04F3

	VendorUsagePage = 0x000A

	StatusInputReportID   = 0x04
	StatusFeatureReportID = 0x05
	CommandReportID       = 0x06
	IAPReportID           = 0xBF

	// CommandReportDataLen is the number of command bytes after the report ID.
	CommandReportDataLen = 31
	// CommandReportLen includes the report ID and is the wire report length.
	CommandReportLen = CommandReportDataLen + 1
	// IAPReportDataLen is the feature-report payload used for the read-only
	// flash/IAP channel. The report itself is one byte longer.
	IAPReportDataLen = 135
	IAPReportLen     = IAPReportDataLen + 1

	// The physical SM809 Pro enumerates 18 assignable buttons. The Windows
	// application's key writes carry two packets of nine three-byte actions
	// each (verified from the USBPcap captures). The 16-button web-driver
	// protocol documented by the reference project is therefore not enough to
	// preserve buttons 17 and 18.
	NumButtons = 18

	// The SM809 web configuration exposes six DPI stages. The firmware has
	// storage for eight, so the eight-entry arrays retain unused slots.
	MaxDPILevels    = 6
	DPIStorageSlots = 8

	MacroMaxData    = 15 * 25 // 15 packets of 25 bytes
	MacroMaxActions = MacroMaxData / 3
	MacroPacketData = 25
	MaxDelayMs      = 4095

	cmdKeys       = 1
	cmdDPI        = 2
	cmdDPIColors  = 3
	cmdPollRate   = 4
	cmdLOD        = 5
	cmdLighting   = 6
	cmdPower      = 7
	cmdSensor     = 8
	cmdDebounce   = 9
	cmdZones      = 10
	cmdReset      = 15
	cmdMacroData  = 16
	cmdMacroErase = 17

	cmdReportID = CommandReportID
)

// Lift-off distance presets confirmed by the Windows USBPcap captures.
//
// Command 5 has the same four-byte prefix as the web-driver reference
// ({cmd, seq, sub=1, millimetres}) and the reference's 0xFF padding:
//
//	06 05 seq 01 <checksum> 01 ff ...   # USBPcap 70 (receiver), 2 -> 1 mm
//	06 05 seq 01 <checksum> 02 ff ...   # USBPcap 71 (receiver), 1 -> 2 mm
//	06 05 seq 01 <checksum> 01 ff ...   # USBPcap 72 (wired),    2 -> 1 mm
//	06 05 seq 01 <checksum> 02 ff ...   # USBPcap 73 (wired),    1 -> 2 mm
//
// The wired and receiver captures use the same command layout; only the
// sequence, checksum and selected value change. The checksum byte is inserted
// at wire index 4 (after sub) and includes the 0xFF padding, so the captured
// checksum bytes are easy to mistake for a second payload byte. They are not
// payload. Only 1 mm and 2 mm appear in the captures; no other value is
// accepted.
var lodPresets = []struct {
	mm    int
	value byte
}{
	{mm: 1, value: 0x01},
	{mm: 2, value: 0x02},
}

// SupportedLODValues returns the lift-off distances with captured encodings,
// in ascending order. The result is a copy.
func SupportedLODValues() []int {
	out := make([]int, 0, len(lodPresets))
	for _, p := range lodPresets {
		out = append(out, p.mm)
	}
	return out
}

// ValidLOD reports whether mm has a captured command-5 encoding.
func ValidLOD(mm int) bool {
	for _, p := range lodPresets {
		if p.mm == mm {
			return true
		}
	}
	return false
}

// LODValue returns the captured command-5 value byte for one preset.
func LODValue(mm int) (byte, bool) {
	for _, p := range lodPresets {
		if p.mm == mm {
			return p.value, true
		}
	}
	return 0, false
}

// DecodeLOD maps a command-5 value byte (also the byte stored in the wired
// settings flash at 0x76) back to millimetres. Only the values observed in
// USBPcap 70-73 are accepted; anything else is unknown rather than silently
// defaulted.
func DecodeLOD(value byte) (int, bool) {
	for _, p := range lodPresets {
		if p.value == value {
			return p.mm, true
		}
	}
	return 0, false
}

// KeyCode is the three-byte action assigned to one physical button.
type KeyCode [3]byte

// Unassigned is the disabled/unset button value used by the vendor driver.
var Unassigned = KeyCode{0xFF, 0xFF, 0xFF}

// dualPacketOrder is the button order used by the two keys packets. The array
// is indexed by physical button number minus one. Values are zero-based button
// indices. The captured Windows application sends the first nine buttons in
// the first packet and the remaining nine in the second; buttons 17 and 18 are
// not padding.
var dualPacketOrder = [NumButtons]int{11, 12, 13, 14, 15, 9, 10, 0, 1, 2, 3, 4, 5, 8, 6, 7, 16, 17}

// SetChecksum mirrors the web driver's checksum insertion. The checksum starts
// at the command report ID (6), sums all payload bytes and is inserted at
// index 3. The reference encoder pads normal payloads to 30 bytes and macro
// payloads to 31 bytes before calling this function; the transport therefore
// always transmits 31 bytes after the report ID (the final macro byte is
// padding zero).
func SetChecksum(u []byte) []byte {
	s := int(CommandReportID)
	for _, b := range u {
		s += int(b)
	}
	out := make([]byte, 0, len(u)+1)
	out = append(out, u[:3]...)
	out = append(out, byte(s&0xFF))
	out = append(out, u[3:]...)
	return out
}

func pad(u []byte, n int, v byte) []byte {
	for len(u) < n {
		u = append(u, v)
	}
	return u
}

// EncodeKeys builds the two key-assignment packets for all 18 buttons.
// codes[i] is the action for physical button i+1; a zero code is treated as
// unassigned and encoded as FF FF FF. The firmware's packet order is defined
// by dualPacketOrder, not by the physical numbering.
func EncodeKeys(codes [NumButtons]KeyCode, seq func() byte) [][]byte {
	get := func(i int) []byte {
		c := codes[i]
		if c == (KeyCode{}) {
			return Unassigned[:]
		}
		return c[:]
	}
	h := []byte{cmdKeys, seq(), 2}
	for i := 0; i < 9; i++ {
		h = append(h, get(dualPacketOrder[i])...)
	}
	p1 := SetChecksum(h)
	y := []byte{cmdKeys, seq(), 18}
	for i := 9; i < NumButtons; i++ {
		y = append(y, get(dualPacketOrder[i])...)
	}
	p2 := SetChecksum(y)
	return [][]byte{p1, p2}
}

// MacroButtonCode is the key code that binds a macro to a physical button.
// execType: 1 = while held, 2 = run N times, 3 = until any key is pressed.
// Button 16 uses macro slot 12.
func MacroButtonCode(buttonID, execType, repeat int) KeyCode {
	h, n := 1, 0
	switch execType {
	case 2:
		h = 2
		n = repeat
		if n < 1 {
			n = 1
		}
	case 3:
		h = 4
	}
	slot := buttonID & 15
	if buttonID == 16 {
		slot = 12
	}
	return KeyCode{144, byte(h<<4 | slot), byte(n)}
}

// SensorInfo describes a sensor type reported in the status report.
type SensorInfo struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Step    int    `json:"step"`
	MinDPI  int    `json:"minDPI"`
	MaxDPI  int    `json:"maxDPI"`
	Default []int  `json:"-"`
}

// Sensors is the sensor table from the vendor web driver. MaxDPI is clamped
// to the firmware lookup tables where their extent is known.
var Sensors = map[int]SensorInfo{
	// The Windows SM809 Pro application allowed 100 DPI on the PAW3311,
	// which is one sensor step (code 0). The reference web driver used a
	// 2*step minimum; that remains the conservative value for sensors for
	// which no Windows-application capture exists.
	0x11: {ID: 0x11, Name: "PAW3311", Step: 100, MinDPI: 100, MaxDPI: 24000, Default: []int{1200, 1600, 2400, 3200, 6400, 16000}},
	0x95: {ID: 0x95, Name: "PAW3395", Step: 50, MinDPI: 100, MaxDPI: 26000, Default: []int{400, 800, 1600, 3200, 6400, 26000}},
	0x50: {ID: 0x50, Name: "PAW3950", Step: 50, MinDPI: 100, MaxDPI: 30000, Default: []int{400, 800, 1600, 3200, 6400, 30000}},
	0x20: {ID: 0x20, Name: "PAW3220", Step: 100, MinDPI: 200, MaxDPI: 8000, Default: []int{400, 800, 1600, 3200, 6400, 8000}},
	0x12: {ID: 0x12, Name: "PAW3212", Step: 100, MinDPI: 200, MaxDPI: 4800, Default: []int{400, 800, 1600, 2400, 3200, 4800}},
	0x09: {ID: 0x09, Name: "PMW3809", Step: 100, MinDPI: 200, MaxDPI: 6000, Default: []int{400, 800, 1600, 2400, 3200, 6000}},
	0x06: {ID: 0x06, Name: "S205", Step: 100, MinDPI: 200, MaxDPI: 12800, Default: []int{400, 800, 1600, 3200, 6400, 12800}},
	0x70: {ID: 0x70, Name: "OM70", Step: 100, MinDPI: 200, MaxDPI: 30000, Default: []int{400, 800, 1600, 3200, 6400, 30000}},
	0x25: {ID: 0x25, Name: "0x25", Step: 100, MinDPI: 200, MaxDPI: 12800, Default: []int{400, 800, 1600, 3200, 6400, 12800}},
}

// SensorFor returns the sensor description. Unknown sensor types fall back to a
// conservative 100-DPI-step description; callers that are about to write a DPI
// table must reject unknown sensors rather than rely on that fallback.
func SensorFor(t int) SensorInfo {
	if s, ok := Sensors[t]; ok {
		return s
	}
	return SensorInfo{ID: t, Name: fmt.Sprintf("0x%02X", t), Step: 100, MinDPI: 200, MaxDPI: 12000, Default: []int{400, 800, 1600, 3200, 6400, 12000}}
}

// EncodeDPI mirrors the vendor encoder. sub 2 is the X axis and sub 18 the Y
// axis. current is zero-based. The Y axis is sent as a second command.
func EncodeDPI(axis byte, levels []int, count, current, sensorType int, seq func() byte) []byte {
	si := SensorFor(sensorType)
	o := []byte{cmdDPI, seq(), axis, byte(current)}
	mask := 0
	for i := 0; i < count && i < DPIStorageSlots; i++ {
		mask |= 1 << i
	}
	o = append(o, byte(mask))
	for i := 0; i < DPIStorageSlots; i++ {
		pe := 0
		if i < count {
			de := 1600
			if i < len(levels) && levels[i] != 0 {
				de = levels[i]
			}
			pe = de/si.Step - 1
		}
		o = append(o, byte(pe&0xFF), byte((pe>>8)&0xFF))
	}
	// The Windows application stores zero for DPI slots above the enabled
	// stage count and zero-pads the rest of the report. The web-driver
	// reference used 0xFFFF and 0xFF padding; the captures show 0x0000/0x00.
	return SetChecksum(pad(o, 30, 0))
}

// EncodeDPIColors encodes the eight DPI-stage colours.
func EncodeDPIColors(colors [8]uint32, seq func() byte) []byte {
	o := []byte{cmdDPIColors, seq(), 1}
	for _, c := range colors {
		o = append(o, byte(c>>16), byte(c>>8), byte(c))
	}
	// The Windows application pads the three remaining bytes with zero; the
	// web-driver reference used 0xFF.
	return SetChecksum(pad(o, 30, 0))
}

// EncodePollRate encodes a firmware polling-rate code, not a frequency in Hz.
func EncodePollRate(code int, seq func() byte) []byte {
	return SetChecksum(pad([]byte{cmdPollRate, seq(), 1, byte(code)}, 30, 0))
}

// EncodeLOD encodes the lift-off distance in millimetres. Only 1 mm and 2 mm
// have captured encodings; an unsupported value returns nil. Callers validate
// the value first (BuildGroup, ValidateLocal and the API).
func EncodeLOD(mm int, seq func() byte) []byte {
	value, ok := LODValue(mm)
	if !ok {
		return nil
	}
	return SetChecksum(pad([]byte{cmdLOD, seq(), 1, value}, 30, 0xFF))
}

// EncodePower encodes sleep and illumination-on-movement settings.
func EncodePower(sleepMin int, moveWakeup, moveLighting bool, seq func() byte) []byte {
	return SetChecksum(pad([]byte{cmdPower, seq(), 1, byte(sleepMin), b2u(moveWakeup), b2u(moveLighting)}, 30, 0))
}

// EncodeDebounce sets the hidden key debounce threshold (command 9). The stock
// firmware accepts it, but the vendor tools never send it.
func EncodeDebounce(v int, seq func() byte) []byte {
	return SetChecksum(pad([]byte{cmdDebounce, seq(), 1, byte(v)}, 30, 0xFF))
}

// EncodeZones sets the lighting-zones byte (command 10) used only by an
// optional firmware patch. Stock firmware stores but does not act on it.
func EncodeZones(v int, seq func() byte) []byte {
	return SetChecksum(pad([]byte{cmdZones, seq(), 1, byte(v)}, 30, 0xFF))
}

// EncodeSensor encodes angle snap, motion sync and ripple control.
func EncodeSensor(angleSnap, motionSync, ripple bool, seq func() byte) []byte {
	return SetChecksum(pad([]byte{cmdSensor, seq(), 1, b2u(angleSnap), b2u(motionSync), b2u(ripple)}, 30, 0))
}

// Lighting bytes observed as constant in every Windows-application capture.
// The reference web driver used 0xFF for the first byte; the Windows
// application uses 0x00. Bytes 2 and 3 match the reference's
// brightness/speed and direction fields. No capture changes them, so they are
// exposed in LightingConfig for read-back/preservation but are not presented
// as verified brightness or speed controls.
const (
	LightingSchemeByte             = 0x00
	DefaultLightingBrightnessSpeed = 0x42
	DefaultLightingDirection       = 0x01
)

// EncodeLighting encodes command 6. mode is 0..7 or 15 (always on), color is
// 0xRRGGBB, brightnessSpeed is the opaque brightness/speed byte and direction
// is the opaque direction byte. The Windows application sends the current
// always-on colour with every mode; the firmware ignores that colour while an
// effect mode is selected (verified read-back).
func EncodeLighting(mode int, color uint32, brightnessSpeed, direction byte, seq func() byte) []byte {
	o := []byte{
		cmdLighting, seq(), 1,
		LightingSchemeByte, byte(mode), brightnessSpeed, direction,
		byte(color >> 16), byte(color >> 8), byte(color),
	}
	return SetChecksum(pad(o, 30, 0))
}

// EncodeReset is the protocol's factory reset. It is intentionally not exposed
// by the Linux application's current UI/workflow.
func EncodeReset(seq func() byte) []byte {
	// Captured Windows application reset: body 0xFF, rest padded with 0x00.
	return SetChecksum(pad([]byte{cmdReset, seq(), 1, 255}, 30, 0))
}

func b2u(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// MacroEvent mirrors the vendor web driver's macro event object. Delay is the
// delay before the event as stored by the recorder. Key events transmit the
// delay of the following event, so decoding and re-encoding are not simple
// per-event transformations.
type MacroEvent struct {
	Type      string `json:"type"` // keydown, keyup, delay, cursorMove
	Code      int    `json:"code"`
	Delay     int    `json:"delay"`
	Direction string `json:"direction,omitempty"` // left/right/up/down for cursorMove
	Value     int    `json:"value,omitempty"`
	Index     int    `json:"index"`
}

// Macro is an app-side macro definition. Only the execute type, repeat count
// and events are sent to the mouse; Name and ID stay local.
type Macro struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	ExecuteType int          `json:"executeType"` // 1 while held, 2 N times, 3 until any key
	RepeatCount int          `json:"repeatCount"`
	Events      []MacroEvent `json:"events"`
}

func clampDelay(d int) int {
	if d < 0 {
		return 0
	}
	if d > MaxDelayMs {
		return MaxDelayMs
	}
	return d
}

var bitTab = [8]byte{1, 2, 4, 8, 16, 32, 64, 128}

// EncodeMacroEvents is a literal port of the vendor encoder. Cursor moves are
// encoded for protocol equivalence, but ValidateMacro rejects them because the
// firmware's macro player does not raise the motion-pending flag and the move
// is lost.
func EncodeMacroEvents(m Macro) []byte {
	ev := append([]MacroEvent(nil), m.Events...)
	sort.SliceStable(ev, func(a, b int) bool { return ev[a].Index < ev[b].Index })
	var d []byte
	for i, o := range ev {
		switch o.Type {
		case "delay":
			w := clampDelay(o.Delay)
			d = append(d, byte((w>>8)&15), byte(w&255), 0)
		case "cursorMove":
			v := o.Value
			if v == 0 {
				v = 1
			}
			k := clampDelay(o.Delay)
			le, ne := 112, 0
			switch o.Direction {
			case "left":
				le, ne = 64, (0-v)&255
			case "right":
				le, ne = 65, v
			case "up":
				le, ne = 80, (0-v)&255
			case "down":
				le, ne = 81, v
			}
			d = append(d, byte(le), byte(k&255), byte(ne))
		case "keydown", "keyup":
			k := o.Code
			le := 0
			if i < len(ev)-1 {
				le = clampDelay(ev[i+1].Delay)
			}
			z := (le >> 8) & 15
			ne, ie := 0, k
			switch {
			case k < 145:
				ne = 48
			case k < 232:
				ne, ie = 32, int(bitTab[k&7])
			case k >= 240 && k <= 244:
				ne, ie = 16, int(bitTab[k&7])
			case k == 245:
				ne = 64
			case k == 246:
				ne = 80
			case k == 247:
				ne = 96
			}
			if o.Type == "keyup" {
				z |= 128
			}
			z |= ne
			d = append(d, byte(z), byte(le&255), byte(ie))
		}
	}
	return d
}

// ValidateMacro rejects events the firmware cannot reliably execute. Cursor
// moves are explicitly rejected: the upstream project confirmed the stock
// firmware loses them.
func ValidateMacro(m Macro) error {
	if len(m.Events) == 0 {
		return errors.New("the macro is empty")
	}
	if m.ExecuteType != 1 && m.ExecuteType != 2 && m.ExecuteType != 3 {
		return fmt.Errorf("macro execute type %d is not one of 1 (hold), 2 (repeat) or 3 (until key)", m.ExecuteType)
	}
	if m.ExecuteType == 2 && (m.RepeatCount < 1 || m.RepeatCount > 255) {
		return errors.New("repeat count must be 1..255")
	}
	n := 0
	for _, e := range m.Events {
		if e.Delay < 0 || e.Delay > MaxDelayMs {
			return fmt.Errorf("delay %d ms is out of range 0..%d", e.Delay, MaxDelayMs)
		}
		switch e.Type {
		case "keydown", "keyup":
			n++
			k := e.Code
			ok := (k > 0 && k < 145) || (k >= 224 && k <= 231) || (k >= 240 && k <= 244)
			if !ok {
				return fmt.Errorf("key code %d is not supported in macros", k)
			}
		case "delay":
			n++
		case "cursorMove":
			return errors.New("cursor movement is not supported: the stock firmware does not execute it correctly")
		default:
			return fmt.Errorf("unknown macro event type %q", e.Type)
		}
	}
	if n > MacroMaxActions {
		return fmt.Errorf("too many macro actions: %d (maximum %d)", n, MacroMaxActions)
	}
	if len(EncodeMacroEvents(m)) > MacroMaxData {
		return errors.New("the macro does not fit the mouse memory")
	}
	return nil
}

// EncodeMacroUpload mirrors the vendor's per-button macro data packet builder.
// Data packets returned here may be 32 bytes long; the transport sends the
// first 31 payload bytes and drops the trailing padding byte, exactly as the
// reference Windows implementation does.
func EncodeMacroUpload(buttonID int, m Macro, seq func() byte) [][]byte {
	data := EncodeMacroEvents(m)
	ne := len(data)
	ie := ne / MacroPacketData
	if ne%MacroPacketData != 0 {
		ie++
	}
	if ie == 0 {
		ie = 1
	}
	slot := buttonID
	if slot == 16 {
		slot = 12
	}
	var pkts [][]byte
	ce := ne
	for y := 0; y < ie; y++ {
		oe := []byte{cmdMacroData, seq(), byte((y<<4)&240 | ie&15)}
		ae := 0
		if ce <= MacroPacketData {
			ae = ce
		} else {
			ae = MacroPacketData
			ce -= MacroPacketData
		}
		oe = append(oe, byte(1+ae), byte(slot))
		ge := y * MacroPacketData
		for g := 0; g < ae; g++ {
			if ge+g < len(data) {
				oe = append(oe, data[ge+g])
			} else {
				oe = append(oe, 0)
			}
		}
		oe = pad(oe, 31, 0)
		pkts = append(pkts, SetChecksum(oe))
	}
	return pkts
}

// EncodeMacroErase erases the macro area before uploading macros.
func EncodeMacroErase(seq func() byte) []byte {
	return SetChecksum(pad([]byte{cmdMacroErase, seq(), 1, 255}, 30, 0))
}

// WirePayload returns the 31 command payload bytes that follow report ID 6.
// Normal encoders already return 31 bytes; macro data encoders return 32
// bytes with a trailing padding zero which the vendor's HID layer drops.
func WirePayload(packet []byte) ([]byte, error) {
	if len(packet) < CommandReportDataLen || len(packet) > CommandReportLen {
		return nil, fmt.Errorf("command payload length %d is outside 31..32", len(packet))
	}
	out := make([]byte, CommandReportDataLen)
	copy(out, packet[:CommandReportDataLen])
	return out, nil
}

// Sequencer reproduces the firmware's rolling sequence counter. Values are
// 1..255 (never zero); the firmware ignores a command whose sequence equals
// the immediately preceding command, which is what makes an identical retry
// safe. The last value should be persisted by the caller.
type Sequencer struct {
	last int
}

// NewSequencer starts after the supplied last-used value. A value outside
// 1..255 is normalised to 1, as in the reference implementation.
func NewSequencer(last int) *Sequencer {
	if last < 1 || last > 255 {
		last = 1
	}
	return &Sequencer{last: last}
}

// Next advances and returns the next sequence value.
func (s *Sequencer) Next() byte {
	if s.last < 1 || s.last > 255 {
		s.last = 1
	}
	s.last = s.last%255 + 1
	return byte(s.last)
}

// Last is the most recently returned sequence value.
func (s *Sequencer) Last() int { return s.last }

// NextAfter returns the value that follows last in the 1..255 sequence.
func NextAfter(last int) int {
	if last < 1 || last > 255 {
		last = 1
	}
	return last%255 + 1
}

// ReserveSequences returns the first of n consecutive sequence values that
// follow last and the new last-used value. It is used to persist a high-water
// mark before sending, so a crash cannot make the next session immediately
// repeat the last command.
func ReserveSequences(last, n int) (first, newLast int) {
	if n <= 0 {
		if last < 1 || last > 255 {
			last = 1
		}
		return 0, last
	}
	first = NextAfter(last)
	newLast = first
	for i := 1; i < n; i++ {
		newLast = NextAfter(newLast)
	}
	return first, newLast
}
