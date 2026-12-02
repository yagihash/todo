package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yagihash/todo/internal/todo"
)

// TestMain lets the test binary run again as the todo command: with
// TODO_TEST_AS_MAIN set it runs main and exits.
func TestMain(m *testing.M) {
	if os.Getenv("TODO_TEST_AS_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// asTodo returns a command that runs this test binary as `todo args...` on the
// file at path.
func asTodo(t *testing.T, path string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "TODO_TEST_AS_MAIN=1", "TODO_FILE="+path)
	return cmd
}

var listLine = regexp.MustCompile(`^ *\d+  \[[ x]\] .+$`)

func TestConcurrentAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	const n = 50
	cmds := make([]*exec.Cmd, n)
	outs := make([]bytes.Buffer, n)
	for i := range cmds {
		cmds[i] = asTodo(t, path, "add", "task")
		cmds[i].Stdout, cmds[i].Stderr = &outs[i], &outs[i]
	}
	var wg sync.WaitGroup
	for i := range cmds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmds[i].Run()
		}()
	}
	wg.Wait()
	for i, c := range cmds {
		if !c.ProcessState.Success() {
			t.Errorf("process %d failed: %s", i, outs[i].String())
		}
	}
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for _, task := range l.Tasks() {
		if seen[task.ID] {
			t.Errorf("duplicate ID %d", task.ID)
		}
		seen[task.ID] = true
	}
	if len(seen) != n {
		t.Fatalf("got %d tasks, want %d", len(seen), n)
	}
	out, err := asTodo(t, path, "list").Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != n+1 || lines[n] != "50 tasks, 0 done" {
		t.Errorf("list shows %d lines, last %q", len(lines), lines[len(lines)-1])
	}
}

func TestListWhileAdding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	const n = 30
	var wg sync.WaitGroup
	errs := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if out, err := asTodo(t, path, "add", "task").CombinedOutput(); err != nil {
				errs <- "add: " + string(out)
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		var stderr bytes.Buffer
		cmd := asTodo(t, path, "list")
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("list failed: %v: %s", err, stderr.String())
		}
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		if len(out) == 0 {
			continue
		}
		for _, line := range lines[:len(lines)-1] {
			if !listLine.MatchString(line) {
				t.Fatalf("invalid line %q in %q", line, out)
			}
		}
	}
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

func TestLockedError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	if code, _, _ := runCmd(t, path, "add", "first"); code != 0 {
		t.Fatal("add failed")
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := todo.LockTimeout
	todo.LockTimeout = 50 * time.Millisecond
	t.Cleanup(func() { todo.LockTimeout = old })

	hold := make(chan struct{})
	held := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		finished <- todo.Update(path, func(*todo.List) error {
			close(held)
			<-hold
			return os.ErrInvalid // do not save
		})
	}()
	<-held
	defer func() { close(hold); <-finished }()

	for _, args := range [][]string{{"add", "x"}, {"done", "1"}, {"remove", "1"}, {"edit", "1", "y"}} {
		code, out, errOut := runCmd(t, path, args...)
		if code != 1 || out != "" {
			t.Errorf("%v: code=%d out=%q", args, code, out)
		}
		if !strings.HasPrefix(errOut, "todo: ") || strings.Count(errOut, "todo:") != 1 || strings.Count(errOut, "\n") != 1 {
			t.Errorf("%v: stderr=%q", args, errOut)
		}
	}
	// list does not wait for the lock.
	if code, out, _ := runCmd(t, path, "list"); code != 0 || !strings.Contains(out, "first") {
		t.Errorf("list: code=%d out=%q", code, out)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("the file was changed")
	}
}

func TestConcurrentMoveAndAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for i := 0; i < 5; i++ {
		if out, err := asTodo(t, path, "add", "seed").CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := asTodo(t, path, "add", "task")
			if i%2 == 0 {
				cmd = asTodo(t, path, "move", "1", "3")
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				errs <- string(out)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	var order []int
	for _, task := range l.Tasks() {
		order = append(order, task.ID)
		if seen[task.ID] {
			t.Errorf("duplicate ID %d", task.ID)
		}
		seen[task.ID] = true
	}
	if len(seen) != 5+n/2 {
		t.Fatalf("got %d tasks, want %d", len(seen), 5+n/2)
	}
	// Every move takes the first task to place 3, so the first three tasks
	// are rotated n/2 times, whatever the order of the moves and the adds; each
	// add appends the next ID.
	want := []int{2, 3, 1, 4, 5}
	for id := 6; id < 6+n/2; id++ {
		want = append(want, id)
	}
	if !slices.Equal(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
	out, err := asTodo(t, path, "list", "--no-summary").Output()
	if err != nil || strings.Count(string(out), "\n") != 5+n/2 {
		t.Errorf("list: %v %q", err, out)
	}
}
