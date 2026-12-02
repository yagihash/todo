package todo

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"strings"
)

// The codes of the problems Check finds.
const (
	ProblemNotJSON       = "not-json"       // the file does not parse as JSON of the expected shape
	ProblemInvalidFormat = "invalid-format" // valid JSON, but not a list of tasks or a todo object
	ProblemUnreadable    = "unreadable"     // the file cannot be read
	ProblemBadID         = "bad-id"         // a task ID is not positive or is above MaxID
	ProblemDuplicateID   = "duplicate-id"   // an ID is used twice (in tasks, archive and trash together)
	ProblemInvalidTask   = "invalid-task"   // a task breaks a rule (tags, priority, note)
	ProblemNextID        = "next-id"        // next_id is not greater than the largest ID
	ProblemNextIDRange   = "next-id-range"  // next_id is above the limit
	ProblemMode          = "mode"           // the file is accessible by others (mode wider than 0600)
	ProblemLockFile      = "lock-file"      // the lock file is not a regular file
	ProblemBackups       = "stale-backups"  // more backups than MaxBackups
)

// Problem is one finding of Check.
type Problem struct {
	// Code is a short, stable name of the kind of problem (Problem* constants).
	Code string
	// Safe is a one-line message that is safe to print: it holds no text
	// taken from the file, only fixed words and numbers.
	Safe string
	// Fixable tells that Fix repairs the problem.
	Fixable bool
}

// diagnosis is what Check learns about a file.
type diagnosis struct {
	problems []Problem
	fd       fileData // the parsed file, when parsed
	parsed   bool
	current  bool // the file is in the current format (an object)
	maxID    int  // the largest valid ID
	idsOK    bool // every ID is in 1..MaxID, so next_id can be repaired
	backups  []BackupFile
}

func (d *diagnosis) add(code string, fixable bool, format string, args ...any) {
	d.problems = append(d.problems, Problem{Code: code, Safe: fmt.Sprintf(format, args...), Fixable: fixable})
}

// Check examines the save file at path and returns its problems. Unlike
// Load it does not stop at the first one. A healthy or missing file has
// none. Check only reads: it takes no lock and creates nothing. It returns an
// error only when path cannot be resolved (a loop of links).
func Check(path string) ([]Problem, error) {
	target, err := resolveLink(path)
	if err != nil {
		return nil, fmt.Errorf("check %s: %w", path, err)
	}
	return diagnose(target).problems, nil
}

func diagnose(target string) *diagnosis {
	d := &diagnosis{}
	fi, err := os.Stat(target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// A missing file is healthy; there is nothing more to check of it.
	case err != nil:
		d.add(ProblemUnreadable, false, "the file cannot be examined")
	default:
		d.checkFile(target, fi)
	}
	d.checkLock(target)
	d.backups, _ = listBackups(target)
	if n := len(d.backups) - MaxBackups; n > 0 {
		d.add(ProblemBackups, true, "%d backups beyond the %d kept", n, MaxBackups)
	}
	return d
}

func (d *diagnosis) checkFile(target string, fi fs.FileInfo) {
	if runtime.GOOS != "windows" && fi.Mode().Perm()&^0o600 != 0 {
		d.add(ProblemMode, true, "the file mode is %04o, which allows more than 0600", fi.Mode().Perm())
	}
	data, err := os.ReadFile(target)
	if err != nil {
		d.add(ProblemUnreadable, false, "the file cannot be read")
		return
	}
	fd, current, err := parseFile("", data)
	if err != nil {
		if errors.Is(err, ErrInvalidFile) {
			d.add(ProblemInvalidFormat, false, "the file is neither a list of tasks nor an object with next_id and tasks")
		} else {
			d.add(ProblemNotJSON, false, "the file does not parse as a todo file")
		}
		return
	}
	d.fd, d.parsed, d.current = fd, true, current
	trashed := make([]Task, len(fd.Trash))
	for i, t := range fd.Trash {
		trashed[i] = t.Task
	}
	d.checkIDs([][]Task{fd.Tasks, fd.Archived, trashed})
	if current {
		d.checkNextID()
	}
}

