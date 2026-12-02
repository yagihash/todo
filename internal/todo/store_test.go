package todo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "todos.json")
	var l List
	for _, s := range []string{"a", "b"} {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Done(2); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tasks(), l.Tasks()) {
		t.Errorf("Tasks() = %+v, want %+v", got.Tasks(), l.Tasks())
	}

	// Windows does not report Unix permission bits.
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("file mode = %v, want 0600", fi.Mode().Perm())
		}
		di, err := os.Stat(filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		if di.Mode().Perm() != 0o700 {
			t.Errorf("dir mode = %v, want 0700", di.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("directory has %d entries, want only the file", len(entries))
	}
}

func TestLoadMissing(t *testing.T) {
	l, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Tasks()) != 0 {
		t.Errorf("Tasks() = %+v, want empty", l.Tasks())
	}
}

func TestLoadInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("Load error = %v, want one naming %s", err, path)
	}
}

func TestNextIDAfterLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	data := `[{"id":2,"text":"a","done":false},{"id":7,"text":"b","done":true}]`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Add("c")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 8 {
		t.Errorf("ID = %d, want 8", got.ID)
	}
}

func TestSaveEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := new(List).Save(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := "{\n  \"next_id\": 1,\n  \"tasks\": []\n}"
	if strings.TrimSpace(string(b)) != want {
		t.Errorf("file = %q, want %q", b, want)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Run("TODO_FILE wins", func(t *testing.T) {
		t.Setenv(EnvFile, "/x/y.json")
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		got, err := DefaultPath()
		if err != nil || got != "/x/y.json" {
			t.Errorf("DefaultPath() = %q, %v", got, err)
		}
	})
	t.Run("config dir", func(t *testing.T) {
		t.Setenv(EnvFile, "")
		cfg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", cfg)
		t.Setenv("HOME", cfg)
		t.Setenv("AppData", cfg)
		dir, err := os.UserConfigDir()
		if err != nil {
			t.Skip(err)
		}
		got, err := DefaultPath()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(dir, "todo", "todos.json"); got != want {
			t.Errorf("DefaultPath() = %q, want %q", got, want)
		}
	})
}

func TestLoadChecksIDs(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string // substring of the error; empty means valid
	}{
		{"zero", `[{"id":0,"text":"a","done":false}]`, "task 1"},
		{"negative", `[{"id":1,"text":"a","done":false},{"id":-3,"text":"b","done":false}]`, "task 2"},
		{"duplicate", `[{"id":1,"text":"a","done":false},{"id":1,"text":"b","done":false}]`, "duplicate ID 1 (same as task 1)"},
		{"duplicate apart", `[{"id":1,"text":"a","done":false},{"id":2,"text":"b","done":false},{"id":1,"text":"c","done":false}]`, "task 3: duplicate ID 1 (same as task 1)"},
		{"out of order", `[{"id":3,"text":"a","done":false},{"id":1,"text":"b","done":false},{"id":2,"text":"c","done":false}]`, ""},
		{"gaps", `[{"id":2,"text":"a","done":false},{"id":5,"text":"b","done":true},{"id":9,"text":"c","done":false}]`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			if err := os.WriteFile(path, []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			l, err := Load(path)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Load error = %v, want none", err)
				}
				if len(l.Tasks()) != 3 {
					t.Errorf("Tasks() = %+v, want 3 tasks", l.Tasks())
				}
				return
			}
			if err == nil {
				t.Fatalf("Load = %+v, want an error", l.Tasks())
			}
			if l != nil {
				t.Errorf("Load returned a list with an error")
			}
			if !errors.Is(err, ErrInvalidFile) {
				t.Errorf("error %v does not wrap ErrInvalidFile", err)
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to name %s and contain %q", err, path, tt.want)
			}
		})
	}
}

func saveOne(t *testing.T, path, title string) {
	t.Helper()
	l := &List{}
	if _, err := l.Add(title); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
}

func checkLinkKept(t *testing.T, link, target string) {
	t.Helper()
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s is no longer a symbolic link", link)
	}
	l, err := Load(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.tasks) != 1 || l.tasks[0].Text != "x" {
		t.Errorf("target tasks = %+v, want one task \"x\"", l.tasks)
	}
	ti, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if ti.Mode().Perm() != 0o600 {
		t.Errorf("target mode = %v, want 0600", ti.Mode().Perm())
	}
}

func TestSaveThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	if err := os.WriteFile(target, []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	saveOne(t, link, "x")
	checkLinkKept(t, link, target)
}

func TestSaveThroughSymlinkOtherDir(t *testing.T) {
	target := filepath.Join(t.TempDir(), "real.json")
	if err := os.WriteFile(target, []byte("[]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	saveOne(t, link, "x")
	checkLinkKept(t, link, target)
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(link), ".todos-*")); len(m) != 0 {
		t.Errorf("temporary files left next to the link: %v", m)
	}
}

func TestSaveMissingFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "todos.json")
	saveOne(t, path, "x")
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want a regular file with 0600", fi.Mode())
	}
}

func TestSaveDanglingLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "newdir", "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	saveOne(t, link, "x")
	checkLinkKept(t, link, target)
	fi, err := os.Stat(filepath.Dir(target))
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("target directory: %v, %v; want mode 0700", fi, err)
	}
}

func TestSaveLinkChain(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	mid := filepath.Join(dir, "mid.json")
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink("real.json", mid); err != nil { // relative, dangling
		t.Skip("symlinks not available:", err)
	}
	if err := os.Symlink(mid, link); err != nil {
		t.Fatal(err)
	}
	saveOne(t, link, "x")
	checkLinkKept(t, link, target)
	if fi, err := os.Lstat(mid); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("middle link was replaced: %v, %v", fi, err)
	}
}

func TestSaveLinkLoop(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.json"), filepath.Join(dir, "b.json")
	if err := os.Symlink(b, a); err != nil {
		t.Skip("symlinks not available:", err)
	}
	if err := os.Symlink(a, b); err != nil {
		t.Fatal(err)
	}
	var l List
	err := l.Save(a)
	if err == nil || !strings.Contains(err.Error(), a) {
		t.Fatalf("Save error = %v, want one that names %s", err, a)
	}
}

func TestSaveErrorNamesPathAndTarget(t *testing.T) {
	dir := t.TempDir()
	// The target's directory is a regular file, so it cannot be created.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(blocker, "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	var l List
	err := l.Save(link)
	if err == nil {
		t.Fatal("Save succeeded, want an error")
	}
	want := link + " (-> " + target + ")"
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}

func TestSaveSyncDirError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Save does not sync the directory on Windows")
	}
	old := syncDirFunc
	syncDirFunc = func(string) error { return errors.New("boom") }
	defer func() { syncDirFunc = old }()
	path := filepath.Join(t.TempDir(), "todos.json")
	var l List
	err := l.Save(path)
	if err == nil || !strings.Contains(err.Error(), "the file was written, but the directory") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error = %v", err)
	}
	if _, err := Load(path); err != nil {
		t.Errorf("file not in place: %v", err)
	}
}

func writeFile(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewFormatRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := &List{}
	for _, s := range []string{"a", "b", "c"} {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Remove(2); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"next_id": 4`) {
		t.Errorf("file = %s, want next_id 4", b)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tasks(), l.Tasks()) {
		t.Errorf("Tasks() = %+v, want %+v", got.Tasks(), l.Tasks())
	}
	if task, _ := got.Add("d"); task.ID != 4 {
		t.Errorf("ID = %d, want 4", task.ID)
	}
}

func TestOldFormatUpgraded(t *testing.T) {
	path := writeFile(t, `[{"id":2,"text":"a","done":false},{"id":5,"text":"b","done":true}]`)
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"next_id": 6`) || !strings.Contains(string(b), `"tasks"`) {
		t.Errorf("file = %s, want the new format with next_id 6", b)
	}
}

func TestLastIDNotReused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := &List{}
	l.Add("a")
	l.Add("b")
	if _, err := l.Remove(2); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if task, _ := l.Add("c"); task.ID != 3 {
		t.Errorf("ID = %d, want 3", task.ID)
	}
}

