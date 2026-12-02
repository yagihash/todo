package todo

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/yagihash/todo/internal/benchutil"
)

// benchSlowdown is how many times slower than the baseline a result must be
// to be reported.
const benchSlowdown = 2.0

// benchRegressions compares results (ns/op by name) with baseline and returns
// one line for each result that is more than benchSlowdown times the baseline
// or that has no baseline. The lines are sorted by name.
func benchRegressions(baseline, results map[string]float64) []string {
	names := make([]string, 0, len(results))
	for name := range results {
		names = append(names, name)
	}
	slices.Sort(names)
	var lines []string
	for _, name := range names {
		got := results[name]
		base, ok := baseline[name]
		switch {
		case !ok:
			lines = append(lines, fmt.Sprintf("%s: missing from the baseline (now %.1f ns/op)", name, got))
		case got > base*benchSlowdown:
			lines = append(lines, fmt.Sprintf("%s: %.1f ns/op, baseline %.1f ns/op (%.1fx)", name, got, base, got/base))
		}
	}
	return lines
}

func TestBenchRegressions(t *testing.T) {
	baseline := map[string]float64{"A": 100, "B": 100, "C": 100}
	results := map[string]float64{"A": 210, "B": 190, "C": 100, "D": 5}
	got := benchRegressions(baseline, results)
	if len(got) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(got), got)
	}
	if want := "A: 210.0 ns/op, baseline 100.0 ns/op (2.1x)"; got[0] != want {
		t.Errorf("got %q, want %q", got[0], want)
	}
	if want := "D: missing from the baseline (now 5.0 ns/op)"; got[1] != want {
		t.Errorf("got %q, want %q", got[1], want)
	}
}

// TestBenchBaseline runs the benchmarks and logs a line for every result that
// is more than twice the baseline. It never fails because of timing. It runs
// only when TODO_BENCH_CHECK=1.
func TestBenchBaseline(t *testing.T) {
	if os.Getenv("TODO_BENCH_CHECK") != "1" {
		t.Skip("set TODO_BENCH_CHECK=1 to run")
	}
	data, err := os.ReadFile("testdata/bench-baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	var baseline map[string]float64
	if err := json.Unmarshal(data, &baseline); err != nil {
		t.Fatal(err)
	}
	results := map[string]float64{}
	for _, n := range benchutil.Sizes {
		for name, f := range map[string]func(*testing.B){
			"Load": loadBench(n),
			"Save": saveBench(n),
			"Add":  addBench(n),
		} {
			r := testing.Benchmark(f)
			key := fmt.Sprintf("%s/n=%d", name, n)
			if r.N == 0 {
				t.Fatalf("benchmark %s did not run", key)
			}
			results[key] = float64(r.T.Nanoseconds()) / float64(r.N)
		}
	}
	for name := range baseline {
		if _, ok := results[name]; !ok {
			t.Errorf("baseline key %q matches no benchmark", name)
		}
	}
	lines := benchRegressions(baseline, results)
	for _, l := range lines {
		t.Log("benchmark regression: " + l)
	}
	if len(lines) == 0 {
		t.Log("no benchmark is more than 2x the baseline")
	}
}
