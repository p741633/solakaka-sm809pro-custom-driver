package platform

import (
	"context"
	"os/exec"
	"time"
)

// Notify sends a KDE-compatible desktop notification through notify-send. It
// is intentionally best-effort: a missing notification daemon must never
// change a hardware operation's result.
func Notify(title, body string, warning bool) error {
	path, err := exec.LookPath("notify-send")
	if err != nil {
		return err
	}
	urgency := "normal"
	if warning {
		urgency = "critical"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-a", "SOLAKAKA SM809 Pro", "-u", urgency, title, body)
	return cmd.Run()
}
