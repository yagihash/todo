package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/todo"
)

func press(t *testing.T, m Model, keys ...tea.KeyPressMsg) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var next tea.Model
		next, cmd = m.Update(k)
		m = next.(Model)
	}
	return m, cmd
}

func ch(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var (
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	up    = tea.KeyPressMsg{Code: tea.KeyUp}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	space = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

func newModel(t *testing.T, texts ...string) (Model, string) {
	t.Helper()
	l := &todo.List{}
	for _, s := range texts {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "todo.json")
	return New(l, path), path
}

func TestMove(t *testing.T) {
	m, _ := newModel(t, "a", "b", "c")
	steps := []struct {
		key  tea.KeyPressMsg
		want int
	}{
		{ch('k'), 0}, {up, 0}, {ch('j'), 1}, {down, 2}, {down, 2}, {ch('j'), 2}, {ch('k'), 1}, {up, 0},
	}
	for i, s := range steps {
		m, _ = press(t, m, s.key)
		if m.cursor != s.want {
			t.Fatalf("step %d: cursor = %d, want %d", i, m.cursor, s.want)
		}
	}
}

func TestToggle(t *testing.T) {
	for name, key := range map[string]tea.KeyPressMsg{"space": space, "enter": enter} {
		t.Run(name, func(t *testing.T) {
			m, path := newModel(t, "a", "b")
			m, _ = press(t, m, down, key)
			if got := m.list.Tasks(); got[0].Done || !got[1].Done {
				t.Fatalf("tasks = %+v", got)
			}
			l, err := todo.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := l.Tasks(); got[0].Done || !got[1].Done {
				t.Fatalf("saved tasks = %+v", got)
			}
			m, _ = press(t, m, key)
			l, err = todo.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if l.Tasks()[1].Done || m.list.Tasks()[1].Done {
				t.Fatal("second toggle did not undo the first")
			}
		})
	}
}

func TestQuit(t *testing.T) {
	for name, key := range map[string]tea.KeyPressMsg{"q": ch('q'), "ctrl+c": ctrlC} {
		m, _ := newModel(t, "a")
		_, cmd := press(t, m, key)
		if cmd == nil {
			t.Fatalf("%s: no command", name)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%s: command did not quit", name)
		}
	}
}

func TestSaveFailure(t *testing.T) {
	m, _ := newModel(t, "a")
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.path = filepath.Join(file, "todo.json")
	m, _ = press(t, m, space)
	if m.list.Tasks()[0].Done {
		t.Fatal("toggle was not undone")
	}
	if m.message == "" {
		t.Fatal("no message")
	}
	m, _ = press(t, m, ch('j'))
	if m.message != "" {
		t.Fatalf("message not cleared: %q", m.message)
	}
}

func TestEmpty(t *testing.T) {
	m, path := newModel(t)
	m, cmd := press(t, m, down, up, space, enter, ch('j'), ch('k'))
	if cmd != nil || m.cursor != 0 {
		t.Fatalf("cursor = %d, cmd = %v", m.cursor, cmd)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("file was written")
	}
	want := "No tasks.\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestUnchanged(t *testing.T) {
	m, _ := newModel(t, "a")
	before := m.View().Content
	next, cmd := m.Update(tea.WindowSizeMsg{Width: 10, Height: 5})
	next, _ = next.Update(ch('x'))
	if cmd != nil || next.(Model).View().Content != before {
		t.Fatal("state changed")
	}
}

func TestView(t *testing.T) {
	m, _ := newModel(t, "buy milk", "walk dog")
	want := "> 1  [ ] buy milk\n  2  [ ] walk dog\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, space, down)
	want = "  1  [x] buy milk\n> 2  [ ] walk dog\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m.message = "boom"
	want = "  1  [x] buy milk\n> 2  [ ] walk dog\nboom\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}
