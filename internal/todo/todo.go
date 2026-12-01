// Package todo holds the core logic of the todo app: tasks kept in memory.
package todo

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ErrEmptyText is returned by Add and Edit when the text is empty or only white space.
var ErrEmptyText = errors.New("text is empty")

// ErrNotFound is returned when no task has the given ID.
var ErrNotFound = errors.New("not found")

// ErrFull is wrapped by the error Add returns when the list has given out
// every ID up to MaxID and has none left.
var ErrFull = errors.New("no task ID left")

// MaxID is the largest task ID. It is the same on 32-bit and 64-bit platforms
// (below the largest 32-bit int), so a file written on one loads on the other,
// and next_id, which is one more than the last ID given out, always fits in an
// int and in the file.
const MaxID = math.MaxInt32 - 1

// Task is one item of the list.
type Task struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// List keeps tasks in memory. The zero value is an empty list ready to use.
// It is not safe for concurrent use.
type List struct {
	tasks  []Task
	nextID int
}

// Add appends a new task at the end of the list and returns it. IDs start at 1 and count up from the
// list's next ID; an ID given out once is not given again (Load and Save keep
// the counter in the file).
func (l *List) Add(text string) (Task, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Task{}, ErrEmptyText
	}
	if l.nextID >= MaxID {
		return Task{}, fmt.Errorf("add a task: the largest ID %d is used: %w", MaxID, ErrFull)
	}
	l.nextID++
	t := Task{ID: l.nextID, Text: text}
	l.tasks = append(l.tasks, t)
	return t, nil
}

// Clone returns a copy of the list that shares nothing with it, next ID
// included.
func (l *List) Clone() *List {
	return &List{tasks: append([]Task(nil), l.tasks...), nextID: l.nextID}
}

// Tasks returns a copy of the tasks in the order of the list: the order they
// were added in, changed by Move, and the order of the file after Load.
func (l *List) Tasks() []Task {
	return append([]Task(nil), l.tasks...)
}

// Done marks the task with the given ID as done.
func (l *List) Done(id int) error {
	_, err := l.SetDone(id, true)
	return err
}

// SetDone sets the done flag of the task with the given ID and returns the
// task. Setting the state the task already has is not an error.
func (l *List) SetDone(id int, done bool) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	l.tasks[i].Done = done
	return l.tasks[i], nil
}

// index returns the position of the task with the given ID in the list.
func (l *List) index(id int) (int, bool) {
	for i := range l.tasks {
		if l.tasks[i].ID == id {
			return i, true
		}
	}
	return -1, false
}

// Remove deletes the task with the given ID and returns it. The ID is not given
// to a later task: the next ID of the list is not lowered, and Save keeps it in
// the file, so this holds across runs too.
func (l *List) Remove(id int) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	t := l.tasks[i]
	l.tasks = append(l.tasks[:i], l.tasks[i+1:]...)
	return t, nil
}

// Edit replaces the text of the task with the given ID and returns the task.
// The text is trimmed and must not be empty (ErrEmptyText). The done flag is
// kept.
func (l *List) Edit(id int, text string) (Task, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Task{}, ErrEmptyText
	}
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	l.tasks[i].Text = text
	return l.tasks[i], nil
}

// Move puts the task with the given ID at the given place and returns it.
// Places are 1-based and counted in the order Tasks returns; every other task
// keeps its relative order. A place below 1 or above the number of tasks is an
// error; an unknown ID is ErrNotFound; the place the task already has changes
// nothing.
func (l *List) Move(id, place int) (Task, error) {
	from, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	if place < 1 || place > len(l.tasks) {
		return Task{}, fmt.Errorf("place %d: out of range, the list has %d tasks", place, len(l.tasks))
	}
	t := l.tasks[from]
	to := place - 1
	switch {
	case to < from:
		copy(l.tasks[to+1:from+1], l.tasks[to:from])
	case to > from:
		copy(l.tasks[from:to], l.tasks[from+1:to+1])
	}
	l.tasks[to] = t
	return t, nil
}
