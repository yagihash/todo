package todo

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fixClock makes the clock return now until the test ends.
func fixClock(t *testing.T, now time.Time) {
	t.Helper()
	old := clock
	clock = func() time.Time { return now }
	t.Cleanup(func() { clock = old })
}

func date(t *testing.T, y int, m time.Month, d int) Date {
	t.Helper()
	got, err := NewDate(y, m, d)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestParseRepeat(t *testing.T) {
	for _, ok := range []string{"daily", "weekly", "monthly", "every 1d", "every 2d", "every 365d"} {
		if got, err := ParseRepeat(ok); err != nil || got != ok {
			t.Errorf("ParseRepeat(%q) = %q, %v", ok, got, err)
		}
	}
	for _, bad := range []string{"", "hourly", "every 0d", "every 366d", "every 07d", "every -1d", "every +1d", "every d", "every 1", "every  1d", "Daily", " daily", "every 1D", "every 99999999999999999999d"} {
		if _, err := ParseRepeat(bad); !errors.Is(err, ErrInvalidRepeat) {
			t.Errorf("ParseRepeat(%q) error = %v, want ErrInvalidRepeat", bad, err)
		}
	}
}

func TestSetRepeat(t *testing.T) {
	var l List
	task, _ := l.Add("water plants")
	got, err := l.SetRepeat(task.ID, "weekly")
	if err != nil || got.Repeat != "weekly" {
		t.Fatalf("SetRepeat = %+v, %v", got, err)
	}
	if _, err := l.SetRepeat(task.ID, "every 0d"); !errors.Is(err, ErrInvalidRepeat) {
		t.Errorf("error = %v", err)
	}
	if l.Tasks()[0].Repeat != "weekly" {
		t.Error("a failed SetRepeat changed the task")
	}
	if _, err := l.SetRepeat(99, "daily"); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v", err)
	}
	if _, err := l.ClearRepeat(99); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v", err)
	}
	if got, err := l.ClearRepeat(task.ID); err != nil || got.Repeat != "" {
		t.Errorf("ClearRepeat = %+v, %v", got, err)
	}
}

