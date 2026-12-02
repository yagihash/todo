package todo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// FuzzLoad checks that Load never panics and that a list it accepts keeps the
// rules: positive unique IDs, a next ID above all of them, and a Save/Load
// round trip that gives the same tasks in the same order.
func FuzzLoad(f *testing.F) {
	for _, s := range []string{
		``,
		`[{"id":1,"text":"a","done":false},{"id":2,"text":"b","done":true}]`,
		`{"next_id":3,"tasks":[{"id":1,"text":"a","done":false},{"id":2,"text":"b","done":true}]}`,
		`{"next_id":10,"tasks":[{"id":2,"text":"a","done":false},{"id":7,"text":"b","done":false}]}`,
		`[{"id":1,"text":"a","done":false},{"id":1,"text":"b","done":false}]`,
		`{"next_id":1,"tasks":[{"id":1,"text":"a","done":false}]}`,
		`{"next_id":0,"tasks":[]}`,
		`{"next_id":-5,"tasks":[{"id":-1,"text":"a","done":false}]}`,
		`{"next_id":2147483647,"tasks":[{"id":2147483646,"text":"a","done":false}]}`,
		`[{"id":1,"text":"a"`,
		`not json`,
		`42`,
		`"text"`,
		`null`,
		`true`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		path := filepath.Join(dir, "todo.json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := Load(path)
		if err != nil {
			return
		}
		tasks := l.Tasks()
		seen := map[int]bool{}
		maxID := 0
		for _, task := range tasks {
			if task.ID <= 0 || task.ID > MaxID {
				t.Fatalf("ID %d out of range", task.ID)
			}
			if seen[task.ID] {
				t.Fatalf("duplicate ID %d", task.ID)
			}
			seen[task.ID] = true
			maxID = max(maxID, task.ID)
		}

		// The next task gets an ID above every ID in the list (unless the
		// IDs are used up).
		added, err := l.Clone().Add("next")
		switch {
		case errors.Is(err, ErrFull):
		case err != nil:
			t.Fatalf("Add: %v", err)
		case added.ID <= maxID:
			t.Fatalf("Add gave ID %d, not above %d", added.ID, maxID)
		}

		out := filepath.Join(dir, "out.json")
		if err := l.Save(out); err != nil {
			t.Fatalf("Save: %v", err)
		}
		l2, err := Load(out)
		if err != nil {
			t.Fatalf("Load after Save: %v", err)
		}
		if !reflect.DeepEqual(tasks, l2.Tasks()) {
			t.Fatalf("round trip changed tasks: %v -> %v", tasks, l2.Tasks())
		}
	})
}
