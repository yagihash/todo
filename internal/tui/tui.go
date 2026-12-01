// Package tui holds the terminal UI of the todo app, built on Bubble Tea.
package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/todo"
)

const help = "j/k or up/down: move  space/enter: toggle  q: quit"

// Model is the state of the TUI. It implements tea.Model.
type Model struct {
	list    *todo.List
	path    string
	cursor  int
	message string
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
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	m.message = ""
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
	}
	return m, nil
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
		fmt.Fprintf(&b, "%s %d  %s %s\n", marker, t.ID, box, t.Text)
	}
	b.WriteString(m.message + "\n")
	b.WriteString(help + "\n")
	return b.String()
}
