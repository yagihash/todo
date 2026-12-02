package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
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
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, down, space)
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
	m, _ = press(t, m, space)
	l, err = todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if l.Tasks()[1].Done || m.list.Tasks()[1].Done {
		t.Fatal("second toggle did not undo the first")
	}
}

func TestEnterDoesNotToggle(t *testing.T) {
	m, _ := newModel(t, "a")
	m, _ = press(t, m, enter)
	if m.list.Tasks()[0].Done {
		t.Fatal("enter toggled done")
	}
}

// withNotes returns a model of tasks a, b, c where the notes are set by id.
func withNotes(t *testing.T, notes map[int]string) Model {
	t.Helper()
	m, path := newModel(t, "a", "b", "c")
	other(t, path, func(l *todo.List) error {
		for id, n := range notes {
			if _, err := l.SetNote(id, n); err != nil {
				return err
			}
		}
		return nil
	})
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m.list = l
	return m
}

func TestNoteShowHide(t *testing.T) {
	m := withNotes(t, map[int]string{1: "one\ntwo", 2: "other"})
	m, _ = press(t, m, enter)
	want := "> 1  [ ]   a\n    one\n    two\n  2  [ ]   b\n  3  [ ]   c\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, down, enter) // only one note at a time
	want = "  1  [ ]   a\n> 2  [ ]   b\n    other\n  3  [ ]   c\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, enter)
	want = "  1  [ ]   a\n> 2  [ ]   b\n  3  [ ]   c\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestNoteNone(t *testing.T) {
	m := withNotes(t, map[int]string{1: "x"})
	m, _ = press(t, m, enter, down, enter)
	if m.message != "task 2 has no note" || m.noteID != 1 {
		t.Fatalf("message = %q, noteID = %d", m.message, m.noteID)
	}
}

func TestNoteSafeAndFit(t *testing.T) {
	m := withNotes(t, map[int]string{1: "a\x1b[31mb\nc\u202ed\nあいうえおかき"})
	m = withSize(m, 10, 20)
	m, _ = press(t, m, enter)
	got := m.View().Content
	for _, bad := range []string{"\x1b", "\u202e"} {
		if strings.Contains(got, bad) {
			t.Fatalf("View has %q: %q", bad, got)
		}
	}
	want := "> 1  [ ] …\n    a\uFFFD[31…\n    c\uFFFDd\n    あい…\n"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("View = %q, want prefix %q", got, want)
	}
}

func TestNoteScroll(t *testing.T) {
	var lines []string
	for i := range 10 {
		lines = append(lines, fmt.Sprintf("line%d", i))
	}
	m := withNotes(t, map[int]string{1: strings.Join(lines, "\n")})
	m = withSize(m, 40, 6)
	m, _ = press(t, m, enter)
	for _, k := range []tea.KeyPressMsg{ch('j'), ch('j'), ch('k'), ch('k')} {
		got := strings.Split(m.View().Content, "\n")
		if len(got) > 7 { // at most 6 lines and the final newline
			t.Fatalf("View = %q", m.View().Content)
		}
		if !strings.Contains(m.View().Content, fmt.Sprintf("> %d ", m.list.Tasks()[m.cursor].ID)) {
			t.Fatalf("cursor off screen: %q", m.View().Content)
		}
		m, _ = press(t, m, k)
	}
}

func TestNoteCloses(t *testing.T) {
	m := withNotes(t, map[int]string{1: "x"})
	path := m.path
	m, _ = press(t, m, enter)
	other(t, path, func(l *todo.List) error { _, err := l.SetNote(1, ""); return err })
	m, _ = press(t, m, space)
	if m.noteID != 0 || strings.Contains(m.View().Content, "    x") {
		t.Fatalf("note still open: %q", m.View().Content)
	}
	m = withNotes(t, map[int]string{1: "x"})
	m, _ = press(t, m, enter, ch('d'), ch('y'))
	if m.noteID != 0 || len(m.list.Tasks()) != 2 {
		t.Fatalf("noteID = %d", m.noteID)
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
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
	want := "No tasks.\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestUnchanged(t *testing.T) {
	m, _ := newModel(t, "a")
	before := m.View().Content
	next, cmd := m.Update(tea.WindowSizeMsg{Width: 200, Height: 5})
	next, _ = next.Update(ch('x'))
	if cmd != nil || next.(Model).View().Content != before {
		t.Fatal("state changed")
	}
}

func TestView(t *testing.T) {
	m, _ := newModel(t, "buy milk", "walk dog")
	want := "> 1  [ ]   buy milk\n  2  [ ]   walk dog\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, space, down)
	want = "  1  [x]   buy milk\n> 2  [ ]   walk dog\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m.message = "boom"
	want = "  1  [x]   buy milk\n> 2  [ ]   walk dog\nboom\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m, _ = press(t, m, ch(r))
	}
	return m
}

var (
	esc       = tea.KeyPressMsg{Code: tea.KeyEscape}
	backspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
)

func loadTexts(t *testing.T, path string) []string {
	t.Helper()
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, k := range l.Tasks() {
		got = append(got, k.Text)
	}
	return got
}

func TestAdd(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "buy milk")
	m, _ = press(t, m, enter)
	if m.typing() {
		t.Fatal("input mode still on")
	}
	if m.cursor != 2 {
		t.Fatalf("cursor = %d, want 2", m.cursor)
	}
	want := []string{"a", "b", "buy milk"}
	if got := loadTexts(t, path); !slices.Equal(got, want) {
		t.Fatalf("saved = %q", got)
	}
	if got := m.list.Tasks(); len(got) != 3 || got[2].Text != "buy milk" {
		t.Fatalf("tasks = %+v", got)
	}
}

func TestAddCursorMovesFromTop(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	m, _ = press(t, m, ch('a'), ch('x'), enter)
	if m.cursor != 2 {
		t.Fatalf("cursor = %d", m.cursor)
	}
}

func TestInputBackspace(t *testing.T) {
	m, _ := newModel(t)
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "ab日本")
	m, _ = press(t, m, backspace)
	if got := string(m.mode.input); got != "ab日" {
		t.Fatalf("input = %q", got)
	}
	m, _ = press(t, m, backspace, backspace, backspace, backspace)
	if len(m.mode.input) != 0 {
		t.Fatalf("input = %q", string(m.mode.input))
	}
}

func TestInputPaste(t *testing.T) {
	m, path := newModel(t)
	m, _ = press(t, m, ch('a'))
	next, _ := m.Update(tea.PasteMsg{Content: "買い物 milk"})
	m = next.(Model)
	_, _ = press(t, m, enter)
	if got := loadTexts(t, path); !slices.Equal(got, []string{"買い物 milk"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestInputEscape(t *testing.T) {
	m, path := newModel(t, "a")
	before := m.View().Content
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "x")
	m, _ = press(t, m, esc)
	if m.typing() || m.View().Content != before {
		t.Fatalf("not restored: %q", m.View().Content)
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
	m, _ = press(t, m, ch('a'))
	if len(m.mode.input) != 0 {
		t.Fatal("old text kept")
	}
}

func TestInputEmpty(t *testing.T) {
	m, path := newModel(t, "a")
	m, _ = press(t, m, ch('a'), space, space, enter)
	if !m.typing() || string(m.mode.input) != "  " {
		t.Fatalf("typing = %v, input = %q", m.typing(), string(m.mode.input))
	}
	if m.message != todo.ErrEmptyText.Error() {
		t.Fatalf("message = %q", m.message)
	}
	if len(m.list.Tasks()) != 1 {
		t.Fatal("task added")
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
}

func TestInputIgnoredKeys(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	m, cmd := press(t, m, ch('a'), ch('j'), ch('q'), down, up, tea.KeyPressMsg{Code: tea.KeyTab})
	if cmd != nil {
		t.Fatal("q quit in input mode")
	}
	if string(m.mode.input) != "jq" || m.cursor != 0 || !m.typing() {
		t.Fatalf("input = %q, cursor = %d", string(m.mode.input), m.cursor)
	}
	_, cmd = press(t, m, ctrlC)
	if cmd == nil {
		t.Fatal("ctrl+c did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+c did not quit")
	}
}

func TestInputSaveFailure(t *testing.T) {
	m, _ := newModel(t, "a")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.path = filepath.Join(file, "todo.json")
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "new")
	m, _ = press(t, m, enter)
	if m.typing() || m.message == "" {
		t.Fatalf("typing = %v, message = %q", m.typing(), m.message)
	}
	if got := m.list.Tasks(); len(got) != 1 || got[0].Text != "a" {
		t.Fatalf("tasks = %+v", got)
	}
	if m.cursor != 0 {
		t.Fatalf("cursor = %d", m.cursor)
	}
}

func TestInputView(t *testing.T) {
	m, _ := newModel(t, "buy milk")
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "日本")
	want := "> 1  [ ]   buy milk\nadd> 日本\n\n" + addHelp + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, backspace, backspace, enter)
	want = "> 1  [ ]   buy milk\nadd> \n" + todo.ErrEmptyText.Error() + "\n" + addHelp + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func checkNoControls(t *testing.T, view string) {
	t.Helper()
	for i, line := range strings.Split(view, "\n") {
		for _, r := range line {
			if todo.IsControl(r) {
				t.Errorf("line %d has control %U: %q", i, r, line)
			}
		}
	}
}

func TestViewSanitizesTasks(t *testing.T) {
	raw := "a\x1b[31mred\nb\tc\rd\x7f\u009b"
	m, path := newModel(t, raw)
	before, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	got := m.View().Content
	checkNoControls(t, got)
	want := "> 1  [ ]   a�[31mred�b�c�d��\n"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("View = %q, want prefix %q", got, want)
	}
	if texts := m.list.Tasks(); texts[0].Text != raw {
		t.Fatalf("memory changed: %q", texts[0].Text)
	}
	after, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("file changed by drawing")
	}
}

