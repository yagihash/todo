package todo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// MaxBackups is how many backups of a file Backup keeps.
const MaxBackups = 10

// ErrBackupExists is wrapped by the error Backup returns when a backup with
// the same name (the same second) already exists.
var ErrBackupExists = errors.New("a backup for this second already exists")

const (
	backupTimeLayout = "20060102-150405"
	backupSuffix     = ".bak"
)

// BackupFile is a backup of the save file.
type BackupFile struct {
	Path string    // the path of the backup
	Time time.Time // the time in its name, in UTC
}

// Backup copies the file at path to <file>.YYYYMMDD-HHMMSS.bak in the same
// directory, with now in UTC in the name (so that the names sort in time
// order across a daylight saving change) and the mode of the original, and
// returns the path of the backup. When path is a symbolic link, the file
// it points to is copied and the backup is put next to that file, as Save
// writes there.
//
// Two backups in the same second do not overwrite each other: the second
// returns an error wrapping ErrBackupExists and leaves the first alone. A
// missing file is an error wrapping fs.ErrNotExist.
//
// After the copy, Backup removes the oldest backups (by the time in the name)
// beyond MaxBackups, but never the one it just wrote, also when the clock went
// back and its name is older than the others. Only files whose name matches the pattern exactly are
// counted or removed. A failure to remove an old backup is returned as an
// error, but the new backup is then already written and its path is returned
// too. Backup takes the same lock as Update.
func Backup(path string, now time.Time) (string, error) {
	target, err := resolveLink(path)
	if err != nil {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	// Check before the lock, which creates the directory and the lock file.
	if _, err := os.Stat(target); err != nil {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	unlock, err := lockFile(path, target)
	if err != nil {
		return "", err
	}
	defer unlock()
	return backupLocked(path, target, now)
}

// backupLocked is Backup for a caller that already holds the lock on target.
func backupLocked(path, target string, now time.Time) (string, error) {
	data, err := os.ReadFile(target)
	if err != nil {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	fi, err := os.Stat(target)
	if err != nil {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	dest := target + "." + now.UTC().Format(backupTimeLayout) + backupSuffix
	if _, err := os.Lstat(dest); err == nil {
		return "", fmt.Errorf("back up %s: %s: %w", path, dest, ErrBackupExists)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("back up %s: %w", path, err)
	}
	if err := writeAtomic(dest, dest, data, fi.Mode().Perm(), ".todos-backup-*.tmp"); err != nil {
		return "", err
	}
	backups, err := listBackups(target)
	if err != nil {
		return dest, fmt.Errorf("back up %s: %w", path, err)
	}
	// Keep dest and the newest others, MaxBackups in all.
	others := slices.DeleteFunc(backups, func(b BackupFile) bool { return b.Path == dest })
	for _, b := range others[min(MaxBackups-1, len(others)):] {
		if err := os.Remove(b.Path); err != nil {
			return dest, fmt.Errorf("back up %s: remove the old backup: %w", path, err)
		}
	}
	return dest, nil
}

// Backups lists the backups of the file at path (as Backup names them),
// newest first. A missing directory or no backups is an empty list. Files
// whose names do not match the pattern exactly are not listed.
func Backups(path string) ([]BackupFile, error) {
	target, err := resolveLink(path)
	if err != nil {
		return nil, fmt.Errorf("list backups of %s: %w", path, err)
	}
	list, err := listBackups(target)
	if err != nil {
		return nil, fmt.Errorf("list backups of %s: %w", path, err)
	}
	return list, nil
}

func listBackups(target string) ([]BackupFile, error) {
	dir, base := filepath.Split(target)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []BackupFile
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		stamp, ok := strings.CutPrefix(e.Name(), base+".")
		if !ok {
			continue
		}
		stamp, ok = strings.CutSuffix(stamp, backupSuffix)
		if !ok || len(stamp) != len(backupTimeLayout) {
			continue
		}
		t, err := time.ParseInLocation(backupTimeLayout, stamp, time.UTC)
		if err != nil {
			continue
		}
		list = append(list, BackupFile{Path: filepath.Join(dir, e.Name()), Time: t})
	}
	// The names are in UTC, so they sort like the times.
	sort.Slice(list, func(i, j int) bool { return list[i].Path > list[j].Path })
	return list, nil
}

// RestoreBackup replaces the file at path with the backup. The backup must
// load with Load (a missing or broken backup returns that error and changes
// nothing). The file is replaced atomically (mode 0600, as Save does) under
// the lock that Update takes, so it does not race with commands; the backup
// itself is not changed. A link at path is followed, as Save does.
func RestoreBackup(path, backup string) error {
	data, err := os.ReadFile(backup)
	if err != nil {
		return fmt.Errorf("restore %s: %w", backup, err)
	}
	if _, err := Load(backup); err != nil {
		return fmt.Errorf("restore %s: %w", backup, err)
	}
	target, err := resolveLink(path)
	if err != nil {
		return fmt.Errorf("restore %s: %w", path, err)
	}
	unlock, err := lockFile(path, target)
	if err != nil {
		return err
	}
	defer unlock()
	name := path
	if target != path {
		name = fmt.Sprintf("%s (-> %s)", path, target)
	}
	return writeAtomic(name, target, data, 0o600, ".todos-*.tmp")
}
