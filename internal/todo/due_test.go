package todo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustDate(t *testing.T, y int, m time.Month, d int) Date {
	t.Helper()
	date, err := NewDate(y, m, d)
	if err != nil {
		t.Fatal(err)
	}
	return date
}

func TestParseDue(t *testing.T) {
	utc := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 13, 30, 0, 0, time.UTC) }
	tests := []struct {
		name string
		in   string
		now  time.Time
		want string // "" for an error
	}{
		{"iso", "2026-03-15", utc(2026, 1, 1), "2026-03-15"},
		{"iso in the past", "2020-01-01", utc(2026, 1, 1), "2020-01-01"},
		{"leap day in a leap year", "2028-02-29", utc(2026, 1, 1), "2028-02-29"},
		{"leap day in a common year", "2026-02-29", utc(2026, 1, 1), ""},
		{"feb 28 in a common year", "2026-02-28", utc(2026, 1, 1), "2026-02-28"},
		{"feb 30", "2026-02-30", utc(2026, 1, 1), ""},
		{"month 13", "2026-13-01", utc(2026, 1, 1), ""},
		{"short month", "2026-1-05", utc(2026, 1, 1), ""},
		{"slashes", "2026/01/05", utc(2026, 1, 1), ""},
		{"empty", "", utc(2026, 1, 1), ""},
		{"space around", " today", utc(2026, 1, 1), ""},
		{"upper case", "Today", utc(2026, 1, 1), ""},
		{"today", "today", utc(2026, 5, 20), "2026-05-20"},
		{"tomorrow", "tomorrow", utc(2026, 5, 20), "2026-05-21"},
		{"tomorrow at a month end", "tomorrow", utc(2026, 4, 30), "2026-05-01"},
		{"tomorrow at a year end", "tomorrow", utc(2026, 12, 31), "2027-01-01"},
		{"+0d", "+0d", utc(2026, 5, 20), "2026-05-20"},
		{"+1d on Jan 31", "+1d", utc(2026, 1, 31), "2026-02-01"},
		{"+1d on Feb 28, common year", "+1d", utc(2026, 2, 28), "2026-03-01"},
		{"+1d on Feb 28, leap year", "+1d", utc(2028, 2, 28), "2028-02-29"},
		{"+30d across the year", "+30d", utc(2026, 12, 15), "2027-01-14"},
		{"+3650d", "+3650d", utc(2026, 1, 1), "2035-12-30"},
		{"+3651d", "+3651d", utc(2026, 1, 1), ""},
		{"+d", "+d", utc(2026, 1, 1), ""},
		{"+-1d", "+-1d", utc(2026, 1, 1), ""},
		{"+1", "+1", utc(2026, 1, 1), ""},
		{"1d", "1d", utc(2026, 1, 1), ""},
		{"+99999999999999999999d", "+99999999999999999999d", utc(2026, 1, 1), ""},
		// 2026-05-20 is a Wednesday.
		{"mon from Wed", "mon", utc(2026, 5, 20), "2026-05-25"},
		{"wed from Wed is a week away", "wed", utc(2026, 5, 20), "2026-05-27"},
		{"thu from Wed", "thu", utc(2026, 5, 20), "2026-05-21"},
		{"sun from Wed", "sun", utc(2026, 5, 20), "2026-05-24"},
		{"sat from Sun", "sat", utc(2026, 5, 24), "2026-05-30"},
		{"mon from Sun", "mon", utc(2026, 5, 24), "2026-05-25"},
		{"fri across a year end", "fri", utc(2026, 12, 30), "2027-01-01"},
		{"full weekday name", "monday", utc(2026, 5, 20), ""},
		{"nonsense", "soon", utc(2026, 5, 20), ""},
	}
	if len(tests) < 20 {
		t.Fatal("too few cases")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseDue(tt.in, tt.now)
			if tt.want == "" {
				if !errors.Is(err, ErrInvalidDue) {
					t.Fatalf("ParseDue(%q) = %q, %v; want ErrInvalidDue", tt.in, got, err)
				}
				if !got.IsZero() {
					t.Errorf("date = %q with an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDue(%q): %v", tt.in, err)
			}
			if got.String() != tt.want {
				t.Errorf("ParseDue(%q, %s) = %s, want %s", tt.in, tt.now.Format(time.DateOnly), got, tt.want)
			}
		})
	}
}

