package platform

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	kwinBus                  = "org.kde.KWin"
	kwinInputDeviceInterface = "org.kde.KWin.InputDevice"
	kwinInputDeviceManager   = "org.kde.KWin.InputDeviceManager"
	kwinInputDeviceRoot      = "/org/kde/KWin/InputDevice"
	kwinInputDevicePrefix    = kwinInputDeviceRoot + "/"
)

// KWinScrollFactors is the scroll-speed preset list used by Plasma's Mouse
// KCM (kcms/mouse/ui/main.qml). KWin stores the factor in kcminputrc.
var KWinScrollFactors = []float64{0.1, 0.3, 0.5, 0.75, 1, 1.5, 2, 3, 4, 5, 7, 9, 12, 15, 20}

const (
	// Defaults and bounds come from Plasma's Workspace Options KCM
	// (kcms/workspaceoptions/workspaceoptions_kdeglobalssettings.kcfg).
	KWinDoubleClickDefault = 400
	KWinDoubleClickMin     = 100
	KWinDoubleClickMax     = 2000

	KWinPointerAccelerationMin = -1.0
	KWinPointerAccelerationMax = 1.0
)

// KWin is the KDE Plasma Wayland integration for pointer settings. KWin owns
// libinput on Wayland; its org.kde.KWin.InputDevice D-Bus objects are the same
// API Plasma's Mouse KCM uses. No X11 APIs and no root helper are involved.
//
// Run and LookPath are injectable so the bridge can be tested without KWin.
type KWin struct {
	Run      func(ctx context.Context, name string, args ...string) ([]byte, error)
	LookPath func(file string) (string, error)
}

// NewKWin returns the production bridge.
func NewKWin() *KWin {
	return &KWin{Run: runCommand, LookPath: exec.LookPath}
}

// KWinTools records which command-line D-Bus/KConfig helpers are available.
type KWinTools struct {
	Busctl       bool `json:"busctl"`
	KReadConfig6 bool `json:"kreadconfig6"`
	KWriteConfig bool `json:"kwriteconfig6"`
}

// KWinDoubleClick is KWriteConfig/KReadConfig view of the global KDE
// double-click interval. It is a desktop setting, not mouse firmware.
type KWinDoubleClick struct {
	Available  bool   `json:"available"`
	IntervalMS int    `json:"intervalMs"`
	DefaultMS  int    `json:"defaultMs"`
	MinMS      int    `json:"minMs"`
	MaxMS      int    `json:"maxMs"`
	Explicit   bool   `json:"explicit"`
	Reason     string `json:"reason,omitempty"`
}

// KWinPointer is one pointer device as exposed by KWin. Only the target
// requested 04f3:SM809 Pro pointer is returned to the UI; unrelated devices are not exported.
type KWinPointer struct {
	SysName                                    string  `json:"sysName"`
	Name                                       string  `json:"name"`
	Vendor                                     uint32  `json:"vendor"`
	Product                                    uint32  `json:"product"`
	Pointer                                    bool    `json:"pointer"`
	SupportsPointerAcceleration                bool    `json:"supportsPointerAcceleration"`
	SupportsPointerAccelerationProfileAdaptive bool    `json:"supportsPointerAccelerationProfileAdaptive"`
	SupportsPointerAccelerationProfileFlat     bool    `json:"supportsPointerAccelerationProfileFlat"`
	SupportsScrollFactor                       bool    `json:"supportsScrollFactor"`
	SupportsNaturalScroll                      bool    `json:"supportsNaturalScroll"`
	PointerAcceleration                        float64 `json:"pointerAcceleration"`
	PointerAccelerationProfileAdaptive         bool    `json:"pointerAccelerationProfileAdaptive"`
	PointerAccelerationProfileFlat             bool    `json:"pointerAccelerationProfileFlat"`
	ScrollFactor                               float64 `json:"scrollFactor"`
	NaturalScroll                              bool    `json:"naturalScroll"`
}