func TestViewSanitizesMessageAndInput(t *testing.T) {
	m, _ := newModel(t, "x")
	m.message = "open \x1b]0;evil\x07file\n: no"
	got := m.View().Content
	checkNoControls(t, got)
	if !strings.Contains(got, "open �]0;evil�file�: no\n") {
		t.Fatalf("View = %q", got)
	}
	m.mode = mode{kind: modeAdd, input: []rune("p\x1b[2Jq")}
	got = m.View().Content
	checkNoControls(t, got)
	if !strings.Contains(got, "add> p�[2Jq\n") {
		t.Fatalf("View = %q", got)
	}
}

func TestInputDropsControls(t *testing.T) {
	m, path := newModel(t)
	m, _ = press(t, m, ch('a'))
	next, _ := m.Update(tea.PasteMsg{Content: "a\x1b[31mb\nc\td\r\x7fe\u0085"})
	m = next.(Model)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'z', Text: "z\x1b"})
	_, _ = press(t, m, enter)
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a[31mbcdez"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestViewKeepsNormalText(t *testing.T) {
	m, _ := newModel(t, "買い物 milk, (2) \"q\" #!?")
	want := "> 1  [ ]   買い物 milk, (2) \"q\" #!?\n"
	if got := m.View().Content; !strings.HasPrefix(got, want) {
		t.Fatalf("View = %q", got)
	}
}

