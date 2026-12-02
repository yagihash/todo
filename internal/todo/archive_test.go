package todo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func archiveList(t *testing.T) *List {
	t.Helper()
	var l List
	for _, s := range []string{"a", "b", "c", "d"} {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	return &l
}

func TestArchiveNoneDone(t *testing.T) {
	l := archiveList(t)
	got := l.Archive()
	if got == nil || len(got) != 0 {
		t.Errorf("Archive() = %#v, want an empty slice", got)
	}
	if len(l.Tasks()) != 4 || len(l.Archived()) != 0 {
		t.Errorf("tasks %v, archived %v", l.Tasks(), l.Archived())
	}
}

func TestArchiveSomeDone(t *testing.T) {
	l := archiveList(t)
	for _, id := range []int{3, 1} {
		if err := l.Done(id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Tag(3, "x"); err != nil {
		t.Fatal(err)
	}
	got := l.Archive()
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 || !reflect.DeepEqual(got[1].Tags, []string{"x"}) {
		t.Errorf("Archive() = %+v", got)
	}
	var ids []int
	for _, task := range l.Tasks() {
		ids = append(ids, task.ID)
	}
	if !reflect.DeepEqual(ids, []int{2, 4}) {
		t.Errorf("open IDs = %v, want [2 4]", ids)
	}
	// A second archive appends.
	if err := l.Done(2); err != nil {
		t.Fatal(err)
	}
	l.Archive()
	arch := l.Archived()
	if len(arch) != 3 || arch[2].ID != 2 {
		t.Errorf("Archived() = %+v", arch)
	}
	// The returned slices are copies.
	arch[0].Text = "changed"
	if l.Archived()[0].Text == "changed" {
		t.Error("Archived() shares its tasks")
	}
}

func TestArchivedIDsAreGone(t *testing.T) {
	l := archiveList(t)
	if err := l.Done(2); err != nil {
		t.Fatal(err)
	}
	l.Archive()
	checks := map[string]func() error{
		"Done":   func() error { return l.Done(2) },
		"Remove": func() error { _, err := l.Remove(2); return err },
		"Edit":   func() error { _, err := l.Edit(2, "x"); return err },
		"Move":   func() error { _, err := l.Move(2, 1); return err },
		"Tag":    func() error { _, err := l.Tag(2, "x"); return err },
		"SetDue": func() error { _, err := l.SetDue(2, Date{2026, 1, 1}); return err },
	}
	for name, f := range checks {
		if err := f(); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s(2) = %v, want ErrNotFound", name, err)
		}
	}
	if got := l.Stats(time.Now()); got.Total != 3 {
		t.Errorf("Stats().Total = %d, want 3", got.Total)
	}
}

func TestArchiveAddGetsFreshID(t *testing.T) {
	l := archiveList(t)
	for _, id := range []int{1, 2, 3, 4} {
		l.Done(id)
	}
	l.Archive()
	task, err := l.Add("e")
	if err != nil || task.ID != 5 {
		t.Errorf("Add = %+v, %v; want ID 5", task, err)
	}
}

func TestArchiveSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := archiveList(t)
	l.Tag(1, "work")
	l.SetPriority(1, "high")
	l.SetNote(1, "note")
	l.SetDue(1, Date{2026, 5, 6})
	l.Done(1)
	l.Done(4)
	l.Archive()
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tasks(), l.Tasks()) || !reflect.DeepEqual(got.Archived(), l.Archived()) {
		t.Errorf("reload: tasks %+v archived %+v; want %+v %+v", got.Tasks(), got.Archived(), l.Tasks(), l.Archived())
	}
	a := got.Archived()[0]
	if a.Priority != "high" || a.Note != "note" || a.Due != (Date{2026, 5, 6}) || !reflect.DeepEqual(a.Tags, []string{"work"}) {
		t.Errorf("archived task lost fields: %+v", a)
	}
	if task, _ := got.Add("x"); task.ID != 5 {
		t.Errorf("Add after reload gave ID %d, want 5", task.ID)
	}
}

func TestNoArchiveKeyUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := archiveList(t)
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(path)
	if strings.Contains(string(first), "archived") {
		t.Errorf("empty archive was written: %s", first)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := got.Save(path); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Errorf("file changed:\n%s\n%s", first, second)
	}
}

func TestLoadArchiveRules(t *testing.T) {
	tests := []struct {
		name, data string
		ok         bool
	}{
		{"fine", `{"next_id":5,"tasks":[{"id":1,"text":"a"}],"archived":[{"id":4,"text":"b","done":true}]}`, true},
		{"only archived", `{"next_id":2,"tasks":[],"archived":[{"id":1,"text":"b","done":true}]}`, true},
		{"duplicate across", `{"next_id":5,"tasks":[{"id":1,"text":"a"}],"archived":[{"id":1,"text":"b"}]}`, false},
		{"duplicate inside archive", `{"next_id":5,"tasks":[],"archived":[{"id":1,"text":"a"},{"id":1,"text":"b"}]}`, false},
		{"next_id equal to archived", `{"next_id":4,"tasks":[{"id":1,"text":"a"}],"archived":[{"id":4,"text":"b"}]}`, false},
		{"next_id below archived", `{"next_id":2,"tasks":[],"archived":[{"id":4,"text":"b"}]}`, false},
		{"bad archived ID", `{"next_id":5,"tasks":[],"archived":[{"id":0,"text":"b"}]}`, false},
		{"bad archived priority", `{"next_id":5,"tasks":[],"archived":[{"id":1,"text":"b","priority":"urgent"}]}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			if err := os.WriteFile(path, []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			l, err := Load(path)
			if tt.ok {
				if err != nil || len(l.Archived()) == 0 {
					t.Fatalf("Load = %v, %v", l, err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidFile) {
				t.Errorf("err = %v, want ErrInvalidFile", err)
			}
		})
	}
}

func TestCloneCopiesArchive(t *testing.T) {
	l := archiveList(t)
	l.Done(1)
	l.Archive()
	c := l.Clone()
	if !reflect.DeepEqual(c.Archived(), l.Archived()) {
		t.Fatalf("clone archive %+v", c.Archived())
	}
	c.Done(2)
	c.Archive()
	if len(l.Archived()) != 1 {
		t.Error("clone shares the archive")
	}
}