// KWinInfo is the read-only OS integration snapshot.
type KWinInfo struct {
	Available              bool            `json:"available"`
	Reason                 string          `json:"reason,omitempty"`
	SessionType            string          `json:"sessionType"`
	Desktop                string          `json:"desktop"`
	Device                 *KWinPointer    `json:"device,omitempty"`
	Multiple               bool            `json:"multiple"`
	CandidateSysNames      []string        `json:"candidateSysNames,omitempty"`
	DoubleClick            KWinDoubleClick `json:"doubleClick"`
	Tools                  KWinTools       `json:"tools"`
	ScrollFactors          []float64       `json:"scrollFactors"`
	PointerAccelerationMin float64         `json:"pointerAccelerationMin"`
	PointerAccelerationMax float64         `json:"pointerAccelerationMax"`
	Note                   string          `json:"note"`
}

// KWinChange is a nullable patch. Nil means "leave unchanged".
type KWinChange struct {
	PointerAcceleration   *float64 `json:"pointerAcceleration"`
	AccelerationEnabled   *bool    `json:"accelerationEnabled"`
	ScrollFactor          *float64 `json:"scrollFactor"`
	NaturalScroll         *bool    `json:"naturalScroll"`
	DoubleClickIntervalMS *int     `json:"doubleClickIntervalMs"`
}

// Empty reports whether no change was requested.
func (c KWinChange) Empty() bool {
	return c.PointerAcceleration == nil && c.AccelerationEnabled == nil &&
		c.ScrollFactor == nil && c.NaturalScroll == nil && c.DoubleClickIntervalMS == nil
}

// Validate checks the ranges and presets before any KWin/KConfig command is
// run. It does not require the device or a live KWin connection.
func (c KWinChange) Validate() error {
	if c.Empty() {
		return errors.New("no OS setting was selected")
	}
	if c.PointerAcceleration != nil {
		v := *c.PointerAcceleration
		if math.IsNaN(v) || math.IsInf(v, 0) || v < KWinPointerAccelerationMin || v > KWinPointerAccelerationMax {
			return fmt.Errorf("pointer acceleration must be between %.1f and %.1f", KWinPointerAccelerationMin, KWinPointerAccelerationMax)
		}
	}
	if c.ScrollFactor != nil && !isScrollFactorPreset(*c.ScrollFactor) {
		return fmt.Errorf("scroll factor %v is not one of the Plasma presets %v", *c.ScrollFactor, KWinScrollFactors)
	}
	if c.DoubleClickIntervalMS != nil {
		ms := *c.DoubleClickIntervalMS
		if ms < KWinDoubleClickMin || ms > KWinDoubleClickMax {
			return fmt.Errorf("double-click interval must be between %d and %d ms", KWinDoubleClickMin, KWinDoubleClickMax)
		}
	}
	return nil
}

