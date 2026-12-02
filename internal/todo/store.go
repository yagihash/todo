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
	"sort"
	"unicode/utf8"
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
// "next_id" and "tasks", task IDs are not positive and unique, or next_id is
// not greater than every task ID, or a task has an invalid or duplicated tag
// or more than MaxTags tags, or a task has a priority that is not high, normal or low.
var ErrInvalidFile = errors.New("invalid todo file")

// fileData is the file format: the counter and the tasks.
type fileData struct {
	NextID   int    `json:"next_id"`
	Tasks    []Task `json:"tasks"`
	Archived []Task `json:"archived,omitempty"`
	// Trash holds the removed tasks with their removal time; a file without
	// it has an empty trash.
	Trash []TrashedTask `json:"trash,omitempty"`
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
// The object may also hold an optional "archived" array of tasks (and a
// "trash"). Archived task IDs follow the same rules as the others: positive,
// unique across tasks, archived and trash, and below next_id. A file without
// the array has an empty archive.
//
// The tasks are kept in the order of the file; the IDs need not increase. A
// file that is neither of the two, whose task IDs are not positive and unique,
// or whose next_id is not valid is an error (wrapping ErrInvalidFile) that
// names the file; it is never repaired. Gaps in the IDs are fine.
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
	fd, current, err := parseFile(path, data)
	if err != nil {
		return nil, err
	}
	maxID, err := checkTasks(path, "", fd.Tasks)
	if err != nil {
		return nil, err
	}
	maxArchived, err := checkTasks(path, "archived", fd.Archived)
	if err != nil {
		return nil, err
	}
	trashed := make([]Task, len(fd.Trash))
	for i, t := range fd.Trash {
		trashed[i] = t.Task
	}
	maxTrash, err := checkTasks(path, "trashed", trashed)
	if err != nil {
		return nil, err
	}
	if err := checkAcrossArchive(path, "archived", fd.Tasks, fd.Archived); err != nil {
		return nil, err
	}
	if err := checkAcrossArchive(path, "trashed", fd.Tasks, trashed); err != nil {
		return nil, err
	}
	if err := checkAcrossArchive(path, "trashed", fd.Archived, trashed); err != nil {
		return nil, err
	}
	maxID = max(maxID, maxArchived, maxTrash)
	counter := maxID
	if current {
		if counter, err = counterFor(path, fd.NextID, maxID); err != nil {
			return nil, err
		}
	}
	normalizeTasks(fd.Tasks)
	normalizeTasks(fd.Archived)
	normalizeTasks(trashed)
	for i := range fd.Trash {
		fd.Trash[i].Task = trashed[i]
	}
	if len(fd.Archived) == 0 {
		fd.Archived = nil
	}
	if len(fd.Trash) == 0 {
		fd.Trash = nil
	}
	l := &List{tasks: fd.Tasks, archived: fd.Archived, trash: fd.Trash, nextID: counter}
	l.expire()
	return l, nil
}

// normalizeTasks applies the loading rules that are not errors: normal
// priority is kept as none, tags are sorted and an empty list is none.
func normalizeTasks(tasks []Task) {
	for i := range tasks {
		if tasks[i].Priority == PriorityNormal {
			tasks[i].Priority = ""
		}
		if len(tasks[i].Tags) == 0 {
			tasks[i].Tags = nil
		} else {
			sort.Strings(tasks[i].Tags)
		}
	}
}

// checkAcrossArchive checks that no ID is in both tasks and other; what names
// other in the error ("archived" or "trashed").
func checkAcrossArchive(path, what string, tasks, archived []Task) error {
	if len(archived) == 0 {
		return nil
	}
	ids := make(map[int]bool, len(tasks))
	for _, t := range tasks {
		ids[t.ID] = true
	}
	for i, t := range archived {
		if ids[t.ID] {
			return fmt.Errorf("%s: %s task %d: duplicate ID %d (also in another list): %w", path, what, i+1, t.ID, ErrInvalidFile)
		}
	}
	return nil
}

// parseFile reads the bytes of a file into its data. current tells that the
// file is in the current format (an object); otherwise it is the old one (an
// array of tasks) and NextID is 0. Anything else is an error: not JSON is a
// parse error, other JSON wraps ErrInvalidFile.
func parseFile(path string, data []byte) (fd fileData, current bool, err error) {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	switch {
	case len(trimmed) > 0 && trimmed[0] == '[':
		if err := json.Unmarshal(data, &fd.Tasks); err != nil {
			return fileData{}, false, fmt.Errorf("parse %s: %w", path, err)
		}
		return fd, false, nil
	case len(trimmed) > 0 && trimmed[0] == '{':
		if err := json.Unmarshal(data, &fd); err != nil {
			return fileData{}, false, fmt.Errorf("parse %s: %w", path, err)
		}
		return fd, true, nil
	}
	if !json.Valid(data) {
		var v any
		return fileData{}, false, fmt.Errorf("parse %s: %w", path, json.Unmarshal(data, &v))
	}
	return fileData{}, false, fmt.Errorf("%s: the file is neither a list of tasks nor an object with next_id and tasks: %w", path, ErrInvalidFile)
}

