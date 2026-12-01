// Package todo holds the core logic of the todo app: tasks kept in memory.
package todo

import (
	"errors"
	"fmt"
	"strings"
)

// ErrEmptyText is returned by Add and Edit when the text is empty or only white space.
var ErrEmptyText = errors.New("text is empty")

// ErrNotFound is returned when no task has the given ID.
var ErrNotFound = errors.New("not found")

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
	for i := range l.tasks {
		if l.tasks[i].ID == id {
			l.tasks[i].Done = done
			return l.tasks[i], nil
		}
	}
	return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
}

// Remove deletes the task with the given ID and returns it. The ID is not given
// to a later task: the next ID of the list is not lowered, and Save keeps it in
// the file, so this holds across runs too.
func (l *List) Remove(id int) (Task, error) {
	for i, t := range l.tasks {
		if t.ID == id {
			l.tasks = append(l.tasks[:i], l.tasks[i+1:]...)
			return t, nil
		}
	}
	return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
}

// Edit replaces the text of the task with the given ID and returns the task.
// The text is trimmed and must not be empty (ErrEmptyText). The done flag is
// kept.
func (l *List) Edit(id int, text string) (Task, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Task{}, ErrEmptyText
	}
	for i := range l.tasks {
		if l.tasks[i].ID == id {
			l.tasks[i].Text = text
			return l.tasks[i], nil
		}
	}
	return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
}

// Move puts the task with the given ID at the given place and returns it.
// Places are 1-based and counted in the order Tasks returns; every other task
// keeps its relative order. A place below 1 or above the number of tasks is an
// error; an unknown ID is ErrNotFound; the place the task already has changes
// nothing.
func (l *List) Move(id, place int) (Task, error) {
	from := -1
	for i := range l.tasks {
		if l.tasks[i].ID == id {
			from = i
			break
		}
	}
	if from < 0 {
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
