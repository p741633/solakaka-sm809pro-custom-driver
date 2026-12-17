package sm809pro

import (
	"errors"
	"fmt"
	"time"
)

// Charge states reported by status byte 5.
const (
	ChargeUnknown  = -1
	ChargeBattery  = 0
	ChargeCharging = 1
	ChargeFull     = 2
)

// Status is the decoded input report 4 layout. Feature report 5 is accepted
// only when it has the same layout; on the physical SM809 Pro it returns a
// firmware string instead. A report that does not pass ParseStatus is never
// used as evidence or displayed as a real reading.
type Status struct {
	Valid bool `json:"valid"`

	ReportID int `json:"reportID,omitempty"`

	Link        bool `json:"link"`
	DPILevel    int  `json:"dpiLevel"`
	PollingCode int  `json:"pollingCode"`
	PollingHz   int  `json:"pollingHz"`

	Battery      int  `json:"battery"`
	BatteryValid bool `json:"batteryValid"`
	Charge       int  `json:"charge"` // 0 battery, 1 charging, 2 full, -1 unknown

	LightingMode int `json:"lightingMode"`

	MaxPollingCode int `json:"maxPollingCode"`
	MaxPollingHz   int `json:"maxPollingHz"`

	Sensor      int    `json:"sensor"`
	SensorName  string `json:"sensorName"`
	SensorKnown bool   `json:"sensorKnown"`

	Updated time.Time `json:"updated"`
}

// PollingCodeToHz maps a firmware polling-rate code to its frequency.
func PollingCodeToHz(code int) (int, bool) {
	switch code {
	case 8:
		return 125, true
	case 4:
		return 250, true
	case 2:
		return 500, true
	case 1:
		return 1000, true
	case 17:
		return 2000, true
	case 18:
		return 4000, true
	case 20:
		return 8000, true
	default:
		return 0, false
	}
}

// PollingHzToCode maps a frequency to its firmware polling-rate code.
func PollingHzToCode(hz int) (int, bool) {
	for _, code := range []int{8, 4, 2, 1, 17, 18, 20} {
		if h, ok := PollingCodeToHz(code); ok && h == hz {
			return code, true
		}
	}
	return 0, false
}

// SupportedPollingRates mirrors the vendor web driver's option list for the
// max-rate code reported in the status report. The base 125–1000 Hz options
// are always offered; a higher rate needs the corresponding reported code.
func SupportedPollingRates(maxRateCode int) []int {
	base := []int{125, 250, 500, 1000}
	switch maxRateCode {
	case 8:
		return append(base, 2000, 4000, 8000)
	case 4:
		return append(base, 2000, 4000)
	case 2:
		return append(base, 2000)
	case 49:
		return []int{125, 250}
	default:
		return base
	}
}

// ParseStatus decodes report 4 or a feature-report-5 status fallback. raw
// includes the report ID at index 0. A report is accepted only when every
// field the protocol relies on is in range and the sensor is one from the
// vendor table; this is what lets the compatibility gate distinguish the
// configuration protocol from an unrelated Elan HID device.
func ParseStatus(raw []byte) (Status, error) {
	var st Status
	if len(raw) < 10 {
		return st, fmt.Errorf("status report is too short: %d bytes", len(raw))
	}
	if raw[0] != StatusInputReportID && raw[0] != StatusFeatureReportID {
		return st, fmt.Errorf("unexpected status report ID 0x%02x", raw[0])
	}
	link := raw[1]
	level := int(raw[2])
	rateCode := int(raw[3])
	battery := int(raw[4])
	charge := int(raw[5])
	light := int(raw[6])
	maxRate := int(raw[8])
	sensor := int(raw[9])
	if link > 1 {
		return st, fmt.Errorf("status link field %d is not 0/1", link)
	}
	if level > 7 {
		return st, fmt.Errorf("status DPI level %d is outside 0..7", level)
	}
	rateHz, ok := PollingCodeToHz(rateCode)
	if !ok {
		return st, fmt.Errorf("status polling code %d is unknown", rateCode)
	}
	if battery > 100 {
		return st, fmt.Errorf("status battery %d%% is outside 0..100", battery)
	}
	if charge > 2 {
		return st, fmt.Errorf("status charge state %d is outside 0..2", charge)
	}
	if !ValidLightingMode(light) {
		return st, fmt.Errorf("status lighting mode %d is not one of the firmware modes 0..7 or 15", light)
	}
	si, known := Sensors[sensor]
	if !known {
		return st, fmt.Errorf("status sensor type 0x%02x is not in the vendor sensor table", sensor)
	}
	maxHz, _ := PollingCodeToHz(maxRate)
	st = Status{
		Valid:          true,
		ReportID:       int(raw[0]),
		Link:           link == 1,
		DPILevel:       level,
		PollingCode:    rateCode,
		PollingHz:      rateHz,
		Battery:        battery,
		BatteryValid:   true,
		Charge:         charge,
		LightingMode:   light,
		MaxPollingCode: maxRate,
		MaxPollingHz:   maxHz,
		Sensor:         sensor,
		SensorName:     si.Name,
		SensorKnown:    true,
	}
	return st, nil
}

// PlausibleStatus reports whether raw looks like the documented status
// layout. It never changes the passed bytes and never treats them as a
// successful write confirmation.
func PlausibleStatus(raw []byte) bool {
	_, err := ParseStatus(raw)
	return err == nil
}

