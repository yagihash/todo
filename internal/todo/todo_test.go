package todo

import (
	"errors"
	"reflect"
	"testing"
)

func TestAdd(t *testing.T) {
	tests := []struct {
		name    string
		texts   []string
		want    []Task
		wantErr []error
	}{
		{
			name:  "one task",
			texts: []string{"buy milk"},
			want:  []Task{{ID: 1, Text: "buy milk"}},
		},
		{
			name:  "ids increase from 1",
			texts: []string{"a", "b", "c"},
			want:  []Task{{ID: 1, Text: "a"}, {ID: 2, Text: "b"}, {ID: 3, Text: "c"}},
		},
		{
			name:    "empty text is refused",
			texts:   []string{""},
			want:    nil,
			wantErr: []error{ErrEmptyText},
		},
		{
			name:    "blank text is refused",
			texts:   []string{" \t\n"},
			want:    nil,
			wantErr: []error{ErrEmptyText},
		},
		{
			name:    "a refused text does not use an ID",
			texts:   []string{"a", "", "b"},
			want:    []Task{{ID: 1, Text: "a"}, {ID: 2, Text: "b"}},
			wantErr: []error{nil, ErrEmptyText, nil},
		},
		{
			name:  "text is trimmed",
			texts: []string{"  write tests  "},
			want:  []Task{{ID: 1, Text: "write tests"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			added := 0 // position of the next task in tt.want
			for i, text := range tt.texts {
				var wantErr error
				if i < len(tt.wantErr) {
					wantErr = tt.wantErr[i]
				}
				got, err := l.Add(text)
				if !errors.Is(err, wantErr) {
					t.Fatalf("Add(%q) error = %v, want %v", text, err, wantErr)
				}
				if err != nil {
					continue
				}
				if added >= len(tt.want) {
					t.Fatalf("Add(%q) = %+v, but no more tasks are expected", text, got)
				}
				if got != tt.want[added] {
					t.Errorf("Add(%q) = %+v, want %+v", text, got, tt.want[added])
				}
				added++
			}
			if got := l.Tasks(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Tasks() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDone(t *testing.T) {
	tests := []struct {
		name    string
		id      int
		wantErr error
		want    []Task
	}{
		{"first", 1, nil, []Task{{1, "a", true}, {2, "b", false}}},
		{"second", 2, nil, []Task{{1, "a", false}, {2, "b", true}}},
		{"zero", 0, ErrNotFound, []Task{{1, "a", false}, {2, "b", false}}},
		{"negative", -1, ErrNotFound, []Task{{1, "a", false}, {2, "b", false}}},
		{"unknown", 3, ErrNotFound, []Task{{1, "a", false}, {2, "b", false}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			for _, text := range []string{"a", "b"} {
				if _, err := l.Add(text); err != nil {
					t.Fatal(err)
				}
			}
			if err := l.Done(tt.id); !errors.Is(err, tt.wantErr) {
				t.Fatalf("Done(%d) error = %v, want %v", tt.id, err, tt.wantErr)
			}
			if got := l.Tasks(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Tasks() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDoneTwice(t *testing.T) {
	var l List
	if _, err := l.Add("a"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := l.Done(1); err != nil {
			t.Fatalf("Done(1) = %v", err)
		}
	}
}

func TestTasksIsACopy(t *testing.T) {
	var l List
	if _, err := l.Add("a"); err != nil {
		t.Fatal(err)
	}
	l.Tasks()[0].Text = "changed"
	if got := l.Tasks()[0].Text; got != "a" {
		t.Errorf("Text = %q, want %q", got, "a")
	}
}

func TestEmptyList(t *testing.T) {
	var l List
	if got := l.Tasks(); len(got) != 0 {
		t.Errorf("Tasks() = %+v, want empty", got)
	}
}
