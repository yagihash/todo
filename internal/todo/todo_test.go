package todo

import (
	"errors"
	"path/filepath"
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
				if !reflect.DeepEqual(got, tt.want[added]) {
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
		{"first", 1, nil, []Task{{ID: 1, Text: "a", Done: true}, {ID: 2, Text: "b", Done: false}}},
		{"second", 2, nil, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"zero", 0, ErrNotFound, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}}},
		{"negative", -1, ErrNotFound, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}}},
		{"unknown", 3, ErrNotFound, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}}},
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

func threeTasks(t *testing.T) *List {
	t.Helper()
	var l List
	for _, text := range []string{"a", "b", "c"} {
		if _, err := l.Add(text); err != nil {
			t.Fatal(err)
		}
	}
	return &l
}

func TestRemove(t *testing.T) {
	tests := []struct {
		name     string
		id       int
		wantTask Task
		wantErr  error
		want     []Task
	}{
		{"first", 1, Task{ID: 1, Text: "a", Done: false}, nil, []Task{{ID: 2, Text: "b", Done: false}, {ID: 3, Text: "c", Done: false}}},
		{"middle", 2, Task{ID: 2, Text: "b", Done: false}, nil, []Task{{ID: 1, Text: "a", Done: false}, {ID: 3, Text: "c", Done: false}}},
		{"last", 3, Task{ID: 3, Text: "c", Done: false}, nil, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}}},
		{"unknown", 4, Task{}, ErrNotFound, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}, {ID: 3, Text: "c", Done: false}}},
		{"zero", 0, Task{}, ErrNotFound, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}, {ID: 3, Text: "c", Done: false}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := threeTasks(t)
			got, err := l.Remove(tt.id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Remove(%d) error = %v, want %v", tt.id, err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.wantTask) {
				t.Errorf("Remove(%d) = %+v, want %+v", tt.id, got, tt.wantTask)
			}
			if tasks := l.Tasks(); !reflect.DeepEqual(tasks, tt.want) {
				t.Errorf("Tasks() = %+v, want %+v", tasks, tt.want)
			}
		})
	}
}

func TestRemoveNotFoundMessage(t *testing.T) {
	l := threeTasks(t)
	_, err := l.Remove(9)
	if err == nil || err.Error() != "task 9: not found" {
		t.Errorf("Remove(9) error = %v, want %q", err, "task 9: not found")
	}
}

func TestIDsAfterRemove(t *testing.T) {
	tests := []struct {
		name   string
		remove int
		reload bool
		wantID int
	}{
		{"first", 1, false, 4},
		{"middle", 2, false, 4},
		{"last", 3, false, 4},
		{"first, reloaded", 1, true, 4},
		{"middle, reloaded", 2, true, 4},
		// The file keeps the counter, so the ID of a removed last task is not
		// given out again after a reload.
		{"last, reloaded", 3, true, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := threeTasks(t)
			if _, err := l.Remove(tt.remove); err != nil {
				t.Fatal(err)
			}
			if tt.reload {
				path := filepath.Join(t.TempDir(), "todos.json")
				if err := l.Save(path); err != nil {
					t.Fatal(err)
				}
				var err error
				if l, err = Load(path); err != nil {
					t.Fatal(err)
				}
			}
			got, err := l.Add("new")
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != tt.wantID {
				t.Errorf("Add after Remove(%d) got ID %d, want %d", tt.remove, got.ID, tt.wantID)
			}
		})
	}
}

func TestEdit(t *testing.T) {
	tests := []struct {
		name     string
		id       int
		text     string
		wantTask Task
		wantErr  error
		want     []Task
	}{
		{"change", 1, "x", Task{ID: 1, Text: "x", Done: false}, nil, []Task{{ID: 1, Text: "x", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"trimmed", 1, "  x y \t", Task{ID: 1, Text: "x y", Done: false}, nil, []Task{{ID: 1, Text: "x y", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"keeps done", 2, "x", Task{ID: 2, Text: "x", Done: true}, nil, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "x", Done: true}}},
		{"empty", 1, "", Task{}, ErrEmptyText, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"white space", 2, " \t\n", Task{}, ErrEmptyText, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"unknown", 3, "x", Task{}, ErrNotFound, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"unknown and empty", 3, "", Task{}, ErrEmptyText, []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			for _, text := range []string{"a", "b"} {
				if _, err := l.Add(text); err != nil {
					t.Fatal(err)
				}
			}
			if err := l.Done(2); err != nil {
				t.Fatal(err)
			}
			got, err := l.Edit(tt.id, tt.text)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Edit(%d, %q) error = %v, want %v", tt.id, tt.text, err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.wantTask) {
				t.Errorf("Edit(%d, %q) = %+v, want %+v", tt.id, tt.text, got, tt.wantTask)
			}
			if tasks := l.Tasks(); !reflect.DeepEqual(tasks, tt.want) {
				t.Errorf("Tasks() = %+v, want %+v", tasks, tt.want)
			}
		})
	}
}

