package todo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetNote(t *testing.T) {
	tests := []struct {
		name    string
		prev    string
		note    string
		want    string
		wantErr error
	}{
		{name: "set", note: "buy milk", want: "buy milk"},
		{name: "replace", prev: "old", note: "new\nlines", want: "new\nlines"},
		{name: "clear", prev: "old", note: "", want: ""},
		{name: "crlf", note: "a\r\nb\r\n", want: "a\nb"},
		{name: "trailing newlines", note: "a\n\n\n", want: "a"},
		{name: "only newlines clears", prev: "old", note: "\n\r\n", want: ""},
		{name: "at the limit", note: strings.Repeat("a", MaxNoteLen), want: strings.Repeat("a", MaxNoteLen)},
		{name: "one byte over", prev: "old", note: strings.Repeat("a", MaxNoteLen+1), want: "old", wantErr: ErrNoteTooLong},
		{name: "trailing newline over the limit is trimmed", note: strings.Repeat("a", MaxNoteLen) + "\n", want: strings.Repeat("a", MaxNoteLen)},
		{name: "invalid UTF-8", prev: "old", note: "a\xffb", want: "old", wantErr: ErrInvalidNote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			l.Add("x")
			if tt.prev != "" {
				if _, err := l.SetNote(1, tt.prev); err != nil {
					t.Fatal(err)
				}
			}
			got, err := l.SetNote(1, tt.note)
			if !errors.Is(err, tt.wantErr) || (err == nil) != (tt.wantErr == nil) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && got.Note != tt.want {
				t.Errorf("returned note %q, want %q", got.Note, tt.want)
			}
			if l.Tasks()[0].Note != tt.want {
				t.Errorf("note = %q, want %q", l.Tasks()[0].Note, tt.want)
			}
		})
	}
}

func TestSetNoteUnknownID(t *testing.T) {
	var l List
	l.Add("x")
	l.SetNote(1, "keep")
	for _, id := range []int{0, 2, -1} {
		if _, err := l.SetNote(id, "n"); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetNote(%d) err = %v, want ErrNotFound", id, err)
		}
	}
	if l.Tasks()[0].Note != "keep" {
		t.Errorf("note changed to %q", l.Tasks()[0].Note)
	}
}

func TestNoteRoundTrip(t *testing.T) {
	var l List
	l.Add("a")
	l.Add("b")
	if _, err := l.SetNote(2, "牛乳を買う\r\n二行目：卵\n"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := got.Tasks()[1].Note; n != "牛乳を買う\n二行目：卵" {
		t.Errorf("loaded note %q", n)
	}
	if got.Tasks()[0].Note != "" || !sameTasks(got.Tasks(), l.Tasks()) {
		t.Errorf("loaded %v, saved %v", got.Tasks(), l.Tasks())
	}
}

func TestNoNoteFileUnchanged(t *testing.T) {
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
      ],
      "priority": "high"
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
	l.SetNote(1, "n")
	l.SetNote(1, "")
	l.Save(path)
	if got, _ := os.ReadFile(path); string(got) != old {
		t.Errorf("file differs after set and clear:\n%s", got)
	}
}

func TestLoadNote(t *testing.T) {
	tests := []struct {
		name string
		note string // JSON value
		ok   bool
	}{
		{"at the limit", `"` + strings.Repeat("a", MaxNoteLen) + `"`, true},
		{"over the limit", `"` + strings.Repeat("a", MaxNoteLen+1) + `"`, false},
		{"multi-line", `"a\nb"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			data := `{"next_id": 8, "tasks": [{"id": 7, "text": "a", "done": false, "note": ` + tt.note + `}]}`
			os.WriteFile(path, []byte(data), 0o600)
			_, err := Load(path)
			if tt.ok {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrInvalidFile) || !errors.Is(err, ErrNoteTooLong) ||
				!strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "task 7") {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// checkTasks is what Load runs on the tasks it read; a Go string can hold
// invalid UTF-8 even though encoding/json repairs it while reading.
func TestCheckTasksInvalidNote(t *testing.T) {
	_, err := checkTasks("f.json", "", []Task{{ID: 7, Text: "a", Note: "a\xff"}})
	if !errors.Is(err, ErrInvalidFile) || !strings.Contains(err.Error(), "f.json") || !strings.Contains(err.Error(), "task 7") {
		t.Errorf("err = %v", err)
	}
}

// A note is stored as given; printing it line by line with Safe shows none of
// the escape or bidi characters.
func TestNotePrintedWithSafe(t *testing.T) {
	var l List
	l.Add("x")
	raw := "plain\n\x1b[31mred\x1b[0m\nflip \u202eabc\u2066 end"
	task, err := l.SetNote(1, raw)
	if err != nil || task.Note != raw {
		t.Fatalf("note %q, err %v", task.Note, err)
	}
	for _, line := range strings.Split(task.Note, "\n") {
		out := Safe(line)
		for _, r := range out {
			if r == 0x1b || r == '\u202e' || r == '\u2066' || IsControl(r) {
				t.Errorf("Safe(%q) = %q still has %U", line, out, r)
			}
		}
	}
}
