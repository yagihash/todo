package todo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRaw(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAddAtLimit(t *testing.T) {
	l := &List{nextID: MaxID - 1}
	got, err := l.Add("last")
	if err != nil || got.ID != MaxID {
		t.Fatalf("Add = %+v, %v; want ID %d", got, err, MaxID)
	}
	_, err = l.Add("one more")
	if !errors.Is(err, ErrFull) {
		t.Fatalf("Add at the limit: err = %v, want ErrFull", err)
	}
	if len(l.Tasks()) != 1 {
		t.Errorf("a refused Add changed the list: %+v", l.Tasks())
	}
}

func TestLoadLimit(t *testing.T) {
	cases := []struct {
		name, content string
		ok            bool
	}{
		{"next_id at the limit", fmt.Sprintf(`{"next_id": %d, "tasks": []}`, int64(MaxID)+1), true},
		{"next_id over the limit", fmt.Sprintf(`{"next_id": %d, "tasks": []}`, int64(MaxID)+2), false},
		{"task ID at the limit", fmt.Sprintf(`{"next_id": %d, "tasks": [{"id": %d, "text": "a"}]}`, int64(MaxID)+1, MaxID), true},
		{"task ID over the limit", fmt.Sprintf(`{"next_id": %d, "tasks": [{"id": %d, "text": "a"}]}`, int64(MaxID)+2, int64(MaxID)+1), false},
		{"old format at the limit", fmt.Sprintf(`[{"id": %d, "text": "a"}]`, MaxID), true},
		{"old format over the limit", fmt.Sprintf(`[{"id": %d, "text": "a"}]`, int64(MaxID)+1), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := writeRaw(t, c.content)
			_, err := Load(path)
			if c.ok {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidFile) || !strings.Contains(err.Error(), path) {
				t.Errorf("err = %v, want ErrInvalidFile naming %s", err, path)
			}
		})
	}
}

func TestOldFormatAtLimitIsFull(t *testing.T) {
	l, err := Load(writeRaw(t, fmt.Sprintf(`[{"id": %d, "text": "a"}]`, MaxID)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add("b"); !errors.Is(err, ErrFull) {
		t.Errorf("Add: err = %v, want ErrFull", err)
	}
}

func TestLargestIDRoundTrip(t *testing.T) {
	l := &List{nextID: MaxID - 1}
	if _, err := l.Add("last"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if ts := got.Tasks(); len(ts) != 1 || ts[0].ID != MaxID {
		t.Errorf("Tasks = %+v", ts)
	}
	if _, err := got.Add("x"); !errors.Is(err, ErrFull) {
		t.Errorf("Add: err = %v, want ErrFull", err)
	}
}
