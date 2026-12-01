package todo

import (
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
		return "", fmt.Errorf("todo: find the config directory: %w", err)
	}
	return filepath.Join(dir, "todo", "todos.json"), nil
}

// ErrInvalidFile is wrapped by the error Load returns when the file is valid
// JSON but its tasks break the rules: IDs are positive, unique and increasing.
var ErrInvalidFile = errors.New("invalid todo file")

// Load reads the list from the JSON file at path. A missing file is an empty
// list. A file that is not valid JSON is an error that names the file. A file
// whose task IDs are not positive, unique and in increasing order is an error
// (wrapping ErrInvalidFile) that names the file and the task; it is never
// repaired. Gaps in the IDs are fine. New tasks get IDs after the largest one
// in the file.
func Load(path string) (*List, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &List{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("todo: read %s: %w", path, err)
	}
	var tasks []Task
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, fmt.Errorf("todo: parse %s: %w", path, err)
	}
	l := &List{tasks: tasks}
	first := make(map[int]int, len(tasks)) // ID -> position of the first task with it
	for i, t := range tasks {
		prev, seen := first[t.ID]
		switch {
		case t.ID <= 0:
			return nil, fmt.Errorf("todo: %s: task %d (ID %d): ID must be positive: %w", path, i+1, t.ID, ErrInvalidFile)
		case seen && prev == i:
			return nil, fmt.Errorf("todo: %s: task %d: duplicate ID %d (same as task %d): %w", path, i+1, t.ID, prev, ErrInvalidFile)
		case seen:
			return nil, fmt.Errorf("todo: %s: task %d: duplicate ID %d (same as task %d) and out of order (not greater than the previous ID %d): %w", path, i+1, t.ID, prev, tasks[i-1].ID, ErrInvalidFile)
		case i > 0 && t.ID < tasks[i-1].ID:
			return nil, fmt.Errorf("todo: %s: task %d: ID %d is not greater than the previous ID %d: %w", path, i+1, t.ID, tasks[i-1].ID, ErrInvalidFile)
		}
		first[t.ID] = i + 1
		l.nextID = t.ID
	}
	return l, nil
}

// Save writes the list to path as JSON. It creates the directory (mode 0700)
// when it is missing, and replaces the file (mode 0600) atomically: it writes
// a temporary file in the same directory, renames it and syncs the directory
// (not on Windows). When path is a symbolic link, Save writes to the file the
// link points to and the link stays a link.
func (l *List) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("todo: create %s: %w", dir, err)
	}
	// A missing path (or a dangling link) is not resolved: it is written as is.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
		dir = filepath.Dir(path)
	}
	tasks := l.tasks
	if tasks == nil {
		tasks = []Task{}
	}
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return fmt.Errorf("todo: encode: %w", err)
	}
	data = append(data, '\n')

	f, err := os.CreateTemp(dir, ".todos-*.tmp") // created with mode 0600
	if err != nil {
		return fmt.Errorf("todo: write %s: %w", path, err)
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
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return fmt.Errorf("todo: write %s: %w", path, err)
	}
	if runtime.GOOS != "windows" {
		if err := syncDir(dir); err != nil {
			return fmt.Errorf("todo: sync %s: %w", dir, err)
		}
	}
	return nil
}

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