// checkTasks checks that the task IDs are positive and unique and returns the
// largest one (0 for no tasks).
func checkTasks(path, what string, tasks []Task) (int, error) {
	maxID := 0
	noun := "task"
	if what != "" {
		noun = what + " task"
	}
	first := make(map[int]int, len(tasks)) // ID -> number of the first task with it
	for i, t := range tasks {
		if t.ID > MaxID {
			return 0, fmt.Errorf("%s: %s %d (ID %d): ID is larger than the limit %d: %w", path, noun, i+1, t.ID, MaxID, ErrInvalidFile)
		}
		if t.ID <= 0 {
			return 0, fmt.Errorf("%s: %s %d (ID %d): ID must be positive: %w", path, noun, i+1, t.ID, ErrInvalidFile)
		}
		if prev, seen := first[t.ID]; seen {
			return 0, fmt.Errorf("%s: %s %d: duplicate ID %d (same as %s %d): %w", path, noun, i+1, t.ID, noun, prev, ErrInvalidFile)
		}
		first[t.ID] = i + 1
		if err := checkFileTags(path, noun, i+1, t); err != nil {
			return 0, err
		}
		if _, err := storedPriority(t.Priority); t.Priority != "" && err != nil {
			return 0, fmt.Errorf("%s: %s %d: %w: %w", path, noun, t.ID, err, ErrInvalidFile)
		}
		if t.Repeat != "" {
			if _, _, err := parseRepeat(t.Repeat); err != nil {
				return 0, fmt.Errorf("%s: task %d: %w: %w", path, t.ID, err, ErrInvalidFile)
			}
		}
		if len(t.Note) > MaxNoteLen {
			return 0, fmt.Errorf("%s: %s %d: the note is %d bytes, at most %d: %w: %w", path, noun, t.ID, len(t.Note), MaxNoteLen, ErrNoteTooLong, ErrInvalidFile)
		}
		if !utf8.ValidString(t.Note) {
			return 0, fmt.Errorf("%s: %s %d: the note is not valid UTF-8: %w: %w", path, noun, t.ID, ErrInvalidNote, ErrInvalidFile)
		}
		maxID = max(maxID, t.ID)
	}
	return maxID, nil
}

// checkFileTags checks the tags of a task read from the file: valid, no
// duplicates, at most MaxTags. The file is never repaired.
func checkFileTags(path, noun string, n int, t Task) error {
	if len(t.Tags) > MaxTags {
		return fmt.Errorf("%s: %s %d (ID %d): %d tags, at most %d: %w", path, noun, n, t.ID, len(t.Tags), MaxTags, ErrInvalidFile)
	}
	seen := make(map[string]bool, len(t.Tags))
	for _, tag := range t.Tags {
		if err := checkTag(tag, tag); err != nil {
			return fmt.Errorf("%s: %s %d (ID %d): %w: %w", path, noun, n, t.ID, err, ErrInvalidFile)
		}
		if seen[tag] {
			return fmt.Errorf("%s: %s %d (ID %d): duplicate tag %q: %w", path, noun, n, t.ID, tag, ErrInvalidFile)
		}
		seen[tag] = true
	}
	return nil
}

// counterFor checks next_id against the largest task ID and returns the value
// of the list's counter, the last ID given out.
func counterFor(path string, nextID, maxID int) (int, error) {
	if nextID <= 0 {
		return 0, fmt.Errorf("%s: next_id %d must be a positive number: %w", path, nextID, ErrInvalidFile)
	}
	if nextID > MaxID+1 {
		return 0, fmt.Errorf("%s: next_id %d is larger than the limit %d: %w", path, nextID, MaxID+1, ErrInvalidFile)
	}
	if nextID <= maxID {
		return 0, fmt.Errorf("%s: next_id %d is not greater than the largest task ID %d: %w", path, nextID, maxID, ErrInvalidFile)
	}
	return nextID - 1, nil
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
// next_id and tasks (the tasks in the order of the list) and, when the
// archive is not empty, archived, and, when the trash is not empty, trash, so the first save of
// an old file upgrades it. It creates the directory (mode 0700) when it is
// missing, and replaces the file (mode 0600) atomically: it writes a temporary
// file in the same directory, renames it and syncs the directory (not on
// Windows). When path is a symbolic link, Save writes to the file the link
// points to and the link stays a link; a chain of links is followed to its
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
	data, err := json.MarshalIndent(fileData{NextID: l.nextID + 1, Tasks: tasks, Archived: l.archived, Trash: l.trash}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode for %s: %w", name, err)
	}
	data = append(data, '\n')

	return writeAtomic(name, target, data, 0o600, ".todos-*.tmp")
}

// writeAtomic replaces the file target with data: it writes a temporary file
// in the same directory with mode perm, syncs it, renames it over target and
// syncs the directory (not on Windows). The directory must exist. name is
// what the errors call the file; tmpPattern is the pattern of the temporary
// file's name (see os.CreateTemp).
func writeAtomic(name, target string, data []byte, perm fs.FileMode, tmpPattern string) error {
	dir := filepath.Dir(target)
	f, err := os.CreateTemp(dir, tmpPattern) // created with mode 0600
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil && perm != 0o600 {
		err = f.Chmod(perm)
	}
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