func TestEdit(t *testing.T) {
	m, path := newModel(t, "a", "buy milk", "c")
	m, _ = press(t, m, down, ch('e'))
	if !m.typing() || string(m.mode.input) != "buy milk" {
		t.Fatalf("typing = %v, input = %q", m.typing(), string(m.mode.input))
	}
	m, _ = press(t, m, backspace, backspace, backspace, backspace)
	m = typeText(t, m, "eggs")
	m, _ = press(t, m, enter)
	if m.typing() || m.cursor != 1 {
		t.Fatalf("typing = %v, cursor = %d", m.typing(), m.cursor)
	}
	if got := m.list.Tasks()[1].Text; got != "buy eggs" {
		t.Fatalf("memory = %q", got)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "buy eggs", "c"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestEditKeepsDone(t *testing.T) {
	m, path := newModel(t, "a")
	m, _ = press(t, m, space, ch('e'), ch('b'), enter)
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Tasks()[0]; got.Text != "ab" || !got.Done {
		t.Fatalf("saved = %+v", got)
	}
	if got := m.list.Tasks()[0]; got.Text != "ab" || !got.Done {
		t.Fatalf("memory = %+v", got)
	}
}

func TestEditJapanese(t *testing.T) {
	m, path := newModel(t, "買い物")
	m, _ = press(t, m, ch('e'), backspace)
	m = typeText(t, m, "物と掃除")
	_, _ = press(t, m, enter)
	if got := loadTexts(t, path); !slices.Equal(got, []string{"買い物と掃除"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestEditEscape(t *testing.T) {
	m, path := newModel(t, "a")
	before := m.View().Content
	m, _ = press(t, m, ch('e'), ch('x'), esc)
	if m.typing() || (m.mode.kind == modeEdit) || m.View().Content != before {
		t.Fatalf("not restored: %q", m.View().Content)
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
	m, _ = press(t, m, ch('a'))
	if (m.mode.kind == modeEdit) || len(m.mode.input) != 0 {
		t.Fatal("add mode inherited edit state")
	}
}

func TestEditDroppedControls(t *testing.T) {
	m, path := newModel(t, "a", "x\x1b[31m\ty")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, _ = press(t, m, down, ch('e'))
	if m.message != droppedMessage || string(m.mode.input) != "x[31my" {
		t.Fatalf("message = %q, input = %q", m.message, string(m.mode.input))
	}
	want := "  1  [ ]   a\n> 2  [ ]   x\uFFFD[31m\uFFFDy\nedit> x[31my\n" + droppedMessage + "\n" + editHelp + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	c, _ := press(t, m, esc)
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) || c.list.Tasks()[1].Text != "x\x1b[31m\ty" {
		t.Fatalf("changed by esc: %q (%v)", after, err)
	}
	_, _ = press(t, m, enter)
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "x[31my"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestEditNoMessageForNormalText(t *testing.T) {
	m, _ := newModel(t, "買い物 👨‍👩‍👧")
	m, _ = press(t, m, ch('e'))
	if m.message != "" {
		t.Fatalf("message = %q", m.message)
	}
}

func TestEditEmpty(t *testing.T) {
	m, path := newModel(t, "a")
	m, _ = press(t, m, ch('e'), backspace, space, enter)
	if !m.typing() || !(m.mode.kind == modeEdit) || string(m.mode.input) != " " {
		t.Fatalf("typing = %v, input = %q", m.typing(), string(m.mode.input))
	}
	if m.message != todo.ErrEmptyText.Error() {
		t.Fatalf("message = %q", m.message)
	}
	if m.list.Tasks()[0].Text != "a" {
		t.Fatal("task changed")
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
}

func TestEditSaveFailure(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.path = filepath.Join(file, "todo.json")
	m, _ = press(t, m, down, ch('e'), ch('x'), enter)
	if m.typing() || (m.mode.kind == modeEdit) || m.message == "" {
		t.Fatalf("typing = %v, message = %q", m.typing(), m.message)
	}
	if got := m.list.Tasks(); got[1].Text != "b" {
		t.Fatalf("tasks = %+v", got)
	}
	if m.cursor != 1 {
		t.Fatalf("cursor = %d", m.cursor)
	}
}

func TestEditOnEmptyList(t *testing.T) {
	m, path := newModel(t)
	m, cmd := press(t, m, ch('e'))
	if cmd != nil || m.typing() {
		t.Fatal("edit mode on an empty list")
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
}

func TestEditView(t *testing.T) {
	m, _ := newModel(t, "buy milk", "買い物")
	m, _ = press(t, m, down, ch('e'))
	want := "  1  [ ]   buy milk\n> 2  [ ]   買い物\nedit> 買い物\n\n" + editHelp + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, backspace, backspace, backspace, enter)
	want = "  1  [ ]   buy milk\n> 2  [ ]   買い物\nedit> \n" + todo.ErrEmptyText.Error() + "\n" + editHelp + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func texts(m Model) []string {
	var out []string
	for _, k := range m.list.Tasks() {
		out = append(out, k.Text)
	}
	return out
}

func TestRemoveConfirm(t *testing.T) {
	m, path := newModel(t, "a", "b", "c")
	m, _ = press(t, m, down, ch('d'))
	if !(m.mode.kind == modeConfirmRemove) || m.message != `remove 2 "b"? y to confirm` {
		t.Fatalf("removing = %v, message = %q", (m.mode.kind == modeConfirmRemove), m.message)
	}
	m, _ = press(t, m, ch('y'))
	if (m.mode.kind == modeConfirmRemove) || m.message != "" {
		t.Fatalf("removing = %v, message = %q", (m.mode.kind == modeConfirmRemove), m.message)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestRemoveCancel(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{ch('n'), ch('j'), ch('d'), enter, space, ch('Y')} {
		m, path := newModel(t, "a", "b")
		m, _ = press(t, m, ch('d'), key)
		if (m.mode.kind == modeConfirmRemove) || m.cursor != 0 || !slices.Equal(texts(m), []string{"a", "b"}) {
			t.Fatalf("key %v: removing = %v, cursor = %d, tasks = %q", key, (m.mode.kind == modeConfirmRemove), m.cursor, texts(m))
		}
		if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
			t.Fatalf("file changed: %q", got)
		}
	}
}

func TestRemoveCursor(t *testing.T) {
	tests := []struct {
		name   string
		moves  []tea.KeyPressMsg
		want   []string
		cursor int
	}{
		{"first", nil, []string{"b", "c"}, 0},
		{"middle", []tea.KeyPressMsg{down}, []string{"a", "c"}, 1},
		{"last", []tea.KeyPressMsg{down, down}, []string{"a", "b"}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newModel(t, "a", "b", "c")
			m, _ = press(t, m, tc.moves...)
			m, _ = press(t, m, ch('d'), ch('y'))
			if got := texts(m); !slices.Equal(got, tc.want) || m.cursor != tc.cursor {
				t.Fatalf("tasks = %q, cursor = %d", got, m.cursor)
			}
		})
	}
}

func TestRemoveLastTaskLeavesEmptyList(t *testing.T) {
	m, _ := newModel(t, "a")
	m, _ = press(t, m, ch('d'), ch('y'))
	want := "No tasks.\n\n" + help + "\n"
	if got := m.View().Content; got != want || m.cursor != 0 {
		t.Fatalf("View = %q, cursor = %d", got, m.cursor)
	}
}

func TestRemoveOnEmptyList(t *testing.T) {
	m, path := newModel(t)
	m, cmd := press(t, m, ch('d'))
	if cmd != nil || (m.mode.kind == modeConfirmRemove) || m.message != "" {
		t.Fatal("remove mode on an empty list")
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) {
		t.Fatalf("file changed: %q", got)
	}
}

func TestRemoveKeepsIDUnused(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('j'), ch('d'), ch('y'), ch('a'))
	m = typeText(t, m, "c")
	_, _ = press(t, m, enter)
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Tasks(); len(got) != 2 || got[1].Text != "c" || got[1].ID != 3 {
		t.Fatalf("tasks = %+v", got)
	}
}

func TestRemoveSaveFailure(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.path = filepath.Join(file, "todo.json")
	m, _ = press(t, m, down, ch('d'), ch('y'))
	if !(m.mode.kind == modeConfirmRemove) || m.message == "" {
		t.Fatalf("removing = %v, message = %q", (m.mode.kind == modeConfirmRemove), m.message)
	}
	if got := texts(m); !slices.Equal(got, []string{"a", "b"}) || m.cursor != 1 {
		t.Fatalf("tasks = %q, cursor = %d", got, m.cursor)
	}
	if got := m.View().Content; !strings.HasSuffix(got, removeHelp+"\n") {
		t.Fatalf("View = %q", got)
	}
}

func TestRemoveSaveFailureReloadsFile(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('j'), ch('d'), ch('y')) // file has "a" only now
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	// Load of a directory fails, Save fails: the screen keeps the old list.
	m, _ = press(t, m, ch('d'), ch('y'))
	if m.message == "" || !slices.Equal(texts(m), []string{"a"}) {
		t.Fatalf("message = %q, tasks = %q", m.message, texts(m))
	}
}

func TestRemoveView(t *testing.T) {
	m, _ := newModel(t, "buy milk", "買い物")
	m, _ = press(t, m, down, ch('d'))
	want := "  1  [ ]   buy milk\n> 2  [ ]   買い物\nremove 2 \"買い物\"? y to confirm\n" + removeHelp + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, ch('y'))
	want = "> 1  [ ]   buy milk\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func sized(t *testing.T, h int, n int) Model {
	t.Helper()
	var ts []string
	for i := 1; i <= n; i++ {
		ts = append(ts, "t"+string(rune('a'+i-1)))
	}
	m, _ := newModel(t, ts...)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: h})
	return next.(Model)
}

func TestScrollTop(t *testing.T) {
	m := sized(t, 6, 10) // 4 rows: 3 tasks and a marker
	want := "> 1  [ ]   ta\n  2  [ ]   tb\n  3  [ ]   tc\n↓ 7 more\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestScrollMiddle(t *testing.T) {
	m := sized(t, 7, 10) // 5 rows: 3 tasks and two markers
	m, _ = press(t, m, down, down, down, down, down)
	want := "↑ 3 more\n  4  [ ]   td\n  5  [ ]   te\n> 6  [ ]   tf\n↓ 4 more\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestScrollBottom(t *testing.T) {
	m := sized(t, 6, 10)
	m, _ = press(t, m, ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'))
	want := "↑ 7 more\n  8  [ ]   th\n  9  [ ]   ti\n> 10  [ ]   tj\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestScrollPastEdge(t *testing.T) {
	m := sized(t, 6, 10) // window of 3 tasks
	m, _ = press(t, m, down, down)
	if m.top != 0 {
		t.Fatalf("top = %d, want 0", m.top)
	}
	m, _ = press(t, m, down) // cursor 3: the window moves by one, with the up marker
	if !strings.Contains(m.View().Content, "↑ 2 more") || !strings.Contains(m.View().Content, "> 4") {
		t.Fatalf("View = %q", m.View().Content)
	}
	m, _ = press(t, m, up, up, up)
	if m.top != 0 || !strings.Contains(m.View().Content, "> 1") {
		t.Fatalf("top = %d, View = %q", m.top, m.View().Content)
	}
}

func TestScrollAddedTaskVisible(t *testing.T) {
	m := sized(t, 6, 10)
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "new")
	m, _ = press(t, m, enter)
	got := m.View().Content
	if !strings.Contains(got, "> 11  [ ]   new") {
		t.Fatalf("View = %q", got)
	}
}

func TestScrollResizeKeepsCursor(t *testing.T) {
	m := sized(t, 20, 10)
	m, _ = press(t, m, ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'), ch('j'))
	next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 5})
	m = next.(Model)
	got := m.View().Content
	if !strings.Contains(got, "> 9") || len(strings.Split(got, "\n")) != 6 {
		t.Fatalf("View = %q", got)
	}
}

func TestScrollTinyHeights(t *testing.T) {
	m := sized(t, 0, 3)
	if got := m.View().Content; strings.Count(got, "\n") != 5 {
		t.Fatalf("height 0 shows everything: %q", got)
	}
	m = sized(t, 1, 3)
	if got, want := m.View().Content, help+"\n"; got != want {
		t.Fatalf("height 1: View = %q, want %q", got, want)
	}
	m = sized(t, 3, 3)
	m, _ = press(t, m, down, down)
	if got, want := m.View().Content, "> 3  [ ]   tc\n\n"+help+"\n"; got != want {
		t.Fatalf("height 3: View = %q, want %q", got, want)
	}
	m = sized(t, 4, 3) // two rows: no markers
	m, _ = press(t, m, down, down)
	if got, want := m.View().Content, "  2  [ ]   tb\n> 3  [ ]   tc\n\n"+help+"\n"; got != want {
		t.Fatalf("height 4: View = %q, want %q", got, want)
	}
	m = sized(t, 2, 3)
	m, _ = press(t, m, ch('a'))
	if got := m.View().Content; strings.Count(got, "\n") != 2 {
		t.Fatalf("input on, height 2: %q", got)
	}
}

func TestScrollRemoveShrinks(t *testing.T) {
	m := sized(t, 6, 10)
	for range 9 {
		m, _ = press(t, m, ch('j'))
	}
	m, _ = press(t, m, ch('d'), ch('y'))
	got := m.View().Content
	if !strings.Contains(got, "> 9") || strings.Count(got, "\n") != 6 {
		t.Fatalf("View = %q", got)
	}
}

// other does what another process does: it runs fn on the file under the lock.
func other(t *testing.T, path string, fn func(*todo.List) error) {
	t.Helper()
	if err := todo.Update(path, fn); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveGone(t *testing.T) {
	m, path := newModel(t, "a", "b", "c")
	m, _ = press(t, m, ch('j'), ch('d'))
	other(t, path, func(l *todo.List) error { _, err := l.Remove(2); return err })
	m, _ = press(t, m, ch('y'))
	if m.message != "task 2 is gone" || (m.mode.kind == modeConfirmRemove) {
		t.Fatalf("message = %q, removing = %v", m.message, (m.mode.kind == modeConfirmRemove))
	}
	if got := texts(m); !slices.Equal(got, []string{"a", "c"}) || m.cursor != 1 {
		t.Fatalf("tasks = %q, cursor = %d", got, m.cursor)
	}
}

func TestEditGone(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('j'), ch('e'))
	other(t, path, func(l *todo.List) error { _, err := l.Remove(2); return err })
	m, _ = press(t, m, ch('x'), enter)
	if m.message != "task 2 is gone" || m.typing() {
		t.Fatalf("message = %q, typing = %v", m.message, m.typing())
	}
	if got := texts(m); !slices.Equal(got, []string{"a"}) || m.cursor != 0 {
		t.Fatalf("tasks = %q, cursor = %d", got, m.cursor)
	}
}

func TestToggleGone(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('j'))
	other(t, path, func(l *todo.List) error { _, err := l.Remove(2); return err })
	m, _ = press(t, m, space)
	if m.message != "task 2 is gone" || !slices.Equal(texts(m), []string{"a"}) || m.cursor != 0 {
		t.Fatalf("message = %q, tasks = %q, cursor = %d", m.message, texts(m), m.cursor)
	}
}

func TestKeepsOtherProcessAdd(t *testing.T) {
	m, path := newModel(t, "a", "b")
	other(t, path, func(l *todo.List) error { _, err := l.Add("c"); return err })
	m, _ = press(t, m, ch('j'), space)
	if got := texts(m); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("screen = %q", got)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("file = %q", got)
	}
	if m.cursor != 1 || !m.list.Tasks()[1].Done {
		t.Fatalf("cursor = %d, tasks = %+v", m.cursor, m.list.Tasks())
	}
}

