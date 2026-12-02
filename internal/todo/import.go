package todo

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxImportSize is the most bytes Import reads; a longer input is an error and
// nothing is added.
const MaxImportSize = 10 << 20

// ErrImportTooLarge is wrapped by the error Import returns for an input longer
// than MaxImportSize bytes.
var ErrImportTooLarge = errors.New("import too large")

// ErrInvalidImport is wrapped by the error Import returns for an input that
// does not parse (broken JSON or CSV, a line that is not a task, a bad value
// that no other error covers). The message names the 1-based line.
var ErrInvalidImport = errors.New("invalid import")

// Import reads tasks in the given format, one of ExportFormats, from r and
// adds them to the end of l. See docs/file-format.md for how each format is
// read. It returns the number of tasks added and the number skipped.
//
// Imported tasks get new IDs from the list's counter; IDs in the input are
// ignored. A task whose text (after trimming) equals the text of a task
// already in l, or of an earlier task of the same input, is skipped.
//
// It is all or nothing: on any error (an unknown format, wrapping
// ErrUnknownFormat; an input over MaxImportSize bytes, wrapping
// ErrImportTooLarge; a read error; a task that is not valid, wrapping the
// error Add, Tag, SetPriority, SetDue or SetNote would give; or no ID left,
// wrapping ErrFull) l is unchanged and the counts are 0. An error about the
// content begins with "line N:" (1-based).
//
// What each format keeps of a task written by Export:
//
//	json     everything but the ID
//	csv      everything but the ID
//	md       text, done, tags and due; loses priority and note
//	todotxt  text, done, tags, due and priority (high, low); loses the note
//
// Export passes text through Safe for md and todotxt, so a text with a control
// character comes back changed. In todotxt a text that starts with "x " or
// "(A) " reads back as done or with a priority, and in md and todotxt a text
// that ends in a word like "#abc" (md) or "+abc" (todotxt) reads back with
// that tag.
func Import(r io.Reader, l *List, format string) (added, skipped int, err error) {
	var parse func([]byte) ([]Task, error)
	switch format {
	case "json":
		parse = parseJSON
	case "csv":
		parse = parseCSV
	case "md":
		parse = parseMarkdown
	case "todotxt":
		parse = parseTodoTxt
	default:
		return 0, 0, fmt.Errorf("%w %q (known: %s)", ErrUnknownFormat, format, strings.Join(ExportFormats, ", "))
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxImportSize+1))
	if err != nil {
		return 0, 0, fmt.Errorf("import: %w", err)
	}
	if len(data) > MaxImportSize {
		return 0, 0, fmt.Errorf("import: the input is longer than %d bytes: %w", MaxImportSize, ErrImportTooLarge)
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) {
		off := 0
		for off < len(data) {
			r, n := utf8.DecodeRune(data[off:])
			if r == utf8.RuneError && n == 1 {
				break
			}
			off += n
		}
		return 0, 0, fmt.Errorf("line %d: not valid UTF-8: %w", lineAt(data, off), ErrInvalidImport)
	}
	tasks, err := parse(data)
	if err != nil {
		return 0, 0, err
	}

	seen := make(map[string]bool, len(l.tasks)+len(tasks))
	for _, t := range l.tasks {
		seen[t.Text] = true
	}
	var fresh []Task
	for _, t := range tasks {
		if seen[t.Text] {
			skipped++
			continue
		}
		seen[t.Text] = true
		fresh = append(fresh, t)
	}
	if len(fresh) > MaxID-l.nextID {
		return 0, 0, fmt.Errorf("import %d tasks: the largest ID %d would be passed: %w", len(fresh), MaxID, ErrFull)
	}
	for _, t := range fresh {
		l.nextID++
		t.ID = l.nextID
		l.tasks = append(l.tasks, t)
	}
	return len(fresh), skipped, nil
}

// lineAt returns the 1-based line of byte offset off in data.
func lineAt(data []byte, off int) int {
	off = min(off, len(data))
	return 1 + bytes.Count(data[:off], []byte("\n"))
}

