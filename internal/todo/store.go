package todo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// EnvFile is the environment variable that overrides the default file path.
const EnvFile = "TODO_FILE"

// DefaultPath returns $TODO_FILE when it is set and not empty, otherwise
// todo/todos.json under os.UserConfigDir().
func DefaultPath() (string, error) {
	if p := os.Getenv(EnvFile); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the config directory: %w", err)
	}
	return filepath.Join(dir, "todo", "todos.json"), nil
}

// ErrInvalidFile is wrapped by the error Load returns when the file is valid
// JSON but breaks the rules: it is neither a list of tasks nor an object with
// "next_id" and "tasks", task IDs are not positive, unique and increasing, or
// next_id is not greater than every task ID.
var ErrInvalidFile = errors.New("invalid todo file")

// fileData is the file format: the counter and the tasks.
type fileData struct {
	NextID int    `json:"next_id"`
	Tasks  []Task `json:"tasks"`
}

// Load reads the list from the JSON file at path. A missing file is an empty
// list. A file that is not valid JSON is an error that names the file.
//
// Two formats are read. The current one is an object {"next_id": N, "tasks":
// [...]}: next_id must be a positive number greater than every task ID, and
// new tasks get IDs from it, so an ID that was given out once is not given
// again, also after the task was removed and across runs. The old one is a
// plain JSON array of tasks, for which new tasks get IDs after the largest one
// in the file; Save upgrades it to the current format.
//
// A file that is neither of the two, whose task IDs are not positive, unique
// and in increasing order, or whose next_id is not valid is an error (wrapping
// ErrInvalidFile) that names the file; it is never repaired. Gaps in the IDs
// are fine.
func Load(path string) (*List, error) {
	target, err := resolveLink(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return load(path, target)
}

// load is Load for a path that is already resolved: it reads target, and
// names path (the one the user gave) in the errors.
func load(path, target string) (*List, error) {
	data, err := os.ReadFile(target)
	if errors.Is(err, fs.ErrNotExist) {
		return &List{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var fd fileData
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	switch {
	case len(trimmed) > 0 && trimmed[0] == '[':
		if err := json.Unmarshal(data, &fd.Tasks); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	case len(trimmed) > 0 && trimmed[0] == '{':
		if err := json.Unmarshal(data, &fd); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	default:
		if !json.Valid(data) {
			var v any
			return nil, fmt.Errorf("parse %s: %w", path, json.Unmarshal(data, &v))
		}
		return nil, fmt.Errorf("%s: the file is neither a list of tasks nor an object with next_id and tasks: %w", path, ErrInvalidFile)
	}
	tasks := fd.Tasks
	l := &List{tasks: tasks}
	first := make(map[int]int, len(tasks)) // ID -> position of the first task with it
	for i, t := range tasks {
		prev, seen := first[t.ID]
		switch {
		case t.ID <= 0:
			return nil, fmt.Errorf("%s: task %d (ID %d): ID must be positive: %w", path, i+1, t.ID, ErrInvalidFile)
		case seen && prev == i:
			return nil, fmt.Errorf("%s: task %d: duplicate ID %d (same as task %d): %w", path, i+1, t.ID, prev, ErrInvalidFile)
		case seen:
			return nil, fmt.Errorf("%s: task %d: duplicate ID %d (same as task %d) and out of order (not greater than the previous ID %d): %w", path, i+1, t.ID, prev, tasks[i-1].ID, ErrInvalidFile)
		case i > 0 && t.ID < tasks[i-1].ID:
			return nil, fmt.Errorf("%s: task %d: ID %d is not greater than the previous ID %d: %w", path, i+1, t.ID, tasks[i-1].ID, ErrInvalidFile)
		}
		first[t.ID] = i + 1
		l.nextID = t.ID
	}
	if trimmed[0] == '{' {
		if fd.NextID <= 0 {
			return nil, fmt.Errorf("%s: next_id %d must be a positive number: %w", path, fd.NextID, ErrInvalidFile)
		}
		if fd.NextID <= l.nextID {
			return nil, fmt.Errorf("%s: next_id %d is not greater than the largest task ID %d: %w", path, fd.NextID, l.nextID, ErrInvalidFile)
		}
		l.nextID = fd.NextID - 1
	}
	return l, nil
}

// maxLinks is how many symbolic links resolveLink follows before it gives up.
const maxLinks = 255

// resolveLink follows the symbolic links at path, one after the other, to the
// end of the chain and returns the path the chain ends at. The end may be a
// missing file (a dangling link); filepath.EvalSymlinks fails on that, so the
// links are followed with os.Lstat and os.Readlink. A loop of links is an
// error.
func resolveLink(path string) (string, error) {
	cur := path
	for i := 0; i < maxLinks; i++ {
		fi, err := os.Lstat(cur)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			// Missing or not a link: this is the end. Other errors show up
			// when the file is written.
			return cur, nil
		}
		next, err := os.Readlink(cur)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(next) {
			next = filepath.Join(filepath.Dir(cur), next)
		}
		cur = next
	}
	return "", errors.New("too many levels of symbolic links")
}

// Save writes the list to path as JSON in the current format, an object with
// next_id and tasks, so the first save of an old file upgrades it. It creates the directory (mode 0700)
// when it is missing, and replaces the file (mode 0600) atomically: it writes
// a temporary file in the same directory, renames it and syncs the directory
// (not on Windows). When path is a symbolic link, Save writes to the file the
// link points to and the link stays a link; a chain of links is followed to its
// end, a link whose target is missing gets the target created (with its
// directory), and a loop of links is an error. Errors name path and, when it
// differs, the target (path (-> target)).
//
// If the error says the file was written but the directory could not be
// synced, the rename succeeded and the new file is in place; only its
// durability across a crash is not guaranteed.
func (l *List) Save(path string) error {
	target, err := resolveLink(path)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return l.save(path, target)
}

// save is Save for a path that is already resolved: it writes target, and
// names path (the one the user gave) in the errors.
func (l *List) save(path, target string) error {
	name := path
	if target != path {
		name = fmt.Sprintf("%s (-> %s)", path, target)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s for %s: %w", dir, name, err)
	}
	tasks := l.tasks
	if tasks == nil {
		tasks = []Task{}
	}
	data, err := json.MarshalIndent(fileData{NextID: l.nextID + 1, Tasks: tasks}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode for %s: %w", name, err)
	}
	data = append(data, '\n')

	f, err := os.CreateTemp(dir, ".todos-*.tmp") // created with mode 0600
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, target)
	}
	if err != nil {
		os.Remove(tmp)
		return fmt.Errorf("write %s: %w", name, err)
	}
	if runtime.GOOS != "windows" {
		if err := syncDirFunc(dir); err != nil {
			return fmt.Errorf("write %s: the file was written, but the directory %s could not be synced: %w", name, dir, err)
		}
	}
	return nil
}

// syncDirFunc is syncDir; tests replace it to make the sync fail.
// Because it is a package variable, tests in this package that call Save
// must not use t.Parallel().
var syncDirFunc = syncDir

// syncDir flushes the directory so that a rename in it survives a crash.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
