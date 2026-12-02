package todo

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidRepeat is wrapped by the error ParseRepeat and SetRepeat return
// for a rule that is not valid, and by the error Load returns for one in a
// file.
var ErrInvalidRepeat = errors.New("invalid repeat rule")

// maxRepeatDays is the largest N of "every Nd".
const maxRepeatDays = 365

// repeatRule is a parsed repeat rule: a step of days, or of one month.
type repeatRule struct {
	days    int // the step in days; 0 for monthly
	monthly bool
}

// parseRepeat reads a rule and returns it with its stored form.
func parseRepeat(s string) (repeatRule, string, error) {
	switch s {
	case "daily":
		return repeatRule{days: 1}, s, nil
	case "weekly":
		return repeatRule{days: 7}, s, nil
	case "monthly":
		return repeatRule{monthly: true}, s, nil
	}
	if digits, ok := strings.CutPrefix(s, "every "); ok {
		if digits, ok = strings.CutSuffix(digits, "d"); ok && digits != "" && digits[0] != '0' && strings.Trim(digits, "0123456789") == "" {
			if n, err := strconv.Atoi(digits); err == nil && n >= 1 && n <= maxRepeatDays {
				return repeatRule{days: n}, s, nil
			}
		}
	}
	return repeatRule{}, "", fmt.Errorf("repeat rule %q: use daily, weekly, monthly or every Nd with N from 1 to %d, in lowercase: %w", s, maxRepeatDays, ErrInvalidRepeat)
}

// ParseRepeat checks a repeat rule and returns it as it is stored. The rules,
// all in lowercase with single spaces, are:
//
//	daily       every day
//	weekly      every 7 days
//	monthly     the same day of the next month; see below
//	every Nd    every N days, N from 1 to 365 with no leading zero
//
// Anything else, the empty string included, is an error wrapping
// ErrInvalidRepeat.
//
// Days are counted on the calendar, so a daylight saving change does not shift
// them. Monthly takes the day of the month of the date it starts from and
// puts it in the next month; when that month is shorter, it takes the last day
// of that month (January 31 gives February 28, or 29 in a leap year). The
// clamped day is not remembered: the date after January 31 is February 28 and
// the one after that is March 28, not March 31.
func ParseRepeat(s string) (string, error) {
	_, canon, err := parseRepeat(s)
	return canon, err
}

// next returns the date one step after d. A result after the year 9999 is an
// error wrapping ErrInvalidDue.
func (r repeatRule) next(d Date) (Date, error) {
	if !r.monthly {
		return dateOf(d.year, d.month, d.day+r.days)
	}
	y, m := d.year, d.month+1
	if m > time.December {
		y, m = y+1, time.January
	}
	last := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return NewDate(y, m, min(d.day, last))
}

// SetRepeat makes the task with the given ID repeat by rule (see ParseRepeat)
// and returns the task. An invalid rule is an error wrapping ErrInvalidRepeat;
// an unknown ID is ErrNotFound. On an error nothing changes.
//
// When a repeating task becomes done (SetDone or Done on a task that is not
// done), a new task is added right after it in the list: a new ID, the same
// text, tags, priority, note and repeat, not done, and the next due date. The
// next due date is one step after the due date of the task, or after today (the
// day of the clock, in its location) when the task has none. A task that is
// marked not done and then done again adds another task; setting done on a task
// that is already done adds none. If no ID is left (ErrFull) or the next date
// is after the year 9999, nothing changes.
func (l *List) SetRepeat(id int, rule string) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	_, canon, err := parseRepeat(rule)
	if err != nil {
		return Task{}, err
	}
	l.tasks[i].Repeat = canon
	return l.tasks[i].clone(), nil
}

// ClearRepeat turns repeating off for the task with the given ID and returns
// the task. A task that does not repeat is not an error.
func (l *List) ClearRepeat(id int) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	l.tasks[i].Repeat = ""
	return l.tasks[i].clone(), nil
}

// addNextRepeat adds the task that follows the repeating task at position i,
// which has just become done. It changes nothing on an error, so call it
// before changing the task.
func (l *List) addNextRepeat(i int) error {
	t := l.tasks[i]
	rule, _, err := parseRepeat(t.Repeat)
	if err != nil {
		return fmt.Errorf("task %d: %w", t.ID, err)
	}
	if l.nextID >= MaxID {
		return fmt.Errorf("repeat task %d: the largest ID %d is used: %w", t.ID, MaxID, ErrFull)
	}
	base := t.Due
	if base.IsZero() {
		y, m, d := clock().Date()
		if base, err = NewDate(y, m, d); err != nil {
			return fmt.Errorf("repeat task %d: %w", t.ID, err)
		}
	}
	due, err := rule.next(base)
	if err != nil {
		return fmt.Errorf("repeat task %d: the next date: %w", t.ID, err)
	}
	l.nextID++
	n := t.clone()
	n.ID, n.Done, n.Due = l.nextID, false, due
	l.tasks = append(l.tasks, Task{})
	copy(l.tasks[i+2:], l.tasks[i+1:])
	l.tasks[i+1] = n
	return nil
}
