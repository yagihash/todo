package todo

import (
	"sort"
	"time"
)

// TagCount is the number of tasks that carry a tag.
type TagCount struct {
	Tag   string
	Count int
}

// Stats is the count of the tasks of a list.
type Stats struct {
	// Total is the number of all tasks; Total == Done + Open.
	Total int
	Done  int
	Open  int
	// Overdue is the number of open tasks due before the day of now.
	Overdue int
	// Tags has one entry per tag in use, sorted by tag. A task with several
	// tags counts once for each; a task with none counts for none.
	Tags []TagCount
}

// Stats counts the tasks. A task is overdue when it is open and its due date
// is before the calendar day of now in now's own location; a task due today is
// not overdue, and a done task never is. Stats reads the time only from now.
func (l *List) Stats(now time.Time) Stats {
	y, m, d := now.Date()
	today, err := dateOf(y, m, d)
	var s Stats
	counts := map[string]int{}
	for _, t := range l.tasks {
		s.Total++
		if t.Done {
			s.Done++
		} else {
			s.Open++
			// err is set only for a year outside 0 to 9999; no date is
			// overdue then.
			if err == nil && !t.Due.IsZero() && t.Due.Compare(today) < 0 {
				s.Overdue++
			}
		}
		for _, tag := range t.Tags {
			counts[tag]++
		}
	}
	for tag, n := range counts {
		s.Tags = append(s.Tags, TagCount{tag, n})
	}
	sort.Slice(s.Tags, func(i, j int) bool { return s.Tags[i].Tag < s.Tags[j].Tag })
	return s
}
