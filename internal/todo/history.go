package todo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// MaxHistory is how many undoable changes the journal keeps.
const MaxHistory = 100

// History, when true, makes every successful Update that changes the file
// append an entry to a journal next to the resolved save file
// (<target>.history), so that Undo and Redo can walk back and forward. The
// entry is written while the lock is held, after the save succeeded. The
// library does not read the environment: the command sets this.
//
// The journal never harms the save file. When it cannot be read, parsed or
// written, Update still saves what fn changed and reports the problem by
// calling HistoryWarn (if not nil) with the error, while the lock is held. A
// journal that cannot be parsed is replaced by one that holds only the new
// entry. Changes written by something that does not write the journal make
// Undo refuse (see Undo).
var History bool

// HistoryWarn receives the journal errors of Update. See History.
var HistoryWarn func(error)

// ErrNothingToUndo and ErrNothingToRedo are wrapped by the errors Undo and
// Redo return when the journal has no entry to go back or forward to.
var (
	ErrNothingToUndo = errors.New("nothing to undo")
	ErrNothingToRedo = errors.New("nothing to redo")
	// ErrHistoryChanged is wrapped by the error Undo and Redo return when
	// the save file is not what the journal expects, i.e. it was changed by
	// something that did not write the journal.
	ErrHistoryChanged = errors.New("the file was changed outside the history")
)

// historyEntry is one change: the file content before and after it. A nil
// content means that the file did not exist.
type historyEntry struct {
	Before []byte `json:"before"`
	After  []byte `json:"after"`
}

// historyLine is one line of the journal: op is "do" (with the entry),
// "undo" or "redo". The state is found by replaying the lines.
type historyLine struct {
	Op string `json:"op"`
	historyEntry
}

// journal is the replayed state: entries and the number of them that are
// applied (the entries from cur on can be redone).
type journal struct {
	entries []historyEntry
	cur     int
	lines   int
}

func readJournal(name string) (*journal, error) {
	f, err := os.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return &journal{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	j := &journal{}
	dec := json.NewDecoder(f)
	for {
		var ln historyLine
		if err := dec.Decode(&ln); err == io.EOF {
			return j, nil
		} else if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		if err := j.apply(ln); err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
	}
}

func (j *journal) apply(ln historyLine) error {
	j.lines++
	switch {
	case ln.Op == "do":
		j.entries = append(j.entries[:j.cur], ln.historyEntry)
		j.cur++
		if len(j.entries) > MaxHistory {
			j.entries = j.entries[len(j.entries)-MaxHistory:]
			j.cur = len(j.entries)
		}
	case ln.Op == "undo" && j.cur > 0:
		j.cur--
	case ln.Op == "redo" && j.cur < len(j.entries):
		j.cur++
	default:
		return fmt.Errorf("invalid journal line %d (%q)", j.lines, ln.Op)
	}
	return nil
}

// appendJournal adds ln to the journal at name and syncs it, so a crash can
// leave at most a truncated last line and never changes the earlier ones.
// When the journal got long, it is rewritten atomically instead.
func appendJournal(name string, j *journal, ln historyLine, trimmed bool) error {
	if trimmed || j.lines > 3*MaxHistory {
		return rewriteJournal(name, j)
	}
	data, err := json.Marshal(ln)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// rewriteJournal writes the state of j as a minimal journal.
func rewriteJournal(name string, j *journal) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, e := range j.entries {
		enc.Encode(historyLine{Op: "do", historyEntry: e})
	}
	for i := j.cur; i < len(j.entries); i++ {
		enc.Encode(historyLine{Op: "undo"})
	}
	return writeAtomic(name, name, buf.Bytes(), 0o600, ".history-*.tmp")
}

// recordHistory appends the change before -> after (the content of target).
// The caller holds the lock.
func recordHistory(target string, before, after []byte) error {
	if bytes.Equal(before, after) {
		return nil
	}
	name := target + ".history"
	j, err := readJournal(name)
	var warn error
	if err != nil {
		warn = err
		j = &journal{}
		os.Remove(name)
	}
	trimmed := j.cur >= MaxHistory // this entry pushes the oldest out
	ln := historyLine{Op: "do", historyEntry: historyEntry{Before: before, After: after}}
	if err := j.apply(ln); err != nil {
		return err
	}
	if err := appendJournal(name, j, ln, trimmed); err != nil {
		return err
	}
	return warn
}

// Undo restores the file at path to its state before the latest change in
// the journal (see History) and moves back in it; several calls walk back up
// to MaxHistory changes. It takes the same lock as Update and saves the way
// Update does. It returns an error wrapping ErrNothingToUndo when there is
// nothing to undo, and one wrapping ErrHistoryChanged when the file differs
// from the "after" of that change. A journal that cannot be read is an
// error. In every error case the save file is unchanged.
func Undo(path string) error { return stepHistory(path, true) }

// Redo is the reverse of Undo: it goes forward again after an Undo. A new
// change after an Undo drops what could be redone.
func Redo(path string) error { return stepHistory(path, false) }

func stepHistory(path string, undo bool) error {
	target, err := resolveLink(path)
	if err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	unlock, err := lockFile(path, target)
	if err != nil {
		return err
	}
	defer unlock()

	name := target + ".history"
	j, err := readJournal(name)
	if err != nil {
		return err
	}
	var e historyEntry
	var from, to []byte
	op := "redo"
	if undo {
		op = "undo"
		if j.cur == 0 {
			return fmt.Errorf("%s: %w", path, ErrNothingToUndo)
		}
		e = j.entries[j.cur-1]
		from, to = e.After, e.Before
	} else {
		if j.cur == len(j.entries) {
			return fmt.Errorf("%s: %w", path, ErrNothingToRedo)
		}
		e = j.entries[j.cur]
		from, to = e.Before, e.After
	}
	current, err := readRaw(target)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, from) {
		return fmt.Errorf("%s: %w; %s refused", path, ErrHistoryChanged, op)
	}
	if to == nil {
		err = os.Remove(target)
	} else {
		err = writeAtomic(path, target, to, 0o600, ".todos-*.tmp")
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", op, path, err)
	}
	ln := historyLine{Op: op}
	if err := j.apply(ln); err != nil {
		return err
	}
	if err := appendJournal(name, j, ln, false); err != nil {
		return fmt.Errorf("%s: the file was restored, but the journal was not updated: %w", path, err)
	}
	return nil
}

// readRaw returns the content of name, or nil when it does not exist.
func readRaw(name string) ([]byte, error) {
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return data, err
}
