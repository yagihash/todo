//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package todo

import "os"

// tryLock does nothing on this platform: the lock is always taken.
func tryLock(f *os.File) (bool, error) { return true, nil }
