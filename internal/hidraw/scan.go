//go:build linux

package hidraw

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Scanner reads /sys/class/hidraw and groups the nodes into physical devices.
// SysRoot and DevRoot are injectable for tests.
type Scanner struct {
	SysRoot string
	DevRoot string
}

// NewScanner returns the production sysfs scanner.
func NewScanner() Scanner {
	return Scanner{SysRoot: "/sys", DevRoot: "/dev"}
}

type scanNode struct {
	node Node
	bus  uint16
	vid  uint16
	pid  uint16
	id   string
}

// Scan enumerates all hidraw nodes and returns one logical Device per USB or
// Bluetooth physical device. It never opens the character device; all reads
// are sysfs reads.
func (s Scanner) Scan() ([]Device, error) {
	sysRoot := s.SysRoot
	if sysRoot == "" {
		sysRoot = "/sys"
	}
	devRoot := s.DevRoot
	if devRoot == "" {
		devRoot = "/dev"
	}
	classDir := filepath.Join(sysRoot, "class", "hidraw")
	entries, err := os.ReadDir(classDir)
	if err != nil {
		return nil, fmt.Errorf("hidraw: cannot list %s: %w", classDir, err)
	}
	groups := map[string]*Device{}
	var keys []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "hidraw") {
			continue
		}
		n, err := readNode(sysRoot, devRoot, e.Name())
		if err != nil {
			continue
		}
		sn := scanNode{node: n, bus: n.Bus, vid: n.VID, pid: n.PID}
		topology := ""
		if n.USBDevice != "" {
			topology = n.USBDevice
		} else {
			topology = physicalBase(n.Phys)
			if topology == "" {
				topology = n.Uniq
			}
			if topology == "" {
				topology = filepath.Base(n.SysfsDir)
			}
		}
		sn.id = formatID(n.Bus == BusUSB, topology, n.VID, n.PID)
		if _, ok := groups[sn.id]; !ok {
			groups[sn.id] = &Device{
				ID:           sn.id,
				Fingerprint:  sn.id,
				Bus:          n.Bus,
				VID:          n.VID,
				PID:          n.PID,
				Product:      n.Product,
				Manufacturer: n.Manufacturer,
				Serial:       n.Serial,
				Phys:         n.Phys,
				BCDDevice:    n.BCDDevice,
				USBVersion:   n.USBVersion,
				USBSysfsName: n.USBDevice,
			}
			keys = append(keys, sn.id)
		}
		g := groups[sn.id]
		g.Nodes = append(g.Nodes, n)
		if g.Product == "" {
			g.Product = n.Product
		}
		if g.Manufacturer == "" {
			g.Manufacturer = n.Manufacturer
		}
		if g.Serial == "" {
			g.Serial = n.Serial
		}
		if g.Phys == "" {
			g.Phys = n.Phys
		}
		if g.BCDDevice == 0 {
			g.BCDDevice = n.BCDDevice
		}
		if g.USBVersion == "" {
			g.USBVersion = n.USBVersion
		}
	}
	sort.Strings(keys)
	out := make([]Device, 0, len(keys))
	for _, k := range keys {
		d := groups[k]
		sortNodes(d.Nodes)
		d.Access = AggregateAccess(d.Nodes)
		// Fingerprint adds the serial/MAC and device release to the stable
		// topology ID. A different mouse that happens to occupy the same USB
		// port therefore does not inherit another device's app-side write
		// record.
		fp := d.ID
		if d.Serial != "" {
			fp += "|s:" + d.Serial
		}
		if d.BCDDevice != 0 {
			fp += fmt.Sprintf("|bcd:%04x", d.BCDDevice)
		}
		d.Fingerprint = fp
		out = append(out, *d)
	}
	return out, nil
}

func readNode(sysRoot, devRoot, name string) (Node, error) {
	classPath := filepath.Join(sysRoot, "class", "hidraw", name)
	hidDir := filepath.Join(classPath, "device")
	ueventPath := filepath.Join(hidDir, "uevent")
	ue, err := readUevent(ueventPath)
	if err != nil {
		return Node{}, err
	}
	idraw := ue["HID_ID"]
	bus, vid, pid, err := parseHIDID(idraw)
	if err != nil {
		return Node{}, err
	}
	n := Node{
		Name:     name,
		Path:     filepath.Join(devRoot, name),
		HIDName:  ue["HID_NAME"],
		Bus:      bus,
		VID:      vid,
		PID:      pid,
		Phys:     ue["HID_PHYS"],
		Uniq:     ue["HID_UNIQ"],
		SysfsDir: classPath,
		Product:  ue["HID_NAME"],
		Serial:   ue["HID_UNIQ"],
	}
	realHID, err := filepath.EvalSymlinks(hidDir)
	if err != nil {
		realHID = hidDir
	}
	// The kernel stores the HID report descriptor as a binary sysfs attribute
	// on the HID device (the target of the class symlink).
	if raw, err := os.ReadFile(filepath.Join(realHID, "report_descriptor")); err == nil {
		n.ReportDescriptor = raw
	} else {
		n.DescriptorError = err.Error()
	}
	// A USB HID device has a parent with idVendor/idProduct. For Bluetooth HID
	// (HID bus 0x0005) there is no such parent; HID_ID/HID_PHYS remain the
	// authoritative identity.
	if usbDir := findUSBDevice(realHID); usbDir != "" {
		n.USBPath = usbDir
		n.USBDevice = filepath.Base(usbDir)
		n.Manufacturer = readTrim(filepath.Join(usbDir, "manufacturer"))
		n.Product = firstNonEmpty(readTrim(filepath.Join(usbDir, "product")), n.HIDName)
		n.Serial = firstNonEmpty(readTrim(filepath.Join(usbDir, "serial")), n.Uniq)
		if v, ok := readHex16(filepath.Join(usbDir, "bcdDevice")); ok {
			n.BCDDevice = v
		}
		n.USBVersion = readTrim(filepath.Join(usbDir, "version"))
		if v, err := strconv.Atoi(readTrim(filepath.Join(usbDir, "busnum"))); err == nil {
			n.USBBusNum = v
		}
		if v, err := strconv.Atoi(readTrim(filepath.Join(usbDir, "devnum"))); err == nil {
			n.USBDevNum = v
		}
	}
	n.Access = accessFor(n.Path)
	return n, nil
}

func readUevent(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out, nil
}

// parseHIDID parses HID_ID=0003:000004F3:0000809E.
func parseHIDID(s string) (bus, vid, pid uint16, err error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 3 {
		return 0, 0, 0, fmt.Errorf("hidraw: malformed HID_ID %q", s)
	}
	parse := func(x string) (uint16, error) {
		v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(x), "0x"), 16, 16)
		return uint16(v), err
	}
	if bus, err = parse(parts[0]); err != nil {
		return 0, 0, 0, fmt.Errorf("hidraw: bad bus in HID_ID %q", s)
	}
	if vid, err = parse(parts[1]); err != nil {
		return 0, 0, 0, fmt.Errorf("hidraw: bad vendor in HID_ID %q", s)
	}
	if pid, err = parse(parts[2]); err != nil {
		return 0, 0, 0, fmt.Errorf("hidraw: bad product in HID_ID %q", s)
	}
	return bus, vid, pid, nil
}

func findUSBDevice(start string) string {
	dir := start
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "idVendor")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readHex16(path string) (uint16, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(readTrim(path)), "0x")
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(v), true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
