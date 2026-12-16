package platform

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// SystemInfo collects the facts shown in Device diagnostics. No value here is
// a claim about mouse firmware.
type SystemInfo struct {
	AppVersion     string   `json:"appVersion"`
	GoVersion      string   `json:"goVersion"`
	OSID           string   `json:"osId"`
	OSName         string   `json:"osName"`
	OSVersion      string   `json:"osVersion"`
	Hostname       string   `json:"hostname"`
	Kernel         string   `json:"kernel"`
	SessionType    string   `json:"sessionType"`
	Desktop        string   `json:"desktop"`
	PlasmaVersion  string   `json:"plasmaVersion"`
	KWinVersion    string   `json:"kwinVersion"`
	WaylandDisplay string   `json:"waylandDisplay"`
	X11Display     string   `json:"x11Display"`
	UID            int      `json:"uid"`
	GID            int      `json:"gid"`
	Groups         []string `json:"groups"`
	ConfigDir      string   `json:"configDir"`
	StateDir       string   `json:"stateDir"`
	DataDir        string   `json:"dataDir"`
	BackupDir      string   `json:"backupDir"`
	LogFile        string   `json:"logFile"`
	ErrorLogFile   string   `json:"errorLogFile"`
}

// CollectSystemInfo gathers distribution, kernel, session and account facts.
func CollectSystemInfo(p Paths, appVersion string) SystemInfo {
	rel := readOSRelease()
	host, _ := os.Hostname()
	if host == "" {
		host = "unknown"
	}
	uid, gid := os.Getuid(), os.Getgid()
	gids, _ := os.Getgroups()
	groups := groupNames(gids)
	info := SystemInfo{
		AppVersion:     appVersion,
		GoVersion:      runtime.Version(),
		OSID:           rel["ID"],
		OSName:         rel["PRETTY_NAME"],
		OSVersion:      rel["VERSION_ID"],
		Hostname:       host,
		Kernel:         kernelRelease(),
		SessionType:    firstNonEmpty(os.Getenv("XDG_SESSION_TYPE"), guessSession()),
		Desktop:        os.Getenv("XDG_CURRENT_DESKTOP"),
		PlasmaVersion:  firstVersionToken(commandVersion("plasmashell", "--version")),
		KWinVersion:    kwinVersion(),
		WaylandDisplay: os.Getenv("WAYLAND_DISPLAY"),
		X11Display:     os.Getenv("DISPLAY"),
		UID:            uid,
		GID:            gid,
		Groups:         groups,
		ConfigDir:      p.ConfigDir,
		StateDir:       p.StateDir,
		DataDir:        p.DataDir,
		BackupDir:      p.BackupDir,
		LogFile:        p.LogFile,
		ErrorLogFile:   p.ErrorLogFile,
	}
	if info.OSName == "" {
		info.OSName = "Linux (unknown distribution)"
	}
	if info.Kernel == "" {
		info.Kernel = "unknown"
	}
	return info
}

func readOSRelease() map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"'`)
		out[k] = v
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func guessSession() string {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		return "wayland"
	}
	if os.Getenv("DISPLAY") != "" {
		return "x11"
	}
	return "unknown"
}

func firstVersionToken(text string) string {
	for _, token := range strings.Fields(text) {
		if token != "" && token[0] >= '0' && token[0] <= '9' {
			return strings.TrimRight(token, ",;")
		}
	}
	return strings.TrimSpace(text)
}

func kernelRelease() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return ""
	}
	return charsToString(u.Release[:])
}

func charsToString(in []int8) string {
	var b bytes.Buffer
	for _, c := range in {
		if c == 0 {
			break
		}
		b.WriteByte(byte(c))
	}
	return b.String()
}

func commandVersion(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func kwinVersion() string {
	if v := commandVersion("qdbus6", "org.kde.KWin", "/KWin", "org.kde.KWin.supportInformation"); v != "" {
		for _, line := range strings.Split(v, "\n") {
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "kwin version:") {
				if _, after, ok := strings.Cut(line, ":"); ok {
					return strings.TrimSpace(after)
				}
			}
		}
	}
	if v := commandVersion("kwin_wayland", "--version"); v != "" {
		return v
	}
	return commandVersion("kwin_x11", "--version")
}

func groupNames(gids []int) []string {
	out := make([]string, 0, len(gids))
	for _, gid := range gids {
		g, err := user.LookupGroupId(strconv.Itoa(gid))
		if err == nil {
			out = append(out, g.Name)
		} else {
			out = append(out, strconv.Itoa(gid))
		}
	}
	return out
}

// UserSummary is a convenience for diagnostics messages.
func UserSummary() string {
	u, err := user.Current()
	if err != nil {
		return fmt.Sprintf("uid=%d gid=%d", os.Getuid(), os.Getgid())
	}
	return fmt.Sprintf("%s (uid=%d, gid=%d)", u.Username, os.Getuid(), os.Getgid())
}
