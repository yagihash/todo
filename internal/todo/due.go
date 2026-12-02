package todo

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// ErrInvalidDue is wrapped by the error ParseDue and NewDate return for a due
// date that is not valid, and by the error Load returns for one in a file.
var ErrInvalidDue = errors.New("invalid due date")

// Date is a calendar day without a time or a time zone. The zero value is "no
// date". It is comparable, so == works. In the file it is "YYYY-MM-DD".
type Date struct {
	year  int
	month time.Month
	day   int
}

// NewDate returns the date of the given day. A day that does not exist
// (2026-02-30) is an error wrapping ErrInvalidDue, as is a year outside 0 to
// 9999.
func NewDate(year int, month time.Month, day int) (Date, error) {
	if year < 0 || year > 9999 {
		return Date{}, fmt.Errorf("%04d-%02d-%02d: the year must be 0 to 9999: %w", year, int(month), day, ErrInvalidDue)
	}
	y, m, d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Date()
	if y != year || m != month || d != day {
		return Date{}, fmt.Errorf("%04d-%02d-%02d: no such day: %w", year, int(month), day, ErrInvalidDue)
	}
	return Date{year, month, day}, nil
}

// IsZero reports whether d is "no date".
func (d Date) IsZero() bool { return d == Date{} }

// String returns "YYYY-MM-DD", or "" for no date.
func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.year, int(d.month), d.day)
}

// Compare returns -1, 0 or 1 as d is before, the same day as, or after e. No
// date is before every date.
func (d Date) Compare(e Date) int {
	switch {
	case d == e:
		return 0
	case d.year != e.year:
		return cmpInt(d.year, e.year)
	case d.month != e.month:
		return cmpInt(int(d.month), int(e.month))
	}
	return cmpInt(d.day, e.day)
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	return 1
}

// MarshalText makes "YYYY-MM-DD" the JSON form. A task with no date is left
// out of the file by omitzero before this is called.
func (d Date) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// UnmarshalText reads "YYYY-MM-DD", or "" for no date. Anything else is an
// error wrapping ErrInvalidDue.
func (d *Date) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*d = Date{}
		return nil
	}
	date, err := parseISO(string(text))
	if err != nil {
		return err
	}
	*d = date
	return nil
}

// Overdue reports whether t is open and due before today. A task due today, a
// done task and a task without a due date are not overdue.
func (t Task) Overdue(today Date) bool {
	return !t.Done && !t.Due.IsZero() && t.Due.Compare(today) < 0
}

// parseISO reads exactly YYYY-MM-DD, a day that exists.
func parseISO(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Date{}, fmt.Errorf("due date %q: use YYYY-MM-DD: %w", s, ErrInvalidDue)
	}
	y, m, d := t.Date()
	return Date{y, m, d}, nil
}

// dateOf returns the Date of the calendar day y-m-d, counting past the end of
// the month (day 32 of January is February 1). It works on UTC days, so a
// daylight saving change cannot move it.
func dateOf(y int, m time.Month, d int) (Date, error) {
	y, m, d = time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Date()
	return NewDate(y, m, d)
}

// maxDueDays is the largest N of "+Nd".
const maxDueDays = 3650

var weekdays = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// ParseDue reads a due date. The forms, all in lowercase and with no space
// around them, are:
//
//	YYYY-MM-DD  that day (2026-02-30 is an error, as is a year after 9999)
//	today       the day of now
//	tomorrow    the day after today
//	+Nd         N days after today, N from 0 to 3650 (+0d is today), with no
//	            leading zeros (+01d is an error)
//	mon … sun   the next such day after today, never today: on a Monday,
//	            mon is 7 days away
//
// "Today" is the calendar day of now in now's own location, so now decides the
// day and ParseDue never reads the clock. Days are counted on the calendar, so
// a daylight saving change does not shift them. Anything else is an error
// wrapping ErrInvalidDue.
func ParseDue(s string, now time.Time) (Date, error) {
	y, m, d := now.Date()
	switch s {
	case "today":
		return dateOf(y, m, d)
	case "tomorrow":
		return dateOf(y, m, d+1)
	}
	if wd, ok := weekdays[s]; ok {
		ahead := (int(wd) - int(now.Weekday()) + 7) % 7
		if ahead == 0 {
			ahead = 7
		}
		return dateOf(y, m, d+ahead)
	}
	if len(s) >= 3 && s[0] == '+' && s[len(s)-1] == 'd' {
		digits := s[1 : len(s)-1]
		n, err := strconv.Atoi(digits)
		if allDigits(digits) && len(digits) <= 4 && (len(digits) == 1 || digits[0] != '0') && err == nil && n <= maxDueDays {
			return dateOf(y, m, d+n)
		}
		return Date{}, fmt.Errorf("due date %q: +Nd takes N from 0 to %d: %w", s, maxDueDays, ErrInvalidDue)
	}
	date, err := parseISO(s)
	if err != nil {
		return Date{}, fmt.Errorf("due date %q: use YYYY-MM-DD, today, tomorrow, +Nd or mon to sun: %w", s, ErrInvalidDue)
	}
	return date, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// SetDue sets the due date of the task with the given ID and returns the task.
// The zero Date clears it. An unknown ID is ErrNotFound.
func (l *List) SetDue(id int, date Date) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	l.tasks[i].Due = date
	return l.tasks[i].clone(), nil
}

// ClearDue removes the due date of the task with the given ID and returns the
// task. A task with no date is not an error.
func (l *List) ClearDue(id int) (Task, error) { return l.SetDue(id, Date{}) }

// UnmarshalJSON reads a task and checks its "due", so that the error can name
// the task. A malformed date wraps ErrInvalidDue and ErrInvalidFile.
func (t *Task) UnmarshalJSON(data []byte) error {
	type plain Task
	aux := struct {
		*plain
		Due json.RawMessage `json:"due"`
	}{plain: (*plain)(t)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	t.Due = Date{}
	if aux.Due == nil || string(aux.Due) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(aux.Due, &s); err != nil {
		return fmt.Errorf("task %d: the due date %s is not a string: %w: %w", t.ID, aux.Due, ErrInvalidDue, ErrInvalidFile)
	}
	date, err := parseISO(s)
	if err != nil {
		return fmt.Errorf("task %d: the due date %q is not YYYY-MM-DD: %w: %w", t.ID, s, ErrInvalidDue, ErrInvalidFile)
	}
	t.Due = date
	return nil
}
