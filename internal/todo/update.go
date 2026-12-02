package todo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// LockTimeout is how long Update waits for the lock before it gives up with
// ErrLocked. Tests lower it.
var LockTimeout = 5 * time.Second

// afterLock is called, when not nil, right after Update took the lock. Tests
// use it to change things at that point.
var afterLock func()

// AutoBackup, when true, makes Update back up the existing file (as Backup
// does, but under the lock Update already holds) just before it saves a change.
// No backup is made when fn fails or the file does not exist yet. If the
// backup fails, nothing is saved and Update returns the error. When a backup
// for the same second already exists (ErrBackupExists), that one is kept as it
// is and Update goes on without a new one, so a second update within the same
// second is not backed up. The library does not read the environment: the
// command sets this.
var AutoBackup bool

// backupClock is the clock of AutoBackup. Tests replace it.
var backupClock = time.Now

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
// The link at path is resolved once: the lock, the load and the save all use
// the same file, even if the link is changed while Update runs. The lock file
// follows the resolved path: it is <resolved path>.lock, next to the target of
// a link, not next to the link.
//
// Update creates the directory and the lock file (<path>.lock) even when it
// then times out or fn fails, so the lock file stays next to the todo file.
// That is expected: the file is empty and harmless, and can be removed when no
// todo is running.
//
// Plain readers (Load) need no lock: Save replaces the file atomically.
func Update(path string, fn func(*List) error) error {
	target, err := resolveLink(path)
	if err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	unlock, err := lockFile(path, target)
	if err != nil {
		return err
	}
	defer unlock()
	if afterLock != nil {
		afterLock()
	}

	l, err := load(path, target)
	if err != nil {
		return err
	}
	var before []byte
	record := History
	if record {
		if before, err = readRaw(target); err != nil {
			warnHistory(err)
			record = false
		}
	}
	if err := fn(l); err != nil {
		return err
	}
	if AutoBackup {
		if _, err := os.Stat(target); err == nil {
			if _, err := backupLocked(path, target, backupClock()); err != nil && !errors.Is(err, ErrBackupExists) {
				return fmt.Errorf("autobackup: %w", err)
			}
		}
	}
	if err := l.save(path, target); err != nil {
		return err
	}
	if record {
		after, err := readRaw(target)
		if err == nil {
			err = recordHistory(target, before, after)
		}
		warnHistory(err)
	}
	return nil
}

func warnHistory(err error) {
	if err != nil && HistoryWarn != nil {
		HistoryWarn(fmt.Errorf("history: %w", err))
	}
}

// queues holds, for each lock file in use by this process, a one-slot channel
// that goroutines take before they poll the file lock. Go wakes the waiters of
// a channel in order, so goroutines of this process get the lock first come,
// first served. Without it, a goroutine that updates in a tight loop takes the
// lock again right after it released it, and the others, which only look every
// lockPoll, can starve until LockTimeout.
var queues = struct {
	sync.Mutex
	m map[string]*queue
}{m: map[string]*queue{}}

type queue struct {
	slot chan struct{}
	refs int
}

// enter waits for its turn in the queue of name, until deadline. It returns
// the function that gives the turn up, or false on timeout.
func enter(name string, deadline time.Time) (func(), bool) {
	queues.Lock()
	q := queues.m[name]
	if q == nil {
		q = &queue{slot: make(chan struct{}, 1)}
		queues.m[name] = q
	}
	q.refs++
	queues.Unlock()
	leave := func() {
		queues.Lock()
		if q.refs--; q.refs == 0 {
			delete(queues.m, name)
		}
		queues.Unlock()
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case q.slot <- struct{}{}:
		return func() { <-q.slot; leave() }, true
	case <-timer.C:
		leave()
		return nil, false
	}
}

// lockFile creates the directory of target and takes the exclusive lock on
// <target>.lock, waiting up to LockTimeout. It returns the function that
// releases the lock. path is the name the errors use.
func lockFile(path, target string) (func(), error) {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create %s for %s: %w", dir, path, err)
	}
	deadline := time.Now().Add(LockTimeout)
	done, ok := enter(target+".lock", deadline)
	if !ok {
		return nil, fmt.Errorf("%s: %w (waited %s)", path, ErrLocked, LockTimeout)
	}
	f, err := os.OpenFile(target+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		done()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	for {
		ok, err := tryLock(f)
		if err != nil {
			f.Close()
			done()
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
		if ok {
			return func() { f.Close(); done() }, nil
		}
		if !time.Now().Before(deadline) {
			f.Close()
			done()
			return nil, fmt.Errorf("%s: %w (waited %s)", path, ErrLocked, LockTimeout)
		}
		time.Sleep(lockPoll)
	}
}
