package app

import (
	"time"

	"solakaka-sm809pro/internal/platform"
)

// diagnostics builds the exportable report. It is read-only and never sends a
// configuration packet.
func (s *Server) diagnostics() Diagnostics {
	backups, err := s.store.Backups()
	if err != nil {
		s.log.Warn("cannot list backups for diagnostics", "error", err)
	}
	notes := []string{
		"The application never writes a configuration packet at startup, during a scan, or when selecting or saving a profile.",
		"Configuration writes require an explicit API request with acknowledge=true and the active local profile. The UI saves locally first and offers Apply as a separate action.",
		"Every write re-scans HID devices, re-reads the report descriptor and live status on the open handle, and refuses to proceed if the identity, descriptor, feature sizes or link state no longer match.",
		"The firmware acknowledgement (feature report 6, byte 1 == 1) is recorded as a firmware-acknowledged group. Flash persistence and the physical effect are not independently verified by this acknowledgement.",
		"Before a write the app compares the requested command groups with its own record of acknowledged writes or an explicit read from the mouse; unchanged groups are not rewritten. The journal is app-side evidence, not a live read.",
		"Read-only settings-memory access uses feature report 0xBF with write length 0 and command 0 only, and only over the wired identity. The dongle and Bluetooth are refused because the dongle would answer that channel itself.",
		"Firmware flashing, bootloader entry, IAP writes and the factory-reset command 15 are not exposed. Optional lighting-zone firmware commands 10 are not exposed; only read-only patch detection is performed during a memory read.",
		"Cursor movement inside macros is not exposed because the reference project confirmed the stock firmware does not execute it correctly.",
		"The reference project documents 04F3:026E/026F/026D; this physical mouse reports 04F3:809E/809F/809D. Both PID groups require the same descriptor and live status-probe gate before writes are enabled. The visible descriptor evidence in this report is the correct input for resolving that discrepancy on physical hardware.",
		"No physical SM809 Pro was attached to the environment where this build and its automated tests were produced. Fixture and mock tests are not physical verification.",
	}
	return Diagnostics{
		GeneratedAt:       time.Now().UTC(),
		Version:           s.version,
		System:            s.system,
		Udev:              platform.CheckUdev(),
		Device:            s.manager.View(),
		Capabilities:      Capabilities(),
		Journal:           s.journal.Records(),
		Backups:           backups,
		ReadbackSupported: s.manager.View().ReadbackSupported,
		SafetyNotes:       notes,
	}
}

// Diagnostics returns the exportable report to the command-line diagnostics
// mode. It performs no configuration write.
func (s *Server) Diagnostics() Diagnostics { return s.diagnostics() }