func TestDoneAddsNext(t *testing.T) {
	fixClock(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	var l List
	a, _ := l.Add("a")
	b, _ := l.Add("b")
	l.Tag(a.ID, "home", "chore")
	l.SetPriority(a.ID, "high")
	l.SetNote(a.ID, "line1\nline2")
	l.SetRepeat(a.ID, "every 3d")
	l.SetDue(a.ID, date(t, 2026, 12, 30))

	if err := l.Done(a.ID); err != nil {
		t.Fatal(err)
	}
	tasks := l.Tasks()
	if len(tasks) != 3 || tasks[0].ID != a.ID || tasks[2].ID != b.ID {
		t.Fatalf("tasks = %+v", tasks)
	}
	want := Task{ID: 3, Text: "a", Tags: []string{"chore", "home"}, Priority: "high", Note: "line1\nline2", Repeat: "every 3d", Due: date(t, 2027, 1, 2)}
	got := tasks[1]
	if got.ID != want.ID || got.Text != want.Text || got.Done || !slices.Equal(got.Tags, want.Tags) ||
		got.Priority != want.Priority || got.Note != want.Note || got.Repeat != want.Repeat || got.Due != want.Due {
		t.Errorf("new task = %+v, want %+v", got, want)
	}
	if !tasks[0].Done {
		t.Error("the task is not done")
	}
	// The tags are not shared.
	l.Untag(tasks[0].ID, "home")
	if len(l.Tasks()[1].Tags) != 2 {
		t.Error("the new task shares tags")
	}

	// Done again adds nothing; not done then done adds another.
	l.SetDone(a.ID, true)
	if len(l.Tasks()) != 3 {
		t.Errorf("done twice: %d tasks", len(l.Tasks()))
	}
	l.SetDone(a.ID, false)
	if len(l.Tasks()) != 3 {
		t.Errorf("not done: %d tasks", len(l.Tasks()))
	}
	l.SetDone(a.ID, true)
	if ts := l.Tasks(); len(ts) != 4 || ts[1].ID != 4 || ts[1].Due != date(t, 2027, 1, 2) {
		t.Errorf("done again: %+v", ts)
	}
}

func TestDoneWithoutDueCountsFromToday(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	// 2026-03-08 23:30 in New York is the day before the clocks go forward at
	// 02:00 on the 8th; a daily step is the next calendar day.
	fixClock(t, time.Date(2026, 3, 8, 23, 30, 0, 0, ny))
	var l List
	a, _ := l.Add("a")
	l.SetRepeat(a.ID, "daily")
	l.Done(a.ID)
	if got := l.Tasks()[1].Due; got != date(t, 2026, 3, 9) {
		t.Errorf("due = %v, want 2026-03-09", got)
	}
	fixClock(t, time.Date(2026, 3, 7, 12, 0, 0, 0, ny))
	b, _ := l.Add("b")
	l.SetRepeat(b.ID, "every 2d")
	l.SetDue(b.ID, date(t, 2026, 3, 7))
	l.Done(b.ID)
	if got := l.Tasks()[3].Due; got != date(t, 2026, 3, 9) {
		t.Errorf("due across the change = %v, want 2026-03-09", got)
	}
}

func TestRepeatSteps(t *testing.T) {
	d := func(y int, m time.Month, day int) Date { return date(t, y, m, day) }
	tests := []struct {
		rule string
		from Date
		want Date
	}{
		{"daily", d(2026, 12, 31), d(2027, 1, 1)},
		{"daily", d(2028, 2, 28), d(2028, 2, 29)},
		{"weekly", d(2026, 12, 28), d(2027, 1, 4)},
		{"every 365d", d(2026, 1, 1), d(2027, 1, 1)},
		{"monthly", d(2026, 1, 31), d(2026, 2, 28)},
		{"monthly", d(2028, 1, 31), d(2028, 2, 29)},
		{"monthly", d(2028, 2, 29), d(2028, 3, 29)},
		{"monthly", d(2026, 2, 28), d(2026, 3, 28)},
		{"monthly", d(2026, 3, 31), d(2026, 4, 30)},
		{"monthly", d(2026, 12, 31), d(2027, 1, 31)},
		{"monthly", d(2026, 5, 15), d(2026, 6, 15)},
	}
	for _, tt := range tests {
		var l List
		task, _ := l.Add("x")
		l.SetRepeat(task.ID, tt.rule)
		l.SetDue(task.ID, tt.from)
		if err := l.Done(task.ID); err != nil {
			t.Fatal(err)
		}
		if got := l.Tasks()[1].Due; got != tt.want {
			t.Errorf("%s from %v = %v, want %v", tt.rule, tt.from, got, tt.want)
		}
	}
}

func TestRepeatNoDrift(t *testing.T) {
	// The clamped day is kept: Jan 31, Feb 28, Mar 28.
	var l List
	task, _ := l.Add("x")
	l.SetRepeat(task.ID, "monthly")
	l.SetDue(task.ID, date(t, 2026, 1, 31))
	l.Done(task.ID)
	l.Done(l.Tasks()[1].ID)
	if got := l.Tasks()[2].Due; got != date(t, 2026, 3, 28) {
		t.Errorf("second step = %v, want 2026-03-28", got)
	}
}

func TestRepeatFull(t *testing.T) {
	var l List
	task, _ := l.Add("x")
	l.SetRepeat(task.ID, "daily")
	l.nextID = MaxID
	before := l.Clone()
	_, err := l.SetDone(task.ID, true)
	if !errors.Is(err, ErrFull) {
		t.Fatalf("error = %v, want ErrFull", err)
	}
	if !sameTasks(l.Tasks(), before.Tasks()) || l.nextID != before.nextID {
		t.Error("a failed done changed the list")
	}
	// Without a repeat the task is still marked done.
	l.ClearRepeat(task.ID)
	if err := l.Done(task.ID); err != nil {
		t.Error(err)
	}
}

func TestRepeatPastYear9999(t *testing.T) {
	var l List
	task, _ := l.Add("x")
	l.SetRepeat(task.ID, "daily")
	l.SetDue(task.ID, date(t, 9999, 12, 31))
	if _, err := l.SetDone(task.ID, true); !errors.Is(err, ErrInvalidDue) {
		t.Fatalf("error = %v", err)
	}
	if l.Tasks()[0].Done || len(l.Tasks()) != 1 {
		t.Error("a failed done changed the list")
	}
}

func TestRepeatSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	var l List
	a, _ := l.Add("a")
	l.Add("b")
	l.SetRepeat(a.ID, "every 10d")
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Count(string(data), `"repeat"`) != 1 {
		t.Errorf("file: %s", data)
	}
	got, err := Load(path)
	if err != nil || got.Tasks()[0].Repeat != "every 10d" || got.Tasks()[1].Repeat != "" {
		t.Fatalf("Load = %+v, %v", got.Tasks(), err)
	}
	l.ClearRepeat(a.ID)
	l.Save(path)
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "repeat") {
		t.Errorf("repeat is saved when empty: %s", data)
	}
}

func TestLoadRejectsInvalidRepeat(t *testing.T) {
	for _, rule := range []string{"", "hourly", "every 0d", "every 366d", "Daily"} {
		path := filepath.Join(t.TempDir(), "todos.json")
		body := `{"next_id":2,"tasks":[{"id":1,"text":"a","done":false,"repeat":"` + rule + `"}]}`
		os.WriteFile(path, []byte(body), 0o644)
		_, err := Load(path)
		if rule == "" {
			if err != nil {
				t.Errorf("empty repeat: %v", err)
			}
			continue
		}
		if !errors.Is(err, ErrInvalidRepeat) || !errors.Is(err, ErrInvalidFile) {
			t.Errorf("rule %q: error = %v", rule, err)
		}
	}
}