func TestCursorByIDAfterReload(t *testing.T) {
	m, path := newModel(t, "a", "b", "c")
	m, _ = press(t, m, ch('j'), ch('j'))
	other(t, path, func(l *todo.List) error { _, err := l.Remove(1); return err })
	m, _ = press(t, m, space)
	if m.cursor != 1 || m.list.Tasks()[m.cursor].ID != 3 {
		t.Fatalf("cursor = %d, tasks = %+v", m.cursor, m.list.Tasks())
	}
}

func TestAddAfterOtherProcessAdd(t *testing.T) {
	m, path := newModel(t, "a")
	other(t, path, func(l *todo.List) error { _, err := l.Add("b"); return err })
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "c")
	m, _ = press(t, m, enter)
	if got := texts(m); !slices.Equal(got, []string{"a", "b", "c"}) || m.cursor != 2 {
		t.Fatalf("screen = %q, cursor = %d", got, m.cursor)
	}
}

func TestLockedKeepsScreen(t *testing.T) {
	old := todo.LockTimeout
	todo.LockTimeout = 20 * time.Millisecond
	defer func() { todo.LockTimeout = old }()
	m, path := newModel(t, "a", "b")
	other(t, path, func(l *todo.List) error {
		// The lock is held here: every key of the TUI times out.
		m, _ = press(t, m, ch('j'), space)
		if m.message != lockedMessage || m.list.Tasks()[1].Done || m.cursor != 1 {
			t.Errorf("toggle: message = %q, tasks = %+v", m.message, m.list.Tasks())
		}
		m, _ = press(t, m, ch('e'), ch('x'), enter)
		if m.message != lockedMessage || !m.typing() || string(m.mode.input) != "bx" {
			t.Errorf("edit: message = %q, typing = %v, input = %q", m.message, m.typing(), string(m.mode.input))
		}
		m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}, ch('d'), ch('y'))
		if m.message != lockedMessage || !(m.mode.kind == modeConfirmRemove) || len(m.list.Tasks()) != 2 {
			t.Errorf("remove: message = %q, removing = %v", m.message, (m.mode.kind == modeConfirmRemove))
		}
		return nil
	})
}

func TestInputDropsBidiAndInvisible(t *testing.T) {
	bad := "\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\u200e\u200f\u061c\u200b\u200c\u200d\u2060\ufeff\u00ad\u034f\u180e\u2061\U000e0020"
	for _, tc := range []struct {
		name  string
		paste bool
	}{{"paste", true}, {"typed", false}} {
		t.Run(tc.name, func(t *testing.T) {
			m, path := newModel(t)
			m, _ = press(t, m, ch('a'))
			var msg tea.Msg = tea.KeyPressMsg{Code: 'b', Text: "b" + bad + "c"}
			if tc.paste {
				msg = tea.PasteMsg{Content: "b" + bad + "c"}
			}
			next, _ := m.Update(msg)
			_, _ = press(t, next.(Model), enter)
			if got := loadTexts(t, path); !slices.Equal(got, []string{"bc"}) {
				t.Fatalf("saved = %q", got)
			}
		})
	}
}

func TestInputKeepsEmojiJoinerAndJapanese(t *testing.T) {
	const text = "買い物 👨‍👩‍👧 milk"
	m, path := newModel(t)
	m, _ = press(t, m, ch('a'))
	next, _ := m.Update(tea.PasteMsg{Content: text})
	_, _ = press(t, next.(Model), enter)
	if got := loadTexts(t, path); !slices.Equal(got, []string{text}) {
		t.Fatalf("saved = %q", got)

	}
}

func TestMoveTask(t *testing.T) {
	m, path := newModel(t, "a", "b", "c")
	m, _ = press(t, m, ch('J'))
	if got := texts(m); !slices.Equal(got, []string{"b", "a", "c"}) || m.cursor != 1 {
		t.Fatalf("tasks = %q, cursor = %d", got, m.cursor)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("saved = %q", got)
	}
	m, _ = press(t, m, ch('J'), ch('J')) // second J is at the end: nothing
	if got := texts(m); !slices.Equal(got, []string{"b", "c", "a"}) || m.cursor != 2 || m.message != "" {
		t.Fatalf("tasks = %q, cursor = %d, message = %q", got, m.cursor, m.message)
	}
	m, _ = press(t, m, ch('K'), ch('K'), ch('K'))
	if got := texts(m); !slices.Equal(got, []string{"a", "b", "c"}) || m.cursor != 0 || m.message != "" {
		t.Fatalf("tasks = %q, cursor = %d, message = %q", got, m.cursor, m.message)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("saved = %q", got)
	}
}

func TestMoveTaskEndsDoNotSave(t *testing.T) {
	m, path := newModel(t, "a", "b")
	other(t, path, func(l *todo.List) error { _, err := l.Add("c"); return err })
	m, _ = press(t, m, ch('K'))
	if got := texts(m); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("screen = %q", got)
	}
	m, _ = press(t, m, down, ch('J')) // last place on the screen: no save, no reload
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "b", "c"}) || len(m.list.Tasks()) != 2 || m.message != "" {
		t.Fatalf("file = %q", got)
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'k', Mod: tea.ModShift, Text: "K"})
	if got := loadTexts(t, path); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("file = %q", got)
	}
}

func TestMoveTaskScrolls(t *testing.T) {
	m := sized(t, 7, 10)
	m, _ = press(t, m, down, down, down, down, down, down)
	for range 3 {
		m, _ = press(t, m, ch('J'))
	}
	if m.cursor != 9 || m.list.Tasks()[9].Text != "tg" {
		t.Fatalf("cursor = %d", m.cursor)
	}
	if got := m.View().Content; !strings.Contains(got, "> 7  [ ]   tg") {
		t.Fatalf("View = %q", got)
	}
	for range 9 {
		m, _ = press(t, m, ch('K'))
	}
	if got := m.View().Content; !strings.Contains(got, "> 7  [ ]   tg") || m.cursor != 0 {
		t.Fatalf("View = %q", got)
	}
}

func TestMoveTaskKeepsOtherProcessChange(t *testing.T) {
	m, path := newModel(t, "a", "b")
	other(t, path, func(l *todo.List) error { _, err := l.Add("c"); return err })
	m, _ = press(t, m, ch('J'))
	if got := texts(m); !slices.Equal(got, []string{"b", "a", "c"}) || m.cursor != 1 {
		t.Fatalf("screen = %q, cursor = %d", got, m.cursor)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("file = %q", got)
	}
}

func TestMoveTaskGone(t *testing.T) {
	m, path := newModel(t, "a", "b", "c")
	m, _ = press(t, m, ch('j'))
	other(t, path, func(l *todo.List) error { _, err := l.Remove(2); return err })
	m, _ = press(t, m, ch('K'))
	if m.message != "task 2 is gone" || !slices.Equal(texts(m), []string{"a", "c"}) {
		t.Fatalf("message = %q, tasks = %q", m.message, texts(m))
	}
}

func TestMoveTaskSaveFailure(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.path = filepath.Join(file, "todo.json")
	m, _ = press(t, m, ch('J'))
	if m.message == "" || !slices.Equal(texts(m), []string{"a", "b"}) || m.cursor != 0 {
		t.Fatalf("message = %q, tasks = %q, cursor = %d", m.message, texts(m), m.cursor)
	}
}

