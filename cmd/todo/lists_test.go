package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yagihash/todo/internal/todo"
)

// startIn runs start with the default file in dir and TODO_LIST set to env.
func startIn(t *testing.T, dir, env string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("TODO_LIST", env)
	var out, errb bytes.Buffer
	code := start(args, &out, &errb, func() (string, error) { return filepath.Join(dir, "todos.json"), nil })
	return code, out.String(), errb.String()
}

func count(t *testing.T, path string) int {
	t.Helper()
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return len(l.Tasks())
}

func TestNamedListsAreSeparate(t *testing.T) {
	dir := t.TempDir()
	for _, a := range [][]string{
		{"--list", "work", "add", "a"},
		{"--list", "work", "add", "b"},
		{"--list=home", "add", "c"},
		{"add", "d"},
		{"--list", "default", "add", "e"},
	} {
		if code, _, e := startIn(t, dir, "", a...); code != 0 {
			t.Fatalf("%v: %d %s", a, code, e)
		}
	}
	if code, out, _ := startIn(t, dir, "", "--list", "work", "done", "2"); code != 0 || out != "2  [x] b\n" {
		t.Errorf("done: %d %q", code, out)
	}
	for p, want := range map[string]int{
		filepath.Join(dir, "lists", "work.json"): 2,
		filepath.Join(dir, "lists", "home.json"): 1,
		filepath.Join(dir, "todos.json"):         2,
	} {
		if got := count(t, p); got != want {
			t.Errorf("%s: %d tasks, want %d", p, got, want)
		}
	}
	if _, out, _ := startIn(t, dir, "", "--list", "work", "list"); out != "1  [ ] a\n2  [x] b\n2 tasks, 1 done\n" {
		t.Errorf("list = %q", out)
	}
	if fi, err := os.Stat(filepath.Join(dir, "lists")); err != nil || fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("lists dir: %v %v", fi, err)
	}
}

func TestListPrecedence(t *testing.T) {
	dir := t.TempDir()
	startIn(t, dir, "envlist", "add", "x")
	if count(t, filepath.Join(dir, "lists", "envlist.json")) != 1 {
		t.Error("TODO_LIST not used")
	}
	startIn(t, dir, "envlist", "--list", "flaglist", "add", "y")
	if count(t, filepath.Join(dir, "lists", "flaglist.json")) != 1 || count(t, filepath.Join(dir, "lists", "envlist.json")) != 1 {
		t.Error("--list does not win over TODO_LIST")
	}
	startIn(t, dir, "envlist", "--list", "default", "add", "z")
	if count(t, filepath.Join(dir, "todos.json")) != 1 {
		t.Error("--list default is not the default file")
	}
	startIn(t, dir, "default", "add", "w")
	startIn(t, dir, "", "add", "v")
	if count(t, filepath.Join(dir, "todos.json")) != 3 {
		t.Error("empty or default TODO_LIST is not the default file")
	}
}

func TestListErrors(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct {
		env  string
		args []string
	}{
		{"", []string{"--list", "Bad Name", "add", "x"}},
		{"", []string{"--list", "", "add", "x"}},
		{"-x", []string{"add", "x"}},
	} {
		code, out, e := startIn(t, dir, tt.env, tt.args...)
		if code != 1 || out != "" || !strings.HasPrefix(e, "todo: ") || strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1 {
			t.Errorf("%v: %d %q %q", tt.args, code, out, e)
		}
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Errorf("created %v", es)
	}
	if code, _, e := startIn(t, dir, "", "--list"); code != 2 || !strings.HasPrefix(e, "todo: ") {
		t.Errorf("no value: %d %q", code, e)
	}
	if code, _, _ := startIn(t, dir, "", "--list", "work"); code != 2 {
		t.Errorf("no command: %d", code)
	}
}

func TestMissingNamedListIsEmpty(t *testing.T) {
	dir := t.TempDir()
	if code, out, _ := startIn(t, dir, "", "--list", "nope", "list"); code != 0 || out != "" {
		t.Errorf("%d %q", code, out)
	}
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Errorf("created %v", es)
	}
}

func TestInfoCommandsIgnoreList(t *testing.T) {
	dir := t.TempDir()
	for _, env := range []string{"", "Bad Name"} {
		for _, args := range [][]string{{"help"}, {"version"}, {"man"}, {"completion", "bash"}} {
			plain, _, _ := startIn(t, dir, env, args...)
			if plain != 0 {
				t.Errorf("env %q %v: %d", env, args, plain)
			}
			with, _, _ := startIn(t, dir, env, append([]string{"--list", "work"}, args...)...)
			if with != 0 {
				t.Errorf("env %q --list %v: %d", env, args, with)
			}
		}
	}
}

func TestListLocksAreSeparate(t *testing.T) {
	dir := t.TempDir()
	def := filepath.Join(dir, "todos.json")
	t.Setenv("TODO_LIST", "")
	old := todo.LockTimeout
	todo.LockTimeout = 50 * time.Millisecond
	t.Cleanup(func() { todo.LockTimeout = old })

	work, _ := todo.ListPath(def, "work")
	hold, held, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		finished <- todo.Update(work, func(*todo.List) error {
			close(held)
			<-hold
			return os.ErrInvalid
		})
	}()
	<-held
	defer func() { close(hold); <-finished }()

	dp := func() (string, error) { return def, nil }
	run1 := func(args ...string) int {
		var o, e bytes.Buffer
		return start(args, &o, &e, dp)
	}
	if run1("--list", "work", "add", "x") != 1 {
		t.Error("work is not locked")
	}
	if run1("--list", "home", "add", "x") != 0 || run1("add", "y") != 0 {
		t.Error("another list is blocked by work")
	}
}

func TestListCompletion(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	dir := t.TempDir()
	def := filepath.Join(dir, "todos.json")
	for _, n := range []string{"work", "home"} {
		p, _ := todo.ListPath(def, n)
		if err := todo.Update(p, func(l *todo.List) error { l.Add(n + " task"); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	f := filepath.Join(dir, "todo.bash")
	os.WriteFile(f, []byte(script(t, "bash")), 0o600)
	wrapper := filepath.Join(dir, "todo")
	sh := "#!/bin/sh\nTODO_TEST_AS_MAIN=1 TODO_FILE='" + def + "' exec '" + os.Args[0] + "' \"$@\"\n"
	os.WriteFile(wrapper, []byte(sh), 0o700)
	for _, tt := range []struct{ line, want string }{
		{"todo --", "--list"},
		{"todo --list ", "home work"},
		{"todo --list w", "work"},
		{"todo --list work a", "add archive"},
		{"todo --list work done ", "1"},
		{"todo --list work list --op", "--open"},
		{"todo lists ", "new rename delete"},
		{"todo lists rename ", "home work"},
		{"todo lists delete w", "work"},
		{"todo --list work lists delete h", "home"},
	} {
		w := strings.Split(tt.line, " ")
		w[0] = wrapper
		prog := `source "$1"; COMP_WORDS=(` + strings.Join(quoteAll(w), " ") + `); COMP_CWORD=` +
			itoa(len(w)-1) + `; _todo; echo "${COMPREPLY[*]}"`
		out, err := exec.Command(bash, "-c", prog, "bash", f).Output()
		if err != nil {
			t.Fatalf("%q: %v", tt.line, err)
		}
		if got := strings.TrimSpace(string(out)); got != tt.want {
			t.Errorf("%q: %q, want %q", tt.line, got, tt.want)
		}
	}
}
