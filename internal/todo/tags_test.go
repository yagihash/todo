package todo

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func listWith(t *testing.T, tags ...string) *List {
	t.Helper()
	l := &List{}
	if _, err := l.Add("x"); err != nil {
		t.Fatal(err)
	}
	if len(tags) > 0 {
		if _, err := l.Tag(1, tags...); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func TestTag(t *testing.T) {
	many := func(n int) []string {
		var s []string
		for i := 0; i < n; i++ {
			s = append(s, "t"+string(rune('a'+i)))
		}
		return s
	}
	tests := []struct {
		name     string
		have     []string
		add      []string
		want     []string
		wantErr  error
		errNames string
	}{
		{name: "one tag", add: []string{"work"}, want: []string{"work"}},
		{name: "sorted", add: []string{"b", "c", "a"}, want: []string{"a", "b", "c"}},
		{name: "hash prefix", add: []string{"#work"}, want: []string{"work"}},
		{name: "hash and plain collapse", add: []string{"#work", "work"}, want: []string{"work"}},
		{name: "duplicates in args", add: []string{"a", "a"}, want: []string{"a"}},
		{name: "already has", have: []string{"a"}, add: []string{"a", "b"}, want: []string{"a", "b"}},
		{name: "no args", have: []string{"a"}, want: []string{"a"}},
		{name: "digits and dash", add: []string{"a-1", "2"}, want: []string{"2", "a-1"}},
		{name: "32 chars", add: []string{strings.Repeat("a", 32)}, want: []string{strings.Repeat("a", 32)}},
		{name: "33 chars", add: []string{strings.Repeat("a", 33)}, wantErr: ErrInvalidTag, errNames: strings.Repeat("a", 33)},
		{name: "empty", add: []string{""}, wantErr: ErrInvalidTag},
		{name: "only hash", add: []string{"#"}, wantErr: ErrInvalidTag},
		{name: "two hashes", add: []string{"##a"}, wantErr: ErrInvalidTag, errNames: "##a"},
		{name: "upper case", have: []string{"a"}, add: []string{"b", "Work"}, wantErr: ErrInvalidTag, errNames: "Work"},
		{name: "space", add: []string{"a b"}, wantErr: ErrInvalidTag},
		{name: "underscore", add: []string{"a_b"}, wantErr: ErrInvalidTag},
		{name: "non-ASCII", add: []string{"é"}, wantErr: ErrInvalidTag},
		{name: "leading dash", add: []string{"-a"}, wantErr: ErrInvalidTag},
		{name: "trailing dash", add: []string{"a-"}, wantErr: ErrInvalidTag},
		{name: "exactly 10", add: many(10), want: many(10)},
		{name: "11", add: many(11), wantErr: ErrTooManyTags},
		{name: "10 then 1 more", have: many(10), add: []string{"zz"}, want: many(10), wantErr: ErrTooManyTags},
		{name: "10 then an existing", have: many(10), add: []string{"ta"}, want: many(10)},
		{name: "11 with duplicates is 10", add: append(many(10), "ta"), want: many(10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := listWith(t, tt.have...)
			before := l.Tasks()
			got, err := l.Tag(1, tt.add...)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				if tt.errNames != "" && !strings.Contains(err.Error(), tt.errNames) {
					t.Errorf("err = %v, want it to name %q", err, tt.errNames)
				}
				if !reflect.DeepEqual(l.Tasks(), before) {
					t.Errorf("list changed on error: %v, was %v", l.Tasks(), before)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Tags, tt.want) || !reflect.DeepEqual(l.Tasks()[0].Tags, tt.want) {
				t.Errorf("tags = %v, list has %v, want %v", got.Tags, l.Tasks()[0].Tags, tt.want)
			}
		})
	}
	t.Run("unknown ID", func(t *testing.T) {
		l := listWith(t)
		if _, err := l.Tag(9, "a"); !errors.Is(err, ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestUntag(t *testing.T) {
	tests := []struct {
		name    string
		have    []string
		remove  []string
		want    []string
		wantErr error
	}{
		{name: "one", have: []string{"a", "b"}, remove: []string{"a"}, want: []string{"b"}},
		{name: "all", have: []string{"a", "b"}, remove: []string{"b", "a"}, want: nil},
		{name: "with hash", have: []string{"a"}, remove: []string{"#a"}, want: nil},
		{name: "missing tag", have: []string{"a"}, remove: []string{"b"}, want: []string{"a"}},
		{name: "no tags at all", remove: []string{"a"}, want: nil},
		{name: "duplicates", have: []string{"a", "b"}, remove: []string{"a", "a"}, want: []string{"b"}},
		{name: "invalid", have: []string{"a"}, remove: []string{"a", "A"}, want: []string{"a"}, wantErr: ErrInvalidTag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := listWith(t, tt.have...)
			got, err := l.Untag(1, tt.remove...)
			if !errors.Is(err, tt.wantErr) && tt.wantErr != nil || err != nil && tt.wantErr == nil {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(got.Tags, tt.want) {
				t.Errorf("returned tags = %v, want %v", got.Tags, tt.want)
			}
			if tags := l.Tasks()[0].Tags; !reflect.DeepEqual(tags, tt.want) {
				t.Errorf("list tags = %v, want %v", tags, tt.want)
			}
		})
	}
	t.Run("unknown ID", func(t *testing.T) {
		if _, err := listWith(t).Untag(9, "a"); !errors.Is(err, ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestTagsAreNotShared(t *testing.T) {
	l := listWith(t, "a", "b")
	l.Tasks()[0].Tags[0] = "changed"
	l.Clone().Tasks()[0].Tags[0] = "changed"
	c := l.Clone()
	c.tasks[0].Tags[0] = "changed"
	ret, _ := l.Tag(1, "c")
	ret.Tags[0] = "changed"
	if got := l.Tasks()[0].Tags; !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("tags = %v, want [a b c]", got)
	}
}

func TestOldFilesHaveNoTags(t *testing.T) {
	forms := map[string]string{
		"object": `{"next_id": 3, "tasks": [{"id":1,"text":"a","done":false},{"id":2,"text":"b","done":true}]}`,
		"array":  `[{"id":1,"text":"a","done":false},{"id":2,"text":"b","done":true}]`,
	}
	for name, content := range forms {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "f.json")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			l, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			tasks := l.Tasks()
			if len(tasks) != 2 {
				t.Fatalf("got %d tasks, want 2", len(tasks))
			}
			for _, task := range tasks {
				if task.Tags != nil {
					t.Errorf("task %d has tags %v", task.ID, task.Tags)
				}
			}
			if err := l.Save(path); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			if strings.Contains(string(data), "tags") {
				t.Errorf("saved file has tags:\n%s", data)
			}
		})
	}
}

func TestLoadTags(t *testing.T) {
	file := func(tags string) string {
		return `{"next_id": 8, "tasks": [{"id":1,"text":"a","done":false},{"id":7,"text":"b","done":false,"tags":` + tags + `}]}`
	}
	tests := []struct {
		name string
		tags string
		want []string
		bad  bool
	}{
		{name: "valid", tags: `["a","b"]`, want: []string{"a", "b"}},
		{name: "unsorted is sorted", tags: `["b","a"]`, want: []string{"a", "b"}},
		{name: "empty list", tags: `[]`},
		{name: "null", tags: `null`},
		{name: "exactly 10", tags: `["a","b","c","d","e","f","g","h","i","j"]`, want: strings.Split("a b c d e f g h i j", " ")},
		{name: "11", tags: `["a","b","c","d","e","f","g","h","i","j","k"]`, bad: true},
		{name: "duplicate", tags: `["a","a"]`, bad: true},
		{name: "upper case", tags: `["A"]`, bad: true},
		{name: "hash", tags: `["#a"]`, bad: true},
		{name: "empty tag", tags: `[""]`, bad: true},
		{name: "leading dash", tags: `["-a"]`, bad: true},
		{name: "too long", tags: `["` + strings.Repeat("a", 33) + `"]`, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "f.json")
			if err := os.WriteFile(path, []byte(file(tt.tags)), 0o600); err != nil {
				t.Fatal(err)
			}
			l, err := Load(path)
			if tt.bad {
				if !errors.Is(err, ErrInvalidFile) || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "(ID 7)") {
					t.Fatalf("err = %v, want ErrInvalidFile naming the file and ID 7", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := l.Tasks()[1].Tags; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("tags = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSaveLoadTags(t *testing.T) {
	l := listWith(t, "work", "a-1")
	if _, err := l.Add("y"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "f.json")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Tasks(), l.Tasks()) {
		t.Errorf("loaded %v, want %v", got.Tasks(), l.Tasks())
	}
}

func TestLoadTagErrorForm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")
	data := `{"next_id":9,"tasks":[],"archived":[{"id":3,"text":"a","tags":["A"]}]}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if !errors.Is(err, ErrInvalidFile) || !strings.HasPrefix(err.Error(), path+": archived task 1 (ID 3): ") {
		t.Errorf("err = %v", err)
	}
}

func TestTagRejectsControlCharacters(t *testing.T) {
	l := &List{}
	task, _ := l.Add("x")
	for _, tag := range []string{"a\x1bb", "\x1b[31m", "a b", "a\x7f", "a\nb"} {
		if _, err := l.Tag(task.ID, tag); !errors.Is(err, ErrInvalidTag) {
			t.Errorf("%q: err %v, want ErrInvalidTag", tag, err)
		}
	}
}
