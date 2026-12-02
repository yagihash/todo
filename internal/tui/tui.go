// Package tui holds the terminal UI of the todo app, built on Bubble Tea.
package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yagihash/todo/internal/todo"
)

const (
	help           = "j/k: move  space: toggle  a: add  /: search  q: quit  ?: keys"
	keysHelp       = "?/esc/q: close"
	searchHelp     = "enter: keep filter  esc: clear"
	searchPrompt   = "search> "
	noMatch        = "No task matches."
	moveOffMessage = "moving tasks is off while a filter is on; esc clears it"
	addHelp        = "enter: save  esc: cancel"
	editHelp       = "enter: save  esc: cancel"
	removeHelp     = "y: remove  other key: cancel"
	addPrompt      = "add> "
	editPrompt     = "edit> "
)

// keyList is what the key overlay shows: one key per line.
var keyList = []string{
	"j, down       move the cursor down",
	"k, up         move the cursor up",
	"J             move the task down",
	"K             move the task up",
	"ctrl+d        half a page down",
	"ctrl+u        half a page up",
	"g             go to the first task",
	"G             go to the last task",
	"space         toggle done",
	"enter         show or hide the note",
	"a             add a task",
	"e             edit the task",
	"d             remove the task",
	"/             search",
	"q, ctrl+c     quit",
	"esc            clear the filter, or close this list",
	"?             show or close this list",
}

// Model is the state of the TUI. It implements tea.Model.
type Model struct {
	// list is the list on the screen. The cache is keyed by this pointer, so
	// the list must never be changed in place once a Model has it: to change
	// the list, put a new *todo.List here (save does this after each write).
	list    *todo.List
	path    string
	cursor  int
	message string
	mode    mode
	width   int // size of the terminal; 0 until the first tea.WindowSizeMsg
	height  int
	top     int    // index of the first task shown, when the list is scrolled
	noteID  int    // the task whose note is shown below its row; 0 when none
	filter  string // the words kept by enter in the search line; "" when no filter is on
	cache   *taskCache
}

// taskCache keeps the copy of the tasks that todo.List.Tasks makes, and the
// ones that match the filter, so that a key or a View does not copy the whole
// list again. It is shared by the copies of a Model and is refilled when the
// list (the pointer) or the words of the filter are not the ones it was made
// for. The slices are shared: do not change them. mu is there because the
// copies share the cache and Bubble Tea may call View on another goroutine
// than Update.
type taskCache struct {
	mu       sync.Mutex
	list     *todo.List
	all      []todo.Task
	haveAll  bool
	wordsKey string
	shown    []todo.Task
	haveShow bool
}

