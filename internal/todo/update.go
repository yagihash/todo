package todo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// LockTimeout is how long Update waits for the lock before it gives up with
// ErrLocked. Tests lower it.
var LockTimeout = 5 * time.Second

// lockPoll is the pause between two attempts to take the lock.
const lockPoll = 5 * time.Millisecond

// ErrLocked is wrapped by the error Update returns when it could not get the
// lock within LockTimeout.
var ErrLocked = errors.New("the file is in use by another process")

// Update reads the list from path (as Load does), calls fn with it and, when
// fn returns nil, saves the list (as Save does). The whole step holds an
// exclusive lock on a file next to the todo file (its name plus ".lock"), so
// calls from several processes or goroutines do not interleave and no update
// is lost. fn sees the list as it is in the file at that moment.
//
// If fn returns an error, nothing is saved and that error is returned. The
// lock is held by the operating system (flock) on an open file, so it is
// released when the process ends, also when it is killed. It is not taken on
// platforms without flock (Windows). When the lock is not free after
// LockTimeout, Update returns an error wrapping ErrLocked and leaves the file
// alone.
//
// Plain readers (Load) need no lock: Save replaces the file atomically.
func Update(path string, fn func(*List) error) error {
	target, err := resolveLink(path)
	if err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s for %s: %w", dir, path, err)
	}
	lockPath := target + ".lock"
	f, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	defer f.Close()

	deadline := time.Now().Add(LockTimeout)
	for {
		ok, err := tryLock(f)
		if err != nil {
			return fmt.Errorf("lock %s: %w", path, err)
		}
		if ok {
			break
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%s: %w (waited %s)", path, ErrLocked, LockTimeout)
		}
		time.Sleep(lockPoll)
	}

	l, err := Load(path)
	if err != nil {
		return err
	}
	if err := fn(l); err != nil {
		return err
	}
	return l.Save(path)
}
