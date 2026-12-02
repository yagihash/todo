package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/todo"
)

var viewSizes = []int{1000, 100000}

// viewBench measures View on an 80x24 terminal for a list of n tasks, with
// the cursor on the first task or, if middle is set, in the middle of the list.
func viewBench(n int, middle bool) func(*testing.B) {
	return func(b *testing.B) {
		l, err := todo.Load(benchFile(b, n))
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
	for _, n := range viewSizes {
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

// benchFile writes a file of n tasks that look like real use (tags, a
// priority, a due date, some Japanese text) and returns its path. Writing the
// JSON directly keeps building the 100000-task fixture fast. It is called only
// from benchmarks, so tests do not pay for it.
func benchFile(b *testing.B, n int) string {
	b.Helper()
	tags := []string{"work", "home", "urgent", "shopping"}
	prios := []string{"high", "low", ""}
	var sb strings.Builder
	fmt.Fprintf(&sb, `{"next_id":%d,"tasks":[`, n+1)
	for i := range n {
		if i > 0 {
			sb.WriteByte(',')
		}
		text := fmt.Sprintf("write the report for project %d and send it to the team", i)
		if i%3 == 0 {
			text = fmt.Sprintf("牛乳を買う %d (スーパーで)", i)
		}
		fmt.Fprintf(&sb, `{"id":%d,"text":%q,"done":%t,"tags":[%q,%q]`, i+1, text, i%10 == 0, tags[i%4], tags[(i+1)%4])
		if p := prios[i%3]; p != "" {
			fmt.Fprintf(&sb, `,"priority":%q`, p)
		}
		fmt.Fprintf(&sb, `,"due":"2030-%02d-%02d"}`, 1+i%12, 1+i%28)
	}
	sb.WriteString("]}")
	path := filepath.Join(b.TempDir(), "todo.json")
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	return path
}
