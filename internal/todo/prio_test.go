package todo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetPriority(t *testing.T) {
	tests := []struct {
		name    string
		p       string
		want    string // Task.Priority after the call
		wantErr error
	}{
		{name: "high", p: "high", want: "high"},
		{name: "normal", p: "normal", want: ""},
		{name: "low", p: "low", want: "low"},
		{name: "upper case", p: "HIGH", wantErr: ErrInvalidPriority},
		{name: "unknown word", p: "urgent", wantErr: ErrInvalidPriority},
		{name: "empty", p: "", wantErr: ErrInvalidPriority},
		{name: "padded", p: " low", wantErr: ErrInvalidPriority},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := listWith(t)
			if _, err := l.SetPriority(1, "high"); err != nil {
				t.Fatal(err)
			}
			got, err := l.SetPriority(1, tt.p)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				if l.Tasks()[0].Priority != "high" {
					t.Errorf("priority changed to %q on an error", l.Tasks()[0].Priority)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Priority != tt.want || l.Tasks()[0].Priority != tt.want {
				t.Errorf("priority = %q (returned %q), want %q", l.Tasks()[0].Priority, got.Priority, tt.want)
			}
		})
	}
}

func TestSetPriorityUnknownID(t *testing.T) {
	l := listWith(t)
	for _, id := range []int{0, 2, -1} {
		if _, err := l.SetPriority(id, "high"); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetPriority(%d) err = %v, want ErrNotFound", id, err)
		}
	}
	if l.Tasks()[0].Priority != "" {
		t.Error("the list changed")
	}
	// An unknown ID together with an invalid value is an error too, and the
	// unknown ID is the one reported.
	if _, err := l.SetPriority(2, "urgent"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetPriority(2, urgent) err = %v, want ErrNotFound", err)
	}
}

func TestPriorityRoundTrip(t *testing.T) {
	l := &List{}
	for _, p := range []string{"high", "normal", "low"} {
		task, err := l.Add(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.SetPriority(task.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if n := strings.Count(string(data), `"priority"`); n != 2 {
		t.Errorf("file has %d priority fields, want 2 (normal is not saved):\n%s", n, data)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !sameTasks(got.Tasks(), l.Tasks()) {
		t.Errorf("loaded %v, saved %v", got.Tasks(), l.Tasks())
	}
}

// A file written before priorities existed loads and saves byte for byte.
func TestNoPriorityFileUnchanged(t *testing.T) {
	const old = `{
  "next_id": 3,
  "tasks": [
    {
      "id": 1,
      "text": "a",
      "done": false
    },
    {
      "id": 2,
      "text": "b",
      "done": true,
      "tags": [
        "x"
      ]
    }
  ]
}
`
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != old {
		t.Errorf("saved file differs:\n%s", got)
	}
}

func TestLoadPriority(t *testing.T) {
	file := func(p string) string {
		return `{"next_id": 8, "tasks": [{"id": 7, "text": "a", "done": false, "priority": ` + p + `}]}`
	}
	for _, p := range []string{`"HIGH"`, `"urgent"`, `" high"`, `5`} {
		t.Run("invalid "+p, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			if err := os.WriteFile(path, []byte(file(p)), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil {
				t.Fatal("no error")
			}
			if p == "5" {
				return // not a string: a parse error
			}
			if !errors.Is(err, ErrInvalidFile) || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "task 7") {
				t.Errorf("err = %v, want ErrInvalidFile naming the file and task 7", err)
			}
		})
	}
	t.Run("explicit normal loads as normal", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "todos.json")
		if err := os.WriteFile(path, []byte(file(`"normal"`)), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if l.Tasks()[0].Priority != "" {
			t.Errorf("priority = %q", l.Tasks()[0].Priority)
		}
	})
}
