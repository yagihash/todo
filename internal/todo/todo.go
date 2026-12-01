// Package todo holds the core logic of the todo app: tasks kept in memory.
package todo

import (
	"errors"
	"fmt"
	"strings"
)

// ErrEmptyText is returned by Add when the text is empty or only white space.
var ErrEmptyText = errors.New("todo: text is empty")

// ErrNotFound is returned when no task has the given ID.
var ErrNotFound = errors.New("todo: task not found")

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

// Add appends a new task and returns it. IDs start at 1 and are never reused.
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

// Tasks returns a copy of the tasks in ID order.
func (l *List) Tasks() []Task {
	return append([]Task(nil), l.tasks...)
}

// Done marks the task with the given ID as done.
func (l *List) Done(id int) error {
	for i := range l.tasks {
		if l.tasks[i].ID == id {
			l.tasks[i].Done = true
			return nil
		}
	}
	return fmt.Errorf("task %d: %w", id, ErrNotFound)
}
