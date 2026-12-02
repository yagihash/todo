# Performance

This page records measurements only. Nothing was optimized for them.

## How to run

```sh
go test -run '^$' -bench . -benchmem ./internal/...
```

A quick check that the benchmarks still run (one iteration each):

```sh
go test -run '^$' -bench . -benchtime 1x ./...
```

The benchmarks are in `internal/todo/bench_test.go` (`BenchmarkLoad`,
`BenchmarkSave`, `BenchmarkAdd`) and `internal/tui/bench_test.go`
(`BenchmarkView`). Each runs as sub-benchmarks `n=1000` and `n=100000`. The
tasks have tags, a priority, a due date, and every third one has Japanese text.
The fixtures are built inside the benchmarks only, never in tests, and outside
the timed part. Files are in `b.TempDir()`.

- `BenchmarkLoad` reads a file of n tasks.
- `BenchmarkSave` writes a list of n tasks (temp file, fsync, rename).
- `BenchmarkAdd` adds one task to a list that has n tasks. The list grows by
  one task per iteration, so the B/op is the amortized growth of the slice.
- `BenchmarkView` calls `Model.View` on an 80x24 terminal with the cursor on
  the first task (`n=…`) and with the cursor in the middle of the list
  (`n=…/middle`, reached with `G` and `ctrl+u`).

## Checking for a regression

```sh
TODO_BENCH_CHECK=1 go test -run TestBenchBaseline -v ./internal/...
```

`TestBenchBaseline` (in `internal/todo` and `internal/tui`) runs each
benchmark with `testing.Benchmark` and compares ns/op with the baseline in
`internal/todo/testdata/bench-baseline.json` and
`internal/tui/testdata/bench-baseline.json`. A result more than 2x the
baseline, or one missing from the baseline, is logged as one line
(`benchmark regression: ...`). The test never fails because of timing, and it
is skipped unless `TODO_BENCH_CHECK=1`, so normal `go test` runs do not run
it. The baseline is from the machine below, so run the check on a similar
machine. The comparison itself (`benchRegressions`) has a unit test that
always runs.

To update the baseline, run the benchmarks (see "How to run"), copy the new
ns/op into the two JSON files (keys look like `Load/n=1000` and
`View/n=1000/middle`) and update the Results table.

## Machine

- OS: macOS (Darwin 25.6.0), arm64
- CPU: Apple M4 Pro (12 cores)
- Go: go1.27.4 darwin/arm64

Numbers vary from run to run; these are from one run of the command above.

## Results

| Benchmark | n | ns/op | B/op | allocs/op |
|---|---:|---:|---:|---:|
| Load | 1000 | 1,111,639 | 798,842 | 7,738 |
| Load | 100000 | 113,424,810 | 93,013,405 | 771,773 |
| Save | 1000 | 9,149,816 | 448,983 | 4,022 |
| Save | 100000 | 75,745,497 | 98,299,347 | 400,051 |
| Add | 1000 | 83.94 | 614 | 0 |
| Add | 100000 | 104.4 | 634 | 0 |
| View | 1000 | 21,448 | 12,360 | 215 |
| View | 1000, cursor in the middle | 20,962 | 12,408 | 228 |
| View | 100000 | 20,754 | 12,353 | 215 |
| View | 100000, cursor in the middle | 21,657 | 12,880 | 228 |

The View rows are from a second run, after `View` and `scroll` were changed to
build only the rows on the screen (the model keeps one copy of the tasks, which
`todo.List.Tasks` makes, until the list or the filter changes). Before that
change, View at 1000 tasks took 103,164 ns/op (452,964 B/op, 3,223 allocs/op)
and at 100000 tasks 7,008,988 ns/op (43,233,660 B/op, 300,226 allocs/op).
The other rows are from the first run.

## Findings

- **100000 tasks load within 1 second: yes.** `Load` takes about 0.11 s.
- **`View` cost grows with the number of tasks: no longer.** It was about
  100x the time and bytes for 100x the tasks. Now it takes about 21 µs and
  12 KB at 1000 and at 100000 tasks, with the cursor at the top or in the
  middle.
- Moving the cursor far down a 100000-task list used to take minutes through
  `scroll`; now `G` and `ctrl+u` steps to the middle take a fraction of a
  second (`TestLargeListMiddle`). Each key still copies the list once when it
  changes the list or the filter (one `Tasks()` call, about 7 ms at 100000).
- `Add` is cheap and does not depend on n in a meaningful way.
- `Save` at 100000 tasks takes about 0.08 s; at 1000 tasks it is dominated by
  the fsync, not by the size.
