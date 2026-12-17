package platform

import (
	"os"
	"path/filepath"
	"strings"
)

// UdevStatus reports whether a rule granting access to a target 04f3 HID raw
// node appears to be installed.
type UdevStatus struct {
	Installed bool     `json:"installed"`
	Sources   []string `json:"sources"`
	Dirs      []string `json:"dirs"`
	Advice    string   `json:"advice"`
}

// CheckUdev inspects the standard rule directories. A rule qualifies when an
// active hidraw line mentions VID 04f3, a supported SM809 Pro product ID (or a
// broad vendor-only filter) and grants access with MODE="0666"/"0660" or the
// uaccess tag. The application does not require its own filename.
func CheckUdev() UdevStatus {
	st := UdevStatus{Dirs: UdevRuleDirs()}
	for _, dir := range st.Dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".rules") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			info, err := e.Info()
			if err != nil || info.Size() > 1<<20 {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if ruleGrantsAccess(string(raw)) {
				st.Installed = true
				st.Sources = append(st.Sources, path)
			}
		}
	}
	if st.Installed {
		st.Advice = "A hidraw access rule for 04f3 SM809 Pro identities appears to be installed. If access is still denied, run: sudo udevadm control --reload-rules && sudo udevadm trigger --subsystem-match=hidraw && sudo udevadm trigger --subsystem-match=usb --attr-match=idVendor=04f3, then unplug and reconnect the mouse. For Bluetooth, also reconnect the mouse's Bluetooth pairing."
	} else {
		st.Advice = "No hidraw access rule for the supported SM809 Pro identities was found. Install the bundled 70-solakaka-sm809pro.rules (or packaging/install-udev.sh), which covers the USB and HIDRAW nodes, reload udev, then unplug and reconnect the mouse. The application never runs as root."
	}
	return st
}

func ruleGrantsAccess(text string) bool {
	targets := []string{"026e", "026f", "026d", "809e", "809f", "809d"}
	for _, line := range strings.Split(text, "\n") {
		l := strings.ToLower(strings.TrimSpace(line))
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if !strings.Contains(l, "hidraw") || !strings.Contains(l, "04f3") {
			continue
		}
		access := strings.Contains(l, "uaccess") || strings.Contains(l, `mode="0666"`) || strings.Contains(l, `mode="0660"`)
		if !access {
			continue
		}
		// A product-specific match must name one of the supported PIDs. A
		// vendor-only filter (common in generic Elan rules) is broader and is
		// accepted as coverage.
		if strings.Contains(l, "idproduct") || strings.Contains(l, "kernels") {
			productMatched := false
			for _, p := range targets {
				if strings.Contains(l, p) {
					productMatched = true
					break
				}
			}
			// A KERNELS glob that matches the HID device name can include the
			// product in the same string; without a PID it is not evidence
			// of coverage for this mouse.
			if !productMatched {
				continue
			}
		}
		return true
	}
	return false
}