// LightingModeAlwaysOn is the Windows application's "always on" mode. Its RGB
// colour is the colour carried by command 6. Modes 0..7 are effects.
const LightingModeAlwaysOn = 15

// LightingModeInfo describes one mode for the UI.
type LightingModeInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	On   bool   `json:"on"`
}

// LightingModes is the captured firmware mode catalog. The web-driver
// reference listed modes 8/9/10 as red/green/blue; the Windows application
// instead uses mode 15 for any fixed colour, which is verified by the status
// report and the configuration read-back.
var LightingModes = []LightingModeInfo{
	{ID: 0, Name: "Off"},
	{ID: 1, Name: "Twinkling stars", On: true},
	{ID: 2, Name: "Colorful streaming", On: true},
	{ID: 3, Name: "Seven-color stretch", On: true},
	{ID: 4, Name: "Seven-color flashing", On: true},
	{ID: 5, Name: "Colorful breathing", On: true},
	{ID: 6, Name: "Explosion flash", On: true},
	{ID: 7, Name: "Colorful coverage", On: true},
	{ID: LightingModeAlwaysOn, Name: "Always on", On: true},
}

// LightingModeList returns the mode catalog.
func LightingModeList() []LightingModeInfo {
	return append([]LightingModeInfo(nil), LightingModes...)
}

// ChargeLabel converts the status charge value into a stable UI label.
func ChargeLabel(charge int) string {
	switch charge {
	case ChargeCharging:
		return "Charging"
	case ChargeFull:
		return "Fully charged"
	case ChargeBattery:
		return "On battery"
	default:
		return "Unknown"
	}
}

// Battery timing rules copied from the reference project: the firmware sends
// 0% and a too-high value for roughly the first 15 seconds after a link comes
// up, and near a 10% step boundary it jitters. These constants only filter
// reports; they never invent a battery value.
const (
	BatterySettleTime = 15 * time.Second
	BatteryDropHold   = 3 * time.Minute
	BatteryRiseHold   = 30 * time.Minute
	BatteryJump       = 20
)

// BatterySmoother holds a stable battery percentage. It is seeded by the
// first settled report for a connection; charge changes are applied at once.
type BatterySmoother struct {
	seeded  bool
	pct     int
	charge  int
	hasCand bool
	cand    int
	since   time.Time
}

// Seed starts the smoother without waiting for a step to hold.
func (b *BatterySmoother) Seed(pct, charge int) {
	b.seeded = true
	b.pct = pct
	b.charge = charge
	b.hasCand = false
}

// Feed returns the stable value for a settled report.
func (b *BatterySmoother) Feed(pct, charge int, now time.Time) int {
	if !b.seeded || charge != b.charge {
		b.Seed(pct, charge)
		return pct
	}
	d := pct - b.pct
	if d == 0 {
		b.hasCand = false
		return b.pct
	}
	if d >= BatteryJump || d <= -BatteryJump {
		b.Seed(pct, charge)
		return pct
	}
	hold := BatteryDropHold
	// A step up while discharging or down while charging goes against the
	// expected direction and must hold longer.
	if (charge == ChargeBattery) == (d > 0) {
		hold = BatteryRiseHold
	}
	if !b.hasCand || b.cand != pct {
		b.hasCand, b.cand, b.since = true, pct, now
	}
	if now.Sub(b.since) >= hold {
		b.Seed(pct, charge)
	}
	return b.pct
}

// StatusFilter applies the reference project's link-settle and battery
// smoothing behavior to one device's status stream. Each connection-mode
// identity has its own filter in the device manager.
type StatusFilter struct {
	last      Status
	hasLast   bool
	linkSince time.Time
	wasLinked bool
	smoother  BatterySmoother
}

// Apply returns a filtered copy. Invalid statuses are passed through
// unchanged. The filter never makes an absent battery reading appear.
func (f *StatusFilter) Apply(in Status, now time.Time) Status {
	if !in.Valid {
		return in
	}
	out := in
	settling := false
	if !in.Link {
		f.wasLinked = false
		f.linkSince = time.Time{}
		if f.hasLast {
			out.DPILevel = f.last.DPILevel
			out.Battery = f.last.Battery
			out.BatteryValid = f.last.BatteryValid
			out.Charge = f.last.Charge
			out.LightingMode = f.last.LightingMode
		}
	} else {
		if !f.wasLinked {
			f.linkSince = now
			f.wasLinked = true
		}
		settling = now.Sub(f.linkSince) < BatterySettleTime
		if settling {
			if f.hasLast && f.last.BatteryValid {
				out.Battery = f.last.Battery
				out.BatteryValid = f.last.BatteryValid
				out.Charge = f.last.Charge
			} else {
				out.Battery = 0
				out.BatteryValid = false
				// The charge state itself is not the noisy part of the
				// report; keep it so the UI can say "Charging" without
				// inventing a percentage.
				out.Charge = in.Charge
			}
		} else if in.BatteryValid {
			b := in.Battery
			if in.Charge == ChargeFull {
				b = 100
			}
			if b > 100 {
				b = 100
			}
			out.Battery = f.smoother.Feed(b, in.Charge, now)
			out.BatteryValid = true
		} else {
			out.Battery = 0
			out.BatteryValid = false
			out.Charge = in.Charge
		}
	}
	out.Updated = now
	f.last = out
	f.hasLast = true
	return out
}

// ErrNoStatus is returned when a status poll produced no plausible report.
var ErrNoStatus = errors.New("no plausible SM809 status report was received")
