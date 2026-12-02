// Package todo holds the core logic of the todo app: tasks kept in memory.
package todo

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// ErrEmptyText is returned by Add and Edit when the text is empty or only white space.
var ErrEmptyText = errors.New("text is empty")

// MaxTextLen is the longest task text, counted in Unicode code points (runes)
// after the text is trimmed. A file whose tasks are longer still loads; Edit
// makes such a text shorter, and Add and Edit refuse a longer one.
const MaxTextLen = 200

// ErrTextTooLong is wrapped by the error Add and Edit return for a text longer
// than MaxTextLen runes.
var ErrTextTooLong = errors.New("text too long")

// checkText trims text and returns it, or an error if it is empty or too long.
func checkText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ErrEmptyText
	}
	if n := utf8.RuneCountInString(text); n > MaxTextLen {
		return "", fmt.Errorf("text is %d characters, at most %d: %w", n, MaxTextLen, ErrTextTooLong)
	}
	return text, nil
}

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
	// Tags are sorted, unique and valid (see Tag). A task without tags has
	// none and is saved without the field.
	Tags []string `json:"tags,omitempty"`
	// Priority is "high" or "low"; "" is normal, the default, and is saved
	// without the field. Use SetPriority to change it.
	Priority string `json:"priority,omitempty"`
	// Note is free text that may hold several lines ("\n" ends a line). ""
	// is no note and is saved without the field. Use SetNote to change it.
	Note string `json:"note,omitempty"`
	// Due is the due date, saved as "YYYY-MM-DD"; the zero Date is none and is
	// saved without the field. Use SetDue to change it.
	Due Date `json:"due,omitzero"`
	// Repeat is the repeat rule ("daily", "weekly", "monthly" or "every Nd");
	// "" is none and is saved without the field. Use SetRepeat to change it.
	Repeat string `json:"repeat,omitempty"`
}

// clone returns the task with a copy of its tags.
func (t Task) clone() Task {
	if len(t.Tags) == 0 {
		t.Tags = nil
		return t
	}
	t.Tags = append([]string(nil), t.Tags...)
	return t
}

// List keeps tasks in memory. The zero value is an empty list ready to use.
// It is not safe for concurrent use.
type List struct {
	tasks    []Task
	archived []Task        // done tasks moved out of tasks by Archive; see archive.go
	trash    []TrashedTask // removed tasks kept for TrashTTL; see trash.go
	nextID   int
}

// Add appends a new task at the end of the list and returns it. IDs start at 1 and count up from the
// list's next ID; an ID given out once is not given again (Load and Save keep
// the counter in the file).
func (l *List) Add(text string) (Task, error) {
	text, err := checkText(text)
	if err != nil {
		return Task{}, err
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
	return &List{tasks: l.Tasks(), archived: l.Archived(), trash: l.cloneTrash(), nextID: l.nextID}
}

// Tasks returns a copy of the tasks in the order of the list: the order they
// were added in, changed by Move, and the order of the file after Load.
func (l *List) Tasks() []Task {
	var out []Task
	if l.tasks != nil {
		out = make([]Task, len(l.tasks))
	}
	for i, t := range l.tasks {
		out[i] = t.clone()
	}
	return out
}

// Done marks the task with the given ID as done.
func (l *List) Done(id int) error {
	_, err := l.SetDone(id, true)
	return err
}

// SetDone sets the done flag of the task with the given ID and returns the
// task. Setting the state the task already has is not an error. When a task
// with a repeat rule becomes done, the next one is added after it; see
// SetRepeat. On an error nothing changes, and the returned task is the one
// marked done.
func (l *List) SetDone(id int, done bool) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	if done && !l.tasks[i].Done && l.tasks[i].Repeat != "" {
		if err := l.addNextRepeat(i); err != nil {
			return Task{}, err
		}
	}
	l.tasks[i].Done = done
	return l.tasks[i].clone(), nil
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

// Remove moves the task with the given ID to the trash, with the time of the
// clock, and returns it; Restore puts it back and tasks removed 30 days or more
// ago are dropped (see Trash). The ID is not given
// to a later task: the next ID of the list is not lowered, and Save keeps it in
// the file, so this holds across runs too.
func (l *List) Remove(id int) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	l.expire()
	t := l.tasks[i]
	l.tasks = append(l.tasks[:i], l.tasks[i+1:]...)
	l.trash = append(l.trash, TrashedTask{Task: t, RemovedAt: clock().Round(0).UTC()})
	return t.clone(), nil
}

// Edit replaces the text of the task with the given ID and returns the task.
// The text is trimmed and must not be empty (ErrEmptyText) or longer than
// MaxTextLen runes (ErrTextTooLong). The done flag is
// kept.
func (l *List) Edit(id int, text string) (Task, error) {
	text, err := checkText(text)
	if err != nil {
		return Task{}, err
	}
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	l.tasks[i].Text = text
	return l.tasks[i].clone(), nil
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
	return t.clone(), nil
}

// ErrInvalidTag is wrapped by the error Tag and Untag return for a tag that is
// not valid, and by the error Load returns for one in a file.
var ErrInvalidTag = errors.New("invalid tag")

// ErrTooManyTags is wrapped by the error Tag returns when the task would have
// more than MaxTags tags.
var ErrTooManyTags = errors.New("too many tags")

// MaxTags is the most tags a task can have.
const MaxTags = 10

// maxTagLen is the longest tag, in characters.
const maxTagLen = 32

