package device

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"solakaka-sm809pro/internal/hidraw"
	"solakaka-sm809pro/internal/sm809pro"
	"solakaka-sm809pro/internal/usb"
)

// Backend is injectable for tests and the explicit --mock mode.
type Backend interface {
	Scan() ([]RawDevice, error)
	Verify(ctx context.Context, d RawDevice) Verification
	ReadStatus(ctx context.Context, d RawDevice) (sm809pro.Status, []byte, error)
	ApplyGroups(ctx context.Context, d RawDevice, groups []CommandGroup) ApplyResult
	ReadMemory(ctx context.Context, d RawDevice) (*sm809pro.MouseMemory, error)
	IsMock() bool
}

// RealBackend uses Linux hidraw for feature reports and read-only sysfs for
// enumeration. It never detaches a kernel driver and never opens USBFS.
type RealBackend struct {
	Log *slog.Logger
}

func (RealBackend) IsMock() bool { return false }

func (b RealBackend) logger() *slog.Logger {
	if b.Log != nil {
		return b.Log
	}
	return slog.Default()
}

// Scan lists target identities and attaches the read-only USB topology.
func (b RealBackend) Scan() ([]RawDevice, error) {
	hids, err := hidraw.NewScanner().Scan()
	if err != nil {
		return nil, err
	}
	usbByName := map[string]*usb.Device{}
	if usbDevs, uerr := usb.NewEnumerator().Scan(); uerr == nil {
		for i := range usbDevs {
			usbByName[usbDevs[i].SysfsName] = &usbDevs[i]
		}
	} else {
		b.logger().Warn("USB topology scan failed", "error", uerr)
	}
	out := make([]RawDevice, 0, len(hids))
	for _, h := range hids {
		if h.VID != sm809pro.VendorID {
			continue
		}
		if _, ok := sm809pro.LookupIdentity(h.VID, h.PID); !ok {
			continue
		}
		r := RawDevice{HID: h}
		if h.USBSysfsName != "" {
			r.USB = usbByName[h.USBSysfsName]
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out, nil
}

// roleSet is the result of locating the protocol reports among the device's
// HID collections. Linux exposes one hidraw node per HID interface, which may
// combine several collections, so the reports are located independently.
type roleSet struct {
	command           hidraw.Node
	commandInfo       sm809pro.DescriptorInfo
	hasCommand        bool
	status            hidraw.Node
	statusInfo        sm809pro.DescriptorInfo
	hasStatus         bool
	input             hidraw.Node
	inputInfo         sm809pro.DescriptorInfo
	hasInput          bool
	iap               hidraw.Node
	iapInfo           sm809pro.DescriptorInfo
	hasIAP            bool
	vendorCollections int
}

func hasFeature(info sm809pro.DescriptorInfo, id, minData int) bool {
	r, ok := info.FeatureReports[id]
	return ok && r.Vendor && r.DataBytes >= minData
}

func hasInput(info sm809pro.DescriptorInfo, id, minData int) bool {
	r, ok := info.InputReports[id]
	return ok && r.Vendor && r.DataBytes >= minData
}

func featureBytes(info sm809pro.DescriptorInfo, id int) int {
	if r, ok := info.FeatureReports[id]; ok {
		return r.DataBytes
	}
	return 0
}

func findRoles(d RawDevice) roleSet {
	var r roleSet
	var commandCandidates, statusCandidates, inputCandidates, iapCandidates []struct {
		node hidraw.Node
		info sm809pro.DescriptorInfo
	}
	for i := range d.HID.Nodes {
		n := d.HID.Nodes[i]
		info := sm809pro.ParseDescriptor(n.ReportDescriptor)
		r.vendorCollections += info.VendorCollections
		if hasFeature(info, sm809pro.CommandReportID, sm809pro.CommandReportDataLen) {
			commandCandidates = append(commandCandidates, struct {
				node hidraw.Node
				info sm809pro.DescriptorInfo
			}{n, info})
		}
		if hasFeature(info, sm809pro.StatusFeatureReportID, 10) {
			statusCandidates = append(statusCandidates, struct {
				node hidraw.Node
				info sm809pro.DescriptorInfo
			}{n, info})
		}
		if hasInput(info, sm809pro.StatusInputReportID, 10) {
			inputCandidates = append(inputCandidates, struct {
				node hidraw.Node
				info sm809pro.DescriptorInfo
			}{n, info})
		}
		if r0, ok := info.FeatureReports[sm809pro.IAPReportID]; ok && r0.Vendor && r0.DataBytes >= sm809pro.IAPReportDataLen {
			iapCandidates = append(iapCandidates, struct {
				node hidraw.Node
				info sm809pro.DescriptorInfo
			}{n, info})
		}
	}
	if len(commandCandidates) > 0 {
		chosen := commandCandidates[0]
		for _, c := range commandCandidates {
			if hasFeature(c.info, sm809pro.StatusFeatureReportID, 10) {
				chosen = c
				break
			}
		}
		r.command, r.commandInfo, r.hasCommand = chosen.node, chosen.info, true
	}
	if r.hasCommand && hasFeature(r.commandInfo, sm809pro.StatusFeatureReportID, 10) {
		r.status, r.statusInfo, r.hasStatus = r.command, r.commandInfo, true
	} else if len(statusCandidates) > 0 {
		r.status, r.statusInfo, r.hasStatus = statusCandidates[0].node, statusCandidates[0].info, true
	}
	if len(inputCandidates) > 0 {
		r.input, r.inputInfo, r.hasInput = inputCandidates[0].node, inputCandidates[0].info, true
	}
	if len(iapCandidates) > 0 {
		r.iap, r.iapInfo, r.hasIAP = iapCandidates[0].node, iapCandidates[0].info, true
	}
	return r
}

// IsReadbackSupported reports whether the current mode and HID layout can
// carry the read-only settings-memory channel.
func IsReadbackSupported(d RawDevice, compat Compatibility) bool {
	id, ok := sm809pro.LookupIdentity(d.HID.VID, d.HID.PID)
	return ok && id.Mode.SupportsMemoryRead() && compat.IAPAvailable && compat.ProtocolSupported
}

// Verify performs the strict compatibility gate and a live, read-only
// GET_FEATURE(5) protocol probe. It never sends a configuration command.
func (b RealBackend) Verify(ctx context.Context, d RawDevice) Verification {
	now := time.Now().UTC()
	var checks []Check
	add := func(name string, ok bool, detail string) {
		checks = append(checks, Check{Name: name, OK: ok, Detail: detail, Blocking: true})
	}
	fail := func(state, detail string) Verification {
		return Verification{Compatibility: Compatibility{
			State: state, Detail: detail, Checks: checks, CheckedAt: now,
		}}
	}
	id, idOK := sm809pro.LookupIdentity(d.HID.VID, d.HID.PID)
	add("VID:PID is a supported SM809 Pro identity",
		idOK, fmt.Sprintf("found %04x:%04x", d.HID.VID, d.HID.PID))
	if idOK {
		add("HID transport bus matches the PID's connection mode",
			sm809pro.IdentityMatchesBus(id, d.HID.Bus),
			fmt.Sprintf("bus 0x%04x, expected 0x%04x for %s", d.HID.Bus, id.Bus, id.Mode.Label()))
	} else {
		add("HID transport bus matches the PID's connection mode", false, "identity is not in the supported list")
	}
	protocolSupported := idOK && id.ProtocolSupported()
	protocolDetail := "the captured 18-button Windows-application packet layout is implemented for the wired 04f3:809e and the 04f3:809f 2.4 GHz receiver; Bluetooth 04f3:809d is not a supported configuration path"
	if !idOK {
		protocolDetail = "identity is not supported"
	} else if !protocolSupported {
		if id.Mode == sm809pro.ModeBluetooth {
			protocolDetail = "configuration over Bluetooth is out of scope: the vendor software does not support it and no Bluetooth capture exists; only wired USB and the 2.4 GHz receiver can be configured"
		} else {
			protocolDetail = "the packet layout for this identity is not implemented in this build"
		}
	}
	checks = append(checks, Check{
		Name:   "A packet layout is implemented for this identity",
		OK:     protocolSupported,
		Detail: protocolDetail,
	})
	roles := findRoles(d)
	add("A vendor HID collection (usage page 0x000A) exists", roles.vendorCollections > 0,
		fmt.Sprintf("found %d vendor collection(s)", roles.vendorCollections))
	add("Status input report 4 exists with at least 10 data bytes", roles.hasInput,
		inputDetail(roles))
	if roles.hasStatus {
		// Informational only: the captured Windows application consumes
		// status from input report 4. On the physical SM809 Pro feature
		// report 5 returns a firmware string, not a status record.
		checks = append(checks, Check{
			Name:   "Feature report 5 is present (optional status fallback)",
			OK:     true,
			Detail: featureDetail(roles, sm809pro.StatusFeatureReportID),
		})
	}
	add("Command feature report 6 exists with at least 31 data bytes", roles.hasCommand,
		featureDetail(roles, sm809pro.CommandReportID))
	if idOK {
		// The interface count and endpoint layout are reported in the device
		// view. They are not used as a positive identity signal on their own:
		// the protocol gate is the report-level evidence below.
	}
	if !checksPass(checks) {
		return failWithChecks(fail, "incompatible", "the HID report descriptors do not expose the SM809 Pro configuration protocol")
	}
	if err := ctx.Err(); err != nil {
		return fail("error", err.Error())
	}

	// Open the command node read-write. Merely opening it proves the current
	// user has write access; no packet is sent yet.
	cmdHandle, err := hidraw.Open(roles.command.Path)
	if err != nil {
		add("Command feature-report node can be opened read-write", false, err.Error())
		return failWithChecks(fail, stateForOpenError(err), "cannot open the command channel: "+err.Error())
	}
	defer cmdHandle.Close()
	add("Command feature-report node can be opened read-write", true, roles.command.Path)
	_, cmdDesc, cmdDescBytes, err := liveNode(cmdHandle, d.HID, func(info sm809pro.DescriptorInfo) bool {
		return info.VendorCollections > 0 && hasFeature(info, sm809pro.CommandReportID, sm809pro.CommandReportDataLen)
	})
	if err != nil {
		add("Live command HID descriptor matches the protocol", false, err.Error())
		return failWithChecks(fail, stateForOpenError(err), "the command channel changed during verification: "+err.Error())
	}
	add("Live command HID descriptor matches the protocol", true,
		fmt.Sprintf("feature report 6: %d data bytes", featureBytes(cmdDesc, sm809pro.CommandReportID)))

	// The Windows application consumes status from input report 4 on the
	// vendor interface. Feature report 5 is only a fallback: on the physical
	// SM809 Pro it returns a firmware string instead of a status record.
	status, raw, serr := b.readStatus(ctx, d, roles)
	if serr != nil {
		add("Live status report is readable and plausible", false, serr.Error())
		state := stateForOpenError(serr)
		if state == "" || state == "incompatible" {
			state = "verification-failed"
		}
		return Verification{Compatibility: compatibilityWith(fail("", "").Compatibility, checks, state, "the read-only status probe failed: "+serr.Error())}
	}
	add("Live status report is readable and plausible", true,
		fmt.Sprintf("report 0x%02x link=%v sensor=0x%02x (%s) polling=%dHz",
			status.ReportID, status.Link, status.Sensor, status.SensorName, status.PollingHz))

	// The IAP flash-read channel is optional for command writes. It exists on
	// the wired configuration interface only, so it is a capability, not a
	// general write-gate requirement.
	if idOK && id.Mode.SupportsMemoryRead() && roles.hasIAP {
		checks = append(checks, Check{
			Name: "Wired IAP feature report 0xBF is available for read-only settings memory",
			OK:   true, Detail: fmt.Sprintf("feature report 0xBF: %d data bytes", featureBytes(roles.iapInfo, sm809pro.IAPReportID)),
		})
	}
	compat := Compatibility{
		State:               "verified",
		Detail:              "HID report descriptors and a live input-report 4 status report match the SM809 Pro protocol. No configuration packet was sent.",
		Checks:              checks,
		ReportDescriptorHex: spacedHex(cmdDescBytes),
		CommandNode:         roles.command.Path,
		StatusNode:          roles.status.Path,
		InputNode:           pathIf(roles.hasInput, roles.input.Path),
		IAPNode:             pathIf(roles.hasIAP, roles.iap.Path),
		IAPAvailable:        roles.hasIAP,
		ProtocolSupported:   protocolSupported,
		ProtocolDetail:      protocolDetail,
		CheckedAt:           now,
	}
	compat.Checks = checks
	return Verification{Compatibility: compat, Status: &status, RawStatus: raw}
}

func pathIf(ok bool, path string) string {
	if !ok {
		return ""
	}
	return path
}

func inputDetail(r roleSet) string {
	if !r.hasInput {
		return "input report 4 not found in a vendor collection"
	}
	return fmt.Sprintf("%s: %d data bytes", r.input.Path, r.inputInfo.InputReports[sm809pro.StatusInputReportID].DataBytes)
}

func featureDetail(r roleSet, id int) string {
	switch id {
	case sm809pro.StatusFeatureReportID:
		if !r.hasStatus {
			return "feature report 5 not found in a vendor collection"
		}
		return fmt.Sprintf("%s: %d data bytes", r.status.Path, featureBytes(r.statusInfo, id))
	case sm809pro.CommandReportID:
		if !r.hasCommand {
			return "feature report 6 not found in a vendor collection"
		}
		return fmt.Sprintf("%s: %d data bytes", r.command.Path, featureBytes(r.commandInfo, id))
	default:
		return ""
	}
}

func checksPass(checks []Check) bool {
	for _, c := range checks {
		if c.Blocking && !c.OK {
			return false
		}
	}
	return true
}

func failWithChecks(fail func(string, string) Verification, state, detail string) Verification {
	v := fail(state, detail)
	return v
}

func compatibilityWith(base Compatibility, checks []Check, state, detail string) Compatibility {
	base.State = state
	base.Detail = detail
	base.Checks = checks
	return base
}

func stateForOpenError(err error) string {
	switch {
	case errors.Is(err, hidraw.ErrPermission):
		return "permission-denied"
	case errors.Is(err, hidraw.ErrDisconnected), errors.Is(err, hidraw.ErrNotFound):
		return "disconnected"
	case errors.Is(err, hidraw.ErrBusy):
		return "verification-failed"
	default:
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "error"
		}
		return "verification-failed"
	}
}

// liveNode checks the handle's own RAWINFO and report descriptor. Its
// predicate must succeed before the node is trusted.
func liveNode(h *hidraw.Handle, expected hidraw.Device, ok func(sm809pro.DescriptorInfo) bool) (hidraw.Info, sm809pro.DescriptorInfo, []byte, error) {
	info, err := h.Info()
	if err != nil {
		return hidraw.Info{}, sm809pro.DescriptorInfo{}, nil, err
	}
	if info.VID != expected.VID || info.PID != expected.PID || info.Bus != expected.Bus {
		return info, sm809pro.DescriptorInfo{}, nil, fmt.Errorf("live node identity %04x:%04x bus %04x does not match the scanned device", info.VID, info.PID, info.Bus)
	}
	raw, err := h.ReportDescriptor()
	if err != nil {
		return info, sm809pro.DescriptorInfo{}, nil, err
	}
	desc := sm809pro.ParseDescriptor(raw)
	if !ok(desc) {
		return info, desc, raw, errors.New("live HID report descriptor does not expose the required vendor report")
	}
	return info, desc, raw, nil
}

// statusReadTimeout bounds how long the input-report stream is watched. The
// device pushes input report 4 about every five seconds; seven seconds gives
// one full period plus scheduling slack.
const statusReadTimeout = 7 * time.Second

// readStatus obtains the live status the captured Windows application uses:
// input report 4 from the vendor interface. Some firmware also answers feature
// report 5 with a status record (the reference project uses it), so that is
// tried first as a fast compatibility path. A feature-report response that does
// not pass ParseStatus is not trusted; on the physical SM809 Pro it is a
// firmware string. Every source is validated by ParseStatus.
func (b RealBackend) readStatus(ctx context.Context, d RawDevice, roles roleSet) (sm809pro.Status, []byte, error) {
	var errs []error
	if roles.hasStatus {
		h, err := hidraw.OpenRead(roles.status.Path)
		if err != nil {
			errs = append(errs, fmt.Errorf("open feature report 5 node %s: %w", roles.status.Path, err))
		} else {
			_, desc, _, lerr := liveNode(h, d.HID, func(info sm809pro.DescriptorInfo) bool {
				return info.VendorCollections > 0 && hasFeature(info, sm809pro.StatusFeatureReportID, 10)
			})
			if lerr != nil {
				errs = append(errs, fmt.Errorf("feature report 5 descriptor: %w", lerr))
			} else {
				n := featureBytes(desc, sm809pro.StatusFeatureReportID)
				raw, rerr := h.GetFeature(sm809pro.StatusFeatureReportID, n)
				if rerr != nil {
					errs = append(errs, fmt.Errorf("feature report 5 read: %w", rerr))
				} else if st, perr := sm809pro.ParseStatus(raw); perr != nil {
					errs = append(errs, fmt.Errorf("feature report 5 is not a status report: %w", perr))
				} else {
					_ = h.Close()
					return st, raw, nil
				}
			}
			_ = h.Close()
		}
	}
	if err := ctx.Err(); err != nil {
		return sm809pro.Status{}, nil, err
	}
	if !roles.hasInput {
		errs = append(errs, errors.New("input report 4 is not present"))
		return sm809pro.Status{}, nil, errors.Join(errs...)
	}
	h, err := hidraw.OpenInput(roles.input.Path)
	if err != nil {
		errs = append(errs, fmt.Errorf("open input node %s: %w", roles.input.Path, err))
		return sm809pro.Status{}, nil, errors.Join(errs...)
	}
	defer h.Close()
	_, _, _, lerr := liveNode(h, d.HID, func(info sm809pro.DescriptorInfo) bool {
		return info.VendorCollections > 0 && hasInput(info, sm809pro.StatusInputReportID, 10)
	})
	if lerr != nil {
		errs = append(errs, fmt.Errorf("input node descriptor: %w", lerr))
		return sm809pro.Status{}, nil, errors.Join(errs...)
	}
	rctx, cancel := context.WithTimeout(ctx, statusReadTimeout)
	defer cancel()
	for {
		raw, rerr := h.ReadInput(rctx)
		if rerr != nil {
			errs = append(errs, fmt.Errorf("input report 4: %w", rerr))
			break
		}
		if len(raw) < 2 || raw[0] != sm809pro.StatusInputReportID {
			continue
		}
		st, perr := sm809pro.ParseStatus(raw)
		if perr == nil {
			return st, raw, nil
		}
		errs = append(errs, fmt.Errorf("input report 4: %w", perr))
	}
	return sm809pro.Status{}, nil, errors.Join(errs...)
}

// ReadStatus performs one read-only status acquisition. On the captured SM809
// Pro it reads the pushed input report 4; feature report 5 is only a validated
// fallback. It never opens the command report for writing.
func (b RealBackend) ReadStatus(ctx context.Context, d RawDevice) (sm809pro.Status, []byte, error) {
	if err := ctx.Err(); err != nil {
		return sm809pro.Status{}, nil, err
	}
	roles := findRoles(d)
	return b.readStatus(ctx, d, roles)
}

// ApplyGroups re-verifies the live device, checks the link through the
// read-only status report, then sends the prebuilt groups. A group is reported
// complete only when every one of its packets received a firmware
// acknowledgement.
func (b RealBackend) ApplyGroups(ctx context.Context, d RawDevice, groups []CommandGroup) ApplyResult {
	log := b.logger()
	for _, g := range groups {
		if !sm809pro.IsKnownGroup(g.Key) {
			return ApplyResult{Err: fmt.Errorf("unknown command group %q", g.Key)}
		}
		for _, p := range g.Packets {
			if _, err := sm809pro.WirePayload(p); err != nil {
				return ApplyResult{Err: fmt.Errorf("group %s: %w", g.Key, err)}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return ApplyResult{Err: err}
	}
	current, err := b.Scan()
	if err != nil {
		return ApplyResult{Err: fmt.Errorf("cannot re-scan HID devices before write: %w", err)}
	}
	var fresh *RawDevice
	for i := range current {
		if current[i].Fingerprint() == d.Fingerprint() {
			fresh = &current[i]
			break
		}
	}
	if fresh == nil {
		return ApplyResult{Err: errors.New("the selected mouse is no longer present; no packet was sent")}
	}
	roles := findRoles(*fresh)
	if !roles.hasCommand {
		return ApplyResult{Err: errors.New("the command feature report is no longer present; no packet was sent")}
	}
	cmd, err := hidraw.Open(roles.command.Path)
	if err != nil {
		return ApplyResult{Err: err}
	}
	defer cmd.Close()
	_, _, _, err = liveNode(cmd, fresh.HID, func(info sm809pro.DescriptorInfo) bool {
		return info.VendorCollections > 0 && hasFeature(info, sm809pro.CommandReportID, sm809pro.CommandReportDataLen)
	})
	if err != nil {
		return ApplyResult{Err: fmt.Errorf("command channel failed live verification: %w", err)}
	}

	// Check that the mouse is actually online using the read-only input
	// report 4 status stream. The dongle can stay plugged in while the mouse
	// is off; configuration must not be attempted then.
	status, _, err := b.readStatus(ctx, *fresh, roles)
	if err != nil {
		return ApplyResult{Err: fmt.Errorf("cannot read the live status before writing: %w", err)}
	}
	if !status.Link {
		return ApplyResult{Err: errors.New("the mouse reports that it is offline; no packet was sent")}
	}

	log.Info("[HID] live write gate passed", "device", fresh.ID(), "commandNode", roles.command.Path, "link", status.Link)
	var completed []string
	for _, g := range groups {
		if err := ctx.Err(); err != nil {
			return ApplyResult{CompletedGroups: completed, FailedGroup: g.Key, Err: err}
		}
		for i, p := range g.Packets {
			if err := sm809pro.SendCommand(ctx, cmd, p); err != nil {
				log.Warn("[HID] command group failed", "device", fresh.ID(), "group", g.Key, "packet", i, "error", err)
				return ApplyResult{CompletedGroups: completed, FailedGroup: g.Key, Err: fmt.Errorf("%s packet %d: %w", g.Key, i, err)}
			}
			log.Info("[HID] command acknowledged", "device", fresh.ID(), "group", g.Key, "packet", i)
			if g.Key == sm809pro.GroupKeys && i >= 2 {
				if err := sleepCtx(ctx, 120*time.Millisecond); err != nil {
					return ApplyResult{CompletedGroups: completed, FailedGroup: g.Key, Err: err}
				}
			}
		}
		if g.Key == sm809pro.GroupDPI {
			if err := sleepCtx(ctx, 200*time.Millisecond); err != nil {
				return ApplyResult{CompletedGroups: completed, FailedGroup: g.Key, Err: err}
			}
		}
		completed = append(completed, g.Key)
	}
	return ApplyResult{CompletedGroups: completed}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// zonesFWCode is the first bytes of the optional lighting-zones firmware patch
// at 0x41C00. Detecting it is read-only and does not enable any zone write by
// itself (zone writes are not exposed by this build).
var zonesFWCode = []byte{0x0c, 0x48, 0xc1, 0x7e, 0x00, 0x7f, 0xc9, 0x07, 0x00, 0xd0, 0x00, 0x20, 0x70, 0x47, 0x09, 0x4b}

const zonesFWAddr = 0x41C00

// ReadMemory performs the explicit read-only IAP (0xBF) read of the settings
// and macro sectors. The IAP channel is accepted only on the wired identity.
func (b RealBackend) ReadMemory(ctx context.Context, d RawDevice) (*sm809pro.MouseMemory, error) {
	id, ok := sm809pro.LookupIdentity(d.HID.VID, d.HID.PID)
	if !ok {
		return nil, errors.New("unsupported identity")
	}
	if !id.Mode.SupportsMemoryRead() {
		return nil, fmt.Errorf("settings memory can be read only over wired USB; this device is %s", id.Mode.Label())
	}
	roles := findRoles(d)
	if !roles.hasIAP {
		return nil, errors.New("IAP feature report 0xBF is not present on this device")
	}
	iap, err := hidraw.Open(roles.iap.Path)
	if err != nil {
		return nil, err
	}
	defer iap.Close()
	_, desc, _, err := liveNode(iap, d.HID, func(info sm809pro.DescriptorInfo) bool {
		return info.VendorCollections > 0 && hasFeature(info, sm809pro.IAPReportID, sm809pro.IAPReportDataLen)
	})
	if err != nil {
		return nil, err
	}
	_ = desc
	readStable := func(addr uint32, n int) ([]byte, error) {
		a, err := readChunks(ctx, iap, addr, n)
		if err != nil {
			return nil, err
		}
		bb, err := readChunks(ctx, iap, addr, n)
		if err != nil {
			return nil, err
		}
		for i := range a {
			if a[i] != bb[i] {
				return nil, fmt.Errorf("two reads of 0x%X..0x%X differ", addr, addr+uint32(n)-1)
			}
		}
		return a, nil
	}
	cfg, err := readStable(sm809pro.ConfigAddr, sm809pro.ConfigLen)
	if err != nil {
		return nil, err
	}
	mem := &sm809pro.MouseMemory{Config: cfg, Macros: map[int][]byte{}}
	mem.Debounce = int(cfg[cfgDebounceOffset])
	mem.Zones = int(cfg[cfgZonesOffset])
	buttons, err := sm809pro.MacroButtonsInConfig(cfg)
	if err != nil {
		return nil, err
	}
	for _, btn := range buttons {
		raw, err := readStable(sm809pro.MacroSlotAddress(btn), sm809pro.MacroSlotLen)
		if err != nil {
			return nil, fmt.Errorf("button %d macro slot: %w", btn, err)
		}
		mem.Macros[btn] = raw
	}
	// Best-effort detection of the optional lighting-zones firmware. Any
	// failure means "stock/unknown"; it never enables a write.
	if code, err := readChunks(ctx, iap, zonesFWAddr, len(zonesFWCode)); err == nil {
		same := len(code) == len(zonesFWCode)
		for i := 0; same && i < len(zonesFWCode); i++ {
			same = code[i] == zonesFWCode[i]
		}
		mem.ZonesFW = same
	}
	return mem, nil
}

const (
	cfgDebounceOffset = 0x78
	cfgZonesOffset    = 0x7B
)

func readChunks(ctx context.Context, t sm809pro.Transport, addr uint32, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for off := 0; off < n; off += sm809pro.IAPReadChunk {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		chunk := n - off
		if chunk > sm809pro.IAPReadChunk {
			chunk = sm809pro.IAPReadChunk
		}
		b, err := sm809pro.ReadIAP(ctx, t, addr+uint32(off), chunk, sm809pro.IAPDelay)
		if err != nil {
			return nil, fmt.Errorf("IAP read 0x%X: %w", addr+uint32(off), err)
		}
		out = append(out, b...)
	}
	return out, nil
}