// Read returns the target pointer's KWin settings and the global double-click
// interval. It is read-only. An unavailable integration is reported in the
// result (Available=false, Reason=...) rather than as a hard error.
func (k *KWin) Read(ctx context.Context, vendor, product uint16) (KWinInfo, error) {
	info := KWinInfo{
		SessionType:            os.Getenv("XDG_SESSION_TYPE"),
		Desktop:                os.Getenv("XDG_CURRENT_DESKTOP"),
		ScrollFactors:          append([]float64(nil), KWinScrollFactors...),
		PointerAccelerationMin: KWinPointerAccelerationMin,
		PointerAccelerationMax: KWinPointerAccelerationMax,
		DoubleClick: KWinDoubleClick{
			DefaultMS: KWinDoubleClickDefault,
			MinMS:     KWinDoubleClickMin,
			MaxMS:     KWinDoubleClickMax,
		},
		Note: "KDE/KWin host settings for this pointer device. They are not stored on the mouse and are not firmware DPI, polling rate, debounce or lighting.",
	}
	info.Tools = KWinTools{
		Busctl:       k.hasTool("busctl"),
		KReadConfig6: k.hasTool("kreadconfig6"),
		KWriteConfig: k.hasTool("kwriteconfig6"),
	}
	info.DoubleClick = k.readDoubleClick(ctx, info.Tools.KReadConfig6)
	if !info.Tools.Busctl {
		info.Reason = "busctl is not installed, so KWin's input-device D-Bus API cannot be read"
		return info, nil
	}
	out, err := k.exec(ctx, "busctl", "--user", "call", kwinBus, kwinInputDeviceRoot, kwinInputDeviceManager, "ListPointers")
	if err != nil {
		if ctx.Err() != nil {
			return info, ctx.Err()
		}
		info.Reason = "KWin's input-device D-Bus API is not reachable (is this a Plasma Wayland session?): " + err.Error()
		return info, nil
	}
	names := parseQuotedStrings(out)
	type candidate struct {
		sys             string
		name            string
		vendor, product uint32
		supportsAccel   bool
	}
	var candidates []candidate
	for _, sys := range names {
		v, err := k.getUint32(ctx, sys, "vendor")
		if err != nil || v != uint32(vendor) {
			continue
		}
		p, err := k.getUint32(ctx, sys, "product")
		if err != nil || p != uint32(product) {
			continue
		}
		pointer, err := k.getBool(ctx, sys, "pointer")
		if err != nil || !pointer {
			continue
		}
		supports, _ := k.getBool(ctx, sys, "supportsPointerAcceleration")
		name, _ := k.getString(ctx, sys, "name")
		candidates = append(candidates, candidate{sys: sys, name: name, vendor: v, product: p, supportsAccel: supports})
	}
	if len(candidates) == 0 {
		info.Reason = fmt.Sprintf("no pointer device with USB ID %04x:%04x is exposed by KWin", vendor, product)
		return info, nil
	}
	if len(candidates) > 1 {
		var accelerated []candidate
		for _, c := range candidates {
			if c.supportsAccel {
				accelerated = append(accelerated, c)
			}
		}
		if len(accelerated) == 1 {
			candidates = accelerated
		} else {
			info.Multiple = true
			for _, c := range candidates {
				info.CandidateSysNames = append(info.CandidateSysNames, c.sys)
			}
			info.Reason = "more than one pointer with this USB ID is exposed by KWin; the application will not guess which device to tune"
			return info, nil
		}
	}
	c := candidates[0]
	dev := KWinPointer{SysName: c.sys, Name: c.name, Vendor: c.vendor, Product: c.product, Pointer: true, SupportsPointerAcceleration: c.supportsAccel}
	dev.SupportsPointerAccelerationProfileAdaptive, _ = k.getBool(ctx, c.sys, "supportsPointerAccelerationProfileAdaptive")
	dev.SupportsPointerAccelerationProfileFlat, _ = k.getBool(ctx, c.sys, "supportsPointerAccelerationProfileFlat")
	dev.PointerAcceleration, _ = k.getDouble(ctx, c.sys, "pointerAcceleration")
	dev.PointerAccelerationProfileAdaptive, _ = k.getBool(ctx, c.sys, "pointerAccelerationProfileAdaptive")
	dev.PointerAccelerationProfileFlat, _ = k.getBool(ctx, c.sys, "pointerAccelerationProfileFlat")
	if v, err := k.getDouble(ctx, c.sys, "scrollFactor"); err == nil {
		dev.ScrollFactor = v
		dev.SupportsScrollFactor = true
	}
	dev.NaturalScroll, _ = k.getBool(ctx, c.sys, "naturalScroll")
	dev.SupportsNaturalScroll, _ = k.getBool(ctx, c.sys, "supportsNaturalScroll")
	info.Device = &dev
	info.Available = true
	return info, nil
}

