// Package tui holds the terminal UI of the todo app, built on Bubble Tea.
package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/todo"
)

const (
	help       = "j/k or up/down: move  space/enter: toggle  a: add  e: edit  d: remove  q: quit"
	addHelp    = "enter: add  esc: cancel"
	editHelp   = "enter: save  esc: cancel"
	removeHelp = "y: remove  any other key: cancel"
	addPrompt  = "add> "
	editPrompt = "edit> "
)

// Model is the state of the TUI. It implements tea.Model.
type Model struct {
	list     *todo.List
	path     string
	cursor   int
	message  string
	input    []rune // the text typed so far, in input mode
	inputOn  bool   // keys go to the input line, not to the list
	editing  bool   // input mode edits the task editID; otherwise it adds one
	editID   int
	removeID int  // the task asked to be removed, when removing is true
	removing bool // the next key answers "remove ...?"
	width    int  // size of the terminal; 0 until the first tea.WindowSizeMsg
	height   int
	top      int // index of the first task shown, when the list is scrolled
}

var _ tea.Model = Model{}

// New returns a Model for the list, which is saved to path after each change.
func New(list *todo.List, path string) Model {
	return Model{list: list, path: path}
}

// Init implements tea.Model. It starts no command.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	nm := next.(Model)
	nm.scroll()
	return nm, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width, m.height = size.Width, size.Height
		return m, nil
	}
	if paste, ok := msg.(tea.PasteMsg); ok {
		if m.inputOn {
			m.message = ""
			m.input = append(m.input, dropControls(paste.Content)...)
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	m.message = ""
	if m.inputOn {
		return m.updateInput(key)
	}
	if m.removing {
		return m.updateRemove(key)
	}
	n := len(m.list.Tasks())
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
	case "space", "enter":
		if n > 0 {
			m.toggle()
		}
	case "a":
		m.inputOn, m.editing = true, false
		m.input = nil
	case "d":
		if n > 0 {
			t := m.list.Tasks()[m.cursor]
			m.removing, m.removeID = true, t.ID
			m.message = fmt.Sprintf("remove %d %q? y to confirm", t.ID, todo.Safe(t.Text))
		}
	case "e":
		if n > 0 {
			t := m.list.Tasks()[m.cursor]
			m.inputOn, m.editing, m.editID = true, true, t.ID
			m.input = dropControls(t.Text)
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
		m.removing = false
	}
	return m, nil
}

// remove removes the task asked for and saves. If saving fails, the list is
// made equal to the file again, the error is put on the message line and the
// confirmation stays.
func (m *Model) remove() {
	snap := m.list.Clone()
	if _, err := m.list.Remove(m.removeID); err != nil {
		m.removing = false
		m.message = err.Error()
		return
	}
	if err := m.list.Save(m.path); err != nil {
		m.recoverSave(err, func() error { m.list = snap; return nil })
		return
	}
	m.removing = false
	m.cursor = min(m.cursor, max(len(m.list.Tasks())-1, 0))
}

// updateInput handles a key in input mode.
func (m Model) updateInput(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.Keystroke() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.inputOn, m.editing = false, false
		m.input = nil
	case "enter":
		m.confirm()
	case "backspace":
		if len(m.input) > 0 {
			m.input = m.input[:len(m.input)-1]
		}
	default:
		m.input = append(m.input, dropControls(key.Text)...)
	}
	return m, nil
}

// confirm adds the typed text as a task, or changes the task being edited,
// and saves. An empty text is refused and the input mode stays on. If saving
// fails, the list is made equal to the file again, the error is put on the
// message line and the input mode ends.
func (m *Model) confirm() {
	var (
		t    todo.Task
		old  todo.Task
		err  error
		undo func() error
	)
	editing := m.editing
	if editing {
		for _, k := range m.list.Tasks() {
			if k.ID == m.editID {
				old = k
			}
		}
		t, err = m.list.Edit(m.editID, string(m.input))
		undo = func() error { _, e := m.list.Edit(old.ID, old.Text); return e }
	} else {
		t, err = m.list.Add(string(m.input))
		undo = func() error { _, e := m.list.Remove(t.ID); return e }
	}
	if err != nil {
		m.message = err.Error()
		return
	}
	m.inputOn, m.editing = false, false
	m.input = nil
	if err := m.list.Save(m.path); err != nil {
		m.recoverSave(err, undo)
		return
	}
	if !editing {
		m.cursor = len(m.list.Tasks()) - 1
	}
}

