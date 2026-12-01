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
			m.message = fmt.Sprintf("remove %d %q? y to confirm", t.ID, safe(t.Text))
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
		if l, lerr := todo.Load(m.path); lerr == nil {
			m.list = l
		} else {
			m.list = snap
		}
		m.cursor = min(m.cursor, max(len(m.list.Tasks())-1, 0))
		m.message = err.Error()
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
		if l, lerr := todo.Load(m.path); lerr == nil {
			m.list = l
		} else if uerr := undo(); uerr != nil {
			err = fmt.Errorf("%w (undo: %v)", err, uerr)
		}
		m.cursor = min(m.cursor, max(len(m.list.Tasks())-1, 0))
		m.message = err.Error()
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
		if _, uerr := m.list.SetDone(t.ID, t.Done); uerr != nil {
			err = fmt.Errorf("%w (undo: %v)", err, uerr)
		}
		m.message = err.Error()
	}
}

// View implements tea.Model.
func (m Model) View() tea.View {
	return tea.NewView(m.render())
}

func (m Model) render() string {
	var b strings.Builder
	tasks := m.list.Tasks()
	if len(tasks) == 0 {
		b.WriteString("No tasks.\n")
	}
	for i, t := range tasks {
		marker, box := " ", "[ ]"
		if i == m.cursor {
			marker = ">"
		}
		if t.Done {
			box = "[x]"
		}
		fmt.Fprintf(&b, "%s %d  %s %s\n", marker, t.ID, box, safe(t.Text))
	}
	pr, hp := addPrompt, addHelp
	if m.editing {
		pr, hp = editPrompt, editHelp
	}
	if m.inputOn {
		b.WriteString(pr + safe(string(m.input)) + "\n")
	}
	b.WriteString(safe(m.message) + "\n")
	if m.inputOn {
		b.WriteString(hp + "\n")
	} else if m.removing {
		b.WriteString(removeHelp + "\n")
	} else {
		b.WriteString(help + "\n")
	}
	return b.String()
}

// isControl reports whether r is a C0 control, DEL or a C1 control.
func isControl(r rune) bool {
	return r < 0x20 || (r >= 0x7f && r <= 0x9f)
}

// safe returns s with each control character replaced by U+FFFD, so that
// nothing drawn can act on the terminal. s itself is not changed.
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if isControl(r) {
			return '\uFFFD'
		}
		return r
	}, s)
}

// dropControls returns the runes of s without the control characters.
func dropControls(s string) []rune {
	var out []rune
	for _, r := range s {
		if !isControl(r) {
			out = append(out, r)
		}
	}
	return out
}