func TestLoadChecksNextID(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"zero", `{"next_id":0,"tasks":[]}`, "next_id 0"},
		{"negative", `{"next_id":-2,"tasks":[]}`, "next_id -2"},
		{"missing", `{"tasks":[]}`, "next_id 0"},
		{"equal to task ID", `{"next_id":2,"tasks":[{"id":2,"text":"a","done":false}]}`, "next_id 2 is not greater"},
		{"below task ID", `{"next_id":1,"tasks":[{"id":1,"text":"a","done":false},{"id":4,"text":"b","done":false}]}`, "next_id 1 is not greater"},
		{"not a number", `{"next_id":"x","tasks":[]}`, "parse"},
		{"number", `42`, "neither"},
		{"null", `null`, "neither"},
		{"string", `"x"`, "neither"},
		{"empty file", ``, "parse"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFile(t, tt.data)
			l, err := Load(path)
			if err == nil {
				t.Fatalf("Load = %+v, want an error", l.Tasks())
			}
			if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to name %s and contain %q", err, path, tt.want)
			}
		})
	}
}

func TestLoadNewFormatValid(t *testing.T) {
	path := writeFile(t, `{"next_id":10,"tasks":[{"id":2,"text":"a","done":false}]}`)
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if task, _ := l.Add("b"); task.ID != 10 {
		t.Errorf("ID = %d, want 10", task.ID)
	}
}

func ids(l *List) []int {
	var out []int
	for _, t := range l.Tasks() {
		out = append(out, t.ID)
	}
	return out
}

func TestLoadKeepsFileOrder(t *testing.T) {
	for name, data := range map[string]string{
		"old array": `[{"id":3,"text":"a","done":false},{"id":1,"text":"b","done":true},{"id":2,"text":"c","done":false}]`,
		"object":    `{"next_id":4,"tasks":[{"id":3,"text":"a","done":false},{"id":1,"text":"b","done":true},{"id":2,"text":"c","done":false}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			l, err := Load(writeFile(t, data))
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(l); !reflect.DeepEqual(got, []int{3, 1, 2}) {
				t.Errorf("IDs = %v, want [3 1 2]", got)
			}
			if task, _ := l.Add("d"); task.ID != 4 {
				t.Errorf("ID = %d, want 4", task.ID)
			}
			if got := ids(l); !reflect.DeepEqual(got, []int{3, 1, 2, 4}) {
				t.Errorf("IDs after Add = %v, want [3 1 2 4]", got)
			}
		})
	}
}

func TestOldFormatOutOfOrderNextID(t *testing.T) {
	l, err := Load(writeFile(t, `[{"id":5,"text":"a","done":false},{"id":2,"text":"b","done":false}]`))
	if err != nil {
		t.Fatal(err)
	}
	if task, _ := l.Add("c"); task.ID != 6 {
		t.Errorf("ID = %d, want 6", task.ID)
	}
}

func TestOldFormatIncreasingSameList(t *testing.T) {
	l, err := Load(writeFile(t, `[{"id":2,"text":"a","done":false},{"id":5,"text":"b","done":true}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := []Task{{ID: 2, Text: "a"}, {ID: 5, Text: "b", Done: true}}
	if !reflect.DeepEqual(l.Tasks(), want) {
		t.Errorf("Tasks() = %+v, want %+v", l.Tasks(), want)
	}
}

func TestMoveSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := &List{}
	for _, s := range []string{"a", "b", "c"} {
		l.Add(s)
	}
	if _, err := l.Move(3, 1); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tasks(), l.Tasks()) || !reflect.DeepEqual(ids(got), []int{3, 1, 2}) {
		t.Errorf("Tasks() = %+v, want %+v (IDs 3 1 2)", got.Tasks(), l.Tasks())
	}
	if task, _ := got.Add("d"); task.ID != 4 {
		t.Errorf("ID = %d, want 4", task.ID)
	}
	if got := ids(got); !reflect.DeepEqual(got, []int{3, 1, 2, 4}) {
		t.Errorf("IDs = %v, want [3 1 2 4]", got)
	}
}

func TestMoveRemoveKeepsNextID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := &List{}
	for _, text := range []string{"a", "b"} {
		if _, err := l.Add(text); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Move(2, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Remove(2); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	task, err := got.Add("c")
	if err != nil {
		t.Fatal(err)
	}
	if task.ID != 3 {
		t.Errorf("ID = %d, want 3", task.ID)
	}
}
