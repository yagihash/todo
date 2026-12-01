// Package tui holds the terminal UI of the todo app, built on Bubble Tea.
package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/todo"
)

const (
	help      = "j/k or up/down: move  space/enter: toggle  a: add  q: quit"
	inputHelp = "enter: add  esc: cancel"
	prompt    = "> "
)

// Model is the state of the TUI. It implements tea.Model.
type Model struct {
	list    *todo.List
	path    string
	cursor  int
	message string
	input   []rune // the text typed so far, in input mode
	inputOn bool   // keys go to the input line, not to the list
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
		m.inputOn = true
		m.input = nil
	}
	return m, nil
}

// updateInput handles a key in input mode.
func (m Model) updateInput(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.Keystroke() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.inputOn = false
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

// confirm adds the typed text as a task and saves. An empty text is refused
// and the input mode stays on. If saving fails, the list is made equal to the
// file again, the error is put on the message line and the input mode ends.
func (m *Model) confirm() {
	t, err := m.list.Add(string(m.input))
	if err != nil {
		m.message = err.Error()
		return
	}
	m.inputOn = false
	m.input = nil
	if err := m.list.Save(m.path); err != nil {
		if l, lerr := todo.Load(m.path); lerr == nil {
			m.list = l
		} else if _, rerr := m.list.Remove(t.ID); rerr != nil {
			err = fmt.Errorf("%w (undo: %v)", err, rerr)
		}
		m.cursor = min(m.cursor, max(len(m.list.Tasks())-1, 0))
		m.message = err.Error()
		return
	}
	m.cursor = len(m.list.Tasks()) - 1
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
	if m.inputOn {
		b.WriteString(prompt + safe(string(m.input)) + "\n")
	}
	b.WriteString(safe(m.message) + "\n")
	if m.inputOn {
		b.WriteString(inputHelp + "\n")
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