// allTasks returns all the tasks of the list, whatever the filter.
func (m Model) allTasks() []todo.Task {
	c := m.cache
	if c == nil {
		return m.list.Tasks()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fillAll(m.list)
}

// fillAll returns the cached tasks of l; the caller holds c.mu.
func (c *taskCache) fillAll(l *todo.List) []todo.Task {
	if !c.haveAll || c.list != l {
		c.list, c.all, c.haveAll, c.haveShow = l, l.Tasks(), true, false
	}
	return c.all
}

// modeKind says what the keys do.
type modeKind int

const (
	modeList          modeKind = iota // keys move around the list and start the other modes
	modeAdd                           // keys go to the input line, which adds a task
	modeEdit                          // keys go to the input line, which edits a task
	modeConfirmRemove                 // the next key answers "remove ...?"
	modeSearch                        // keys go to the search line, which narrows the list as it is typed
	modeKeys                          // the list of keys is shown in place of the tasks
)

// mode is what the TUI is doing, with the data that belongs to it. The zero
// value is modeList.
type mode struct {
	kind  modeKind
	id    int    // the task being edited (modeEdit) or asked to be removed (modeConfirmRemove)
	input []rune // the text typed so far (modeAdd, modeEdit and modeSearch); copied when the mode starts, and on each change (see typed)
}

// typed returns the input with add put at its end. It copies, so that Model
// values that share the old input never see the change.
func (m Model) typed(add []rune) []rune {
	return append(slices.Clone(m.mode.input), add...)
}

// typing reports whether keys go to the input line.
func (m Model) typing() bool {
	return m.mode.kind == modeAdd || m.mode.kind == modeEdit || m.mode.kind == modeSearch
}

// words returns the words of the filter that is on: the ones being typed in
// the search line, or the ones kept by enter. It is empty when no filter is on.
func (m Model) words() []string {
	if m.mode.kind == modeSearch {
		return strings.Fields(string(m.mode.input))
	}
	return strings.Fields(m.filter)
}

// tasks returns the tasks shown: all of them, or the ones that match the
// filter. The cursor is an index into this slice.
func (m Model) tasks() []todo.Task {
	w := m.words()
	c := m.cache
	if len(w) == 0 {
		return m.allTasks()
	}
	if c == nil {
		return m.list.Find(w...)
	}
	key := strings.Join(w, "\x00")
	c.mu.Lock()
	defer c.mu.Unlock()
	all := c.fillAll(m.list)
	if !c.haveShow || c.wordsKey != key {
		var found []todo.Task
		for _, t := range all {
			if todo.Matches(t, w...) {
				found = append(found, t)
			}
		}
		c.shown, c.wordsKey, c.haveShow = found, key, true
	}
	return c.shown
}

// cursorID returns the ID of the task under the cursor, or 0 when none is shown.
func (m Model) cursorID() int {
	if t := m.tasks(); m.cursor >= 0 && m.cursor < len(t) {
		return t[m.cursor].ID
	}
	return 0
}

// focus puts the cursor on the shown task with the ID, or on 0 when it is not shown.
func (m *Model) focus(id int) {
	m.cursor = 0
	for i, t := range m.tasks() {
		if t.ID == id {
			m.cursor = i
			return
		}
	}
}

var _ tea.Model = Model{}

// New returns a Model for the list, which is saved to path after each change.
func New(list *todo.List, path string) Model {
	return Model{list: list, path: path, cache: &taskCache{}}
}

// Init implements tea.Model. It starts no command.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	nm := next.(Model)
	nm.closeStaleNote()
	nm.scroll()
	return nm, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		return m, nil
	}
	if paste, ok := msg.(tea.PasteMsg); ok {
		if m.typing() {
			m.message = ""
			id := m.cursorID()
			m.mode.input = m.typed(dropControls(paste.Content))
			if m.mode.kind == modeSearch {
				m.focus(id)
			}
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	m.message = ""
	switch m.mode.kind {
	case modeAdd, modeEdit:
		return m.updateInput(key)
	case modeSearch:
		return m.updateSearch(key)
	case modeConfirmRemove:
		return m.updateRemove(key)
	case modeKeys:
		switch key.Keystroke() {
		case "ctrl+c":
			return m, tea.Quit
		case "?", "shift+?", "esc", "q":
			m.mode = mode{}
		}
		return m, nil
	}
	return m.updateList(key)
}

// updateList handles a key in modeList.
func (m Model) updateList(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	tasks := m.tasks()
	n := len(tasks)
	filtered := len(m.words()) > 0
	switch key.Keystroke() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "j", "down":
		if m.cursor < n-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "ctrl+d":
		m.cursor = min(m.cursor+m.half(), max(n-1, 0))
	case "ctrl+u":
		m.cursor = max(m.cursor-m.half(), 0)
	case "g":
		m.cursor = 0
	case "G", "shift+g":
		m.cursor = max(n-1, 0)
	case "K", "shift+k", "J", "shift+j":
		if filtered {
			m.message = moveOffMessage
		} else if key.Keystroke() == "K" || key.Keystroke() == "shift+k" {
			if m.cursor > 0 {
				m.moveTask(-1)
			}
		} else if m.cursor < n-1 {
			m.moveTask(1)
		}
	case "?", "shift+?":
		m.mode = mode{kind: modeKeys}
	case "/":
		m.mode = mode{kind: modeSearch, input: []rune(m.filter)}
	case "esc":
		if filtered {
			id := m.cursorID()
			m.filter = ""
			m.focus(id)
		}
	case "space":
		if n > 0 {
			m.toggle()
		}
	case "enter":
		if n > 0 {
			m.toggleNote()
		}
	case "a":
		m.mode = mode{kind: modeAdd}
	case "d":
		if n > 0 {
			t := tasks[m.cursor]
			m.mode = mode{kind: modeConfirmRemove, id: t.ID}
			m.message = fmt.Sprintf("remove %d %q? y to confirm", t.ID, todo.Safe(t.Text))
		}
	case "e":
		if n > 0 {
			t := tasks[m.cursor]
			m.mode = mode{kind: modeEdit, id: t.ID, input: dropControls(t.Text)}
			if len(m.mode.input) != len([]rune(t.Text)) {
				m.message = droppedMessage
			}
		}
	}
	return m, nil
}

