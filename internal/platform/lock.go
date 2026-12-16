package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ErrAlreadyRunning is returned when another GUI instance holds the lock.
var ErrAlreadyRunning = errors.New("another SOLAKAKA SM809 Pro Control instance is already running")

// InstanceLock is an advisory exclusive lock. It prevents two GUI processes
// from writing the same profile store and device simultaneously.
type InstanceLock struct {
	file *os.File
}

// AcquireInstanceLock takes a non-blocking exclusive lock on path. The lock is
// released automatically if the process exits or crashes.
func AcquireInstanceLock(path string) (*InstanceLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("cannot lock %s: %w", path, err)
	}
	return &InstanceLock{file: f}, nil
}

// Release drops the lock and closes the file.
func (l *InstanceLock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	err := l.file.Close()
	l.file = nil
	return err
}
