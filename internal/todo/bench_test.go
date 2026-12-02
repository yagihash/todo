package todo

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/yagihash/todo/internal/benchutil"
)

func benchFile(b *testing.B, n int) string { return benchutil.File(b, n) }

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
	for _, n := range benchutil.Sizes {
		b.Run(fmt.Sprintf("n=%d", n), mk(n))
	}
}

func BenchmarkLoad(b *testing.B) { runSizes(b, loadBench) }

func BenchmarkSave(b *testing.B) { runSizes(b, saveBench) }

func BenchmarkAdd(b *testing.B) { runSizes(b, addBench) }
