package platform

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

const logRotateBytes = 5 << 20

type mirrorHandler struct {
	base  slog.Handler
	extra slog.Handler
}

func (h mirrorHandler) Enabled(ctx context.Context, l slog.Level) bool {
	return h.base.Enabled(ctx, l) || h.extra.Enabled(ctx, l)
}

func (h mirrorHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		_ = h.extra.Handle(ctx, r.Clone())
	}
	if h.base.Enabled(ctx, r.Level) {
		return h.base.Handle(ctx, r)
	}
	return nil
}

func (h mirrorHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return mirrorHandler{base: h.base.WithAttrs(attrs), extra: h.extra.WithAttrs(attrs)}
}

func (h mirrorHandler) WithGroup(name string) slog.Handler {
	return mirrorHandler{base: h.base.WithGroup(name), extra: h.extra.WithGroup(name)}
}

// NewLogger writes structured logs to the state directory and stderr. Error
// records are also appended to errors.log. If the log file cannot be opened,
// the logger still works on stderr so the application can report the failure.
func NewLogger(p Paths) (*slog.Logger, func() error, error) {
	if err := os.MkdirAll(p.StateDir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("cannot create log directory: %w", err)
	}
	rotate(p.LogFile)
	rotate(p.ErrorLogFile)
	appFile, appErr := os.OpenFile(p.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	errFile, errErr := os.OpenFile(p.ErrorLogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	opts := &slog.HandlerOptions{Level: slog.LevelInfo}
	base := slog.NewTextHandler(io.MultiWriter(os.Stderr, fallbackWriter(appFile)), opts)
	extra := slog.NewTextHandler(fallbackWriter(errFile), &slog.HandlerOptions{Level: slog.LevelError})
	logger := slog.New(mirrorHandler{base: base, extra: extra})
	closer := func() error {
		var first error
		if appFile != nil {
			if err := appFile.Close(); err != nil && first == nil {
				first = err
			}
		}
		if errFile != nil {
			if err := errFile.Close(); err != nil && first == nil {
				first = err
			}
		}
		return first
	}
	var initErr error
	if appErr != nil {
		initErr = appErr
	} else if errErr != nil {
		initErr = errErr
	}
	if initErr != nil {
		logger.Warn("log file could not be opened; logging to stderr only", "error", initErr)
	}
	return logger, closer, initErr
}

func fallbackWriter(f *os.File) io.Writer {
	if f == nil {
		return io.Discard
	}
	return f
}

func rotate(path string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() < logRotateBytes {
		return
	}
	old := path + ".1"
	_ = os.Remove(old)
	_ = os.Rename(path, old)
}

// RotateLogs is exposed for tests and for an explicit user action if needed.
func RotateLogs(p Paths) {
	rotate(p.LogFile)
	rotate(p.ErrorLogFile)
}

// LogPathInfo is used by diagnostics.
func LogPathInfo(p Paths) map[string]string {
	return map[string]string{
		"appLog":    p.LogFile,
		"errorLog":  p.ErrorLogFile,
		"configDir": p.ConfigDir,
		"stateDir":  p.StateDir,
		"backupDir": p.BackupDir,
		"lockFile":  p.LockFile,
		"appConfig": filepath.Base(p.StoreFile),
	}
}
