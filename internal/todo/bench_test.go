package todo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var benchSizes = []int{1000, 100000}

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

// benchList returns a list of n tasks. Callers must not change it.
func benchList(b *testing.B, n int) *List {
	b.Helper()
	l, err := Load(benchFile(b, n))
	if err != nil {
		b.Fatal(err)
	}
	return l
}

func loadBench(n int) func(*testing.B) {
	return func(b *testing.B) {
		path := benchFile(b, n)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := Load(path); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func saveBench(n int) func(*testing.B) {
	return func(b *testing.B) {
		l := benchList(b, n)
		path := filepath.Join(b.TempDir(), "todo.json")
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if err := l.Save(path); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// addBench measures Add on a list that already has n tasks. The list grows by
// one task per iteration.
func addBench(n int) func(*testing.B) {
	return func(b *testing.B) {
		l := benchList(b, n)
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if _, err := l.Add("新しいタスク: call the bank"); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func runSizes(b *testing.B, mk func(n int) func(*testing.B)) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("n=%d", n), mk(n))
	}
}

func BenchmarkLoad(b *testing.B) { runSizes(b, loadBench) }

func BenchmarkSave(b *testing.B) { runSizes(b, saveBench) }

func BenchmarkAdd(b *testing.B) { runSizes(b, addBench) }