// Apply validates and writes only the settings that differ, then verifies each
// one by reading it back. The returned KWinInfo is a fresh read. applied lists
// the properties that were actually changed; an error may coexist with a
// non-empty applied list when a later step failed.
func (k *KWin) Apply(ctx context.Context, vendor, product uint16, change KWinChange) (KWinInfo, []string, error) {
	if err := change.Validate(); err != nil {
		return KWinInfo{}, nil, err
	}
	before, err := k.Read(ctx, vendor, product)
	if err != nil {
		return before, nil, err
	}
	if !before.Available || before.Device == nil {
		return before, nil, fmt.Errorf("KDE/KWin pointer settings are not available: %s", before.Reason)
	}
	dev := before.Device
	var applied []string
	fail := func(step string, err error) (KWinInfo, []string, error) {
		return before, applied, fmt.Errorf("%s failed after [%s]: %w", step, strings.Join(applied, ", "), err)
	}

	if change.PointerAcceleration != nil {
		v := *change.PointerAcceleration
		if math.IsNaN(v) || math.IsInf(v, 0) || v < KWinPointerAccelerationMin || v > KWinPointerAccelerationMax {
			return before, applied, fmt.Errorf("pointer acceleration must be between %.1f and %.1f", KWinPointerAccelerationMin, KWinPointerAccelerationMax)
		}
		if !dev.SupportsPointerAcceleration {
			return before, applied, errors.New("KWin reports that this pointer does not support pointer acceleration")
		}
		if math.Abs(dev.PointerAcceleration-v) > 1e-6 {
			if err := k.setProperty(ctx, dev.SysName, "pointerAcceleration", "d", formatFloat(v)); err != nil {
				return fail("writing pointerAcceleration", err)
			}
			got, err := k.getDouble(ctx, dev.SysName, "pointerAcceleration")
			if err != nil {
				return fail("reading back pointerAcceleration", err)
			}
			if math.Abs(got-v) > 1e-4 {
				return fail("verifying pointerAcceleration", fmt.Errorf("read %v, requested %v", got, v))
			}
			applied = append(applied, "pointerAcceleration")
			dev.PointerAcceleration = got
		}
	}

	if change.AccelerationEnabled != nil {
		enabled := *change.AccelerationEnabled
		if !dev.SupportsPointerAccelerationProfileAdaptive && !dev.SupportsPointerAccelerationProfileFlat {
			return before, applied, errors.New("KWin reports that this pointer does not support an acceleration profile")
		}
		// KWin exposes two booleans. Plasma's Mouse KCM sets both together:
		// adaptive=true means "Enable pointer acceleration".
		targetAdaptive, targetFlat := enabled, !enabled
		// Clear the flag that must become false before setting the other, so
		// the device never carries two active profiles during the change.
		if dev.PointerAccelerationProfileAdaptive != targetAdaptive && targetAdaptive {
			if err := k.setProperty(ctx, dev.SysName, "pointerAccelerationProfileFlat", "b", "false"); err != nil {
				return fail("writing pointerAccelerationProfileFlat", err)
			}
			applied = append(applied, "pointerAccelerationProfileFlat")
			dev.PointerAccelerationProfileFlat = false
		}
		if dev.PointerAccelerationProfileFlat != targetFlat && targetFlat {
			if err := k.setProperty(ctx, dev.SysName, "pointerAccelerationProfileAdaptive", "b", "false"); err != nil {
				return fail("writing pointerAccelerationProfileAdaptive", err)
			}
			applied = append(applied, "pointerAccelerationProfileAdaptive")
			dev.PointerAccelerationProfileAdaptive = false
		}
		if dev.PointerAccelerationProfileAdaptive != targetAdaptive {
			if err := k.setProperty(ctx, dev.SysName, "pointerAccelerationProfileAdaptive", "b", formatBool(targetAdaptive)); err != nil {
				return fail("writing pointerAccelerationProfileAdaptive", err)
			}
			applied = append(applied, "pointerAccelerationProfileAdaptive")
		}
		if dev.PointerAccelerationProfileFlat != targetFlat {
			if err := k.setProperty(ctx, dev.SysName, "pointerAccelerationProfileFlat", "b", formatBool(targetFlat)); err != nil {
				return fail("writing pointerAccelerationProfileFlat", err)
			}
			applied = append(applied, "pointerAccelerationProfileFlat")
		}
		a, err := k.getBool(ctx, dev.SysName, "pointerAccelerationProfileAdaptive")
		if err != nil {
			return fail("reading back pointerAccelerationProfileAdaptive", err)
		}
		f, err := k.getBool(ctx, dev.SysName, "pointerAccelerationProfileFlat")
		if err != nil {
			return fail("reading back pointerAccelerationProfileFlat", err)
		}
		if a != targetAdaptive || f != targetFlat {
			return fail("verifying acceleration profile", fmt.Errorf("read adaptive=%v flat=%v, requested adaptive=%v flat=%v", a, f, targetAdaptive, targetFlat))
		}
	}

	if change.ScrollFactor != nil {
		v := *change.ScrollFactor
		if !isScrollFactorPreset(v) {
			return before, applied, fmt.Errorf("scroll factor %v is not one of the Plasma presets %v", v, KWinScrollFactors)
		}
		if !dev.SupportsScrollFactor {
			return before, applied, errors.New("KWin did not expose a scrollFactor property for this pointer")
		}
		if math.Abs(dev.ScrollFactor-v) > 1e-6 {
			if err := k.setProperty(ctx, dev.SysName, "scrollFactor", "d", formatFloat(v)); err != nil {
				return fail("writing scrollFactor", err)
			}
			got, err := k.getDouble(ctx, dev.SysName, "scrollFactor")
			if err != nil {
				return fail("reading back scrollFactor", err)
			}
			if math.Abs(got-v) > 1e-4 {
				return fail("verifying scrollFactor", fmt.Errorf("read %v, requested %v", got, v))
			}
			applied = append(applied, "scrollFactor")
		}
	}

	if change.NaturalScroll != nil {
		if !dev.SupportsNaturalScroll {
			return before, applied, errors.New("KWin reports that this pointer does not support natural scrolling")
		}
		if dev.NaturalScroll != *change.NaturalScroll {
			if err := k.setProperty(ctx, dev.SysName, "naturalScroll", "b", formatBool(*change.NaturalScroll)); err != nil {
				return fail("writing naturalScroll", err)
			}
			got, err := k.getBool(ctx, dev.SysName, "naturalScroll")
			if err != nil {
				return fail("reading back naturalScroll", err)
			}
			if got != *change.NaturalScroll {
				return fail("verifying naturalScroll", fmt.Errorf("read %v, requested %v", got, *change.NaturalScroll))
			}
			applied = append(applied, "naturalScroll")
		}
	}

	if change.DoubleClickIntervalMS != nil {
		ms := *change.DoubleClickIntervalMS
		if ms < KWinDoubleClickMin || ms > KWinDoubleClickMax {
			return before, applied, fmt.Errorf("double-click interval must be between %d and %d ms", KWinDoubleClickMin, KWinDoubleClickMax)
		}
		if !before.Tools.KWriteConfig || !before.Tools.KReadConfig6 {
			return before, applied, errors.New("kwriteconfig6/kreadconfig6 are required to change the KDE double-click interval")
		}
		if before.DoubleClick.IntervalMS != ms {
			if err := k.setDoubleClick(ctx, ms); err != nil {
				return fail("writing DoubleClickInterval", err)
			}
			got := k.readDoubleClick(ctx, true)
			if !got.Available || got.IntervalMS != ms {
				return fail("verifying DoubleClickInterval", fmt.Errorf("read %d, requested %d", got.IntervalMS, ms))
			}
			if err := k.notifyGlobalSettings(ctx); err != nil {
				return fail("notifying KDE applications", err)
			}
			applied = append(applied, "DoubleClickInterval")
		}
	}

	after, err := k.Read(ctx, vendor, product)
	if err != nil {
		return before, applied, err
	}
	if after.Device == nil || after.Device.SysName != dev.SysName {
		return after, applied, errors.New("the KWin pointer device changed while the settings were being applied; nothing further was changed")
	}
	return after, applied, nil
}

