package todo

import (
	"reflect"
	"testing"
	"time"
)

func statsList(t *testing.T, tasks ...Task) *List {
	t.Helper()
	l := &List{}
	l.tasks = append(l.tasks, tasks...)
	return l
}

func day(t *testing.T, y int, m time.Month, d int) Date {
	t.Helper()
	date, err := NewDate(y, m, d)
	if err != nil {
		t.Fatal(err)
	}
	return date
}

func TestStatsEmpty(t *testing.T) {
	got := (&List{}).Stats(time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local))
	if !reflect.DeepEqual(got, Stats{}) {
		t.Errorf("Stats() = %+v, want all zero", got)
	}
	if got.Tags != nil {
		t.Errorf("Tags = %v, want nil", got.Tags)
	}
}

func TestStatsDoneAndOpen(t *testing.T) {
	l := statsList(t, Task{ID: 1}, Task{ID: 2, Done: true}, Task{ID: 3}, Task{ID: 4, Done: true}, Task{ID: 5, Done: true})
	got := l.Stats(time.Date(2026, 5, 10, 0, 0, 0, 0, time.Local))
	if got.Total != 5 || got.Done != 3 || got.Open != 2 || got.Done+got.Open != got.Total {
		t.Errorf("Stats() = %+v, want total 5, done 3, open 2", got)
	}
}

func TestStatsOverdueDayBoundary(t *testing.T) {
	l := statsList(t,
		Task{ID: 1, Due: day(t, 2026, 5, 10)},            // today
		Task{ID: 2, Due: day(t, 2026, 5, 9)},             // yesterday
		Task{ID: 3, Due: day(t, 2026, 5, 11)},            // tomorrow
		Task{ID: 4, Done: true, Due: day(t, 2026, 5, 1)}, // done, never overdue
		Task{ID: 5}, // no date
	)
	for _, tc := range []struct {
		name string
		now  time.Time
		want int
	}{
		{"start of day", time.Date(2026, 5, 10, 0, 0, 0, 0, time.Local), 1},
		{"end of day", time.Date(2026, 5, 10, 23, 59, 59, 0, time.Local), 1},
		{"next day", time.Date(2026, 5, 11, 0, 0, 0, 0, time.Local), 2},
	} {
		if got := l.Stats(tc.now).Overdue; got != tc.want {
			t.Errorf("%s: Overdue = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestStatsOverdueMonthEnd(t *testing.T) {
	l := statsList(t,
		Task{ID: 1, Due: day(t, 2026, 1, 31)},
		Task{ID: 2, Due: day(t, 2026, 2, 28)},
		Task{ID: 3, Due: day(t, 2026, 3, 1)},
	)
	if got := l.Stats(time.Date(2026, 2, 28, 10, 0, 0, 0, time.Local)).Overdue; got != 1 {
		t.Errorf("on Feb 28: Overdue = %d, want 1", got)
	}
	if got := l.Stats(time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)).Overdue; got != 2 {
		t.Errorf("on Mar 1: Overdue = %d, want 2", got)
	}
}

func TestStatsOverdueYearOutOfRange(t *testing.T) {
	l := statsList(t, Task{ID: 1, Due: day(t, 2026, 5, 9)})
	if got := l.Stats(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)).Overdue; got != 0 {
		t.Errorf("Overdue = %d, want 0", got)
	}
}

func TestStatsTags(t *testing.T) {
	l := statsList(t,
		Task{ID: 1, Tags: []string{"work", "home"}},
		Task{ID: 2, Tags: []string{"work"}, Done: true},
		Task{ID: 3},
		Task{ID: 4, Tags: []string{"a", "home", "work"}},
	)
	got := l.Stats(time.Date(2026, 5, 10, 0, 0, 0, 0, time.Local)).Tags
	want := []TagCount{{"a", 1}, {"home", 2}, {"work", 3}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Tags = %v, want %v", got, want)
	}
}

func TestStatsNoTags(t *testing.T) {
	l := statsList(t, Task{ID: 1}, Task{ID: 2, Done: true})
	if got := l.Stats(time.Now()).Tags; len(got) != 0 {
		t.Errorf("Tags = %v, want none", got)
	}
}