func TestSetDone(t *testing.T) {
	// The list holds 1 "a" (not done) and 2 "b" (done).
	tests := []struct {
		name     string
		id       int
		done     bool
		wantTask Task
		wantErr  error
		wantMsg  string
		want     []Task
	}{
		{"not done to done", 1, true, Task{ID: 1, Text: "a", Done: true}, nil, "", []Task{{ID: 1, Text: "a", Done: true}, {ID: 2, Text: "b", Done: true}}},
		{"done to not done", 2, false, Task{ID: 2, Text: "b", Done: false}, nil, "", []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: false}}},
		{"done twice", 2, true, Task{ID: 2, Text: "b", Done: true}, nil, "", []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"not done twice", 1, false, Task{ID: 1, Text: "a", Done: false}, nil, "", []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"unknown", 3, true, Task{}, ErrNotFound, "task 3: not found", []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
		{"zero", 0, false, Task{}, ErrNotFound, "task 0: not found", []Task{{ID: 1, Text: "a", Done: false}, {ID: 2, Text: "b", Done: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l List
			for _, text := range []string{"a", "b"} {
				if _, err := l.Add(text); err != nil {
					t.Fatal(err)
				}
			}
			if err := l.Done(2); err != nil {
				t.Fatal(err)
			}
			got, err := l.SetDone(tt.id, tt.done)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("SetDone(%d, %v) error = %v, want %v", tt.id, tt.done, err, tt.wantErr)
			}
			if err != nil && err.Error() != tt.wantMsg {
				t.Errorf("error message = %q, want %q", err.Error(), tt.wantMsg)
			}
			if !reflect.DeepEqual(got, tt.wantTask) {
				t.Errorf("SetDone(%d, %v) = %+v, want %+v", tt.id, tt.done, got, tt.wantTask)
			}
			if tasks := l.Tasks(); !reflect.DeepEqual(tasks, tt.want) {
				t.Errorf("Tasks() = %+v, want %+v", tasks, tt.want)
			}
		})
	}
}

func TestClone(t *testing.T) {
	l := &List{}
	for _, s := range []string{"a", "b"} {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	c := l.Clone()
	if _, err := l.Remove(2); err != nil {
		t.Fatal(err)
	}
	if got := c.Tasks(); len(got) != 2 || got[1].Text != "b" {
		t.Fatalf("clone = %+v", got)
	}
	got, err := c.Add("c")
	if err != nil || got.ID != 3 {
		t.Fatalf("Add on clone = %+v, %v", got, err)
	}
}

func fiveTasks(t *testing.T) *List {
	t.Helper()
	var l List
	for _, text := range []string{"a", "b", "c", "d", "e"} {
		if _, err := l.Add(text); err != nil {
			t.Fatal(err)
		}
	}
	l.Done(2)
	return &l
}

func TestMove(t *testing.T) {
	tests := []struct {
		name      string
		id, place int
		want      []int
	}{
		{"to first", 4, 1, []int{4, 1, 2, 3, 5}},
		{"to last", 2, 5, []int{1, 3, 4, 5, 2}},
		{"same place", 3, 3, []int{1, 2, 3, 4, 5}},
		{"middle", 1, 3, []int{2, 3, 1, 4, 5}},
		{"up by one", 4, 3, []int{1, 2, 4, 3, 5}},
		{"down by one", 2, 3, []int{1, 3, 2, 4, 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := fiveTasks(t)
			before := map[int]Task{}
			for _, task := range l.Tasks() {
				before[task.ID] = task
			}
			got, err := l.Move(tt.id, tt.place)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, before[tt.id]) {
				t.Errorf("returned %+v, want %+v", got, before[tt.id])
			}
			var gotIDs []int
			for _, task := range l.Tasks() {
				gotIDs = append(gotIDs, task.ID)
				if !reflect.DeepEqual(task, before[task.ID]) {
					t.Errorf("task changed: %+v, was %+v", task, before[task.ID])
				}
			}
			if !reflect.DeepEqual(gotIDs, tt.want) {
				t.Errorf("order = %v, want %v", gotIDs, tt.want)
			}
		})
	}
}

func TestMoveEveryPlace(t *testing.T) {
	for id := 1; id <= 5; id++ {
		for place := 1; place <= 5; place++ {
			l := fiveTasks(t)
			orig := l.Tasks()
			var want []Task
			for _, task := range orig {
				if task.ID != id {
					want = append(want, task)
				}
			}
			want = append(want[:place-1], append([]Task{orig[id-1]}, want[place-1:]...)...)
			if _, err := l.Move(id, place); err != nil {
				t.Fatalf("Move(%d, %d): %v", id, place, err)
			}
			if got := l.Tasks(); !reflect.DeepEqual(got, want) {
				t.Errorf("Move(%d, %d): got %+v, want %+v", id, place, got, want)
			}
		}
	}
}

func TestMoveErrors(t *testing.T) {
	for _, place := range []int{0, -1, 6, 100} {
		l := fiveTasks(t)
		orig := l.Tasks()
		if _, err := l.Move(2, place); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("Move(2, %d) error = %v, want a range error", place, err)
		}
		if !reflect.DeepEqual(l.Tasks(), orig) {
			t.Errorf("Move(2, %d) changed the list", place)
		}
	}
	l := fiveTasks(t)
	if _, err := l.Move(9, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("Move(9, 1) error = %v, want ErrNotFound", err)
	}
	var empty List
	if _, err := empty.Move(1, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("empty Move error = %v, want ErrNotFound", err)
	}
}

func TestOrderKeptAfterMove(t *testing.T) {
	l := fiveTasks(t)
	if _, err := l.Move(5, 1); err != nil { // 5 1 2 3 4
		t.Fatal(err)
	}
	if err := l.Done(3); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Edit(1, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Remove(2); err != nil {
		t.Fatal(err)
	}
	task, err := l.Add("f")
	if err != nil {
		t.Fatal(err)
	}
	if task.ID != 6 {
		t.Errorf("ID = %d, want 6", task.ID)
	}
	var got []int
	for _, task := range l.Tasks() {
		got = append(got, task.ID)
	}
	if want := []int{5, 1, 3, 4, 6}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}