// updateRemove handles the key that answers the confirmation: y removes the
// task, any other key cancels (ctrl+c quits).
func (m Model) updateRemove(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.Keystroke() {
	case "ctrl+c":
		return m, tea.Quit
	case "y":
		m.remove()
	default:
		m.mode = mode{}
	}
	return m, nil
}

// droppedMessage is shown when editing starts on a text with control
// characters, which the input cannot hold.
const droppedMessage = "this text has control or invisible characters; they are dropped if you save the edit"

// lockedMessage is shown when the lock could not be had in time.
const lockedMessage = "the file is in use by another process"

// apply runs fn on the list as it is in the file, under the lock, and saves
// it (todo.Update). Afterwards the list on the screen is the one in the file,
// so that changes of other processes show up, and the cursor is on the task
// with ID focus, or on the same task as before when focus is 0. When that task
// is gone, the cursor goes to the nearest line. If the lock cannot be had, or
// fn refuses an empty text, the screen is left as it is. If the file cannot
// be read again, the list on the screen is kept. On any error the message line
// is set (id is the task named when it is gone); the caller decides what else
// stays on the screen.
func (m *Model) apply(id, focus int, fn func(*todo.List) error) (err error) {
	defer func() {
		if err != nil {
			m.message = failMessage(id, err)
		}
	}()
	return m.save(focus, fn)
}

// save does the work of apply, except for the message.
func (m *Model) save(focus int, fn func(*todo.List) error) error {
	tasks := m.tasks()
	idx := min(m.cursor, len(tasks)-1)
	if focus == 0 && idx >= 0 {
		focus = tasks[idx].ID
	}
	err := todo.Update(m.path, fn)
	if errors.Is(err, todo.ErrLocked) || errors.Is(err, todo.ErrEmptyText) || errors.Is(err, todo.ErrTextTooLong) {
		return err
	}
	l, lerr := todo.Load(m.path)
	if lerr == nil {
		m.list = l
	}
	if err != nil && !errors.Is(err, todo.ErrNotFound) {
		err = &saveError{err: err, reloadErr: lerr}
	}
	tasks = m.tasks()
	for i, t := range tasks {
		if t.ID == focus {
			m.cursor = i
			return err
		}
	}
	m.cursor = min(max(idx, 0), max(len(tasks)-1, 0))
	return err
}

// saveError is the error of apply when saving failed. reloadErr is the error
// of reading the file again, or nil when the list on the screen is now the
// one in the file.
type saveError struct {
	err       error
	reloadErr error
}

func (e *saveError) Error() string { return saveFailedMessage(e.err, e.reloadErr) }
func (e *saveError) Unwrap() error { return e.err }

// failMessage returns the text for the message line for an error of apply.
func failMessage(id int, err error) string {
	switch {
	case errors.Is(err, todo.ErrLocked):
		return lockedMessage
	case errors.Is(err, todo.ErrNotFound):
		return fmt.Sprintf("task %d is gone", id)
	}
	return err.Error() // a failed save: see saveError
}

// remove removes the task asked for and saves. If the task is gone, the
// confirmation ends. If saving fails, the error is put on the message line and
// the confirmation stays.
func (m *Model) remove() {
	id := m.mode.id
	err := m.apply(id, 0, func(l *todo.List) error {
		_, err := l.Remove(id)
		return err
	})
	if err != nil {
		if errors.Is(err, todo.ErrNotFound) {
			m.mode = mode{}
		}
		return
	}
	if m.noteID == id {
		m.noteID = 0
	}
	m.mode = mode{}
}

// updateInput handles a key in input mode.
func (m Model) updateInput(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.Keystroke() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = mode{}
	case "enter":
		m.confirm()
	case "backspace":
		if len(m.mode.input) > 0 {
			m.mode.input = slices.Clone(m.mode.input[:len(m.mode.input)-1])
		}
	default:
		m.mode.input = m.typed(dropControls(key.Text))
	}
	return m, nil
}

