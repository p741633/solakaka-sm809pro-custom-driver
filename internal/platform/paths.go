// Package platform contains Linux/desktop integration helpers. It has no
// dependency on the hardware or profile packages.
package platform

import (
	"fmt"
	"os"
	"path/filepath"
)

const AppID = "solakaka-sm809pro"

// Paths follows the XDG base directory specification. With an ordinary
// desktop environment the defaults are exactly:
//
//	~/.config/solakaka-sm809pro
//	~/.local/state/solakaka-sm809pro
//	~/.local/share/solakaka-sm809pro/backups
type Paths struct {
	ConfigDir    string
	StateDir     string
	DataDir      string
	BackupDir    string
	StoreFile    string
	JournalFile  string
	LogFile      string
	ErrorLogFile string
	LockFile     string
}

// NewPaths resolves the XDG paths for the current user.
func NewPaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return Paths{}, fmt.Errorf("cannot determine home directory: %w", err)
	}
	configBase := os.Getenv("XDG_CONFIG_HOME")
	if configBase == "" {
		configBase = filepath.Join(home, ".config")
	}
	stateBase := os.Getenv("XDG_STATE_HOME")
	if stateBase == "" {
		stateBase = filepath.Join(home, ".local", "state")
	}
	dataBase := os.Getenv("XDG_DATA_HOME")
	if dataBase == "" {
		dataBase = filepath.Join(home, ".local", "share")
	}
	configDir := filepath.Join(configBase, AppID)
	stateDir := filepath.Join(stateBase, AppID)
	dataDir := filepath.Join(dataBase, AppID)
	runtimeBase := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeBase == "" {
		runtimeBase = stateDir
	}
	p := Paths{
		ConfigDir:    configDir,
		StateDir:     stateDir,
		DataDir:      dataDir,
		BackupDir:    filepath.Join(dataDir, "backups"),
		StoreFile:    filepath.Join(configDir, "store.json"),
		JournalFile:  filepath.Join(stateDir, "last-written.json"),
		LogFile:      filepath.Join(stateDir, "app.log"),
		ErrorLogFile: filepath.Join(stateDir, "errors.log"),
		LockFile:     filepath.Join(runtimeBase, AppID+".lock"),
	}
	return p, nil
}

// Ensure creates the application directories with user-private permissions.
// It does not create or overwrite any profile data.
func (p Paths) Ensure() error {
	for _, dir := range []string{p.ConfigDir, p.StateDir, p.DataDir, p.BackupDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("cannot create %s: %w", dir, err)
		}
	}
	return nil
}

// UdevRuleDirs are the directories searched for a compatible permission rule.
func UdevRuleDirs() []string {
	return []string{"/etc/udev/rules.d", "/usr/lib/udev/rules.d", "/usr/local/lib/udev/rules.d", "/run/udev/rules.d"}
}