func TestMoveTaskLocked(t *testing.T) {
	old := todo.LockTimeout
	todo.LockTimeout = 20 * time.Millisecond
	defer func() { todo.LockTimeout = old }()
	m, path := newModel(t, "a", "b")
	other(t, path, func(l *todo.List) error {
		m, _ = press(t, m, ch('J'))
		if m.message != lockedMessage || !slices.Equal(texts(m), []string{"a", "b"}) || m.cursor != 0 {
			t.Errorf("message = %q, tasks = %q", m.message, texts(m))
		}
		return nil
	})
}

func TestMoveTaskKeysInModes(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('a'), ch('J'), ch('K'))
	if string(m.mode.input) != "JK" {
		t.Fatalf("input = %q", string(m.mode.input))
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}, ch('d'), ch('J'))
	if m.mode.kind == modeConfirmRemove {
		t.Fatal("still removing")
	}
	m, _ = press(t, m, down, ch('d'), ch('K'))
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a", "b"}) || !slices.Equal(texts(m), []string{"a", "b"}) {
		t.Fatalf("file = %q", got)
	}
}

func TestMoveTaskHelp(t *testing.T) {
	m, _ := newModel(t, "a")
	if got := m.View().Content; !strings.Contains(got, "?: keys") {
		t.Fatalf("View = %q", got)
	}
}

func TestSaveFailedMessage(t *testing.T) {
	err := errors.New("boom")
	if got, want := saveFailedMessage(err, nil), "could not save: boom; showing the list as it is in the file"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	got := saveFailedMessage(err, errors.New("nope"))
	if !strings.Contains(got, "could not save: boom") || !strings.Contains(got, "could not reload") || !strings.Contains(got, "nope") {
		t.Fatalf("got %q", got)
	}
}

// changedElsewhere returns a model for the list a, b, c whose file was then
// replaced by another process with x, y, and in which saving fails because the
// directory of the file cannot be written. It skips the test where that
// cannot be made to happen (root, or a file system that ignores the mode).
func changedElsewhere(t *testing.T) Model {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "todo.json")
	m := New(&todo.List{}, path)
	for _, s := range []string{"a", "b", "c"} {
		if _, err := m.list.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	elsewhere := &todo.List{}
	for _, s := range []string{"x", "y"} {
		if _, err := elsewhere.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	if err := elsewhere.Save(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if f, err := os.CreateTemp(dir, "probe-*"); err == nil {
		f.Close()
		t.Skip("the directory is writable in spite of its mode (root?)")
	}
	return m
}

func TestSaveFailureShowsFile(t *testing.T) {
	const suffix = "; showing the list as it is in the file"
	ops := []struct {
		name   string
		keys   []tea.KeyPressMsg
		cursor int // line 2 of a, b, c, clamped to the file's two lines, or line 0
	}{
		{"toggle", []tea.KeyPressMsg{down, down, space}, 1},
		{"add", []tea.KeyPressMsg{ch('a'), ch('n'), enter}, 0},
		{"edit", []tea.KeyPressMsg{ch('e'), ch('n'), enter}, 0},
		{"remove", []tea.KeyPressMsg{down, down, ch('d'), ch('y')}, 1},
	}
	for _, op := range ops {
		t.Run(op.name, func(t *testing.T) {
			m := changedElsewhere(t)
			m, _ = press(t, m, op.keys...)
			if !strings.HasPrefix(m.message, "could not save: ") || !strings.HasSuffix(m.message, suffix) {
				t.Fatalf("message = %q", m.message)
			}
			if got := texts(m); !slices.Equal(got, []string{"x", "y"}) {
				t.Fatalf("tasks = %q", got)
			}
			if m.cursor != op.cursor {
				t.Fatalf("cursor = %d, want %d", m.cursor, op.cursor)
			}
			if !strings.Contains(m.View().Content, suffix) {
				t.Fatalf("View = %q", m.View().Content)
			}
		})
	}
}

func TestSaveFailureCursorLine(t *testing.T) {
	m := changedElsewhere(t)
	m, _ = press(t, m, down, space) // line 1 of a, b, c; the file has x, y
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.cursor)
	}
	m, _ = press(t, m, ch('j')) // the list has only two lines: stays on the last
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.cursor)
	}
}

func TestSaveFailureKeepsListWhenReloadFails(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m.path = filepath.Join(file, "todo.json") // neither save nor load can work
	m, _ = press(t, m, down, space)
	if !strings.Contains(m.message, "could not reload") {
		t.Fatalf("message = %q", m.message)
	}
	if got := m.list.Tasks(); len(got) != 2 || got[1].Done {
		t.Fatalf("tasks = %+v", got)
	}
}

func withSize(m Model, w, h int) Model {
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func TestFit(t *testing.T) {
	tests := []struct {
		name  string
		width int
		line  string
		want  string
	}{
		{"japanese even", 8, "あいうえお", "あいう…"},
		{"japanese odd", 7, "あいうえお", "あいう…"},
		{"japanese odd 2", 6, "あいうえお", "あい…"},
		{"emoji", 5, "ab😀😀😀", "ab😀…"},
		{"exact", 5, "abcde", "abcde"},
		{"exact wide", 6, "あいう", "あいう"},
		{"one over", 4, "abcde", "abc…"},
		{"combining", 3, "éééé", "éé…"},
		{"unknown width", 0, "あいうえお", "あいうえお"},
		{"width 1", 1, "abc", "…"},
		{"width 2", 2, "あいう", "…"},
		{"width 3", 3, "あいう", "あ…"},
	}
	for _, tt := range tests {
		m := Model{width: tt.width}
		if got := m.fit(tt.line); got != tt.want {
			t.Errorf("%s: fit(%q, %d) = %q, want %q", tt.name, tt.line, tt.width, got, tt.want)
		}
	}
}

func checkWidths(t *testing.T, view string, width int) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSuffix(view, "\n"), "\n") {
		if w := ansi.StringWidth(line); w > width {
			t.Errorf("line %q is %d columns, width is %d", line, w, width)
		}
	}
}

func TestViewWidth20(t *testing.T) {
	m, _ := newModel(t, "買い物に行ってパンと牛乳を買う", "short")
	m = withSize(m, 20, 10)
	want := "> 1  [ ]   買い物に…\n  2  [ ]   short\n\nj/k: move  space: t…\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "あいうえおかきくけこさしすせそ")
	want = "> 1  [ ]   買い物に…\n  2  [ ]   short\nadd> …けこさしすせそ\n\nenter: save  esc: c…\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape}, ch('d'))
	want = "> 1  [ ]   買い物に…\n  2  [ ]   short\nremove 1 \"買い物に…\ny: remove  other ke…\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestViewNarrow(t *testing.T) {
	long := strings.Repeat("あ😀x", 20)
	m, _ := newModel(t, long, long, long, long, long, long)
	for w := 1; w <= 3; w++ {
		for h := 1; h <= 8; h++ {
			for _, input := range []bool{false, true} {
				v := withSize(m, w, h)
				v.cursor = 3
				if input {
					v, _ = press(t, v, ch('a'))
					v = typeText(t, v, long)
				}
				v.message = long
				out := v.View().Content
				checkWidths(t, out, w)
				if n := strings.Count(out, "\n"); n > h {
					t.Errorf("w=%d h=%d input=%v: %d lines", w, h, input, n)
				}
				if !strings.Contains(out, "…") {
					t.Errorf("w=%d h=%d: no …", w, h)
				}
			}
		}
	}
}

func TestViewScrollKeepsHelp(t *testing.T) {
	long := strings.Repeat("長いテキスト", 10)
	m, _ := newModel(t, long, long, long, long, long, long, long, long)
	m = withSize(m, 15, 6)
	for range 5 {
		m, _ = press(t, m, down)
		out := m.View().Content
		checkWidths(t, out, 15)
		if n := strings.Count(out, "\n"); n != 6 {
			t.Fatalf("%d lines, want 6:\n%s", n, out)
		}
		if !strings.Contains(out, ">") || !strings.HasSuffix(out, "j/k: move  spa…\n") {
			t.Fatalf("cursor or help missing:\n%s", out)
		}
	}
}

