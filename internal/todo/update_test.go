package todo

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// TestHelperProcess is not a test: the tests below run the test binary again
// with TODO_HELPER set, and this function is the body of that process.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("TODO_HELPER")
	if mode == "" {
		t.Skip("helper process only")
	}
	path := os.Getenv("TODO_HELPER_FILE")
	if d, err := time.ParseDuration(os.Getenv("TODO_HELPER_TIMEOUT")); err == nil {
		LockTimeout = d
	}
	var err error
	switch mode {
	case "add":
		err = Update(path, func(l *List) error {
			_, err := l.Add("task " + os.Getenv("TODO_HELPER_N"))
			return err
		})
	case "hold":
		// Hold the lock until killed.
		err = Update(path, func(l *List) error {
			if err := os.WriteFile(os.Getenv("TODO_HELPER_READY"), nil, 0o600); err != nil {
				return err
			}
			time.Sleep(time.Hour)
			return nil
		})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func helper(mode, path string, env ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), "TODO_HELPER="+mode, "TODO_HELPER_FILE="+path)
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// startHolder starts a process that holds the lock and waits until it does.
func startHolder(t *testing.T, path string) *exec.Cmd {
	t.Helper()
	ready := filepath.Join(t.TempDir(), "ready")
	cmd := helper("hold", path, "TODO_HELPER_READY="+ready, "TODO_HELPER_TIMEOUT=1m")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	deadline := time.Now().Add(time.Minute)
	for {
		if _, err := os.Stat(ready); err == nil {
			return cmd
		}
		if time.Now().After(deadline) {
			t.Fatal("the holder did not get the lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func withTimeout(t *testing.T, d time.Duration) {
	old := LockTimeout
	LockTimeout = d
	t.Cleanup(func() { LockTimeout = old })
}

func TestUpdateProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "todos.json")
	const n = 50
	cmds := make([]*exec.Cmd, n)
	outs := make([][]byte, n)
	var wg sync.WaitGroup
	for i := range cmds {
		cmds[i] = helper("add", path, "TODO_HELPER_N="+strconv.Itoa(i), "TODO_HELPER_TIMEOUT=10m")
		wg.Add(1)
		go func() {
			defer wg.Done()
			outs[i], _ = cmds[i].CombinedOutput()
		}()
	}
	wg.Wait()
	for i, c := range cmds {
		if !c.ProcessState.Success() {
			t.Errorf("process %d failed: %s", i, outs[i])
		}
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	tasks := l.Tasks()
	if len(tasks) != n {
		t.Fatalf("got %d tasks, want %d", len(tasks), n)
	}
	seen := map[int]bool{}
	for _, task := range tasks {
		if seen[task.ID] {
			t.Errorf("duplicate ID %d", task.ID)
		}
		seen[task.ID] = true
	}
}

func TestUpdateKilledHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	holder := startHolder(t, path)
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	holder.Wait()
	withTimeout(t, time.Minute)
	err := Update(path, func(l *List) error {
		_, err := l.Add("x")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUpdateTimeout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	saveOne(t, path, "before")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	startHolder(t, path)
	withTimeout(t, 50*time.Millisecond)
	called := false
	err = Update(path, func(l *List) error {
		called = true
		_, err := l.Add("x")
		return err
	})
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v, want ErrLocked", err)
	}
	if called {
		t.Error("fn was called without the lock")
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Errorf("file changed: %s", after)
	}
}

func TestUpdateErrorSavesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	saveOne(t, path, "before")
	before, _ := os.ReadFile(path)
	boom := errors.New("boom")
	err := Update(path, func(l *List) error {
		l.Add("x")
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != string(before) {
		t.Errorf("file changed: %s", after)
	}
	// The lock was released.
	withTimeout(t, time.Minute)
	if err := Update(path, func(*List) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateGoroutines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	withTimeout(t, time.Minute)
	const n = 20
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- Update(path, func(l *List) error {
				_, err := l.Add("t")
				return err
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(l.Tasks()); got != n {
		t.Errorf("got %d tasks, want %d", got, n)
	}
}

func TestUpdateThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := Update(link, func(l *List) error { _, err := l.Add("x"); return err }); err != nil {
		t.Fatal(err)
	}
	checkLinkKept(t, link, target)
}

func TestUpdateResolvesLinkOnce(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.json")
	b := filepath.Join(dir, "b.json")
	link := filepath.Join(dir, "link.json")
	la := &List{}
	if _, err := la.Add("in A"); err != nil {
		t.Fatal(err)
	}
	if err := la.Save(a); err != nil {
		t.Fatal(err)
	}
	lb := &List{}
	if _, err := lb.Add("in B"); err != nil {
		t.Fatal(err)
	}
	if err := lb.Save(b); err != nil {
		t.Fatal(err)
	}
	bBefore, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, link); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	afterLock = func() {
		os.Remove(link)
		if err := os.Symlink(b, link); err != nil {
			t.Error(err)
		}
	}
	defer func() { afterLock = nil }()

	err = Update(link, func(l *List) error {
		if got := l.Tasks(); len(got) != 1 || got[0].Text != "in A" {
			t.Errorf("read %v, want the list of A", got)
		}
		_, err := l.Add("new")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	gotA, err := Load(a)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(gotA.Tasks()); n != 2 {
		t.Errorf("A has %d tasks, want 2", n)
	}
	bAfter, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(bAfter) != string(bBefore) {
		t.Errorf("B was changed:\n%s", bAfter)
	}
}
