package todo

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"time"
)

// TrashTTL is how long a removed task stays in the trash: a task removed
// TrashTTL or more before now is dropped.
const TrashTTL = 30 * 24 * time.Hour

// clock gives the current time for the trash. Tests replace it; it is a
// package variable, so tests that do must not use t.Parallel().
var clock = time.Now

// TrashedTask is a removed task and the time it was removed.
type TrashedTask struct {
	Task
	RemovedAt time.Time `json:"removed_at"`
}

// UnmarshalJSON reads the task and removed_at. It is needed because the
// embedded Task has its own UnmarshalJSON, which would otherwise be promoted
// and ignore removed_at.
func (t *TrashedTask) UnmarshalJSON(data []byte) error {
	var extra struct {
		RemovedAt *time.Time `json:"removed_at"`
	}
	if err := json.Unmarshal(data, &extra); err != nil {
		return err
	}
	if err := t.Task.UnmarshalJSON(data); err != nil {
		return err
	}
	if extra.RemovedAt == nil || extra.RemovedAt.IsZero() {
		return fmt.Errorf("trashed task %d: removed_at is missing: %w", t.ID, ErrInvalidFile)
	}
	t.RemovedAt = *extra.RemovedAt
	return nil
}

// expire drops the trashed tasks removed TrashTTL or more before the clock's
// now. It runs when the file is loaded and at the start of Remove, Restore,
// Trash and Purge, so an expired task is never returned or counted. IDs of
// dropped tasks are not given again.
func (l *List) expire() {
	now := clock()
	l.trash = slices.DeleteFunc(l.trash, func(t TrashedTask) bool {
		return now.Sub(t.RemovedAt) >= TrashTTL
	})
	if len(l.trash) == 0 {
		l.trash = nil
	}
}

// Trash returns a copy of the trashed tasks with the time they were removed,
// oldest first (nil when the trash is empty). Tasks removed 30 days or more ago
// are dropped first; see expire.
func (l *List) Trash() []TrashedTask {
	l.expire()
	out := l.cloneTrash()
	sort.SliceStable(out, func(i, j int) bool { return out[i].RemovedAt.Before(out[j].RemovedAt) })
	return out
}

// Restore puts the trashed task with the given ID back at the end of the list,
// with the same ID, and returns it. An unknown ID is an error wrapping
// ErrNotFound.
func (l *List) Restore(id int) (Task, error) {
	l.expire()
	i := slices.IndexFunc(l.trash, func(t TrashedTask) bool { return t.ID == id })
	if i < 0 {
		return Task{}, fmt.Errorf("trashed task %d: %w", id, ErrNotFound)
	}
	t := l.trash[i].Task
	l.trash = slices.Delete(l.trash, i, i+1)
	if len(l.trash) == 0 {
		l.trash = nil
	}
	l.tasks = append(l.tasks, t)
	return t.clone(), nil
}

// Purge empties the trash and returns how many tasks it dropped (not counting
// the ones that had expired already). IDs are not given again.
func (l *List) Purge() int {
	l.expire()
	n := len(l.trash)
	l.trash = nil
	return n
}

// cloneTrash returns a copy of the trash that shares nothing with it.
func (l *List) cloneTrash() []TrashedTask {
	if len(l.trash) == 0 {
		return nil
	}
	out := make([]TrashedTask, len(l.trash))
	for i, t := range l.trash {
		t.Task = t.Task.clone()
		out[i] = t
	}
	return out
}