func TestViewWindowTallerThanList(t *testing.T) {
	m, _ := newModel(t, "あいうえお")
	m = withSize(m, 10, 30)
	want := "> 1  [ ] …\n\nj/k: move…\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestApply(t *testing.T) {
	boom := errors.New("boom")
	add := func(l *todo.List) error { _, err := l.Add("c"); return err }

	t.Run("success", func(t *testing.T) {
		m, path := newModel(t, "a", "b")
		m.cursor = 1
		if err := m.apply(2, 0, add); err != nil {
			t.Fatal(err)
		}
		if m.message != "" || m.cursor != 1 || !slices.Equal(texts(m), []string{"a", "b", "c"}) {
			t.Fatalf("message = %q, cursor = %d, tasks = %q", m.message, m.cursor, texts(m))
		}
		if l, err := todo.Load(path); err != nil || len(l.Tasks()) != 3 {
			t.Fatalf("file: %v, %v", l, err)
		}
	})

	t.Run("failure, file loads", func(t *testing.T) {
		m, path := newModel(t, "a", "b")
		elsewhere, err := todo.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := elsewhere.Add("x"); err != nil {
			t.Fatal(err)
		}
		if err := elsewhere.Save(path); err != nil {
			t.Fatal(err)
		}
		m.cursor = 1
		err = m.apply(2, 0, func(*todo.List) error { return boom })
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		if want := saveFailedMessage(boom, nil); m.message != want {
			t.Fatalf("message = %q, want %q", m.message, want)
		}
		if m.cursor != 1 || !slices.Equal(texts(m), []string{"a", "b", "x"}) {
			t.Fatalf("cursor = %d, tasks = %q", m.cursor, texts(m))
		}
	})

	t.Run("failure, file does not load", func(t *testing.T) {
		m, path := newModel(t, "a", "b")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		m.cursor = 1
		err := m.apply(2, 0, func(*todo.List) error { return boom })
		if err == nil || !strings.Contains(m.message, "could not reload the file either") {
			t.Fatalf("err = %v, message = %q", err, m.message)
		}
		if m.cursor != 1 || !slices.Equal(texts(m), []string{"a", "b"}) {
			t.Fatalf("cursor = %d, tasks = %q", m.cursor, texts(m))
		}
	})
}

func TestIndexOf(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	if got := m.indexOf(1); got != 0 {
		t.Fatalf("indexOf(1) = %d", got)
	}
	if got := m.indexOf(99); got != 1 {
		t.Fatalf("indexOf(99) = %d, want the last index", got)
	}
}

// TestModesAndKeys goes through every mode with every key the TUI knows and
// checks that the model stays in one of the four modes, that a key of one
// mode does not act in another, and that nothing but the modes' own keys
// changes the data of a mode.
func TestModesAndKeys(t *testing.T) {
	keys := []tea.KeyPressMsg{
		ch('q'), ctrlC, ch('j'), down, ch('k'), up, ch('K'), ch('J'),
		space, enter, ch('a'), ch('d'), ch('e'), ch('y'), ch('x'),
		{Code: tea.KeyEscape}, {Code: tea.KeyBackspace},
		{Code: 'k', Mod: tea.ModShift, Text: "K"},
		{Code: 'j', Mod: tea.ModShift, Text: "J"},
	}
	modes := map[string]func(Model) Model{
		"list":   func(m Model) Model { return m },
		"add":    func(m Model) Model { m.mode = mode{kind: modeAdd}; return m },
		"edit":   func(m Model) Model { m.mode = mode{kind: modeEdit, id: 2, input: []rune("b")}; return m },
		"remove": func(m Model) Model { m.mode = mode{kind: modeConfirmRemove, id: 2}; return m },
	}
	for from, setup := range modes {
		for _, key := range keys {
			m, path := newModel(t, "a", "b", "c")
			m = setup(m)
			m.cursor = 1
			before := m.mode.kind
			next, _ := m.Update(key)
			got := next.(Model)
			switch got.mode.kind {
			case modeList, modeAdd, modeEdit, modeConfirmRemove:
			default:
				t.Fatalf("%s, key %q: mode %d is not one of the four", from, key.Keystroke(), got.mode.kind)
			}
			if got.mode.kind != modeEdit && got.mode.kind != modeConfirmRemove && got.mode.id != 0 {
				t.Errorf("%s, key %q: id %d kept in mode %d", from, key.Keystroke(), got.mode.id, got.mode.kind)
			}
			if got.mode.kind != modeAdd && got.mode.kind != modeEdit && got.mode.input != nil {
				t.Errorf("%s, key %q: input kept in mode %d", from, key.Keystroke(), got.mode.kind)
			}
			if before == modeAdd || before == modeEdit {
				// A printable key is text: it goes to the input, whatever it does in the list.
				if len(key.Text) == 1 && key.Text[0] >= ' ' {
					if got.mode.kind != before || got.cursor != 1 || !strings.HasSuffix(string(got.mode.input), key.Text) {
						t.Errorf("%s, key %q: not taken as text (mode %d, cursor %d, input %q)", from, key.Keystroke(), got.mode.kind, got.cursor, string(got.mode.input))
					}
				}
			}
			if before == modeConfirmRemove && key.Keystroke() != "y" && key.Keystroke() != "ctrl+c" {
				if got.mode.kind != modeList || !slices.Equal(loadTexts(t, path), []string{"a", "b", "c"}) {
					t.Errorf("remove, key %q: not cancelled", key.Keystroke())
				}
			}
			if before == modeList && key.Keystroke() == "y" && got.mode.kind != modeList {
				t.Errorf("list: y changed the mode")
			}
		}
	}
}