// checkTag reports whether tag is valid as it is: 1 to 32 characters of a-z,
// 0-9 and "-", not starting or ending with "-".
func checkTag(tag, shown string) error {
	ok := len(tag) >= 1 && len(tag) <= maxTagLen &&
		tag[0] != '-' && tag[len(tag)-1] != '-'
	for i := 0; ok && i < len(tag); i++ {
		c := tag[i]
		ok = c == '-' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
	}
	if !ok {
		return fmt.Errorf("tag %q: use 1 to %d characters of a-z, 0-9 and -, not starting or ending with -: %w", shown, maxTagLen, ErrInvalidTag)
	}
	return nil
}

// normalizeTags strips one leading "#" from each tag, checks them, and returns
// them sorted without duplicates.
func normalizeTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		stripped := strings.TrimPrefix(tag, "#")
		if err := checkTag(stripped, tag); err != nil {
			return nil, err
		}
		out = append(out, stripped)
	}
	sort.Strings(out)
	return slices.Compact(out), nil
}

// NormalizeTag strips one leading "#" from tag and checks it. An invalid tag is
// an error wrapping ErrInvalidTag.
func NormalizeTag(tag string) (string, error) {
	stripped := strings.TrimPrefix(tag, "#")
	if err := checkTag(stripped, tag); err != nil {
		return "", err
	}
	return stripped, nil
}

// Tag adds tags to the task with the given ID and returns the task. A tag is 1
// to 32 characters of a-z, 0-9 and "-", not starting or ending with "-"; one
// leading "#" is stripped. An invalid tag is an error wrapping ErrInvalidTag;
// more than MaxTags tags on the task is an error wrapping ErrTooManyTags; an
// unknown ID is ErrNotFound. On an error nothing changes. Duplicates collapse
// and a tag the task has already is not an error. The tags stay sorted.
func (l *List) Tag(id int, tags ...string) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	add, err := normalizeTags(tags)
	if err != nil {
		return Task{}, err
	}
	all := append(append([]string(nil), l.tasks[i].Tags...), add...)
	sort.Strings(all)
	all = slices.Compact(all)
	if len(all) > MaxTags {
		return Task{}, fmt.Errorf("task %d: %d tags, at most %d: %w", id, len(all), MaxTags, ErrTooManyTags)
	}
	if len(all) == 0 {
		all = nil
	}
	l.tasks[i].Tags = all
	return l.tasks[i].clone(), nil
}

// Untag removes tags from the task with the given ID and returns the task. The
// tags are written as for Tag. Removing a tag the task does not have is not an
// error. An invalid tag is an error wrapping ErrInvalidTag; an unknown ID is
// ErrNotFound. On an error nothing changes.
func (l *List) Untag(id int, tags ...string) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	drop, err := normalizeTags(tags)
	if err != nil {
		return Task{}, err
	}
	var keep []string
	for _, tag := range l.tasks[i].Tags {
		if _, found := slices.BinarySearch(drop, tag); !found {
			keep = append(keep, tag)
		}
	}
	l.tasks[i].Tags = keep
	return l.tasks[i].clone(), nil
}

// The priorities a task can have. Normal is the default and is kept as "" in
// Task.Priority.
const (
	PriorityHigh   = "high"
	PriorityNormal = "normal"
	PriorityLow    = "low"
)

// ErrInvalidPriority is wrapped by the error SetPriority returns for a value
// that is not high, normal or low.
var ErrInvalidPriority = errors.New("invalid priority")

// SetPriority sets the priority of the task with the given ID and returns the
// task. p is "high", "normal" or "low", in lowercase only; normal is stored as
// "" in Task.Priority. Another value is an error wrapping ErrInvalidPriority;
// an unknown ID is ErrNotFound. On an error nothing changes. Setting the
// priority the task already has is not an error.
func (l *List) SetPriority(id int, p string) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	stored, err := storedPriority(p)
	if err != nil {
		return Task{}, err
	}
	l.tasks[i].Priority = stored
	return l.tasks[i].clone(), nil
}

// storedPriority checks p and returns the form kept in Task.Priority.
func storedPriority(p string) (string, error) {
	switch p {
	case PriorityHigh, PriorityLow:
		return p, nil
	case PriorityNormal:
		return "", nil
	}
	return "", fmt.Errorf("priority %q: use %s, %s or %s: %w", p, PriorityHigh, PriorityNormal, PriorityLow, ErrInvalidPriority)
}

// MaxNoteLen is the longest note, in bytes, after SetNote has normalized it.
const MaxNoteLen = 4096

// ErrNoteTooLong is wrapped by the error SetNote returns for a note longer
// than MaxNoteLen bytes, and by the error Load returns for one in a file.
var ErrNoteTooLong = errors.New("note too long")

// ErrInvalidNote is wrapped by the error SetNote returns for a note that is
// not valid UTF-8, and by the error Load returns for one in a file.
var ErrInvalidNote = errors.New("invalid note")

// SetNote sets the note of the task with the given ID and returns the task;
// an empty note clears it. "\r\n" becomes "\n" and trailing newlines are
// trimmed. The note must be valid UTF-8 (ErrInvalidNote) and at most
// MaxNoteLen bytes after that (ErrNoteTooLong); an unknown ID is ErrNotFound.
// On an error nothing changes. Control characters are kept as given: print a
// note with Safe, line by line.
func (l *List) SetNote(id int, note string) (Task, error) {
	i, ok := l.index(id)
	if !ok {
		return Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	if !utf8.ValidString(note) {
		return Task{}, fmt.Errorf("task %d: the note is not valid UTF-8: %w", id, ErrInvalidNote)
	}
	note = strings.TrimRight(strings.ReplaceAll(note, "\r\n", "\n"), "\n")
	if len(note) > MaxNoteLen {
		return Task{}, fmt.Errorf("task %d: the note is %d bytes, at most %d: %w", id, len(note), MaxNoteLen, ErrNoteTooLong)
	}
	l.tasks[i].Note = note
	return l.tasks[i].clone(), nil
}
