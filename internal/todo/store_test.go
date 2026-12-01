package todo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	if strings.TrimSpace(string(b)) != "[]" {
		t.Errorf("file = %q, want []", b)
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
		{"duplicate apart", `[{"id":1,"text":"a","done":false},{"id":2,"text":"b","done":false},{"id":1,"text":"c","done":false}]`, "task 3: duplicate ID 1 (same as task 1) and out of order (not greater than the previous ID 2)"},
		{"out of order", `[{"id":2,"text":"a","done":false},{"id":1,"text":"b","done":false}]`, "task 2: ID 1 is not greater than the previous ID 2"},
		{"decreasing", `[{"id":3,"text":"a","done":false},{"id":2,"text":"b","done":false}]`, "task 2: ID 2 is not greater than the previous ID 3"},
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