// importFields are the values of one task as read, before they are checked.
type importFields struct {
	text     string
	done     bool
	tags     []string
	priority string
	note     string
	due      string
}

// build checks the fields as Add, Tag, SetPriority, SetNote and SetDue do and
// returns the task (with no ID).
func (f importFields) build() (Task, error) {
	text, err := checkText(f.text)
	if err != nil {
		return Task{}, err
	}
	t := Task{Text: text, Done: f.done}
	if len(f.tags) > 0 {
		if t.Tags, err = normalizeTags(f.tags); err != nil {
			return Task{}, err
		}
		if len(t.Tags) > MaxTags {
			return Task{}, fmt.Errorf("%d tags, at most %d: %w", len(t.Tags), MaxTags, ErrTooManyTags)
		}
	}
	if f.priority != "" {
		if t.Priority, err = storedPriority(f.priority); err != nil {
			return Task{}, err
		}
	}
	note := strings.TrimRight(strings.ReplaceAll(f.note, "\r\n", "\n"), "\n")
	if len(note) > MaxNoteLen {
		return Task{}, fmt.Errorf("the note is %d bytes, at most %d: %w", len(note), MaxNoteLen, ErrNoteTooLong)
	}
	t.Note = note
	if f.due != "" {
		if t.Due, err = parseISO(f.due); err != nil {
			return Task{}, err
		}
	}
	return t, nil
}

// buildAt is build with the line number in the error.
func (f importFields) buildAt(line int) (Task, error) {
	t, err := f.build()
	if err != nil {
		return Task{}, fmt.Errorf("line %d: %w", line, err)
	}
	return t, nil
}

