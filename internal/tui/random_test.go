package tui

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yagihash/todo/internal/todo"
)

const (
	randomSeed      = 20240527
	randomSequences = 250
	randomMaxMsgs   = 100
	randomSaveOneIn = 4 // a key that saves is kept this often; saving is the slow part
)

// randomMsg returns a random message: a key the TUI knows, a printable rune,
// enter, esc, backspace, or a window size (sometimes as small as 1x1).
func randomMsg(r *rand.Rand) tea.Msg {
	known := []tea.KeyPressMsg{
		ch('j'), ch('k'), ch('K'), ch('J'), ch('a'), ch('e'), ch('d'), ch('y'), ch('n'), ch('q'), ch('/'), ch('?'),
		{Code: 'k', Mod: tea.ModShift}, {Code: 'j', Mod: tea.ModShift},
		up, down, space, ctrlC,
	}
	basic := []tea.KeyPressMsg{
		enter, {Code: tea.KeyEscape}, {Code: tea.KeyBackspace},
	}
	runes := []rune("abcxyz019 -_./あ漢é😀́")
	msg := randomKey(r, known, basic, runes)
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.Keystroke() {
		case "enter", "space", "K", "J", "shift+k", "shift+j", "y":
			if r.IntN(randomSaveOneIn) != 0 {
				return ch('j')
			}
		}
	}
	return msg
}

func randomKey(r *rand.Rand, known, basic []tea.KeyPressMsg, runes []rune) tea.Msg {
	switch n := r.IntN(10); {
	case n < 4:
		return known[r.IntN(len(known))]
	case n < 6:
		return ch(runes[r.IntN(len(runes))])
	case n < 8:
		return basic[r.IntN(len(basic))]
	default:
		sizes := []int{1, 2, 3, 5, 10, 40, 80, 200}
		return tea.WindowSizeMsg{Width: sizes[r.IntN(len(sizes))], Height: sizes[r.IntN(len(sizes))]}
	}
}

func checkConsistent(m Model) error {
	n := len(m.tasks())
	if n == 0 && m.cursor != 0 || m.cursor < 0 || n > 0 && m.cursor >= n {
		return fmt.Errorf("cursor %d outside list of %d", m.cursor, n)
	}
	switch m.mode.kind {
	case modeList, modeAdd, modeEdit, modeConfirmRemove, modeSearch, modeKeys:
	default:
		return fmt.Errorf("unknown mode %d", m.mode.kind)
	}
	content := m.View().Content
	if m.width > 0 {
		for _, line := range strings.Split(content, "\n") {
			if w := ansi.StringWidth(line); w > m.width {
				return fmt.Errorf("line %q is %d wide, width is %d", line, w, m.width)
			}
		}
	}
	return nil
}

func TestRandomMessages(t *testing.T) {
	r := rand.New(rand.NewPCG(randomSeed, 0))
	for seq := range randomSequences {
		l := &todo.List{}
		for i := range r.IntN(21) {
			if _, err := l.Add(fmt.Sprintf("task %d あ", i)); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(t.TempDir(), "todo.json")
		if err := l.Save(path); err != nil {
			t.Fatal(err)
		}
		var model tea.Model = New(l, path)
		var history []string
	run:
		for range r.IntN(randomMaxMsgs + 1) {
			msg := randomMsg(r)
			history = append(history, fmt.Sprintf("%#v", msg))
			var cmd tea.Cmd
			model, cmd = model.Update(msg)
			if err := checkConsistent(model.(Model)); err != nil {
				t.Fatalf("seed %d, sequence %d: %v\nmessages: %s", randomSeed, seq, err, strings.Join(history, "\n"))
			}
			if cmd != nil {
				if _, ok := cmd().(tea.QuitMsg); ok {
					break run // this sequence ends; the others go on
				}
			}
		}
		if _, err := todo.Load(path); err != nil {
			t.Fatalf("seed %d, sequence %d: load: %v\nmessages: %s", randomSeed, seq, err, strings.Join(history, "\n"))
		}
	}
}
