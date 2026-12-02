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
  the first task. The cursor is not moved to the middle of the list, because
  scrolling there takes minutes at 100000 tasks (see below).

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
| View | 1000 | 103,164 | 452,964 | 3,223 |
| View | 100000 | 7,008,988 | 43,233,660 | 300,226 |

## Findings

- **100000 tasks load within 1 second: yes.** `Load` takes about 0.11 s.
- **`View` cost grows with the number of tasks: yes.** The screen shows about
  20 rows either way, but `View` takes about 0.1 ms at 1000 tasks and about
  7 ms at 100000 tasks, and allocates 43 MB per call at 100000 (about 100x
  the time and the bytes for 100x the tasks, so linear).
- Moving the cursor far down a 100000-task list is slow for the same reason:
  setting up a cursor at the middle through `scroll` took minutes.
- `Add` is cheap and does not depend on n in a meaningful way.
- `Save` at 100000 tasks takes about 0.08 s; at 1000 tasks it is dominated by
  the fsync, not by the size.
