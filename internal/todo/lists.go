package todo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultListName is the name of the default list, the one in the default
// save file. It is reserved: no named list can have it.
const DefaultListName = "default"

// MaxListName is the longest name of a list, in characters.
const MaxListName = 32

// listsDir is the directory next to the default save file that holds the
// named lists.
const listsDir = "lists"

// ErrInvalidListName is wrapped by the errors for a name that is not allowed
// for a list.
var ErrInvalidListName = errors.New("invalid list name")

// ErrListExists is wrapped by the error RenameList returns when the new name
// is already in use.
var ErrListExists = errors.New("list already exists")

// CheckListName reports whether name can be the name of a named list: 1 to
// MaxListName characters out of lowercase ASCII letters, digits and hyphens,
// not starting with a hyphen, and not DefaultListName. The error wraps
// ErrInvalidListName.
func CheckListName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("%w: name is empty", ErrInvalidListName)
	case len(name) > MaxListName:
		return fmt.Errorf("%w: %d characters, at most %d", ErrInvalidListName, len(name), MaxListName)
	case name[0] == '-':
		return fmt.Errorf("%w: %q starts with a hyphen", ErrInvalidListName, name)
	case name == DefaultListName:
		return fmt.Errorf("%w: %q is reserved for the default list", ErrInvalidListName, name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return fmt.Errorf("%w: %q may hold only a-z, 0-9 and -", ErrInvalidListName, name)
		}
	}
	return nil
}

// ListPath returns the path of the file of the named list, next to the
// default save file defaultPath: <dir of defaultPath>/lists/NAME.json. The
// name must pass CheckListName. The file is not touched.
func ListPath(defaultPath, name string) (string, error) {
	if err := CheckListName(name); err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(defaultPath), listsDir, name+".json"), nil
}

// ListInfo describes one list for Lists.
type ListInfo struct {
	Name string // DefaultListName or the name of a named list
	Path string // the file of the list
	Open int    // the number of tasks that are not done
}

// Lists returns the default list first, then the named lists next to
// defaultPath sorted by name, each with its number of open tasks (tasks that
// are not done; the archive and the trash are not counted). Files in the lists
// directory that are not *.json or whose name is not valid are ignored, as are
// directories. A missing lists directory gives just the default list, and a
// missing file counts 0. A file that cannot be loaded is an error.
func Lists(defaultPath string) ([]ListInfo, error) {
	infos := []ListInfo{{Name: DefaultListName, Path: defaultPath}}
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(defaultPath), listsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("list the lists: %w", err)
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || CheckListName(name) != nil || e.IsDir() {
			continue
		}
		p, _ := ListPath(defaultPath, name)
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			continue
		}
		infos = append(infos, ListInfo{Name: name, Path: p})
	}
	sort.Slice(infos[1:], func(i, j int) bool { return infos[1+i].Name < infos[1+j].Name })
	for i := range infos {
		l, err := Load(infos[i].Path)
		if err != nil {
			return nil, err
		}
		for _, t := range l.Tasks() {
			if !t.Done {
				infos[i].Open++
			}
		}
	}
	return infos, nil
}

// RenameList renames the named list from to to, next to defaultPath. Neither
// can be DefaultListName. It takes the lock of both lists, as Update does
// (for a symbolic link, the lock of the file it points to), and keeps them
// until it is done. The lock files are left in place: removing one while
// another process waits on it would let two processes hold "the" lock. A
// missing list is an error wrapping fs.ErrNotExist; a to that is in use is an
// error wrapping ErrListExists and nothing changes. The lists directory is
// not created.
func RenameList(defaultPath, from, to string) error {
	src, err := ListPath(defaultPath, from)
	if err != nil {
		return err
	}
	dst, err := ListPath(defaultPath, to)
	if err != nil {
		return err
	}
	if err := checkListExists(src, from); err != nil {
		return err
	}
	srcTarget, err := resolveLink(src)
	if err != nil {
		return fmt.Errorf("lock %s: %w", src, err)
	}
	dstTarget, err := resolveLink(dst)
	if err != nil {
		return fmt.Errorf("lock %s: %w", dst, err)
	}
	// Lock in a fixed order, so two renames in opposite directions do not
	// wait on each other. One lock when both names end at the same file.
	type lock struct{ path, target string }
	locks := []lock{{src, srcTarget}, {dst, dstTarget}}
	if dstTarget < srcTarget {
		locks[0], locks[1] = locks[1], locks[0]
	}
	for i, l := range locks {
		if i == 1 && l.target == locks[0].target {
			break
		}
		unlock, err := lockFile(l.path, l.target)
		if err != nil {
			return err
		}
		defer unlock()
	}
	if err := checkListExists(src, from); err != nil {
		return err
	}
	// A hard link fails when dst exists, so a list is never overwritten, even
	// if another process creates it right now.
	if err := os.Link(src, dst); err != nil {
		if _, serr := os.Lstat(dst); serr == nil {
			return fmt.Errorf("rename list %q to %q: %w", from, to, ErrListExists)
		}
		return fmt.Errorf("rename list %q to %q: %w", from, to, err)
	}
	if err := os.Remove(src); err != nil {
		os.Remove(dst)
		return fmt.Errorf("rename list %q to %q: %w", from, to, err)
	}
	return nil
}

// DeleteList deletes the named list next to defaultPath. It cannot be
// DefaultListName. It takes the lock of the list, as Update does (for a
// symbolic link, the lock of the file it points to), and leaves the lock file
// in place, as another process may wait on it. A missing list is an error
// wrapping fs.ErrNotExist.
func DeleteList(defaultPath, name string) error {
	p, err := ListPath(defaultPath, name)
	if err != nil {
		return err
	}
	if err := checkListExists(p, name); err != nil {
		return err
	}
	target, err := resolveLink(p)
	if err != nil {
		return fmt.Errorf("lock %s: %w", p, err)
	}
	unlock, err := lockFile(p, target)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.Remove(p); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("list %q: %w", name, fs.ErrNotExist)
		}
		return fmt.Errorf("delete list %q: %w", name, err)
	}
	return nil
}

// checkListExists returns an error wrapping fs.ErrNotExist when path is
// missing.
func checkListExists(path, name string) error {
	if _, err := os.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("list %q: %w", name, fs.ErrNotExist)
		}
		return fmt.Errorf("list %q: %w", name, err)
	}
	return nil
}
