package todo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setClock replaces the clock until the test ends.
func setClock(t *testing.T, now *time.Time) {
	t.Helper()
	old := clock
	clock = func() time.Time { return *now }
	t.Cleanup(func() { clock = old })
}

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestRemoveTrashRestore(t *testing.T) {
	now := t0
	setClock(t, &now)
	l := &List{}
	for _, s := range []string{"a", "b", "c"} {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Tag(2, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Remove(2); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if _, err := l.Remove(1); err != nil {
		t.Fatal(err)
	}
	tr := l.Trash()
	if len(tr) != 2 || tr[0].ID != 2 || tr[1].ID != 1 || !tr[0].RemovedAt.Equal(t0) || !tr[1].RemovedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("Trash() = %+v", tr)
	}
	tr[0].Tags[0] = "changed"
	if l.Trash()[0].Tags[0] != "x" {
		t.Error("Trash shares tags with the list")
	}
	got, err := l.Restore(2)
	if err != nil || got.ID != 2 || got.Text != "b" {
		t.Fatalf("Restore(2) = %+v, %v", got, err)
	}
	ts := l.Tasks()
	if len(ts) != 2 || ts[0].ID != 3 || ts[1].ID != 2 {
		t.Errorf("Tasks() = %+v, want 3 then 2", ts)
	}
	if _, err := l.Restore(2); !errors.Is(err, ErrNotFound) {
		t.Errorf("Restore(2) again error = %v, want ErrNotFound", err)
	}
	if _, err := l.Restore(99); !errors.Is(err, ErrNotFound) {
		t.Errorf("Restore(99) error = %v, want ErrNotFound", err)
	}
	if n := l.Purge(); n != 1 {
		t.Errorf("Purge() = %d, want 1", n)
	}
	if n := l.Purge(); n != 0 || l.Trash() != nil {
		t.Errorf("second Purge() = %d, Trash = %v", n, l.Trash())
	}
	if a, _ := l.Add("d"); a.ID != 4 {
		t.Errorf("ID after purge = %d, want 4", a.ID)
	}
}

func TestTrashExpiryBoundary(t *testing.T) {
	now := t0
	setClock(t, &now)
	l := &List{}
	l.Add("a")
	l.Add("b")
	l.Remove(1)
	now = now.Add(time.Hour)
	l.Remove(2)
	now = t0.Add(TrashTTL - time.Hour) // task 1: 29 days 23 hours
	if tr := l.Trash(); len(tr) != 2 {
		t.Fatalf("at 29d23h Trash() = %+v, want both", tr)
	}
	now = t0.Add(TrashTTL) // task 1: exactly 30 days; task 2: 29d23h
	tr := l.Trash()
	if len(tr) != 1 || tr[0].ID != 2 {
		t.Fatalf("at 30d Trash() = %+v, want only 2", tr)
	}
	if _, err := l.Restore(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("Restore(1) after expiry error = %v", err)
	}
	if a, _ := l.Add("c"); a.ID != 3 {
		t.Errorf("ID after expiry = %d, want 3", a.ID)
	}
}

func TestTrashFile(t *testing.T) {
	now := t0
	setClock(t, &now)
	path := filepath.Join(t.TempDir(), "todos.json")

	l := &List{}
	l.Add("a")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "trash") {
		t.Errorf("empty trash was written: %s", data)
	}

	l.Add("b")
	l.Remove(2)
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	tr := got.Trash()
	if len(tr) != 1 || tr[0].ID != 2 || tr[0].Text != "b" || !tr[0].RemovedAt.Equal(t0) {
		t.Fatalf("loaded Trash() = %+v", tr)
	}
	if a, _ := got.Add("c"); a.ID != 3 {
		t.Errorf("ID after load = %d, want 3", a.ID)
	}

	// Expired tasks are dropped on load.
	now = t0.Add(TrashTTL)
	got, err = Load(path)
	if err != nil || got.Trash() != nil {
		t.Errorf("Load after expiry: trash %v, err %v", got.Trash(), err)
	}
}

func TestLoadOldFormatHasNoTrash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, content := range []string{
		`[{"id":1,"text":"a","done":false}]`,
		`{"next_id":2,"tasks":[{"id":1,"text":"a","done":false}]}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := Load(path)
		if err != nil || l.Trash() != nil || len(l.Tasks()) != 1 {
			t.Errorf("Load(%s) = %+v, %v", content, l, err)
		}
	}
}

func TestLoadTrashErrors(t *testing.T) {
	task := func(id string) string { return `{"id":` + id + `,"text":"x","done":false}` }
	trashed := func(id string) string {
		return `{"id":` + id + `,"text":"x","done":false,"removed_at":"2026-01-01T00:00:00Z"}`
	}
	now := t0
	setClock(t, &now)
	tests := []struct{ name, content string }{
		{"same as task", `{"next_id":5,"tasks":[` + task("1") + `],"trash":[` + trashed("1") + `]}`},
		{"same as archived", `{"next_id":5,"tasks":[],"archived":[` + task("1") + `],"trash":[` + trashed("1") + `]}`},
		{"duplicate in trash", `{"next_id":5,"tasks":[],"trash":[` + trashed("1") + `,` + trashed("1") + `]}`},
		{"next_id below trash ID", `{"next_id":3,"tasks":[],"trash":[` + trashed("3") + `]}`},
	}
	for _, tt := range tests {
		path := filepath.Join(t.TempDir(), "todos.json")
		if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); !errors.Is(err, ErrInvalidFile) {
			t.Errorf("%s: error = %v, want ErrInvalidFile", tt.name, err)
		}
	}
}

func TestLoadCounterCountsExpiredTrash(t *testing.T) {
	now := t0.Add(2 * TrashTTL)
	setClock(t, &now)
	path := filepath.Join(t.TempDir(), "todos.json")
	content := `{"next_id":8,"tasks":[],"trash":[{"id":7,"text":"x","done":false,"removed_at":"2026-01-01T00:00:00Z"}]}`
	os.WriteFile(path, []byte(content), 0o600)
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := l.Add("n"); a.ID != 8 {
		t.Errorf("ID = %d, want 8", a.ID)
	}
}

func TestLoadTrashWithoutRemovedAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todo.json")
	data := `{"next_id":2,"tasks":[],"trash":[{"id":1,"text":"x"}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); !errors.Is(err, ErrInvalidFile) {
		t.Errorf("err %v, want ErrInvalidFile", err)
	}
}
