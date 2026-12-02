package todo

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	propSeed      = 20240527
	propSequences = 600
	propSaveEvery = 5
	propMaxOps    = 50
)

// propTexts are the texts the generator picks from; the blank ones must be
// refused and the others kept after trimming.
var propTexts = []string{"", " ", "\t\n", "a", "buy milk", "  padded  ", "日本語 task", "with \"quotes\" and \\"}

// propPriorities are the values SetPriority is tried with.
var propPriorities = []string{"high", "normal", "low", "HIGH", "urgent", ""}

// propDues are the values SetDue is tried with; the zero Date clears.
var propDues = []Date{{}, {2026, 1, 31}, {2028, 2, 29}, {2026, 12, 1}}

// sameTasks reports whether two task lists are equal; a nil and an empty list
// of tags are the same.
func sameTasks(a, b []Task) bool {
	return slices.EqualFunc(a, b, func(x, y Task) bool {
		return x.ID == y.ID && x.Text == y.Text && x.Done == y.Done &&
			x.Priority == y.Priority && x.Note == y.Note && x.Due == y.Due && slices.Equal(x.Tags, y.Tags)
	})
}

// TestListProperties applies random operations to a list and checks the
// invariants after each one. Sequence n uses the seed propSeed+n; a failure
// names the seed, so the sequence can be run again with propRun.
func TestListProperties(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for n := range propSequences {
		seed := uint64(propSeed + n)
		// Save fsyncs, which is slow, so only every propSaveEvery-th sequence
		// is saved and loaded back, once at its end.
		if err := propRun(seed, path, n%propSaveEvery == 0); err != nil {
			t.Fatalf("seed %d (sequence %d): %v", seed, n, err)
		}
	}
}

// propRun runs one random sequence and returns the first broken invariant.
func propRun(seed uint64, path string, save bool) error {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	l := &List{}
	var model, archModel, trashModel []Task
	maxGiven := 0
	ops := 1 + rng.IntN(propMaxOps)

	for step := 1; step <= ops; step++ {
		before := l.Clone()
		desc, failed, problem := propApply(rng, l, &model, &archModel, &trashModel, &maxGiven)
		where := fmt.Sprintf("step %d, %s", step, desc)
		if problem != nil {
			return fmt.Errorf("%s: %v", where, problem)
		}

		if failed && (!sameTasks(l.Tasks(), before.Tasks()) || !sameTasks(l.Archived(), before.Archived()) || len(l.Trash()) != len(before.Trash()) || l.nextID != before.nextID) {
			return fmt.Errorf("%s: failed but changed the list: before %v/%d, after %v/%d",
				where, before.Tasks(), before.nextID, l.Tasks(), l.nextID)
		}
		if got := l.Tasks(); !sameTasks(got, model) {
			return fmt.Errorf("%s: tasks %v differ from the model %v", where, got, model)
		}
		if got := l.Archived(); !sameTasks(got, archModel) {
			return fmt.Errorf("%s: archive %v differs from the model %v", where, got, archModel)
		}
		var gotTrash []Task
		for _, tt := range l.Trash() {
			gotTrash = append(gotTrash, tt.Task)
		}
		if !sameTasks(gotTrash, trashModel) {
			return fmt.Errorf("%s: trash %v differs from the model %v", where, gotTrash, trashModel)
		}
		seen := map[int]bool{}
		for _, task := range slices.Concat(l.Tasks(), l.Archived(), gotTrash) {
			if task.ID <= 0 || seen[task.ID] {
				return fmt.Errorf("%s: ID %d is not positive or not unique across tasks and archive in %v and %v", where, task.ID, l.Tasks(), l.Archived())
			}
			seen[task.ID] = true
		}
		// The next ID must be greater than every ID given out so far, also
		// after removes.
		next, err := l.Clone().Add("probe")
		if err != nil {
			return fmt.Errorf("%s: add a probe: %v", where, err)
		}
		if next.ID <= maxGiven {
			return fmt.Errorf("%s: next ID %d is not above the largest given out, %d", where, next.ID, maxGiven)
		}
		if save && step == ops {
			if err := propRoundTrip(l, path); err != nil {
				return fmt.Errorf("%s: %v", where, err)
			}
		}
	}
	return nil
}