// updateSearch handles a key in the search line. The list is narrowed as the
// text changes; the cursor stays on its task when that is still shown.
func (m Model) updateSearch(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	id := m.cursorID()
	switch key.Keystroke() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = mode{}
		m.filter = ""
	case "enter":
		if len(m.words()) > 0 {
			m.filter = string(m.mode.input)
		} else {
			m.filter = ""
		}
		m.mode = mode{}
	case "backspace":
		if len(m.mode.input) > 0 {
			m.mode.input = slices.Clone(m.mode.input[:len(m.mode.input)-1])
		}
	default:
		m.mode.input = m.typed(dropControls(key.Text))
	}
	m.focus(id)
	return m, nil
}

// confirm adds the typed text as a task, or changes the task being edited,
// and saves. An empty text is refused and the input mode stays on, as it does
// when the lock cannot be had. If the task being edited is gone, or saving
// fails, the error is put on the message line and the input mode ends.
func (m *Model) confirm() {
	text, id := string(m.mode.input), m.mode.id
	var err error
	if m.mode.kind == modeEdit {
		var edited todo.Task
		err = m.apply(id, id, func(l *todo.List) (err error) {
			edited, err = l.Edit(id, text)
			return err
		})
		if err == nil && len(m.words()) > 0 && !todo.Matches(edited, m.words()...) {
			m.message = fmt.Sprintf("edited task %d; it does not match the filter", id)
		}
	} else {
		var added todo.Task
		err = m.apply(id, 0, func(l *todo.List) (err error) {
			added, err = l.Add(text)
			return err
		})
		if err == nil {
			if len(m.words()) > 0 && !todo.Matches(added, m.words()...) {
				m.message = fmt.Sprintf("added task %d; it does not match the filter", added.ID)
			} else {
				m.cursor = m.indexOf(added.ID)
			}
		}
	}
	if errors.Is(err, todo.ErrLocked) || errors.Is(err, todo.ErrEmptyText) || errors.Is(err, todo.ErrTextTooLong) {
		return
	}
	m.mode = mode{}
}

// indexOf returns the index of the task with the ID, or the last index.
func (m *Model) indexOf(id int) int {
	tasks := m.tasks()
	for i, t := range tasks {
		if t.ID == id {
			return i
		}
	}
	return max(len(tasks)-1, 0)
}

// toggle flips the done state of the task under the cursor and saves. The
// state is the one the screen shows, flipped, whatever the file has now.
func (m *Model) toggle() {
	t := m.tasks()[m.cursor]
	_ = m.apply(t.ID, 0, func(l *todo.List) error {
		_, err := l.SetDone(t.ID, !t.Done)
		return err
	})
}

// saveFailedMessage builds the message for a failed save; lerr is the error
// of reloading the file, or nil when the reload worked.
func saveFailedMessage(err, lerr error) string {
	if lerr != nil {
		return fmt.Sprintf("could not save: %v; could not reload the file either (%v); keeping the list on the screen", err, lerr)
	}
	return fmt.Sprintf("could not save: %v; showing the list as it is in the file", err)
}

// moveTask moves the task under the cursor by delta places (-1 up, 1 down)
// and saves. The place is taken from the list in the file, so that changes of
// other processes are kept; the cursor goes with the task.
func (m *Model) moveTask(delta int) {
	id := m.tasks()[m.cursor].ID
	_ = m.apply(id, id, func(l *todo.List) error {
		for i, t := range l.Tasks() {
			if t.ID == id {
				place := min(max(i+1+delta, 1), len(l.Tasks()))
				_, err := l.Move(id, place)
				return err
			}
		}
		return fmt.Errorf("task %d: %w", id, todo.ErrNotFound)
	})
}

// View implements tea.Model.
func (m Model) View() tea.View {
	return tea.NewView(m.render())
}

// fixedLines is the number of lines that are always there below the tasks:
// the input line when it is on, the message line and the help line.
func (m Model) fixedLines() int {
	if m.typing() || m.filterLine() {
		return 3
	}
	return 2
}