func TestParseDueDaylightSaving(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("no tzdata: %v", err)
	}
	// Clocks went forward on 2026-03-08 at 02:00, so that day has 23 hours.
	tests := []struct {
		now  time.Time
		in   string
		want string
	}{
		{time.Date(2026, 3, 7, 23, 30, 0, 0, ny), "tomorrow", "2026-03-08"},
		{time.Date(2026, 3, 7, 23, 30, 0, 0, ny), "+2d", "2026-03-09"},
		{time.Date(2026, 3, 8, 0, 30, 0, 0, ny), "+1d", "2026-03-09"},
		{time.Date(2026, 3, 8, 23, 59, 0, 0, ny), "tomorrow", "2026-03-09"},
		{time.Date(2026, 3, 6, 12, 0, 0, 0, ny), "mon", "2026-03-09"},
		// The same instant is the next day in UTC: now's location decides.
		{time.Date(2026, 3, 7, 23, 30, 0, 0, ny), "today", "2026-03-07"},
		{time.Date(2026, 3, 7, 23, 30, 0, 0, ny).UTC(), "today", "2026-03-08"},
	}
	for _, tt := range tests {
		got, err := ParseDue(tt.in, tt.now)
		if err != nil || got.String() != tt.want {
			t.Errorf("ParseDue(%q, %v) = %q, %v; want %s", tt.in, tt.now, got, err, tt.want)
		}
	}
}

func TestNewDate(t *testing.T) {
	for _, tt := range []struct {
		y, m, d int
		ok      bool
	}{
		{2026, 1, 31, true}, {2028, 2, 29, true}, {2026, 2, 29, false}, {2026, 4, 31, false},
		{2026, 0, 1, false}, {2026, 1, 0, false}, {-1, 1, 1, false}, {10000, 1, 1, false}, {0, 1, 1, true},
	} {
		_, err := NewDate(tt.y, time.Month(tt.m), tt.d)
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrInvalidDue)) {
			t.Errorf("NewDate(%d, %d, %d) err = %v, want ok=%v", tt.y, tt.m, tt.d, err, tt.ok)
		}
	}
}

func TestDateCompare(t *testing.T) {
	a, b := Date{2026, 1, 31}, Date{2026, 2, 1}
	if a.Compare(b) != -1 || b.Compare(a) != 1 || a.Compare(a) != 0 {
		t.Error("Compare is wrong within a year")
	}
	if (Date{}).Compare(a) != -1 || a.Compare(Date{2027, 1, 1}) != -1 || (Date{2026, 3, 2}).Compare(Date{2026, 3, 1}) != 1 {
		t.Error("Compare is wrong")
	}
}

