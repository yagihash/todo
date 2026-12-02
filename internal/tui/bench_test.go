package tui

import (
	"fmt"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/benchutil"
	"github.com/yagihash/todo/internal/todo"
)

// viewBench measures View on an 80x24 terminal for a list of n tasks, with
// the cursor on the first task or, if middle is set, in the middle of the list.
func viewBench(n int, middle bool) func(*testing.B) {
	return func(b *testing.B) {
		l, err := todo.Load(benchutil.File(b, n))
		if err != nil {
			b.Fatal(err)
		}
		m := New(l, filepath.Join(b.TempDir(), "todo.json"))
		next, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		m = next.(Model)
		if middle {
			m = moveToMiddle(b, m, n)
		}
		if got := m.View().Content; got == "" {
			b.Fatal("empty view")
		}
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = m.View()
		}
	}
}

// BenchmarkView measures View for lists of n tasks, with the cursor on the
// first task ("top") and in the middle of the list ("middle").
func BenchmarkView(b *testing.B) {
	for _, n := range benchutil.Sizes {
		b.Run(fmt.Sprintf("n=%d", n), viewBench(n, false))
		b.Run(fmt.Sprintf("n=%d/middle", n), viewBench(n, true))
	}
}

// moveToMiddle puts the cursor on the middle task of n with G and ctrl+u.
func moveToMiddle(tb testing.TB, m Model, n int) Model {
	tb.Helper()
	send := func(k tea.KeyPressMsg) {
		next, _ := m.Update(k)
		m = next.(Model)
	}
	send(tea.KeyPressMsg{Code: 'G', Text: "G"})
	for m.cursor > n/2 {
		send(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	}
	return m
}