// filterLine reports whether the "filter: ..." line is shown: a filter is on,
// no input line is open and the key overlay is not.
func (m Model) filterLine() bool {
	return len(m.words()) > 0 && !m.typing() && m.mode.kind != modeKeys
}

// rows is the number of lines left for the tasks (and the markers), or -1 when
// the height of the terminal is not known.
func (m Model) rows() int {
	if m.height <= 0 {
		return -1
	}
	return max(m.height-m.fixedLines(), 0)
}

// half is the number of tasks ctrl+d and ctrl+u move by: half the lines of the
// list, and at least 1 (also when the height is not known).
func (m Model) half() int {
	return max(m.rows()/2, 1)
}

// noteIndent is put before each line of a note.
const noteIndent = "    "

// noteLines returns the lines of the note of task t when it is open, or nil.
// The lines are safe to draw, and not yet cut to the width.
func (m Model) noteLines(t todo.Task) []string {
	if m.noteID == 0 || t.ID != m.noteID || t.Note == "" {
		return nil
	}
	lines := strings.Split(t.Note, "\n")
	for i, l := range lines {
		lines[i] = noteIndent + todo.Safe(l)
	}
	return lines
}

// closeStaleNote closes the open note when its task is gone or has no note.
func (m *Model) closeStaleNote() {
	if m.noteID == 0 {
		return
	}
	for _, t := range m.allTasks() {
		if t.ID == m.noteID && t.Note != "" {
			return
		}
	}
	m.noteID = 0
}

// toggleNote shows the note of the task under the cursor, or hides it when
// it is shown. A task without a note is told on the message line.
func (m *Model) toggleNote() {
	t := m.tasks()[m.cursor]
	switch {
	case m.noteID == t.ID:
		m.noteID = 0
	case t.Note == "":
		m.message = fmt.Sprintf("task %d has no note", t.ID)
	default:
		m.noteID = t.ID
	}
}

// window returns the end of the window of tasks that starts at top: the tasks
// top..end-1 are shown, with their open note, in rows lines. The markers take
// a line each, but only when there are at least three lines; with less, the
// window has no markers. The first task is always in the window (when there is
// a line at all); its note is cut if it does not fit.
func (m Model) window(top, rows int) int {
	tasks := m.tasks()
	fill := func(budget int) int {
		end, used := top, 0
		for end < len(tasks) {
			c := 1 + len(m.noteLines(tasks[end]))
			if used+c > budget && end > top {
				break
			}
			if used+c > budget && budget < 1 {
				break
			}
			used += c
			end++
		}
		return end
	}
	if rows < 3 {
		return fill(rows)
	}
	budget := rows
	if top > 0 {
		budget--
	}
	end := fill(budget)
	if end < len(tasks) { // a task is below: the marker takes a line
		end = fill(budget - 1)
	}
	return end
}