func (k *KWin) exec(ctx context.Context, name string, args ...string) ([]byte, error) {
	if k.Run != nil {
		return k.Run(ctx, name, args...)
	}
	return runCommand(ctx, name, args...)
}

func (k *KWin) hasTool(name string) bool {
	if k.LookPath != nil {
		_, err := k.LookPath(name)
		return err == nil
	}
	_, err := exec.LookPath(name)
	return err == nil
}

func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return out, fmt.Errorf("%s: %w: %s", name, err, detail)
		}
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

func (k *KWin) getProperty(ctx context.Context, sys, prop string) (string, error) {
	out, err := k.exec(ctx, "busctl", "--user", "get-property", kwinBus, kwinInputDevicePrefix+sys, kwinInputDeviceInterface, prop)
	if err != nil {
		return "", err
	}
	_, value, err := parseBusctlTypedValue(out)
	return value, err
}

func (k *KWin) getUint32(ctx context.Context, sys, prop string) (uint32, error) {
	v, err := k.getProperty(ctx, sys, prop)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(v, 10, 32)
	return uint32(n), err
}

func (k *KWin) getDouble(ctx context.Context, sys, prop string) (float64, error) {
	v, err := k.getProperty(ctx, sys, prop)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(v, 64)
}

func (k *KWin) getBool(ctx context.Context, sys, prop string) (bool, error) {
	v, err := k.getProperty(ctx, sys, prop)
	if err != nil {
		return false, err
	}
	return strconv.ParseBool(v)
}