func setPriorities(t *testing.T, path string, prios map[int]string) {
	t.Helper()
	err := todo.Update(path, func(l *todo.List) error {
		for id, p := range prios {
			if _, err := l.SetPriority(id, p); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPriorityMarks(t *testing.T) {
	m, path := newModel(t, "a", "b", "c")
	setPriorities(t, path, map[int]string{1: todo.PriorityHigh, 3: todo.PriorityLow})
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m.list = l
	want := "> 1  [ ] ! a\n  2  [ ]   b\n  3  [ ] . c\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func TestPriorityMarkWidth10(t *testing.T) {
	m, path := newModel(t, "あいうえお")
	setPriorities(t, path, map[int]string{1: todo.PriorityHigh})
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m.list = l
	m = withSize(m, 10, 30)
	want := "> ! あい…\n\nj/k: move…\n"
	got := m.View().Content
	if got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	m = withSize(m, 14, 30)
	got = m.View().Content
	if !strings.HasPrefix(got, "> 1  [ ] ! あ…\n") {
		t.Fatalf("View = %q", got)
	}
	for _, line := range strings.Split(got, "\n") {
		if w := ansi.StringWidth(line); w > 14 {
			t.Errorf("line %q is %d columns, width is 14", line, w)
		}
	}
}

func TestPriorityChangedElsewhereShowsAfterReload(t *testing.T) {
	m, path := newModel(t, "a", "b")
	if got := m.View().Content; !strings.Contains(got, "  2  [ ]   b\n") {
		t.Fatalf("View = %q", got)
	}
	setPriorities(t, path, map[int]string{2: todo.PriorityHigh})
	m, _ = press(t, m, space) // saves, then shows the file as it is
	want := "> 1  [x]   a\n  2  [ ] ! b\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
	setPriorities(t, path, map[int]string{2: todo.PriorityNormal})
	m, _ = press(t, m, space)
	want = "> 1  [ ]   a\n  2  [ ]   b\n\n" + help + "\n"
	if got := m.View().Content; got != want {
		t.Fatalf("View = %q, want %q", got, want)
	}
}

func shown(m Model) []string {
	var out []string
	for _, t := range m.tasks() {
		out = append(out, t.Text)
	}
	return out
}

func TestSearchOpenTypeNarrow(t *testing.T) {
	m, _ := newModel(t, "buy milk", "牛乳を買う", "walk dog", "買い物 list")
	m, _ = press(t, m, ch('/'))
	if m.mode.kind != modeSearch || !strings.Contains(m.View().Content, "search> ") {
		t.Fatalf("search not open:\n%s", m.View().Content)
	}
	m = typeText(t, m, "買")
	if got := shown(m); !slices.Equal(got, []string{"牛乳を買う", "買い物 list"}) {
		t.Fatalf("shown = %q", got)
	}
	m = typeText(t, m, "い")
	if got := shown(m); !slices.Equal(got, []string{"買い物 list"}) {
		t.Fatalf("shown = %q", got)
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if len(shown(m)) != 4 {
		t.Fatalf("shown = %q", shown(m))
	}
}

func TestSearchEnterKeepsFilter(t *testing.T) {
	m, _ := newModel(t, "buy milk", "walk dog", "Milk shake")
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "MILK")
	m, _ = press(t, m, enter)
	if m.mode.kind != modeList || !slices.Equal(shown(m), []string{"buy milk", "Milk shake"}) {
		t.Fatalf("mode %d shown %q", m.mode.kind, shown(m))
	}
	view := m.View().Content
	if !strings.Contains(view, "filter: MILK") || strings.Contains(view, "walk dog") {
		t.Fatalf("view:\n%s", view)
	}
	m, _ = press(t, m, ch('j'))
	if m.cursor != 1 {
		t.Fatalf("cursor = %d", m.cursor)
	}
	m, _ = press(t, m, ch('j'))
	if m.cursor != 1 {
		t.Fatalf("cursor passed the filtered list: %d", m.cursor)
	}
}

func TestSearchEscClears(t *testing.T) {
	m, _ := newModel(t, "a1", "b2", "a3")
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "a")
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.mode.kind != modeList || len(shown(m)) != 3 || m.filter != "" {
		t.Fatalf("esc while typing: mode %d shown %q", m.mode.kind, shown(m))
	}
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "b")
	m, _ = press(t, m, enter)
	if len(shown(m)) != 1 {
		t.Fatalf("shown = %q", shown(m))
	}
	m, _ = press(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(shown(m)) != 3 || m.cursor != 1 {
		t.Fatalf("esc in list: shown %q cursor %d (want the cursor kept on b2)", shown(m), m.cursor)
	}
}

func TestSearchNoMatch(t *testing.T) {
	m, _ := newModel(t, "a", "b")
	m, _ = press(t, m, down, ch('/'))
	m = typeText(t, m, "zzz")
	if m.cursor != 0 || len(shown(m)) != 0 {
		t.Fatalf("cursor %d shown %q", m.cursor, shown(m))
	}
	view := m.View().Content
	if !strings.Contains(view, noMatch) {
		t.Fatalf("view:\n%s", view)
	}
	m, _ = press(t, m, enter, space, ch('e'), ch('d'), ch('j'))
	if m.mode.kind != modeList || m.cursor != 0 {
		t.Fatalf("mode %d cursor %d", m.mode.kind, m.cursor)
	}
}

func TestSearchActsOnFilteredTask(t *testing.T) {
	m, path := newModel(t, "alpha", "beta", "gamma", "bet two")
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "bet")
	m, _ = press(t, m, enter, down, space) // "bet two"
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Tasks(); got[0].Done || got[1].Done || got[2].Done || !got[3].Done {
		t.Fatalf("tasks = %+v", got)
	}
	m, _ = press(t, m, ch('e'))
	if string(m.mode.input) != "bet two" {
		t.Fatalf("edit input = %q", string(m.mode.input))
	}
	m = typeText(t, m, "!")
	m, _ = press(t, m, enter)
	if got := loadTexts(t, path); !slices.Equal(got, []string{"alpha", "beta", "gamma", "bet two!"}) {
		t.Fatalf("texts = %q", got)
	}
	m, _ = press(t, m, ch('d'))
	if !strings.Contains(m.message, "bet two!") {
		t.Fatalf("message = %q", m.message)
	}
	m, _ = press(t, m, ch('y'))
	if got := loadTexts(t, path); !slices.Equal(got, []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("texts = %q", got)
	}
	if !slices.Equal(shown(m), []string{"beta"}) || m.cursor != 0 {
		t.Fatalf("shown %q cursor %d", shown(m), m.cursor)
	}
}

func TestSearchMoveDisabled(t *testing.T) {
	m, path := newModel(t, "a1", "b", "a2")
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "a")
	m, _ = press(t, m, enter, down, ch('K'))
	if m.message != moveOffMessage {
		t.Fatalf("message = %q", m.message)
	}
	m, _ = press(t, m, ch('J'))
	if m.message != moveOffMessage {
		t.Fatalf("message = %q", m.message)
	}
	if got := loadTexts(t, path); !slices.Equal(got, []string{"a1", "b", "a2"}) {
		t.Fatalf("texts = %q", got)
	}
}

func TestSearchInputDropsControls(t *testing.T) {
	m, _ := newModel(t, "abc")
	m, _ = press(t, m, ch('/'))
	next, _ := m.Update(tea.PasteMsg{Content: "a\x1b\u202eb"})
	m = next.(Model)
	m, _ = press(t, m, tea.KeyPressMsg{Code: 'z', Text: "z\x1b"})
	if string(m.mode.input) != "abz" {
		t.Fatalf("input = %q", string(m.mode.input))
	}
	checkNoControls(t, m.View().Content)
}

func TestSearchFitsWidth(t *testing.T) {
	m, _ := newModel(t, "日本語のタスクです", "牛乳を買う")
	for _, w := range []int{1, 2, 3, 5, 9, 15, 40} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 10})
		mm := next.(Model)
		mm, _ = press(t, mm, ch('/'))
		mm = typeText(t, mm, "日本語のタスク")
		check := func() {
			for _, line := range strings.Split(mm.View().Content, "\n") {
				if got := ansi.StringWidth(line); got > w {
					t.Fatalf("width %d: line %q is %d wide", w, line, got)
				}
			}
		}
		check()
		mm, _ = press(t, mm, enter)
		check()
		mm = typeText(t, mm, "x")
		check()
	}
}

func TestKeysOverlayOpenClose(t *testing.T) {
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	for _, k := range []tea.KeyPressMsg{ch('?'), esc, ch('q')} {
		m, _ := newModel(t, "a", "b")
		m = withSize(m, 80, 30)
		m, _ = press(t, m, down, ch('?'))
		if m.mode.kind != modeKeys {
			t.Fatal("? did not open the overlay")
		}
		out := m.View().Content
		for _, want := range []string{"move the cursor down", "toggle done", "remove the task", "search", "quit", keysHelp} {
			if !strings.Contains(out, want) {
				t.Fatalf("overlay lacks %q:\n%s", want, out)
			}
		}
		if strings.Contains(out, "[ ]") {
			t.Fatalf("task rows shown in the overlay:\n%s", out)
		}
		m, cmd := press(t, m, k)
		if m.mode.kind != modeList || m.cursor != 1 || cmd != nil {
			t.Fatalf("%v: mode=%v cursor=%d cmd=%v", k, m.mode.kind, m.cursor, cmd)
		}
		if !strings.HasSuffix(m.View().Content, help+"\n") {
			t.Fatalf("list help missing:\n%s", m.View().Content)
		}
	}
}

func TestKeysOverlayIgnoresKeys(t *testing.T) {
	m, path := newModel(t, "a", "b")
	m, _ = press(t, m, ch('?'))
	for _, k := range []tea.KeyPressMsg{ch('d'), space, ch('a'), ch('e'), ch('J'), ch('j'), enter, ch('y')} {
		m, _ = press(t, m, k)
		if m.mode.kind != modeKeys {
			t.Fatalf("%v left the overlay", k)
		}
	}
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Tasks(); got[0].Done || got[1].Done || len(got) != 2 || m.cursor != 0 {
		t.Fatalf("something changed: %+v", got)
	}
	if _, cmd := press(t, m, ctrlC); cmd == nil {
		t.Fatal("ctrl+c did not quit")
	}
}

func TestHelpLinePerMode(t *testing.T) {
	m, _ := newModel(t, "a")
	last := func(m Model) string {
		lines := strings.Split(strings.TrimSuffix(m.View().Content, "\n"), "\n")
		return lines[len(lines)-1]
	}
	if got := last(m); !strings.HasSuffix(got, "?: keys") {
		t.Fatalf("list: %q", got)
	}
	for _, c := range []struct {
		key  rune
		want string
	}{
		{'a', "enter: save  esc: cancel"},
		{'e', "enter: save  esc: cancel"},
		{'/', "enter: keep filter  esc: clear"},
		{'d', "y: remove  other key: cancel"},
		{'?', "?/esc/q: close"},
	} {
		n, _ := press(t, m, ch(c.key))
		if got := last(n); got != c.want {
			t.Fatalf("%c: %q, want %q", c.key, got, c.want)
		}
	}
}

func TestKeysOverlayNarrow(t *testing.T) {
	m, _ := newModel(t, "a")
	m, _ = press(t, m, ch('?'))
	for _, size := range [][2]int{{20, 5}, {80, 30}, {1, 1}} {
		n := withSize(m, size[0], size[1])
		lines := strings.Split(strings.TrimSuffix(n.View().Content, "\n"), "\n")
		if len(lines) > size[1] {
			t.Fatalf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Fatalf("%v: line %q is %d wide", size, l, w)
			}
		}
	}
}

func TestInputTooLong(t *testing.T) {
	m, path := newModel(t, "a")
	m, _ = press(t, m, ch('a'))
	for range todo.MaxTextLen + 1 {
		m, _ = press(t, m, ch('x'))
	}
	m, _ = press(t, m, enter)
	if !m.typing() || len([]rune(string(m.mode.input))) != todo.MaxTextLen+1 {
		t.Fatalf("typing = %v, input length %d", m.typing(), len(m.mode.input))
	}
	if !strings.Contains(m.message, "text too long") {
		t.Fatalf("message = %q", m.message)
	}
	if got := loadTexts(t, path); !slices.Equal(got, texts(m)) || len(got) != 1 {
		t.Fatalf("file changed: %q", got)
	}
}