// scroll moves the window of tasks as little as needed, so that the cursor
// is in it and no line is left empty while tasks are hidden above.
func (m *Model) scroll() {
	n, rows := len(m.tasks()), m.rows()
	if rows < 0 || n == 0 {
		m.top = 0
		return
	}
	m.top = min(max(m.top, 0), n-1)
	for m.top > 0 && m.window(m.top-1, rows) == n {
		m.top--
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	for m.top < m.cursor && m.cursor >= m.window(m.top, rows) {
		m.top++
	}
}

// fit cuts line to the width of the terminal, counted in columns, and ends a
// cut line with "…". A wide character takes two columns and a combining one
// none; a character is never cut in the middle. Width 0 (not known yet)
// cuts nothing.
func (m Model) fit(line string) string {
	if m.width <= 0 {
		return line
	}
	return ansi.Truncate(line, m.width, "…")
}

func (m Model) render() string {
	m.scroll()
	var lines []string
	tasks := m.tasks()
	rows := m.rows()
	start, end := 0, len(tasks)
	if rows >= 0 {
		start = m.top
		end = m.window(start, rows)
	}
	if m.mode.kind == modeKeys {
		keys := keyList
		if rows >= 2 && len(keys) > rows {
			keys = keys[:rows-1]
		} else if rows >= 0 && len(keys) > rows {
			keys = keys[:rows]
		}
		for _, l := range keys {
			lines = append(lines, m.fit(l))
		}
		if len(keys) < len(keyList) && rows >= 2 {
			lines = append(lines, m.fit(fmt.Sprintf("↓ %d more", len(keyList)-len(keys))))
		}
	} else if rows < 0 || rows > 0 {
		if len(tasks) == 0 {
			if len(m.words()) > 0 {
				lines = append(lines, m.fit(noMatch))
			} else {
				lines = append(lines, m.fit("No tasks."))
			}
		}
		if start > 0 && rows >= 3 {
			lines = append(lines, m.fit(fmt.Sprintf("↑ %d more", start)))
		}
		for i := start; i < end; i++ {
			t := tasks[i]
			marker, box := " ", "[ ]"
			if i == m.cursor {
				marker = ">"
			}
			if t.Done {
				box = "[x]"
			}
			lines = append(lines, m.fit(m.row(t, marker, box)))
			note := m.noteLines(t)
			if rows >= 0 {
				// Only the first task of the window can have its note cut.
				room := rows - len(lines)
				if rows >= 3 && end < len(tasks) {
					room--
				}
				note = note[:min(len(note), max(room, 0))]
			}
			for _, l := range note {
				lines = append(lines, m.fit(l))
			}
		}
		if end < len(tasks) && rows >= 3 {
			lines = append(lines, m.fit(fmt.Sprintf("↓ %d more", len(tasks)-end)))
		}
	}
	pr, hp := addPrompt, addHelp
	switch m.mode.kind {
	case modeEdit:
		pr, hp = editPrompt, editHelp
	case modeSearch:
		pr, hp = searchPrompt, searchHelp
	}
	var tail []string
	if m.typing() {
		tail = append(tail, m.fitEnd(pr, todo.Safe(string(m.mode.input))))
	}
	if w := m.words(); m.filterLine() {
		tail = append(tail, m.fit(fmt.Sprintf("filter: %s (%d of %d tasks)  esc: clear", todo.Safe(strings.Join(w, " ")), len(tasks), len(m.allTasks()))))
	}
	tail = append(tail, m.fit(todo.Safe(m.message)))
	if m.typing() {
		tail = append(tail, m.fit(hp))
	} else if m.mode.kind == modeConfirmRemove {
		tail = append(tail, m.fit(removeHelp))
	} else if m.mode.kind == modeKeys {
		tail = append(tail, m.fit(keysHelp))
	} else {
		tail = append(tail, m.fit(help))
	}
	if m.height > 0 && len(tail) > m.height {
		tail = tail[len(tail)-m.height:] // too small for everything: keep the last lines
	}
	return strings.Join(append(lines, tail...), "\n") + "\n"
}

// row returns the line of task t. When the head of the line (up to the
// priority mark) does not fit the width, the ID and the box are dropped so
// that the mark stays visible.
func (m Model) row(t todo.Task, marker, box string) string {
	mark := priorityMark(t)
	head := fmt.Sprintf("%s %d  %s %s", marker, t.ID, box, mark)
	if m.width > 0 && mark != " " && ansi.StringWidth(head) >= m.width {
		head = marker + " " + mark
	}
	return head + " " + todo.Safe(t.Text)
}

// fitEnd returns prompt followed by text, cut to the width so that the end of
// text is the part that shows; the cut start is marked with "…".
func (m Model) fitEnd(prompt, text string) string {
	avail := m.width - ansi.StringWidth(prompt)
	if m.width <= 0 || ansi.StringWidth(text) <= avail {
		return m.fit(prompt + text)
	}
	if avail < 2 {
		return m.fit(prompt)
	}
	// TruncateLeft keeps a wide character that straddles the cut, so cut
	// one more cell until the line fits.
	for n := ansi.StringWidth(text) - (avail - 1); ; n++ {
		if line := prompt + ansi.TruncateLeft(text, n, "…"); ansi.StringWidth(line) <= m.width {
			return line
		}
	}
}

// priorityMark returns the one-cell mark of the priority of t: "!" for high,
// "." for low and " " for normal.
func priorityMark(t todo.Task) string {
	switch t.Priority {
	case todo.PriorityHigh:
		return "!"
	case todo.PriorityLow:
		return "."
	}
	return " "
}

// dropControls returns the runes of s without the characters that
// todo.Safe would replace when drawing.
func dropControls(s string) []rune {
	return todo.Strip(s)
}
