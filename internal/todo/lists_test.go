package todo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckListName(t *testing.T) {
	for _, n := range []string{"", "Work", "..", "a/b", strings.Repeat("a", 33), "default", "-a", "a b", "é", "a.b"} {
		if err := CheckListName(n); !errors.Is(err, ErrInvalidListName) {
			t.Errorf("CheckListName(%q) = %v, want ErrInvalidListName", n, err)
		}
	}
	for _, n := range []string{"a", "work", "w-1", "0", strings.Repeat("a", 32), "a-", "defaults"} {
		if err := CheckListName(n); err != nil {
			t.Errorf("CheckListName(%q) = %v", n, err)
		}
	}
}

func TestListPath(t *testing.T) {
	got, err := ListPath(filepath.Join("x", "todos.json"), "work")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("x", "lists", "work.json"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := ListPath("x/todos.json", "A"); !errors.Is(err, ErrInvalidListName) {
		t.Errorf("err = %v", err)
	}
}

func saveTasks(t *testing.T, path string, texts ...string) {
	t.Helper()
	l := &List{}
	for i, s := range texts {
		task, err := l.Add(s)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := l.Done(task.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
}

func TestLists(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	got, err := Lists(def)
	if err != nil || len(got) != 1 || got[0].Name != "default" || got[0].Open != 0 {
		t.Fatalf("no dir: %v %v", got, err)
	}
	saveTasks(t, def, "a", "b", "c")
	for name, n := range map[string][]string{"zed": {"x"}, "alpha": {"x", "y"}} {
		p, _ := ListPath(def, name)
		saveTasks(t, p, n...)
	}
	ld := filepath.Join(filepath.Dir(def), "lists")
	for _, f := range []string{"Bad.json", "notes.txt", "x.json.bak", "default.json"} {
		if err := os.WriteFile(filepath.Join(ld, f), []byte("junk"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(ld, "dir.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err = Lists(def)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var opens []int
	for _, i := range got {
		names = append(names, i.Name)
		opens = append(opens, i.Open)
	}
	if want := []string{"default", "alpha", "zed"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if want := []int{2, 1, 0}; !reflect.DeepEqual(opens, want) {
		t.Errorf("open = %v, want %v", opens, want)
	}
}

func TestListsBadFile(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	p, _ := ListPath(def, "bad")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("42"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Lists(def); !errors.Is(err, ErrInvalidFile) {
		t.Errorf("err = %v", err)
	}
}

func TestRenameList(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	b, _ := ListPath(def, "b")
	saveTasks(t, a, "one", "two")
	saveTasks(t, b, "other")
	if err := Update(a, func(*List) error { return nil }); err != nil { // makes a.lock
		t.Fatal(err)
	}

	if err := RenameList(def, "a", "b"); !errors.Is(err, ErrListExists) {
		t.Fatalf("err = %v", err)
	}
	if l, _ := Load(b); len(l.Tasks()) != 1 {
		t.Error("b was changed")
	}
	if _, err := os.Stat(a); err != nil {
		t.Error("a lost")
	}
	if err := RenameList(def, "a", "c"); err != nil {
		t.Fatal(err)
	}
	c, _ := ListPath(def, "c")
	if l, _ := Load(c); len(l.Tasks()) != 2 {
		t.Error("c has not the tasks of a")
	}
	if _, err := os.Lstat(a); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s remains: %v", a, err)
	}
	if _, err := os.Lstat(a + ".lock"); err != nil {
		t.Errorf("lock file was removed: %v", err)
	}
	if err := RenameList(def, "a", "d"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	for _, args := range [][2]string{{"default", "x"}, {"c", "default"}, {"c", "A"}} {
		if err := RenameList(def, args[0], args[1]); !errors.Is(err, ErrInvalidListName) {
			t.Errorf("%v: %v", args, err)
		}
	}
}

func TestDeleteList(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	saveTasks(t, a, "one")
	if err := Update(a, func(*List) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := DeleteList(def, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(a); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s remains: %v", a, err)
	}
	if _, err := os.Lstat(a + ".lock"); err != nil {
		t.Errorf("lock file was removed: %v", err)
	}
	if err := DeleteList(def, "a"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	if err := DeleteList(def, "default"); !errors.Is(err, ErrInvalidListName) {
		t.Errorf("default: %v", err)
	}
}

func TestListLockTimeout(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	saveTasks(t, a, "one")
	old := LockTimeout
	LockTimeout = 50e6
	defer func() { LockTimeout = old }()
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error)
	go func() {
		done <- Update(a, func(*List) error { close(started); <-release; return nil })
	}()
	<-started
	err1 := DeleteList(def, "a")
	err2 := RenameList(def, "a", "b")
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !errors.Is(err1, ErrLocked) || !errors.Is(err2, ErrLocked) {
		t.Errorf("errors: %v, %v", err1, err2)
	}
	if _, err := os.Stat(a); err != nil {
		t.Error("a lost")
	}
}

// hammer runs Update on path from several goroutines while op runs in the
// foreground, and checks that no two Update calls ever ran at the same time.
// It returns how many updates succeeded and the number of tasks they added.
func hammer(t *testing.T, path string, op func()) (added int64) {
	t.Helper()
	var inside, bad, count atomic.Int64
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				err := Update(path, func(l *List) error {
					if inside.Add(1) != 1 {
						bad.Add(1)
					}
					defer inside.Add(-1)
					_, err := l.Add("x")
					if err == nil {
						count.Add(1)
					}
					return err
				})
				if err != nil {
					bad.Add(1)
				}
			}
		}()
	}
	op()
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Errorf("%d updates overlapped or failed", bad.Load())
	}
	return count.Load()
}

func TestRenameListKeepsUpdates(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	b, _ := ListPath(def, "b")
	saveTasks(t, a, "one")
	added := hammer(t, a, func() {
		for range 50 {
			// The update goroutines recreate a, so b may exist: then the
			// rename fails and nothing moves.
			if err := RenameList(def, "a", "b"); err == nil {
				if err := DeleteList(def, "b"); err != nil {
					t.Error(err)
				}
			} else if !errors.Is(err, ErrListExists) && !errors.Is(err, fs.ErrNotExist) {
				t.Error(err)
			}
		}
	})
	if added == 0 {
		t.Error("no update ran")
	}
	for _, p := range []string{a, b} {
		if _, err := Load(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}

func TestRenameListNoLostUpdate(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	b, _ := ListPath(def, "b")
	saveTasks(t, a, "one") // 1 task
	added := hammer(t, a, func() {
		if err := RenameList(def, "a", "b"); err != nil {
			t.Error(err)
		}
	})
	// Every update is in b (before the rename) or in a (recreated after it).
	n := 0
	for _, p := range []string{a, b} {
		l, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		n += len(l.Tasks())
	}
	if want := int(added) + 1; n != want {
		t.Errorf("%d tasks in a and b, want %d: an update was lost", n, want)
	}
}

func TestDeleteListLock(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	saveTasks(t, a, "one")
	hammer(t, a, func() {
		for range 50 {
			if err := DeleteList(def, "a"); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Error(err)
			}
		}
	})
}

func TestListSymlinkLock(t *testing.T) {
	def := filepath.Join(t.TempDir(), "todos.json")
	a, _ := ListPath(def, "a")
	real := filepath.Join(t.TempDir(), "real.json")
	saveTasks(t, real, "one")
	if err := os.MkdirAll(filepath.Dir(a), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, a); err != nil {
		t.Skip("no symlinks:", err)
	}
	old := LockTimeout
	LockTimeout = 50e6
	defer func() { LockTimeout = old }()
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error)
	go func() {
		done <- Update(real, func(*List) error { close(started); <-release; return nil })
	}()
	<-started
	err1 := DeleteList(def, "a")
	err2 := RenameList(def, "a", "b")
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !errors.Is(err1, ErrLocked) || !errors.Is(err2, ErrLocked) {
		t.Errorf("errors: %v, %v", err1, err2)
	}
}

// TestUpdateFairness checks that goroutines which update in a tight loop all
// get the lock within a short LockTimeout: none is starved by the others.
func TestUpdateFairness(t *testing.T) {
	old := LockTimeout
	LockTimeout = 2e9
	defer func() { LockTimeout = old }()
	p := filepath.Join(t.TempDir(), "todos.json")
	var wg sync.WaitGroup
	var failed atomic.Int64
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 40 {
				err := Update(p, func(l *List) error {
					time.Sleep(2e6)
					return nil
				})
				if err != nil {
					failed.Add(1)
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