func (k *KWin) getString(ctx context.Context, sys, prop string) (string, error) {
	v, err := k.getProperty(ctx, sys, prop)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(v, `"`) {
		if s, err := strconv.Unquote(v); err == nil {
			return s, nil
		}
	}
	return strings.Trim(v, `"`), nil
}

func (k *KWin) setProperty(ctx context.Context, sys, prop, typ, value string) error {
	_, err := k.exec(ctx, "busctl", "--user", "set-property", kwinBus, kwinInputDevicePrefix+sys, kwinInputDeviceInterface, prop, typ, value)
	return err
}

func (k *KWin) readDoubleClick(ctx context.Context, available bool) KWinDoubleClick {
	if !available {
		return KWinDoubleClick{Available: false, DefaultMS: KWinDoubleClickDefault, MinMS: KWinDoubleClickMin, MaxMS: KWinDoubleClickMax, Reason: "kreadconfig6 is not installed"}
	}
	out, err := k.exec(ctx, "kreadconfig6", "--file", "kdeglobals", "--group", "KDE", "--key", "DoubleClickInterval")
	if err != nil {
		return KWinDoubleClick{Available: false, DefaultMS: KWinDoubleClickDefault, MinMS: KWinDoubleClickMin, MaxMS: KWinDoubleClickMax, Reason: err.Error()}
	}
	text := strings.TrimSpace(string(out))
	dc := KWinDoubleClick{Available: true, DefaultMS: KWinDoubleClickDefault, MinMS: KWinDoubleClickMin, MaxMS: KWinDoubleClickMax}
	if text == "" {
		dc.IntervalMS = KWinDoubleClickDefault
		return dc
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		dc.Available = false
		dc.Reason = fmt.Sprintf("DoubleClickInterval is not an integer: %q", text)
		return dc
	}
	dc.IntervalMS = n
	dc.Explicit = true
	return dc
}

func (k *KWin) setDoubleClick(ctx context.Context, ms int) error {
	_, err := k.exec(ctx, "kwriteconfig6", "--file", "kdeglobals", "--group", "KDE", "--key", "DoubleClickInterval", "--notify", strconv.Itoa(ms))
	return err
}

func (k *KWin) notifyGlobalSettings(ctx context.Context) error {
	// Plasma's Workspace Options KCM sends exactly this after saving the
	// double-click interval: KGlobalSettings::SettingsChanged (3), category
	// SETTINGS_MOUSE (0).
	_, err := k.exec(ctx, "busctl", "--user", "emit", "/KGlobalSettings", "org.kde.KGlobalSettings", "notifyChange", "ii", "3", "0")
	return err
}

func parseBusctlTypedValue(out []byte) (typ, value string, err error) {
	s := strings.TrimSpace(string(out))
	if s == "" {
		return "", "", errors.New("empty busctl output")
	}
	i := strings.IndexAny(s, " \t\r\n")
	if i < 0 {
		return s, "", nil
	}
	return s[:i], strings.TrimSpace(s[i:]), nil
}

func parseQuotedStrings(out []byte) []string {
	s := string(out)
	var result []string
	for i := 0; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}
		start := i
		i++
		for i < len(s) {
			if s[i] == '\\' {
				i += 2
				continue
			}
			if s[i] == '"' {
				break
			}
			i++
		}
		if i >= len(s) {
			break
		}
		if v, err := strconv.Unquote(s[start : i+1]); err == nil {
			result = append(result, v)
		}
	}
	return result
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatBool(v bool) string {
	return strconv.FormatBool(v)
}

func isScrollFactorPreset(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	for _, p := range KWinScrollFactors {
		if math.Abs(p-v) < 1e-9 {
			return true
		}
	}
	return false
}
