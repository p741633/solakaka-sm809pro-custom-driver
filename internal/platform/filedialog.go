package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// NativeFileDialogs reports whether kdialog is available. The GUI uses a
// browser file input as a fallback when it is not.
func NativeFileDialogs() bool {
	_, err := exec.LookPath("kdialog")
	return err == nil
}

// SaveText asks the user for a path with KDE's native file dialog and writes
// text there. A cancelled dialog returns (false, nil).
func SaveText(title, suggestedName, content string) (bool, error) {
	kdialog, err := exec.LookPath("kdialog")
	if err != nil {
		return false, err
	}
	home, _ := os.UserHomeDir()
	start := filepath.Join(home, suggestedName)
	args := []string{"--title", title, "--getsavefilename", start, "*.json"}
	cmd := exec.Command(kdialog, args...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 {
			return false, nil
		}
		return false, fmt.Errorf("kdialog save dialog: %w", err)
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// OpenText asks the user for a file with KDE's native file dialog and returns
// its text. A cancelled dialog returns ("", nil).
func OpenText(title string) (string, error) {
	kdialog, err := exec.LookPath("kdialog")
	if err != nil {
		return "", err
	}
	home, _ := os.UserHomeDir()
	args := []string{"--title", title, "--getopenfilename", home, "*.json"}
	cmd := exec.Command(kdialog, args...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 {
			return "", nil
		}
		return "", fmt.Errorf("kdialog open dialog: %w", err)
	}
	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > 8<<20 {
		return "", errors.New("selected file is larger than 8 MB")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