func TestSetDue(t *testing.T) {
	l := &List{}
	l.Add("a")
	l.Add("b")
	d := mustDate(t, 2026, 7, 4)
	got, err := l.SetDue(2, d)
	if err != nil || got.Due != d {
		t.Fatalf("SetDue = %+v, %v", got, err)
	}
	if ts := l.Tasks(); !ts[0].Due.IsZero() || ts[1].Due != d {
		t.Errorf("tasks = %+v", ts)
	}
	if got, err := l.ClearDue(2); err != nil || !got.Due.IsZero() {
		t.Errorf("ClearDue = %+v, %v", got, err)
	}
	l.SetDue(1, d)
	if _, err := l.SetDue(1, Date{}); err != nil || !l.Tasks()[0].Due.IsZero() {
		t.Errorf("zero value did not clear: %v", err)
	}
	for _, id := range []int{0, 3, -1} {
		if _, err := l.SetDue(id, d); !errors.Is(err, ErrNotFound) {
			t.Errorf("SetDue(%d) err = %v, want ErrNotFound", id, err)
		}
		if _, err := l.ClearDue(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("ClearDue(%d) err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestDueRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := &List{}
	l.Add("a")
	l.Add("b")
	l.Add("c")
	l.SetDue(1, mustDate(t, 2028, 2, 29))
	l.SetDue(3, mustDate(t, 2026, 12, 31))
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if n := strings.Count(string(data), `"due"`); n != 2 || !strings.Contains(string(data), `"due": "2028-02-29"`) {
		t.Errorf("file has %d due fields:\n%s", n, data)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !sameTasks(got.Tasks(), l.Tasks()) || got.Tasks()[0].Due.String() != "2028-02-29" || !got.Tasks()[1].Due.IsZero() {
		t.Errorf("load gave %+v, saved %+v", got.Tasks(), l.Tasks())
	}
}

func TestLoadDue(t *testing.T) {
	tests := []struct {
		name, due string
		want      string
		ok        bool
	}{
		{"valid", `"2026-03-15"`, "2026-03-15", true},
		{"null", `null`, "", true},
		{"empty", `""`, "", false},
		{"feb 30", `"2026-02-30"`, "", false},
		{"relative word", `"today"`, "", false},
		{"short", `"2026-3-5"`, "", false},
		{"number", `20260315`, "", false},
		{"time attached", `"2026-03-15T00:00:00Z"`, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			body := `{"next_id":10,"tasks":[{"id":1,"text":"a","done":false},{"id":7,"text":"b","done":false,"due":` + tt.due + `}]}`
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			l, err := Load(path)
			if tt.ok {
				if err != nil {
					t.Fatal(err)
				}
				if got := l.Tasks()[1].Due.String(); got != tt.want {
					t.Errorf("due = %q, want %q", got, tt.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "task 7") || !strings.Contains(err.Error(), path) {
				t.Fatalf("err = %v, want one naming the file and task 7", err)
			}
			if !errors.Is(err, ErrInvalidDue) {
				t.Errorf("err = %v, want ErrInvalidDue", err)
			}
			if !errors.Is(err, ErrInvalidFile) {
				t.Errorf("err = %v, want ErrInvalidFile", err)
			}
		})
	}
}

func TestNoDueFileUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	os.WriteFile(path, []byte(`[{"id":1,"text":"a","done":false}]`), 0o600)
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	l.Save(path)
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "due") {
		t.Errorf("file mentions due:\n%s", data)
	}
}

func TestDateUnmarshalText(t *testing.T) {
	var d Date
	if err := d.UnmarshalText([]byte("2026-03-04")); err != nil || d.String() != "2026-03-04" {
		t.Fatalf("got %v, %v", d, err)
	}
	if err := d.UnmarshalText(nil); err != nil || !d.IsZero() {
		t.Fatalf("empty: got %v, %v", d, err)
	}
	if err := d.UnmarshalText([]byte("2026-02-30")); !errors.Is(err, ErrInvalidDue) {
		t.Errorf("err %v, want ErrInvalidDue", err)
	}
}

func TestParseDueLeadingZeros(t *testing.T) {
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	for _, s := range []string{"+00d", "+01d", "+0010d"} {
		if _, err := ParseDue(s, now); !errors.Is(err, ErrInvalidDue) {
			t.Errorf("%s: err %v, want ErrInvalidDue", s, err)
		}
	}
	if d, err := ParseDue("+0d", now); err != nil || d.String() != "2026-03-04" {
		t.Errorf("+0d: %v, %v", d, err)
	}
}

func TestTaskOverdue(t *testing.T) {
	today, _ := NewDate(2026, 3, 4)
	yest, _ := NewDate(2026, 3, 3)
	for _, c := range []struct {
		t    Task
		want bool
	}{
		{Task{Due: yest}, true},
		{Task{Due: today}, false},
		{Task{Due: yest, Done: true}, false},
		{Task{}, false},
	} {
		if got := c.t.Overdue(today); got != c.want {
			t.Errorf("%+v: %v", c.t, got)
		}
	}
}