func pagingModel(t *testing.T, n int) Model {
	t.Helper()
	texts := make([]string, n)
	for i := range texts {
		texts[i] = fmt.Sprintf("task%02d", i+1)
	}
	m, _ := newModel(t, texts...)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	return next.(Model)
}

var (
	ctrlD   = tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}
	ctrlU   = tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	keyG    = tea.KeyPressMsg{Code: 'g', Text: "g"}
	keyBigG = tea.KeyPressMsg{Code: 'G', Text: "G"}
)

func TestPaging(t *testing.T) {
	m := pagingModel(t, 50)
	half := m.half() // 10 lines - 2 fixed = 8 rows
	if half != 4 {
		t.Fatalf("half = %d, want 4", half)
	}
	check := func(want int) {
		t.Helper()
		if m.cursor != want {
			t.Fatalf("cursor = %d, want %d", m.cursor, want)
		}
		if v := m.View().Content; !strings.Contains(v, fmt.Sprintf("> %d ", want+1)) {
			t.Fatalf("cursor line missing from view:\n%s", v)
		}
	}
	m, _ = press(t, m, ctrlD)
	check(4)
	m, _ = press(t, m, ctrlD, ctrlD)
	check(12)
	m, _ = press(t, m, ctrlU)
	check(8)
	m, _ = press(t, m, ctrlU, ctrlU, ctrlU)
	check(0)
	m, _ = press(t, m, keyBigG)
	check(49)
	m, _ = press(t, m, ctrlD)
	check(49)
	m, _ = press(t, m, ctrlU)
	check(45)
	m, _ = press(t, m, keyG)
	check(0)
}

func TestPagingFilterAndInput(t *testing.T) {
	m := pagingModel(t, 50)
	m, _ = press(t, m, ch('/'), ch('1'), enter) // task01 task10-19 ... matches "1"
	n := len(m.tasks())
	m, _ = press(t, m, keyBigG)
	if m.cursor != n-1 {
		t.Fatalf("G in filter: cursor %d, want %d", m.cursor, n-1)
	}
	m, _ = press(t, m, keyG, ctrlD)
	if m.cursor != 3 { // the filter line takes a row: 7 rows, half 3
		t.Fatalf("ctrl+d in filter: cursor %d", m.cursor)
	}
	for _, k := range []tea.KeyPressMsg{ch('a'), ch('/')} {
		mm, _ := press(t, m, k)
		before := mm.cursor
		mm, _ = press(t, mm, ctrlD, ctrlU)
		if mm.cursor != before {
			t.Fatalf("cursor moved in input mode")
		}
	}
	mm, _ := press(t, m, ch('a'), keyG, keyBigG)
	if string(mm.mode.input) != "gG" {
		t.Fatalf("input = %q", string(mm.mode.input))
	}
}

func TestPagingEmpty(t *testing.T) {
	m := pagingModel(t, 0)
	m, _ = press(t, m, ctrlD, ctrlU, keyG, keyBigG)
	if m.cursor != 0 {
		t.Fatalf("cursor = %d", m.cursor)
	}
	_ = m.View()
}

// colourSequence is an SGR sequence (ESC [ parameters m).
var colourSequence = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

// hasColour reports whether s holds an SGR sequence with a colour parameter:
// 30 to 39 or 90 to 97 (foreground, 38 for an extended one), 40 to 49 or 100
// to 107 (background, 48 for an extended one).
func hasColour(s string) bool {
	for _, m := range colourSequence.FindAllStringSubmatch(s, -1) {
		for _, p := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ';' || r == ':' }) {
			n, err := strconv.Atoi(p)
			if err == nil && (n >= 30 && n <= 49 || n >= 90 && n <= 97 || n >= 100 && n <= 107) {
				return true
			}
		}
	}
	return false
}

func TestHasColour(t *testing.T) {
	for _, s := range []string{"\x1b[31m", "\x1b[1;32m", "\x1b[0;7;44m", "\x1b[38;5;196m", "\x1b[38:2::255:0:0m", "\x1b[39m", "\x1b[49m", "\x1b[93m", "\x1b[104m", "a\x1b[1mb\x1b[31mc"} {
		if !hasColour(s) {
			t.Errorf("hasColour(%q) = false", s)
		}
	}
	for _, s := range []string{"", "plain", "\x1b[m", "\x1b[0m", "\x1b[1m", "\x1b[7m", "\x1b[1;4;7m", "\x1b[2K", "\x1b[10;20H", "[31m"} {
		if hasColour(s) {
			t.Errorf("hasColour(%q) = true", s)
		}
	}
}

func TestNoColourSequences(t *testing.T) {
	for _, env := range []string{"", "1"} {
		t.Run("NO_COLOR="+env, func(t *testing.T) {
			if env != "" {
				t.Setenv("NO_COLOR", env)
			}
			m := pagingModel(t, 20)
			m, _ = press(t, m, ctrlD, ch('?'))
			for _, v := range []string{m.View().Content, pagingView(t, m)} {
				if hasColour(v) {
					t.Fatalf("colour sequence in view:\n%q", v)
				}
			}
		})
	}
}

func pagingView(t *testing.T, m Model) string {
	t.Helper()
	m, _ = press(t, m, ch('?'))
	return m.View().Content
}

// TestLargeListMiddle moves the cursor to the middle of a list of 100000
// tasks and checks that the view shows only the rows of the screen around it.
func TestLargeListMiddle(t *testing.T) {
	const n = 100000
	l := &todo.List{}
	for i := range n {
		if _, err := l.Add(fmt.Sprintf("task number %d", i+1)); err != nil {
			t.Fatal(err)
		}
	}
	m := New(l, filepath.Join(t.TempDir(), "todo.json"))
	m = withSize(m, 80, 24)
	m = moveToMiddle(t, m, n)
	if m.cursor > n/2 || m.cursor < n/2-12 {
		t.Fatalf("cursor = %d", m.cursor)
	}
	if m.top > m.cursor || m.top < m.cursor-22 {
		t.Fatalf("top = %d, cursor = %d", m.top, m.cursor)
	}
	view := m.View().Content
	lines := strings.Split(strings.TrimSuffix(view, "\n"), "\n")
	if len(lines) != 24 {
		t.Fatalf("%d lines, want 24: %q", len(lines), view)
	}
	if want := fmt.Sprintf("↑ %d more", m.top); lines[0] != want {
		t.Fatalf("first line = %q, want %q", lines[0], want)
	}
	if !strings.Contains(view, fmt.Sprintf("> %d  [ ] ", m.cursor+1)) {
		t.Fatalf("cursor row missing: %q", view)
	}
	if strings.Contains(view, "task number 1\n") {
		t.Fatalf("first task is drawn: %q", view)
	}
}

func TestKeysOverlayShortWindowAndFilter(t *testing.T) {
	m, _ := newModel(t, "milk", "eggs")
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "milk")
	m, _ = press(t, m, enter)
	m = withSize(m, 40, 6)
	m, _ = press(t, m, ch('?'))
	out := m.View().Content
	if strings.Contains(out, "filter:") {
		t.Fatalf("filter line in the overlay:\n%s", out)
	}
	if !strings.Contains(out, "↓ 14 more") {
		t.Fatalf("no more-hint:\n%s", out)
	}
	if got := strings.Count(out, "\n"); got != 6 {
		t.Fatalf("%d lines, want 6:\n%s", got, out)
	}
}

func TestInputLineShowsEnd(t *testing.T) {
	m, _ := newModel(t, "a")
	m = withSize(m, 14, 10)
	m, _ = press(t, m, ch('a'))
	m = typeText(t, m, "abcdefghijklmnopqrstuvwxyz")
	if out := m.View().Content; !strings.Contains(out, "add> …stuvwxyz\n") {
		t.Fatalf("end of input not shown:\n%s", out)
	}
}

func TestAddNotMatchingKeepsCursor(t *testing.T) {
	m, _ := newModel(t, "milk", "milk bread")
	m, _ = press(t, m, ch('/'))
	m = typeText(t, m, "milk")
	m, _ = press(t, m, enter, down, ch('a'))
	m = typeText(t, m, "eggs")
	m, _ = press(t, m, enter)
	if m.cursor != 1 || !strings.Contains(m.message, "does not match") {
		t.Fatalf("cursor %d, message %q", m.cursor, m.message)
	}
}