// propRoundTrip saves the list, loads it and compares the tasks and the counter.
func propRoundTrip(l *List, path string) error {
	if err := l.Save(path); err != nil {
		return fmt.Errorf("save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		return fmt.Errorf("load: %v", err)
	}
	if !sameTasks(got.Tasks(), l.Tasks()) {
		return fmt.Errorf("load gave %v, saved %v", got.Tasks(), l.Tasks())
	}
	if !sameTasks(got.Archived(), l.Archived()) {
		return fmt.Errorf("load gave archive %v, saved %v", got.Archived(), l.Archived())
	}
	if got.nextID != l.nextID {
		return fmt.Errorf("load gave next ID %d, saved %d", got.nextID, l.nextID)
	}
	return nil
}

// propApply picks one random operation and applies it to the list and to the
// model, and keeps the largest given ID up to date. It returns a description,
// whether the operation returned an error, and a problem when that does not
// match what the model expects: whether it failed, which error it wraps, and
// the task it returns.
func propApply(rng *rand.Rand, l *List, model, archModel, trashModel *[]Task, maxGiven *int) (desc string, failed bool, problem error) {
	// pick returns the ID of a task in the model about half of the time, and
	// otherwise any ID, which may be unknown, zero or negative.
	pick := func() int {
		if len(*model) > 0 && rng.IntN(2) == 0 {
			return (*model)[rng.IntN(len(*model))].ID
		}
		return rng.IntN(*maxGiven+5) - 1
	}
	at := func(id int) int {
		return slices.IndexFunc(*model, func(t Task) bool { return t.ID == id })
	}
	text := propTexts[rng.IntN(len(propTexts))]
	trimmed := strings.TrimSpace(text)

	var (
		got     Task  // what the operation returned
		want    Task  // what the model expects it to return
		err     error // what the operation returned
		wantErr error // the error the operation must wrap, if it fails; nil if it has none
		// wantFail is whether the operation must fail.
		wantFail bool
	)
	switch rng.IntN(10) {
	case 0:
		desc = fmt.Sprintf("Add(%q)", text)
		want = Task{ID: l.nextID + 1, Text: trimmed}
		got, err = l.Add(text)
		wantFail, wantErr = trimmed == "", ErrEmptyText
		if !wantFail {
			*maxGiven = max(*maxGiven, want.ID)
			*model = append(*model, want)
		}
	case 1:
		id := pick()
		desc = fmt.Sprintf("Remove(%d)", id)
		i := at(id)
		wantFail, wantErr = i < 0, ErrNotFound
		got, err = l.Remove(id)
		if !wantFail {
			want = (*model)[i]
			*trashModel = append(*trashModel, want)
			*model = slices.Delete(*model, i, i+1)
		}
	case 2:
		id := pick()
		desc = fmt.Sprintf("Edit(%d, %q)", id, text)
		i := at(id)
		// The text is checked first, so a blank text is ErrEmptyText also
		// for an unknown ID.
		wantFail, wantErr = i < 0 || trimmed == "", ErrNotFound
		if trimmed == "" {
			wantErr = ErrEmptyText
		}
		got, err = l.Edit(id, text)
		if !wantFail {
			(*model)[i].Text = trimmed
			want = (*model)[i]
		}
	case 3:
		id := pick()
		place := rng.IntN(len(*model)+5) - 2
		desc = fmt.Sprintf("Move(%d, %d)", id, place)
		i := at(id)
		wantFail = i < 0 || place < 1 || place > len(*model)
		if i < 0 {
			wantErr = ErrNotFound
		}
		got, err = l.Move(id, place)
		if !wantFail {
			want = (*model)[i]
			*model = slices.Delete(*model, i, i+1)
			*model = slices.Insert(*model, place-1, want)
		}
	case 4:
		id := pick()
		p := propPriorities[rng.IntN(len(propPriorities))]
		desc = fmt.Sprintf("SetPriority(%d, %q)", id, p)
		i := at(id)
		badPriority := p == "HIGH" || p == "urgent" || p == ""
		wantFail, wantErr = i < 0 || badPriority, ErrInvalidPriority
		if i < 0 {
			wantErr = ErrNotFound
		}
		got, err = l.SetPriority(id, p)
		if !wantFail {
			if p == PriorityNormal {
				p = ""
			}
			(*model)[i].Priority = p
			want = (*model)[i]
		}
	case 5:
		id := pick()
		due := propDues[rng.IntN(len(propDues))]
		desc = fmt.Sprintf("SetDue(%d, %v)", id, due)
		i := at(id)
		wantFail, wantErr = i < 0, ErrNotFound
		got, err = l.SetDue(id, due)
		if !wantFail {
			(*model)[i].Due = due
			want = (*model)[i]
		}
	case 6:
		desc = "Archive()"
		var want []Task
		var keep []Task
		for _, task := range *model {
			if task.Done {
				want = append(want, task)
			} else {
				keep = append(keep, task)
			}
		}
		got := l.Archive()
		if got == nil || !sameTasks(got, want) {
			problem = fmt.Errorf("returned %v, want %v", got, want)
		}
		*model = keep
		*archModel = append(*archModel, want...)
		return desc, false, problem
	case 7:
		id := pick()
		desc = fmt.Sprintf("Restore(%d)", id)
		i := slices.IndexFunc(*trashModel, func(t Task) bool { return t.ID == id })
		wantFail, wantErr = i < 0, ErrNotFound
		got, err = l.Restore(id)
		if !wantFail {
			want = (*trashModel)[i]
			*model = append(*model, want)
			*trashModel = slices.Delete(*trashModel, i, i+1)
		}
	case 8:
		desc = "Purge()"
		want := len(*trashModel)
		if got := l.Purge(); got != want {
			problem = fmt.Errorf("returned %d, want %d", got, want)
		}
		*trashModel = nil
		return desc, false, problem
	default:
		id := pick()
		done := rng.IntN(2) == 0
		desc = fmt.Sprintf("SetDone(%d, %t)", id, done)
		i := at(id)
		wantFail, wantErr = i < 0, ErrNotFound
		got, err = l.SetDone(id, done)
		if !wantFail {
			(*model)[i].Done = done
			want = (*model)[i]
		}
	}
	switch {
	case wantFail && err == nil:
		problem = fmt.Errorf("succeeded, want an error")
	case wantFail && wantErr != nil && !errors.Is(err, wantErr):
		problem = fmt.Errorf("failed with %v, want an error wrapping %v", err, wantErr)
	case !wantFail && err != nil:
		problem = fmt.Errorf("failed: %v", err)
	case !wantFail && !sameTasks([]Task{got}, []Task{want}):
		problem = fmt.Errorf("returned %v, want %v", got, want)
	}
	return desc, err != nil, problem
}