// toggle flips the done state of the task under the cursor and saves. If
// saving fails, the flip is undone and the error is put on the message line.
func (m *Model) toggle() {
	t := m.list.Tasks()[m.cursor]
	if _, err := m.list.SetDone(t.ID, !t.Done); err != nil {
		m.message = err.Error()
		return
	}
	if err := m.list.Save(m.path); err != nil {
		m.recoverSave(err, func() error { _, e := m.list.SetDone(t.ID, t.Done); return e })
	}
}

// recoverSave handles a failed save: the list is made equal to the file again
// and the message line says so. If the file cannot be loaded, undo puts the
// list on the screen back as it was before the change and the message says
// that too. The cursor stays on its line, or goes to the last task.
func (m *Model) recoverSave(err error, undo func() error) {
	l, lerr := todo.Load(m.path)
	if lerr == nil {
		m.list = l
	} else if uerr := undo(); uerr != nil {
		lerr = fmt.Errorf("%w (undo: %v)", lerr, uerr)
	}
	m.cursor = min(m.cursor, max(len(m.list.Tasks())-1, 0))
	m.message = saveFailedMessage(err, lerr)
}

// saveFailedMessage builds the message for a failed save; lerr is the error
// of reloading the file, or nil when the reload worked.
func saveFailedMessage(err, lerr error) string {
	if lerr != nil {
		return fmt.Sprintf("could not save: %v; could not reload the file either (%v); keeping the list on the screen", err, lerr)
	}
	return fmt.Sprintf("could not save: %v; showing the list as it is in the file", err)
}

// View implements tea.Model.
func (m Model) View() tea.View {
	return tea.NewView(m.render())
}

// fixedLines is the number of lines that are always there below the tasks:
// the input line when it is on, the message line and the help line.
func (m Model) fixedLines() int {
	if m.inputOn {
		return 3
	}
	return 2
}

// rows is the number of lines left for the tasks (and the markers), or -1 when
// the height of the terminal is not known.
func (m Model) rows() int {
	if m.height <= 0 {
		return -1
	}
	return max(m.height-m.fixedLines(), 0)
}

// span returns how many tasks are shown from index top, given rows lines and
// n tasks. The markers take a line each, but only when there are at least
// three lines; with less, the window has no markers.
func span(top, n, rows int) int {
	if rows < 3 {
		return rows
	}
	w := rows
	if top > 0 {
		w--
	}
	if top+w < n { // a task is below: the marker takes a line
		w--
	}
	return w
}

// scroll moves the window of tasks as little as needed, so that the cursor
// is in it and no line is left empty while tasks are hidden above.
func (m *Model) scroll() {
	n, rows := len(m.list.Tasks()), m.rows()
	if rows < 0 || n <= rows {
		m.top = 0
		return
	}
	m.top = min(max(m.top, 0), n-1)
	for m.top > 0 && m.top+span(m.top, n, rows) > n {
		m.top--
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	for m.top < m.cursor && m.cursor >= m.top+span(m.top, n, rows) {
		m.top++
	}
}

func (m Model) render() string {
	m.scroll()
	var lines []string
	tasks := m.list.Tasks()
	rows := m.rows()
	start, end := 0, len(tasks)
	if rows >= 0 && len(tasks) > rows {
		start = m.top
		end = min(start+span(start, len(tasks), rows), len(tasks))
	}
	if rows < 0 || rows > 0 {
		if len(tasks) == 0 {
			lines = append(lines, "No tasks.")
		}
		if start > 0 && rows >= 3 {
			lines = append(lines, fmt.Sprintf("↑ %d more", start))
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
			lines = append(lines, fmt.Sprintf("%s %d  %s %s", marker, t.ID, box, todo.Safe(t.Text)))
		}
		if end < len(tasks) && rows >= 3 {
			lines = append(lines, fmt.Sprintf("↓ %d more", len(tasks)-end))
		}
	}
	pr, hp := addPrompt, addHelp
	if m.editing {
		pr, hp = editPrompt, editHelp
	}
	var tail []string
	if m.inputOn {
		tail = append(tail, pr+todo.Safe(string(m.input)))
	}
	tail = append(tail, todo.Safe(m.message))
	if m.inputOn {
		tail = append(tail, hp)
	} else if m.removing {
		tail = append(tail, removeHelp)
	} else {
		tail = append(tail, help)
	}
	if m.height > 0 && len(tail) > m.height {
		tail = tail[len(tail)-m.height:] // too small for everything: keep the last lines
	}
	return strings.Join(append(lines, tail...), "\n") + "\n"
}

// dropControls returns the runes of s without the control characters.
func dropControls(s string) []rune {
	var out []rune
	for _, r := range s {
		if !todo.IsControl(r) {
			out = append(out, r)
		}
	}
	return out
}