// checkIDs looks for bad and duplicate IDs and for the other task rules.
func (d *diagnosis) checkIDs(sections [][]Task) {
	d.idsOK = true
	seen := map[int]bool{}
	var dups []int
	bad, invalid := 0, false
	for _, tasks := range sections {
		// Check the other rules on a copy with unique IDs, so that the
		// ID problems above do not hide them.
		c := slices.Clone(tasks)
		for i, t := range tasks {
			c[i].ID = i + 1
			switch {
			case t.ID <= 0 || t.ID > MaxID:
				bad++
				d.idsOK = false
				continue
			case seen[t.ID]:
				if !slices.Contains(dups, t.ID) {
					dups = append(dups, t.ID)
				}
			}
			seen[t.ID] = true
			d.maxID = max(d.maxID, t.ID)
		}
		if _, err := checkTasks("", "", c); err != nil {
			invalid = true
		}
	}
	if bad > 0 {
		d.add(ProblemBadID, false, "%d tasks have an ID that is not between 1 and %d", bad, MaxID)
	}
	if len(dups) > 0 {
		slices.Sort(dups)
		shown := dups[:min(len(dups), 5)]
		parts := make([]string, len(shown))
		for i, id := range shown {
			parts[i] = fmt.Sprint(id)
		}
		more := ""
		if len(dups) > len(shown) {
			more = ", ..."
		}
		d.add(ProblemDuplicateID, false, "%d IDs are used more than once: %s%s", len(dups), strings.Join(parts, ", "), more)
	}
	if invalid {
		d.add(ProblemInvalidTask, false, "a task breaks a rule (tags, priority or note)")
	}
}

func (d *diagnosis) checkNextID() {
	n := d.fd.NextID
	switch {
	case n > MaxID+1:
		d.add(ProblemNextIDRange, false, "next_id %d is above the limit %d", n, MaxID+1)
	case n <= d.maxID:
		d.add(ProblemNextID, d.idsOK, "next_id %d is not greater than the largest ID %d", n, d.maxID)
	}
}

func (d *diagnosis) checkLock(target string) {
	fi, err := os.Stat(target + ".lock")
	if err == nil && !fi.Mode().IsRegular() {
		d.add(ProblemLockFile, false, "the lock file is not a regular file")
	}
}

// Fix repairs the fixable problems of the save file at path and returns the
// ones it repaired: it raises next_id above the largest ID, narrows the mode
// to at most 0600 and removes the backups beyond MaxBackups. It takes the lock that
// Update takes and writes with the same atomic save. A file it cannot parse is
// not touched, and neither is a missing one. Problems that are not fixable are
// left alone; use Check to see them. When the lock cannot be taken (also when
// the lock file is not a regular file), Fix returns that error and changes
// nothing.
func Fix(path string) ([]Problem, error) {
	target, err := resolveLink(path)
	if err != nil {
		return nil, fmt.Errorf("fix %s: %w", path, err)
	}
	// Check before the lock, which creates the directory and the lock file.
	if p, err := Check(path); err != nil || !slices.ContainsFunc(p, func(p Problem) bool { return p.Fixable }) {
		return nil, err
	}
	unlock, err := lockFile(path, target)
	if err != nil {
		return nil, err
	}
	defer unlock()

	d := diagnose(target) // again, under the lock
	var fixed []Problem
	var errs []error
	for _, p := range d.problems {
		if !p.Fixable {
			continue
		}
		var err error
		switch p.Code {
		case ProblemNextID:
			err = d.fixNextID(path, target)
		case ProblemMode:
			err = d.fixMode(target)
		case ProblemBackups:
			for _, b := range d.backups[MaxBackups:] {
				if rerr := os.Remove(b.Path); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
					err = rerr
				}
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("fix %s: %s: %w", path, p.Code, err))
			continue
		}
		fixed = append(fixed, p)
	}
	return fixed, errors.Join(errs...)
}

// fixMode only takes permissions away: it keeps the owner bits that are set
// (perm & 0600) and removes all the others, so a mode of 0400 stays 0400.
func (d *diagnosis) fixMode(target string) error {
	fi, err := os.Stat(target)
	if err != nil {
		return err
	}
	return os.Chmod(target, fi.Mode().Perm()&0o600)
}

// fixNextID rewrites the file with next_id above the largest ID, in the format
// Save writes. The tasks are kept as they are, also when they have other
// problems.
func (d *diagnosis) fixNextID(path, target string) error {
	fd := d.fd
	fd.NextID = d.maxID + 1
	if fd.Tasks == nil {
		fd.Tasks = []Task{}
	}
	data, err := json.MarshalIndent(fd, "", "  ")
	if err != nil {
		return fmt.Errorf("encode for %s: %w", path, err)
	}
	return writeAtomic(path, target, append(data, '\n'), 0o600, ".todos-*.tmp")
}
