package sm809pro

// The 2.4 GHz receiver (04f3:809f) uses the same feature-report-6 command
// envelope, checksum, acknowledgement read and input-report-4 status as the
// wired mouse. Captures 67-71 show four command groups being written through
// it. Those are the groups with direct 2.4 GHz capture evidence; the other
// groups share the same encoders and descriptor layout but have not been
// observed through the receiver.
//
// The wired mouse now has its own LOD captures (USBPcap 72 and 73). They use
// the same command-5 layout as the receiver captures and contain no status
// record or LOD read request. With no LOD field in status, the wired LOD read
// remains a settings-flash read at 0x76 rather than a HID command response.
var wirelessCapturedGroups = []string{GroupDPI, GroupPoll, GroupLOD, GroupLight}

// wirelessCaptureSource names the capture that exercises a 2.4 GHz group.
func wirelessCaptureSource(group string) string {
	switch group {
	case GroupDPI:
		return "USBPcap 67 (command 2, X and Y tables)"
	case GroupPoll:
		return "USBPcap 68 (command 4)"
	case GroupLOD:
		return "USBPcap 70 and 71 (command 5, 1 mm and 2 mm)"
	case GroupLight:
		return "USBPcap 67 and 69 (command 6)"
	default:
		return ""
	}
}

// WirelessCapturedGroups returns the command groups observed on the 2.4 GHz
// receiver in the supplied USBPcap captures. The result is a copy.
func WirelessCapturedGroups() []string {
	return append([]string(nil), wirelessCapturedGroups...)
}

// wiredCaptureSource names the capture that exercises a wired group when a
// more specific source is available.
func wiredCaptureSource(group string) string {
	switch group {
	case GroupLOD:
		return "USBPcap 72 and 73 (command 5, 1 mm and 2 mm) and wired flash read-back at 0x76"
	default:
		return "wired 04f3:809e capture and hardware verification"
	}
}

// VerifiedGroupsForMode returns the command groups that have direct evidence
// on a connection mode. Wired 04f3:809e is hardware-verified for every group.
// The 2.4 GHz receiver has capture evidence for DPI, polling, lift-off
// distance and lighting only. Bluetooth 04f3:809d is not a supported
// configuration path and has no supplied capture or hardware evidence.
//
// The list is evidence metadata, not a write restriction: the application
// still sends the shared 809x command groups through every mode after the
// live compatibility gate. Callers that report confidence must use this list
// instead of assuming the wireless and wired evidence is the same.
func VerifiedGroupsForMode(m Mode) []string {
	switch m {
	case ModeWired:
		return append([]string(nil), AllGroups...)
	case ModeWireless:
		return append([]string(nil), wirelessCapturedGroups...)
	default:
		return []string{}
	}
}

// UnverifiedGroupsForMode returns the implemented command groups that lack
// direct evidence on the mode. It is the complement of VerifiedGroupsForMode
// in AllGroups order.
func UnverifiedGroupsForMode(m Mode) []string {
	verified := make(map[string]bool)
	for _, group := range VerifiedGroupsForMode(m) {
		verified[group] = true
	}
	out := make([]string, 0, len(AllGroups))
	for _, group := range AllGroups {
		if !verified[group] {
			out = append(out, group)
		}
	}
	return out
}

// GroupEvidenceForMode returns the source string for a group on a mode, or an
// empty string when the mode has no direct evidence for that group.
func GroupEvidenceForMode(m Mode, group string) string {
	switch m {
	case ModeWired:
		for _, known := range AllGroups {
			if known == group {
				return wiredCaptureSource(group)
			}
		}
		return ""
	case ModeWireless:
		return wirelessCaptureSource(group)
	default:
		return ""
	}
}