func parseJSON(data []byte) ([]Task, error) {
	type item struct {
		Text     string   `json:"text"`
		Done     bool     `json:"done"`
		Tags     []string `json:"tags"`
		Priority string   `json:"priority"`
		Note     string   `json:"note"`
		Due      string   `json:"due"`
	}
	bad := func(off int64, err error) error {
		return fmt.Errorf("line %d: %v: %w", lineAt(data, int(off)), err, ErrInvalidImport)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		var se *json.SyntaxError
		if errors.As(err, &se) {
			return nil, bad(se.Offset, err)
		}
		return nil, bad(int64(len(data)), errors.New("expected a JSON array of tasks"))
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return nil, bad(0, errors.New("expected a JSON array of tasks"))
	}
	var tasks []Task
	for dec.More() {
		off := int(dec.InputOffset())
		for off < len(data) && strings.IndexByte(" \t\r\n,", data[off]) >= 0 {
			off++
		}
		var it item
		if err := dec.Decode(&it); err != nil {
			var se *json.SyntaxError
			if errors.As(err, &se) {
				return nil, bad(se.Offset, err)
			}
			return nil, bad(int64(off), err)
		}
		t, err := importFields{it.Text, it.Done, it.Tags, it.Priority, it.Note, it.Due}.buildAt(lineAt(data, off))
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if _, err := dec.Token(); err != nil { // the closing ]
		var se *json.SyntaxError
		if errors.As(err, &se) {
			return nil, bad(se.Offset, err)
		}
		return nil, bad(int64(len(data)), errors.New("the array is not closed"))
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, bad(dec.InputOffset(), errors.New("data after the array"))
	}
	return tasks, nil
}

func parseCSV(data []byte) ([]Task, error) {
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	col := map[string]int{}
	var tasks []Task
	for first := true; ; first = false {
		rec, err := cr.Read()
		if err == io.EOF {
			if first {
				return nil, fmt.Errorf("line 1: no header: %w", ErrInvalidImport)
			}
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				return nil, fmt.Errorf("line %d: %v: %w", pe.Line, pe.Err, ErrInvalidImport)
			}
			return nil, fmt.Errorf("line %d: %v: %w", lineAt(data, int(cr.InputOffset())), err, ErrInvalidImport)
		}
		line, _ := cr.FieldPos(0)
		if first {
			for i, name := range rec {
				name = strings.ToLower(strings.TrimSpace(name))
				if _, dup := col[name]; dup {
					return nil, fmt.Errorf("line %d: column %q twice: %w", line, name, ErrInvalidImport)
				}
				col[name] = i
			}
			if _, ok := col["text"]; !ok {
				return nil, fmt.Errorf("line %d: the header has no \"text\" column: %w", line, ErrInvalidImport)
			}
			continue
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(rec) {
				return rec[i]
			}
			return ""
		}
		f := importFields{
			text: get("text"), tags: strings.Fields(get("tags")), priority: get("priority"),
			note: get("note"), due: get("due"),
		}
		if s := strings.TrimSpace(get("done")); s != "" {
			if f.done, err = strconv.ParseBool(s); err != nil {
				return nil, fmt.Errorf("line %d: done %q: use true or false: %w", line, s, ErrInvalidImport)
			}
		}
		t, err := f.buildAt(line)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

// splitLines splits data into lines without "\n" or "\r\n"; a final newline
// does not start another line.
func splitLines(data []byte) []string {
	s := string(data)
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, ln := range lines {
		lines[i] = strings.TrimSuffix(ln, "\r")
	}
	return lines
}

// popWord removes the last space-separated word of s that has the prefix and
// returns it without the prefix.
func popWord(s, prefix string) (rest, word string, ok bool) {
	i := strings.LastIndexByte(s, ' ')
	w := s[i+1:]
	if i < 0 || !strings.HasPrefix(w, prefix) {
		return s, "", false
	}
	return strings.TrimRight(s[:i], " "), w[len(prefix):], true
}

// trailers reads the trailing " #tag" or " +tag" words (marker) and an
// optional due part off the end of s. due reports the due word as written by
// Export, or "" for none.
//
// A trailing word that looks like a tag or due marker but is not valid
// ("#Bob", "+Foo", "due:xyz") ends the reading and stays in the text. The due
// part may come before or after the tags.
func trailers(s, marker string, due func(string) (string, string, bool)) (text string, tags []string, dueStr string) {
	text = s
	for {
		if dueStr == "" {
			if r, d, ok := due(text); ok {
				if _, err := parseISO(d); err == nil {
					text, dueStr = r, d
					continue
				}
			}
		}
		r, w, ok := popWord(text, marker)
		if !ok || checkTag(w, w) != nil {
			break
		}
		text = r
		tags = append(tags, w)
	}
	slices.Reverse(tags)
	return text, tags, dueStr
}

func parseMarkdown(data []byte) ([]Task, error) {
	var tasks []Task
	for i, ln := range splitLines(data) {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		var f importFields
		switch {
		case strings.HasPrefix(ln, "- [ ] "):
			ln = ln[len("- [ ] "):]
		case strings.HasPrefix(ln, "- [x] "), strings.HasPrefix(ln, "- [X] "):
			f.done = true
			ln = ln[len("- [x] "):]
		default:
			return nil, fmt.Errorf("line %d: not a task line (use \"- [ ] text\" or \"- [x] text\"): %w", i+1, ErrInvalidImport)
		}
		f.text, f.tags, f.due = trailers(ln, "#", func(s string) (string, string, bool) {
			if !strings.HasSuffix(s, ")") {
				return s, "", false
			}
			j := strings.LastIndex(s, " (due ")
			if j < 0 {
				return s, "", false
			}
			return s[:j], s[j+len(" (due ") : len(s)-1], true
		})
		t, err := f.buildAt(i + 1)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func parseTodoTxt(data []byte) ([]Task, error) {
	var tasks []Task
	for i, ln := range splitLines(data) {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		var f importFields
		if rest, ok := strings.CutPrefix(ln, "x "); ok {
			f.done, ln = true, rest
		}
		if len(ln) >= 4 && ln[0] == '(' && ln[1] >= 'A' && ln[1] <= 'Z' && ln[2] == ')' && ln[3] == ' ' {
			switch ln[1] {
			case 'A':
				f.priority = PriorityHigh
			case 'C':
				f.priority = PriorityLow
			}
			ln = ln[4:]
		}
		f.text, f.tags, f.due = trailers(ln, "+", func(s string) (string, string, bool) {
			return popWord(s, "due:")
		})
		t, err := f.buildAt(i + 1)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}
