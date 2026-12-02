package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/yagihash/todo/internal/todo"
)

func runCmd(t *testing.T, path string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, path)
	return code, out.String(), errb.String()
}

func TestWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")

	if code, out, _ := runCmd(t, path, "list"); code != 0 || out != "" {
		t.Fatalf("empty list: code=%d out=%q", code, out)
	}
	if code, out, _ := runCmd(t, path, "add", "buy", "milk"); code != 0 || out != "1  [ ] buy milk\n" {
		t.Fatalf("add: code=%d out=%q", code, out)
	}
	runCmd(t, path, "add", "walk dog")
	if code, out, _ := runCmd(t, path, "done", "1"); code != 0 || out != "1  [x] buy milk\n" {
		t.Fatalf("done: code=%d out=%q", code, out)
	}
	code, out, _ := runCmd(t, path, "list")
	if want := "1  [x] buy milk\n2  [ ] walk dog\n2 tasks, 1 done\n"; code != 0 || out != want {
		t.Fatalf("list: code=%d out=%q want %q", code, out, want)
	}
}

func TestListSummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	if code, _, errs := runCmd(t, path, "add", "a"); code != 0 {
		t.Fatalf("add: code=%d stderr=%q", code, errs)
	}
	code, out, _ := runCmd(t, path, "list")
	if want := "1  [ ] a\n1 task, 0 done\n"; code != 0 || out != want {
		t.Fatalf("list: code=%d out=%q want %q", code, out, want)
	}
	if code, _, errs := runCmd(t, path, "done", "1"); code != 0 {
		t.Fatalf("done: code=%d stderr=%q", code, errs)
	}
	code, out, _ = runCmd(t, path, "list")
	if want := "1  [x] a\n1 task, 1 done\n"; code != 0 || out != want {
		t.Fatalf("list: code=%d out=%q want %q", code, out, want)
	}
}

func TestRemoveAndEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "buy milk")
	runCmd(t, path, "add", "walk dog")
	runCmd(t, path, "add", "read")
	runCmd(t, path, "done", "1")

	if code, out, _ := runCmd(t, path, "edit", "1", "buy", "oat", "milk"); code != 0 || out != "1  [x] buy oat milk\n" {
		t.Fatalf("edit: code=%d out=%q", code, out)
	}
	if code, out, _ := runCmd(t, path, "remove", "2"); code != 0 || out != "2  [ ] walk dog\n" {
		t.Fatalf("remove: code=%d out=%q", code, out)
	}
	code, out, _ := runCmd(t, path, "list")
	if want := "1  [x] buy oat milk\n3  [ ] read\n2 tasks, 1 done\n"; code != 0 || out != want {
		t.Fatalf("list: code=%d out=%q want %q", code, out, want)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"no args", nil, 2, "usage"},
		{"unknown command", []string{"nope"}, 1, "unknown command"},
		{"add without text", []string{"add"}, 1, "missing text"},
		{"add blank text", []string{"add", " "}, 1, "empty"},
		{"done without id", []string{"done"}, 1, "ID"},
		{"done non-numeric", []string{"done", "abc"}, 1, "invalid ID"},
		{"done unknown id", []string{"done", "9"}, 1, "not found"},
		{"remove without id", []string{"remove"}, 1, "ID"},
		{"remove non-numeric", []string{"remove", "abc"}, 1, "invalid ID"},
		{"remove unknown id", []string{"remove", "9"}, 1, "not found"},
		{"edit without args", []string{"edit"}, 1, "edit:"},
		{"edit without text", []string{"edit", "1"}, 1, "edit:"},
		{"edit non-numeric", []string{"edit", "abc", "x"}, 1, "invalid ID"},
		{"edit unknown id", []string{"edit", "9", "x"}, 1, "not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			code, out, errs := runCmd(t, path, tt.args...)
			if code != tt.code || out != "" || !strings.Contains(errs, tt.msg) {
				t.Fatalf("code=%d out=%q err=%q", code, out, errs)
			}
		})
	}
}

func TestBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	if code, _, _ := runCmd(t, path, "add", "x"); code != 0 {
		t.Fatal("add failed")
	}
	// A regular file in place of the parent directory makes Load fail.
	bad := filepath.Join(path, "sub.json")
	if code, _, errs := runCmd(t, bad, "list"); code != 1 || errs == "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestErrorMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	if code, _, _ := runCmd(t, path, "add", "x"); code != 0 {
		t.Fatal("add failed")
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown command", []string{"nope"}, "todo: unknown command \"nope\"\n"},
		{"add without text", []string{"add"}, "todo: add: missing text\n"},
		{"done without ID", []string{"done"}, "todo: done: expected exactly one ID\n"},
		{"done with two IDs", []string{"done", "1", "2"}, "todo: done: expected exactly one ID\n"},
		{"empty text", []string{"add", " "}, "todo: text is empty\n"},
		{"unknown ID", []string{"done", "9"}, "todo: task 9: not found\n"},
		{"non-numeric ID", []string{"done", "abc"}, "todo: done: invalid ID \"abc\"\n"},
		{"remove without ID", []string{"remove"}, "todo: remove: expected exactly one ID\n"},
		{"remove with two IDs", []string{"remove", "1", "2"}, "todo: remove: expected exactly one ID\n"},
		{"remove non-numeric ID", []string{"remove", "abc"}, "todo: remove: invalid ID \"abc\"\n"},
		{"remove unknown ID", []string{"remove", "9"}, "todo: task 9: not found\n"},
		{"edit without args", []string{"edit"}, "todo: edit: expected an ID and the new text\n"},
		{"edit without text", []string{"edit", "1"}, "todo: edit: expected an ID and the new text\n"},
		{"edit non-numeric ID", []string{"edit", "abc", "x"}, "todo: edit: invalid ID \"abc\"\n"},
		{"edit unknown ID", []string{"edit", "9", "x"}, "todo: task 9: not found\n"},
		{"edit empty text", []string{"edit", "1", " ", ""}, "todo: text is empty\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errs := runCmd(t, path, tt.args...)
			if code != 1 || out != "" || errs != tt.want {
				t.Fatalf("code=%d out=%q err=%q want %q", code, out, errs, tt.want)
			}
		})
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte(`[{"id":1,"text":"a"},{"id":1,"text":"b"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCmd(t, bad, "list")
	want := "todo: " + bad + ": task 2: duplicate ID 1 (same as task 1): invalid todo file\n"
	if code != 1 || out != "" || errs != want {
		t.Fatalf("code=%d out=%q err=%q want %q", code, out, errs, want)
	}
}

// TestSaveErrors covers the callers of fail that report a failed Save: the
// message must carry the todo: prefix once.
func TestSaveErrors(t *testing.T) {
	check := func(t *testing.T, path string, args ...string) {
		t.Helper()
		code, out, errs := runCmd(t, path, args...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, "todo: write ") ||
			strings.Count(errs, "todo:") != 1 || strings.Count(errs, "\n") != 1 {
			t.Fatalf("code=%d out=%q err=%q", code, out, errs)
		}
	}
	setup := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, "todos.json")
		if code, _, _ := runCmd(t, path, "add", "x"); code != 0 {
			t.Fatal("add failed")
		}
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o700) })
		if f, err := os.CreateTemp(dir, "probe"); err == nil {
			f.Close()
			t.Skip("directory is writable despite chmod (running as root?)")
		}
		return path
	}
	t.Run("add", func(t *testing.T) { check(t, setup(t), "add", "y") })
	t.Run("done", func(t *testing.T) { check(t, setup(t), "done", "1") })
	t.Run("remove", func(t *testing.T) { check(t, setup(t), "remove", "1") })
	t.Run("edit", func(t *testing.T) { check(t, setup(t), "edit", "1", "y") })
}

func TestIDNotReusedAcrossRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "add", "b")
	if code, _, _ := runCmd(t, path, "remove", "2"); code != 0 {
		t.Fatalf("remove: code=%d", code)
	}
	if code, out, _ := runCmd(t, path, "add", "c"); code != 0 || out != "3  [ ] c\n" {
		t.Fatalf("add: code=%d out=%q", code, out)
	}
}

func stubTUI(t *testing.T, f func(*todo.List, string) error) {
	t.Helper()
	old := runTUI
	runTUI = f
	t.Cleanup(func() { runTUI = old })
}

func TestTUI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "buy milk")

	var gotPath string
	var gotLen int
	stubTUI(t, func(l *todo.List, p string) error {
		gotPath, gotLen = p, len(l.Tasks())
		return nil
	})
	if code, out, errs := runCmd(t, path, "tui"); code != 0 || out != "" || errs != "" {
		t.Fatalf("tui: code=%d out=%q err=%q", code, out, errs)
	}
	if gotPath != path || gotLen != 1 {
		t.Fatalf("tui got path=%q tasks=%d", gotPath, gotLen)
	}
}

func TestTUIErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	called := false
	stubTUI(t, func(*todo.List, string) error { called = true; return nil })

	if code, _, errs := runCmd(t, path, "tui", "x"); code != 1 || !strings.HasPrefix(errs, "todo: ") || called {
		t.Fatalf("extra arg: code=%d err=%q called=%v", code, errs, called)
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runCmd(t, bad, "tui"); code != 1 || !strings.HasPrefix(errs, "todo: ") || called {
		t.Fatalf("bad file: code=%d err=%q called=%v", code, errs, called)
	}

	stubTUI(t, func(*todo.List, string) error { return os.ErrClosed })
	code, _, errs := runCmd(t, path, "tui")
	if code != 1 || !strings.HasPrefix(errs, "todo: ") || strings.Count(errs, "\n") != 1 {
		t.Fatalf("run error: code=%d err=%q", code, errs)
	}
}

func TestCommandsPrintSafeText(t *testing.T) {
	raw := "a\x1b[31mred\nb\u202ec\u200bd"
	want := "a�[31mred�b�c�d"
	path := filepath.Join(t.TempDir(), "todos.json")
	l, err := todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(raw); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}

	check := func(name, got string) {
		t.Helper()
		for _, r := range got {
			if r != '\n' && todo.Safe(string(r)) != string(r) {
				t.Errorf("%s: raw %U in %q", name, r, got)
			}
		}
	}
	for _, c := range []struct {
		args []string
		out  string
	}{
		{[]string{"list"}, "1  [ ] " + want + "\n1 task, 0 done\n"},
		{[]string{"done", "1"}, "1  [x] " + want + "\n"},
		{[]string{"edit", "1", raw}, "1  [x] " + want + "\n"},
		{[]string{"add", raw}, "2  [ ] " + want + "\n"},
		{[]string{"remove", "2"}, "2  [ ] " + want + "\n"},
	} {
		code, out, errs := runCmd(t, path, c.args...)
		check(c.args[0], out)
		check(c.args[0]+" stderr", errs)
		if code != 0 || out != c.out {
			t.Errorf("%v: code=%d out=%q, want %q", c.args, code, out, c.out)
		}
	}

	// Error messages are made safe too.
	code, _, errs := runCmd(t, path, "bogus\u202e\x1b")
	check("error", errs)
	if code != 1 || !strings.HasPrefix(errs, "todo: unknown command") {
		t.Errorf("code=%d err=%q", code, errs)
	}
	bad := filepath.Join(t.TempDir(), "bad\u202e\x1b.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errs = runCmd(t, bad, "list")
	check("load error", errs)
	if code != 1 || !strings.Contains(errs, "�") {
		t.Errorf("code=%d err=%q", code, errs)
	}

	// The file keeps the original text.
	l, err = todo.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Tasks()[0].Text; got != raw {
		t.Errorf("stored text = %q, want %q", got, raw)
	}
}

func TestListFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, a := range []string{"a", "b", "c"} {
		runCmd(t, path, "add", a)
	}
	runCmd(t, path, "done", "2")

	tests := []struct {
		args []string
		code int
		out  string
		err  string
	}{
		{[]string{"--open"}, 0, "1  [ ] a\n3  [ ] c\n", ""},
		{[]string{"--done"}, 0, "2  [x] b\n", ""},
		{[]string{}, 0, "1  [ ] a\n2  [x] b\n3  [ ] c\n3 tasks, 1 done\n", ""},
		{[]string{"--no-summary"}, 0, "1  [ ] a\n2  [x] b\n3  [ ] c\n", ""},
		{[]string{"--no-summary", "--open"}, 0, "1  [ ] a\n3  [ ] c\n", ""},
		{[]string{"--done", "--no-summary"}, 0, "2  [x] b\n", ""},
		{[]string{"--no-summary", "--open", "--done"}, 1, "", "todo: list: --open and --done cannot be used together\n"},
		{[]string{"--no-summery"}, 2, "", "todo: list: unknown flag \"--no-summery\"\n" + usage},
		{[]string{"--open", "--done"}, 1, "", "todo: list: --open and --done cannot be used together\n"},
		{[]string{"--bogus"}, 2, "", "todo: list: unknown flag \"--bogus\"\n" + usage},
		{[]string{"--open", "x"}, 1, "", "todo: list: unexpected argument \"x\"\n"},
	}
	for _, tt := range tests {
		code, out, errs := runCmd(t, path, append([]string{"list"}, tt.args...)...)
		if code != tt.code || out != tt.out || errs != tt.err {
			t.Errorf("list %v: code=%d out=%q err=%q; want %d %q %q", tt.args, code, out, errs, tt.code, tt.out, tt.err)
		}
	}

	empty := filepath.Join(t.TempDir(), "todos.json")
	for _, f := range []string{"--open", "--done", "--no-summary"} {
		if code, out, errs := runCmd(t, empty, "list", f); code != 0 || out != "" || errs != "" {
			t.Errorf("empty list %s: code=%d out=%q err=%q", f, code, out, errs)
		}
	}
	runCmd(t, empty, "add", "x")
	if code, out, _ := runCmd(t, empty, "list", "--done"); code != 0 || out != "" {
		t.Errorf("no match: code=%d out=%q", code, out)
	}
}

func TestListTags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, a := range []string{"a", "b", "c", "d"} {
		if code, _, e := runCmd(t, path, "add", a); code != 0 {
			t.Fatal(code, e)
		}
	}
	for _, c := range [][]string{{"tag", "1", "work"}, {"tag", "2", "work", "home"}, {"tag", "3", "home"}, {"done", "2"}} {
		if code, _, e := runCmd(t, path, c...); code != 0 {
			t.Fatal(c, code, e)
		}
	}

	const (
		work = "1  [ ] a #work\n2  [x] b #home #work\n"
		home = "2  [x] b #home #work\n3  [ ] c #home\n"
	)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"all tasks show their tags", []string{}, work + "3  [ ] c #home\n4  [ ] d\n4 tasks, 1 done\n"},
		{"tag", []string{"--tag", "work"}, work + "2 tasks, 1 done\n"},
		{"tag with equals", []string{"--tag=work"}, work + "2 tasks, 1 done\n"},
		{"tag with hash", []string{"--tag", "#home"}, home + "2 tasks, 1 done\n"},
		{"tag and open", []string{"--tag", "work", "--open"}, "1  [ ] a #work\n"},
		{"tag and done", []string{"--tag", "work", "--done"}, "2  [x] b #home #work\n"},
		{"tag and no-summary", []string{"--tag", "home", "--no-summary"}, home},
		{"tag, open and no-summary", []string{"--no-summary", "--open", "--tag=home"}, "3  [ ] c #home\n"},
		{"two tags must both be there", []string{"--tag", "work", "--tag", "home"}, "2  [x] b #home #work\n1 task, 1 done\n"},
		{"unused tag", []string{"--tag", "none"}, ""},
	}
	for _, tt := range tests {
		code, out, e := runCmd(t, path, append([]string{"list"}, tt.args...)...)
		if code != 0 || out != tt.want || e != "" {
			t.Errorf("%s: list %v: code=%d out=%q err=%q; want 0 %q and no error", tt.name, tt.args, code, out, e, tt.want)
		}
	}

	for _, args := range [][]string{
		{"--tag"}, {"--open", "--tag"}, {"--tag", "Bad_Tag"}, {"--tag="}, {"--tag", ""}, {"--tag=UPPER"}, {"--tag", "-x"}, {"--tag", "a b"},
	} {
		code, out, e := runCmd(t, path, append([]string{"list"}, args...)...)
		if code != 2 || out != "" || strings.Count(e, "todo: list:") != 1 || !strings.Contains(e, "usage:") {
			t.Errorf("list %v: code=%d out=%q err=%q; want 2, no output and one usage error", args, code, out, e)
		}
	}
}

func TestListAlignsIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for i := 1; i <= 10; i++ {
		runCmd(t, path, "add", "t")
	}
	runCmd(t, path, "done", "10")
	_, out, _ := runCmd(t, path, "list")
	want := ""
	for i := 1; i <= 9; i++ {
		want += fmt.Sprintf(" %d  [ ] t\n", i)
	}
	want += "10  [x] t\n10 tasks, 1 done\n"
	if out != want {
		t.Errorf("list = %q want %q", out, want)
	}
	// Width follows the IDs that are printed.
	wantOpen := ""
	for i := 1; i <= 9; i++ {
		wantOpen += fmt.Sprintf("%d  [ ] t\n", i)
	}
	if _, out, _ = runCmd(t, path, "list", "--open"); out != wantOpen {
		t.Errorf("list --open = %q want %q", out, wantOpen)
	}
	if _, out, _ = runCmd(t, path, "list", "--done"); out != "10  [x] t\n" {
		t.Errorf("list --done = %q", out)
	}
	runCmd(t, path, "remove", "10")
	if _, out, _ = runCmd(t, path, "list", "--done"); out != "" {
		t.Errorf("list --done = %q", out)
	}
	if _, out, _ = runCmd(t, path, "done", "9"); out != "9  [x] t\n" {
		t.Errorf("done = %q", out)
	}
}

func TestStartDefaultPathError(t *testing.T) {
	var out, errb bytes.Buffer
	defaultPath := func() (string, error) {
		return "", fmt.Errorf("cannot find config dir\x1b[31m\nsecond line")
	}
	code := start([]string{"list"}, &out, &errb, defaultPath)
	if code != 1 || out.String() != "" {
		t.Fatalf("code=%d out=%q", code, out.String())
	}
	got := errb.String()
	if !strings.HasPrefix(got, "todo: cannot find config dir") || strings.Count(got, "\n") != 1 ||
		strings.Count(got, "todo:") != 1 || strings.Contains(got, "\x1b") {
		t.Errorf("stderr = %q", got)
	}
}

func TestStartRunsCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	var out, errb bytes.Buffer
	code := start([]string{"add", "x"}, &out, &errb, func() (string, error) { return path, nil })
	if code != 0 || out.String() != "1  [ ] x\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errb.String())
	}
}

func TestMove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, s := range []string{"a", "b", "c", "d"} {
		runCmd(t, path, "add", s)
	}
	order := func() string {
		_, out, _ := runCmd(t, path, "list", "--no-summary")
		var texts []string
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			f := strings.Fields(line)
			texts = append(texts, f[len(f)-1])
		}
		return strings.Join(texts, "")
	}
	steps := []struct{ id, pos, out, order string }{
		{"1", "3", "1  [ ] a\n", "bcad"}, // down
		{"4", "2", "4  [ ] d\n", "bdca"}, // up
		{"3", "1", "3  [ ] c\n", "cbda"}, // to the first line
		{"3", "4", "3  [ ] c\n", "bdac"}, // to the last line
	}
	for _, s := range steps {
		code, out, errs := runCmd(t, path, "move", s.id, s.pos)
		if code != 0 || out != s.out || errs != "" {
			t.Fatalf("move %s %s: code=%d out=%q err=%q", s.id, s.pos, code, out, errs)
		}
		if got := order(); got != s.order {
			t.Fatalf("after move %s %s: order %q, want %q", s.id, s.pos, got, s.order)
		}
	}
}

func TestMoveSamePlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "add", "b")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	code, out, errs := runCmd(t, path, "move", "2", "2")
	if code != 0 || out != "2  [ ] b\n" || errs != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	after, _ := os.ReadFile(path)
	fi, _ := os.Stat(path)
	if !bytes.Equal(before, after) || !fi.ModTime().Equal(old) {
		t.Errorf("the file was rewritten (mtime %v)", fi.ModTime())
	}
}

func TestMoveErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "add", "b")
	tests := []struct {
		args []string
		msg  string
	}{
		{[]string{"move"}, "todo: move: expected an ID and a position\n"},
		{[]string{"move", "1"}, "todo: move: expected an ID and a position\n"},
		{[]string{"move", "1", "2", "3"}, "todo: move: expected an ID and a position\n"},
		{[]string{"move", "x", "1"}, "todo: move: invalid ID \"x\"\n"},
		{[]string{"move", "1", "x"}, "todo: move: invalid position \"x\"\n"},
		{[]string{"move", "9", "1"}, "todo: task 9: not found\n"},
		{[]string{"move", "1", "0"}, "todo: place 0: out of range, the list has 2 tasks\n"},
		{[]string{"move", "1", "3"}, "todo: place 3: out of range, the list has 2 tasks\n"},
	}
	for _, tt := range tests {
		code, out, errs := runCmd(t, path, tt.args...)
		if code != 1 || out != "" || errs != tt.msg {
			t.Errorf("%v: code=%d out=%q err=%q", tt.args, code, out, errs)
		}
	}
}

func TestTagUntag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "buy milk")
	if code, out, errs := runCmd(t, path, "tag", "1", "home", "#shop"); code != 0 || out != "1  [ ] buy milk\n" || errs != "" {
		t.Fatalf("tag: code=%d out=%q err=%q", code, out, errs)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"home"`) || !strings.Contains(string(raw), `"shop"`) {
		t.Fatalf("tags not saved: %s", raw)
	}
	if code, out, _ := runCmd(t, path, "untag", "1", "home"); code != 0 || out != "1  [ ] buy milk\n" {
		t.Fatalf("untag: code=%d out=%q", code, out)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), `"home"`) || !strings.Contains(string(raw), `"shop"`) {
		t.Fatalf("untag result: %s", raw)
	}
}

func TestTagErrors(t *testing.T) {
	eleven := []string{"tag", "1"}
	for i := 0; i < 10; i++ {
		eleven = append(eleven, "t"+strconv.Itoa(i))
	}
	tests := []struct {
		name string
		args []string
		code int
		want string // the exact first line of stderr
	}{
		{"tag invalid", []string{"tag", "1", "Bad"}, 1, "todo: tag \"Bad\": use 1 to 32 characters of a-z, 0-9 and -, not starting or ending with -: invalid tag"},
		{"untag invalid", []string{"untag", "1", "a_b"}, 1, "todo: tag \"a_b\": use 1 to 32 characters of a-z, 0-9 and -, not starting or ending with -: invalid tag"},
		{"tag too many", eleven, 1, "todo: task 1: 11 tags, at most 10: too many tags"},
		{"tag unknown ID", []string{"tag", "9", "x"}, 1, "todo: task 9: not found"},
		{"untag unknown ID", []string{"untag", "9", "x"}, 1, "todo: task 9: not found"},
		{"tag no args", []string{"tag"}, 2, "todo: tag: expected an ID and at least one tag"},
		{"tag no tag", []string{"tag", "1"}, 2, "todo: tag: expected an ID and at least one tag"},
		{"untag no tag", []string{"untag", "1"}, 2, "todo: untag: expected an ID and at least one tag"},
		{"tag bad ID", []string{"tag", "abc", "x"}, 2, "todo: tag: invalid ID \"abc\""},
		{"untag bad ID", []string{"untag", "abc", "x"}, 2, "todo: untag: invalid ID \"abc\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			runCmd(t, path, "add", "a")
			runCmd(t, path, "tag", "1", "keep")
			before, _ := os.ReadFile(path)
			code, out, errs := runCmd(t, path, tt.args...)
			first, rest, _ := strings.Cut(errs, "\n")
			if code != tt.code || out != "" || first != tt.want {
				t.Fatalf("code=%d out=%q err=%q", code, out, errs)
			}
			if (tt.code == 2) != strings.HasPrefix(rest, "usage:") || (tt.code == 1 && rest != "") {
				t.Fatalf("usage printing wrong: %q", errs)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
				t.Fatalf("file changed:\n%s\n%s", before, after)
			}
		})
	}
}

func TestPrio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	if code, out, errs := runCmd(t, path, "prio", "1", "high"); code != 0 || out != "1  [ ] a\n" || errs != "" {
		t.Fatalf("prio: code=%d out=%q err=%q", code, out, errs)
	}
	if code, out, _ := runCmd(t, path, "list", "--no-summary"); code != 0 || out != "1 ![ ] a\n" {
		t.Fatalf("list: code=%d out=%q", code, out)
	}
	if code, _, _ := runCmd(t, path, "prio", "1", "normal"); code != 0 {
		t.Fatalf("prio normal: %d", code)
	}
	if _, out, _ := runCmd(t, path, "list", "--no-summary"); out != "1  [ ] a\n" {
		t.Fatalf("list: %q", out)
	}
}

func TestPrioErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"invalid value", []string{"prio", "1", "urgent"}, 1, "todo: priority \"urgent\": use high, normal or low: invalid priority"},
		{"unknown ID", []string{"prio", "9", "high"}, 1, "todo: task 9: not found"},
		{"no args", []string{"prio"}, 2, "todo: prio: expected an ID and high, normal or low"},
		{"no value", []string{"prio", "1"}, 2, "todo: prio: expected an ID and high, normal or low"},
		{"bad ID", []string{"prio", "x", "high"}, 2, "todo: prio: invalid ID \"x\""},
		{"list bad prio", []string{"list", "--prio", "urgent"}, 2, "todo: list: --prio \"urgent\": use high, normal or low"},
		{"list bad sort", []string{"list", "--sort", "text"}, 2, "todo: list: --sort \"text\": use prio"},
		{"list sort missing", []string{"list", "--sort"}, 2, "todo: list: --sort needs a value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			runCmd(t, path, "add", "a")
			runCmd(t, path, "prio", "1", "low")
			before, _ := os.ReadFile(path)
			code, out, errs := runCmd(t, path, tt.args...)
			first, rest, _ := strings.Cut(errs, "\n")
			if code != tt.code || out != "" || first != tt.want {
				t.Fatalf("code=%d out=%q err=%q", code, out, errs)
			}
			if (tt.code == 2) != strings.HasPrefix(rest, "usage:") || (tt.code == 1 && rest != "") {
				t.Fatalf("usage printing wrong: %q", errs)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
				t.Fatalf("file changed:\n%s\n%s", before, after)
			}
		})
	}
}

func TestListPrio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, s := range []string{"a", "b", "c", "d", "e", "f"} {
		runCmd(t, path, "add", s)
	}
	for id, p := range map[string]string{"1": "low", "2": "high", "4": "high", "5": "low"} {
		runCmd(t, path, "prio", id, p)
	}
	runCmd(t, path, "done", "2")
	runCmd(t, path, "done", "5")
	before, _ := os.ReadFile(path)
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--prio", "high"}, "2 ![x] b\n4 ![ ] d\n2 tasks, 1 done\n"},
		{[]string{"--prio=low", "--no-summary"}, "1 .[ ] a\n5 .[x] e\n"},
		{[]string{"--prio", "normal", "--no-summary"}, "3  [ ] c\n6  [ ] f\n"},
		{[]string{"--sort", "prio", "--no-summary"}, "2 ![x] b\n4 ![ ] d\n3  [ ] c\n6  [ ] f\n1 .[ ] a\n5 .[x] e\n"},
		{[]string{"--sort", "prio", "--open"}, "4 ![ ] d\n3  [ ] c\n6  [ ] f\n1 .[ ] a\n"},
		{[]string{"--sort=prio", "--prio", "high", "--done"}, "2 ![x] b\n"},
	}
	for _, tt := range tests {
		code, out, errs := runCmd(t, path, append([]string{"list"}, tt.args...)...)
		if code != 0 || out != tt.want || errs != "" {
			t.Errorf("%v: code=%d out=%q err=%q want %q", tt.args, code, out, errs, tt.want)
		}
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatalf("file changed by list")
	}
	if _, out, _ := runCmd(t, path, "list", "--no-summary"); out != "1 .[ ] a\n2 ![x] b\n3  [ ] c\n4 ![ ] d\n5 .[x] e\n6  [ ] f\n" {
		t.Fatalf("saved order changed: %q", out)
	}
}

func withStdin(t *testing.T, s string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(s)
	t.Cleanup(func() { stdin = old })
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestNoteAndShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "walk dog")
	runCmd(t, path, "tag", "1", "home")

	code, out, errs := runCmd(t, path, "note", "1", "--text", "one\ntwo")
	if code != 0 || out != "saved the note of task 1\n" || errs != "" {
		t.Fatalf("note: code=%d out=%q err=%q", code, out, errs)
	}
	code, out, _ = runCmd(t, path, "show", "1")
	if want := "1  [ ] walk dog #home\n    one\n    two\n"; code != 0 || out != want {
		t.Fatalf("show: code=%d out=%q want %q", code, out, want)
	}
	if _, out, _ = runCmd(t, path, "list"); out != "1  [ ] walk dog #home\n1 task, 0 done\n" {
		t.Fatalf("list prints notes: %q", out)
	}

	withStdin(t, "from stdin\nline 2\n\n")
	if code, _, errs := runCmd(t, path, "note", "1"); code != 0 {
		t.Fatalf("note stdin: code=%d err=%q", code, errs)
	}
	if _, out, _ = runCmd(t, path, "show", "1"); out != "1  [ ] walk dog #home\n    from stdin\n    line 2\n" {
		t.Fatalf("show after stdin: %q", out)
	}

	code, out, _ = runCmd(t, path, "note", "1", "--text", "")
	if code != 0 || out != "cleared the note of task 1\n" {
		t.Fatalf("clear: code=%d out=%q", code, out)
	}
	if _, out, _ = runCmd(t, path, "show", "1"); out != "1  [ ] walk dog #home\n" {
		t.Fatalf("show after clear: %q", out)
	}
}

func TestNoteErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "note", "1", "--text", "keep")
	before := readFile(t, path)

	for _, tt := range []struct {
		name  string
		args  []string
		stdin string
		code  int
	}{
		{"unknown ID", []string{"note", "9", "--text", "x"}, "", 1},
		{"too long", []string{"note", "1", "--text", strings.Repeat("a", todo.MaxNoteLen+1)}, "", 1},
		{"too long on stdin", []string{"note", "1"}, strings.Repeat("a", todo.MaxNoteLen+1), 1},
		{"far too long on stdin", []string{"note", "1"}, strings.Repeat("a", 3*todo.MaxNoteLen), 1},
		{"invalid UTF-8", []string{"note", "1", "--text", "a\xffb"}, "", 1},
		{"invalid UTF-8 on stdin", []string{"note", "1"}, "a\xffb", 1},
		{"missing ID", []string{"note"}, "", 2},
		{"missing ID with text", []string{"note", "--text", "x"}, "", 2},
		{"bad ID", []string{"note", "x", "--text", "y"}, "", 2},
		{"unknown flag", []string{"note", "1", "--bogus"}, "", 2},
		{"--text without value", []string{"note", "1", "--text"}, "", 2},
		{"extra argument", []string{"note", "1", "2"}, "", 2},
		{"show missing ID", []string{"show"}, "", 2},
		{"show bad ID", []string{"show", "x"}, "", 2},
		{"show unknown ID", []string{"show", "9"}, "", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			withStdin(t, tt.stdin)
			code, out, errs := runCmd(t, path, tt.args...)
			if code != tt.code || out != "" {
				t.Fatalf("code=%d out=%q err=%q, want code %d and no output", code, out, errs, tt.code)
			}
			if tt.code == 1 && (strings.Count(errs, "todo:") != 1 || strings.Count(errs, "\n") != 1) {
				t.Errorf("stderr = %q, want one line with todo: once", errs)
			}
			if tt.code == 2 && !strings.Contains(errs, "usage:") {
				t.Errorf("stderr = %q, want the usage", errs)
			}
			if got := readFile(t, path); got != before {
				t.Errorf("file changed:\n%s\nwant\n%s", got, before)
			}
		})
	}
}

func TestShowPrintsSafeNote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a\x1b[31mred")
	runCmd(t, path, "note", "1", "--text", "x\x1b[2Jy\n\u202eevil\u2066\a\rz")
	code, out, _ := runCmd(t, path, "show", "1")
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	for _, r := range out {
		if r == '\x1b' || r == '\a' || r == '\r' || r == '\u202e' || r == '\u2066' {
			t.Errorf("output has %q: %q", r, out)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n")[1:] {
		if !strings.HasPrefix(line, "    ") {
			t.Errorf("line %q is not indented", line)
		}
	}
}

func TestFind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, text := range []string{
		"Buy Milk", "walk the dog", "milk the cow", "ひらがなのメモ", "カタカナのメモ", "漢字を書く", "ＡＢＣ", "buy 牛乳 today",
	} {
		if code, _, e := runCmd(t, path, "add", text); code != 0 {
			t.Fatal(code, e)
		}
	}
	runCmd(t, path, "done", "1")
	runCmd(t, path, "prio", "3", "high")
	runCmd(t, path, "tag", "3", "farm")

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"one word", []string{"dog"}, "2  [ ] walk the dog\n"},
		{"several words are ANDed", []string{"milk", "buy"}, "1  [x] Buy Milk\n"},
		{"upper against lower", []string{"BUY", "MILK"}, "1  [x] Buy Milk\n"},
		{"lower against upper", []string{"buy", "milk"}, "1  [x] Buy Milk\n"},
		{"list order, priority and tags", []string{"milk"}, "1  [x] Buy Milk\n3 ![ ] milk the cow #farm\n"},
		{"hiragana", []string{"ひらがな"}, "4  [ ] ひらがなのメモ\n"},
		{"katakana", []string{"カタカナ"}, "5  [ ] カタカナのメモ\n"},
		{"kanji", []string{"漢字"}, "6  [ ] 漢字を書く\n"},
		{"kanji with ASCII", []string{"牛乳", "BUY"}, "8  [ ] buy 牛乳 today\n"},
		{"full-width finds full-width", []string{"ＡＢＣ"}, "7  [ ] ＡＢＣ\n"},
	}
	for _, tt := range tests {
		code, out, e := runCmd(t, path, append([]string{"find"}, tt.args...)...)
		if code != 0 || e != "" {
			t.Errorf("%s: code %d, stderr %q", tt.name, code, e)
		}
		if out != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, out, tt.want)
		}
	}

	// Full-width letters do not match half-width ones, and the reverse.
	for _, w := range []string{"ABC", "abc", "zzz"} {
		code, out, e := runCmd(t, path, "find", w)
		if code != 1 || out != "" || e != "" {
			t.Errorf("find %q: code %d, stdout %q, stderr %q; want 1 and no output", w, code, out, e)
		}
	}
	code, out, e := runCmd(t, path, "find", "milk", "dog")
	if code != 1 || out != "" || e != "" {
		t.Errorf("no match: code %d, %q, %q", code, out, e)
	}
}

func TestFindUsageAndErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "-x dash")
	for _, args := range [][]string{{"find"}, {"find", ""}, {"find", "--bogus"}, {"find", "milk", "-x"}} {
		code, out, e := runCmd(t, path, args...)
		if code != 2 || out != "" || !strings.Contains(e, "usage: todo") {
			t.Errorf("%v: code %d, stdout %q, stderr %q", args, code, out, e)
		}
	}
	if code, out, _ := runCmd(t, path, "find", "--", "-x"); code != 0 || out != "1  [ ] -x dash\n" {
		t.Errorf("find -- -x: %d %q", code, out)
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, e := runCmd(t, bad, "find", "x")
	if code != 1 || out != "" || strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1 {
		t.Errorf("broken file: code %d, stdout %q, stderr %q", code, out, e)
	}
}

func TestFindPrintsSafeText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "red \x1b[31malert")
	code, out, _ := runCmd(t, path, "find", "alert")
	if code != 0 || strings.Contains(out, "\x1b") {
		t.Errorf("code %d, out %q", code, out)
	}
}

// setClock fixes the clock of due to the given local day at noon.
func setClock(t *testing.T, y int, m time.Month, d int) {
	t.Helper()
	old := now
	now = func() time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.Local) }
	t.Cleanup(func() { now = old })
}

func TestDue(t *testing.T) {
	tests := []struct {
		name string
		y, d int
		m    time.Month
		date string
		want string
	}{
		{"iso", 2026, 12, time.March, "2027-01-31", "2027-01-31"},
		{"today", 2026, 12, time.March, "today", "2026-03-12"},
		{"month end tomorrow", 2026, 31, time.January, "tomorrow", "2026-02-01"},
		{"month end +1d", 2026, 31, time.January, "+1d", "2026-02-01"},
		{"year end +1d", 2026, 31, time.December, "+1d", "2027-01-01"},
		{"leap Feb 28 tomorrow", 2028, 28, time.February, "tomorrow", "2028-02-29"},
		{"leap Feb 28 +1d", 2028, 28, time.February, "+1d", "2028-02-29"},
		{"leap Feb 28 +2d", 2028, 28, time.February, "+2d", "2028-03-01"},
		{"non-leap Feb 28 tomorrow", 2027, 28, time.February, "tomorrow", "2027-03-01"},
		{"weekday", 2026, 2, time.December, "mon", "2026-12-07"}, // Dec 2 2026 is a Wednesday
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setClock(t, tt.y, tt.m, tt.d)
			path := filepath.Join(t.TempDir(), "todos.json")
			runCmd(t, path, "add", "a")
			code, out, errs := runCmd(t, path, "due", "1", tt.date)
			if code != 0 || errs != "" || !strings.Contains(out, tt.want) || strings.Count(out, "\n") != 1 {
				t.Fatalf("due: code=%d out=%q err=%q", code, out, errs)
			}
			l, err := todo.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := l.Tasks()[0].Due.String(); got != tt.want {
				t.Fatalf("saved %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDueClearAndShow(t *testing.T) {
	setClock(t, 2026, time.March, 12)
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "note", "1", "--text", "n")
	runCmd(t, path, "due", "1", "+3d")
	if _, out, _ := runCmd(t, path, "show", "1"); out != "1  [ ] a (due 2026-03-15)\n    n\n" {
		t.Fatalf("show: %q", out)
	}
	if _, out, _ := runCmd(t, path, "list", "--no-summary"); out != "1  [ ] a (due 2026-03-15)\n" {
		t.Fatalf("list changed: %q", out)
	}
	if code, out, errs := runCmd(t, path, "due", "1", "--clear"); code != 0 || out == "" || errs != "" {
		t.Fatalf("clear: code=%d out=%q err=%q", code, out, errs)
	}
	if _, out, _ := runCmd(t, path, "show", "1"); out != "1  [ ] a\n    n\n" {
		t.Fatalf("show after clear: %q", out)
	}
}

func TestDueErrors(t *testing.T) {
	setClock(t, 2026, time.March, 12)
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"invalid date", []string{"due", "1", "2026-02-30"}, 1},
		{"garbage date", []string{"due", "1", "soon"}, 1},
		{"unknown ID", []string{"due", "9", "today"}, 1},
		{"unknown ID clear", []string{"due", "9", "--clear"}, 1},
		{"no args", []string{"due"}, 2},
		{"missing date", []string{"due", "1"}, 2},
		{"bad ID", []string{"due", "x", "today"}, 2},
		{"date and clear", []string{"due", "1", "today", "--clear"}, 2},
		{"unknown flag", []string{"due", "1", "--soon"}, 2},
		{"extra argument", []string{"due", "1", "today", "now"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "todos.json")
			runCmd(t, path, "add", "a")
			runCmd(t, path, "due", "1", "2030-01-01")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			code, out, errs := runCmd(t, path, tt.args...)
			if code != tt.code || out != "" {
				t.Fatalf("code=%d out=%q err=%q", code, out, errs)
			}
			if tt.code == 1 && (strings.Count(errs, "todo:") != 1 || strings.Count(errs, "\n") != 1) {
				t.Fatalf("want one line with todo: once, got %q", errs)
			}
			if tt.code == 2 && !strings.Contains(errs, "usage:") {
				t.Fatalf("no usage: %q", errs)
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(before, after) {
				t.Fatalf("file changed:\n%s\n%s", before, after)
			}
		})
	}
}

// dueList adds tasks with the given due dates ("" for none) and returns the
// path of the list.
func dueList(t *testing.T, dues ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	for i, d := range dues {
		runCmd(t, path, "add", fmt.Sprintf("t%d", i+1))
		if d != "" {
			if code, _, errs := runCmd(t, path, "due", fmt.Sprint(i+1), d); code != 0 {
				t.Fatalf("due %s: %s", d, errs)
			}
		}
	}
	return path
}

func TestListDueAndOverdue(t *testing.T) {
	tests := []struct {
		name string
		y, d int
		m    time.Month
		due  string
		want string
	}{
		{"yesterday", 2026, 12, time.March, "2026-03-11", "1  [ ] t1 (due 2026-03-11 OVERDUE)\n"},
		{"today", 2026, 12, time.March, "2026-03-12", "1  [ ] t1 (due 2026-03-12)\n"},
		{"tomorrow", 2026, 12, time.March, "2026-03-13", "1  [ ] t1 (due 2026-03-13)\n"},
		{"month end", 2026, 1, time.February, "2026-01-31", "1  [ ] t1 (due 2026-01-31 OVERDUE)\n"},
		{"month end today", 2026, 28, time.February, "2026-02-28", "1  [ ] t1 (due 2026-02-28)\n"},
		{"year end", 2027, 1, time.January, "2026-12-31", "1  [ ] t1 (due 2026-12-31 OVERDUE)\n"},
		{"year end today", 2026, 31, time.December, "2026-12-31", "1  [ ] t1 (due 2026-12-31)\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setClock(t, tt.y, tt.m, tt.d)
			path := dueList(t, tt.due)
			_, out, _ := runCmd(t, path, "list", "--no-summary")
			if out != tt.want {
				t.Fatalf("list: got %q, want %q", out, tt.want)
			}
			_, out, _ = runCmd(t, path, "list", "--overdue")
			if want := map[bool]string{true: tt.want + "1 task, 0 done\n", false: ""}[strings.Contains(tt.want, "OVERDUE")]; out != want {
				t.Fatalf("--overdue: got %q, want %q", out, want)
			}
		})
	}
}

func TestListDoneNeverOverdue(t *testing.T) {
	setClock(t, 2026, time.March, 12)
	path := dueList(t, "2026-03-01", "2026-03-01")
	runCmd(t, path, "done", "2")
	want := "1  [ ] t1 (due 2026-03-01 OVERDUE)\n2  [x] t2 (due 2026-03-01)\n2 tasks, 1 done\n"
	if _, out, _ := runCmd(t, path, "list"); out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if _, out, _ := runCmd(t, path, "list", "--overdue"); out != "1  [ ] t1 (due 2026-03-01 OVERDUE)\n1 task, 0 done\n" {
		t.Fatalf("--overdue: %q", out)
	}
	if _, out, _ := runCmd(t, path, "list", "--overdue", "--done"); out != "" {
		t.Fatalf("--overdue --done: %q", out)
	}
}

func TestListDueBefore(t *testing.T) {
	setClock(t, 2026, time.December, 30)
	path := dueList(t, "2026-12-30", "2026-12-31", "2027-01-01", "", "2026-12-01")
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"--due-before", "2026-12-31"}, "1  [ ] t1 (due 2026-12-30)\n5  [ ] t5 (due 2026-12-01 OVERDUE)\n2 tasks, 0 done\n"},
		{[]string{"--due-before=tomorrow"}, "1  [ ] t1 (due 2026-12-30)\n5  [ ] t5 (due 2026-12-01 OVERDUE)\n2 tasks, 0 done\n"},
		{[]string{"--due-before", "+2d"}, "1  [ ] t1 (due 2026-12-30)\n2  [ ] t2 (due 2026-12-31)\n5  [ ] t5 (due 2026-12-01 OVERDUE)\n3 tasks, 0 done\n"},
		{[]string{"--due-before", "2027-01-02", "--overdue"}, "5  [ ] t5 (due 2026-12-01 OVERDUE)\n1 task, 0 done\n"},
		{[]string{"--due-before", "2027-01-02", "--done"}, ""},
		{[]string{"--due-before", "2026-12-01"}, ""},
	}
	for _, tt := range tests {
		code, out, errs := runCmd(t, path, append([]string{"list"}, tt.args...)...)
		if code != 0 || errs != "" || out != tt.want {
			t.Errorf("%v: code=%d out=%q err=%q, want %q", tt.args, code, out, errs, tt.want)
		}
	}
	runCmd(t, path, "tag", "2", "x")
	runCmd(t, path, "prio", "2", "high")
	_, out, _ := runCmd(t, path, "list", "--due-before", "2027-01-01", "--tag", "x", "--prio", "high", "--open")
	if out != "2 ![ ] t2 (due 2026-12-31) #x\n" {
		t.Fatalf("combined: %q", out)
	}
}

func TestListDueErrors(t *testing.T) {
	setClock(t, 2026, time.March, 12)
	path := dueList(t, "2026-03-01")
	for _, tt := range []struct {
		args []string
		code int
	}{
		{[]string{"list", "--due-before", "2026-02-30"}, 1},
		{[]string{"list", "--due-before=soon"}, 1},
		{[]string{"list", "--due-before"}, 2},
	} {
		code, out, errs := runCmd(t, path, tt.args...)
		if code != tt.code || out != "" {
			t.Fatalf("%v: code=%d out=%q err=%q", tt.args, code, out, errs)
		}
		if tt.code == 1 && (strings.Count(errs, "todo:") != 1 || strings.Count(errs, "\n") != 1) {
			t.Fatalf("%v: want one line, got %q", tt.args, errs)
		}
		if tt.code == 2 && !strings.Contains(errs, "usage:") {
			t.Fatalf("%v: no usage: %q", tt.args, errs)
		}
	}
}

func TestStats(t *testing.T) {
	setClock(t, 2026, time.March, 12)
	t.Setenv("COLUMNS", "")
	path := filepath.Join(t.TempDir(), "todos.json")

	code, out, errs := runCmd(t, path, "stats")
	if want := "total    0\ndone     0\nopen     0\noverdue  0\n"; code != 0 || out != want || errs != "" {
		t.Fatalf("empty: code=%d out=%q err=%q", code, out, errs)
	}
	code, out, _ = runCmd(t, path, "stats", "--json")
	if want := `{"total":0,"done":0,"open":0,"overdue":0,"tags":[]}` + "\n"; code != 0 || out != want {
		t.Fatalf("empty json: code=%d out=%q", code, out)
	}

	for _, a := range [][]string{
		{"add", "a"}, {"add", "b"}, {"add", "c"}, {"add", "d"},
		{"due", "1", "2026-03-11"}, {"due", "2", "2026-03-12"}, {"due", "3", "2026-01-01"},
		{"done", "3"}, {"tag", "1", "home", "x"}, {"tag", "2", "home"},
	} {
		if code, _, errs := runCmd(t, path, a...); code != 0 {
			t.Fatalf("%v: %d %q", a, code, errs)
		}
	}
	code, out, errs = runCmd(t, path, "stats")
	b := func(n int) string { return strings.Repeat("█", n) }
	want := "total    4\ndone     1 " + b(17) + "\nopen     3 " + b(51) + "\noverdue  1 " + b(17) +
		"\n#home    2 " + b(34) + "\n#x       1 " + b(17) + "\n"
	if code != 0 || out != want || errs != "" {
		t.Fatalf("stats: code=%d out=%q err=%q", code, out, errs)
	}
	t.Setenv("COLUMNS", "40")
	want40 := "total    4\ndone     1 " + b(7) + "\nopen     3 " + b(21) + "\noverdue  1 " + b(7) +
		"\n#home    2 " + b(14) + "\n#x       1 " + b(7) + "\n"
	for _, args := range [][]string{{"stats"}, {"stats", "--width", "40"}, {"stats", "--width=40"}} {
		if code, out, _ = runCmd(t, path, args...); code != 0 || out != want40 {
			t.Fatalf("%v: code=%d out=%q", args, code, out)
		}
	}
	if _, out, _ = runCmd(t, path, "stats", "--width", "80"); out != want {
		t.Fatalf("--width 80 over COLUMNS=40: %q", out)
	}
	for _, c := range []string{"x", "1001", "9223372036854775807"} {
		t.Setenv("COLUMNS", c)
		if _, out, _ = runCmd(t, path, "stats"); out != want {
			t.Fatalf("COLUMNS=%s: %q", c, out)
		}
	}
	for _, w := range []string{"20", "25", "33", "40", "80", "200"} {
		_, out, _ = runCmd(t, path, "stats", "--width", w)
		n, _ := strconv.Atoi(w)
		for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
			if got := ansi.StringWidth(l); got > n {
				t.Errorf("width %d: line %q is %d cells", n, l, got)
			}
		}
	}

	code, out, _ = runCmd(t, path, "stats", "--json")
	var got struct {
		Total, Done, Open, Overdue int
		Tags                       []struct {
			Tag   string
			Count int
		}
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || !strings.HasSuffix(out, "}\n") {
		t.Fatalf("json: code=%d out=%q err=%v", code, out, err)
	}
	if got.Total != 4 || got.Done != 1 || got.Open != 3 || got.Overdue != 1 || len(got.Tags) != 2 ||
		got.Tags[0].Tag != "home" || got.Tags[0].Count != 2 || got.Tags[1].Tag != "x" || got.Tags[1].Count != 1 {
		t.Fatalf("json: %+v", got)
	}
}

func TestStatsErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, args := range [][]string{{"stats", "x"}, {"stats", "--bad"}, {"stats", "--json", "x"},
		{"stats", "--width", "5"}, {"stats", "--width", "x"}, {"stats", "--width"}, {"stats", "--width=19"}, {"stats", "--width", "1001"}, {"stats", "--width", "9223372036854775807"}, {"stats", "--width="}} {
		code, out, errs := runCmd(t, path, args...)
		if code != 2 || out != "" || !strings.Contains(errs, "usage:") {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
	}
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCmd(t, path, "stats")
	if code != 1 || out != "" || !strings.HasPrefix(errs, "todo: ") || strings.Count(errs, "\n") != 1 {
		t.Errorf("broken: code=%d out=%q err=%q", code, out, errs)
	}
}

func TestTextTooLong(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	atLimit := strings.Repeat("あ", todo.MaxTextLen)
	if code, _, errs := runCmd(t, path, "add", atLimit); code != 0 {
		t.Fatalf("add at the limit: code=%d err=%q", code, errs)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", atLimit + "a"}, {"edit", "1", atLimit + "a"}} {
		code, out, errs := runCmd(t, path, args...)
		want := "todo: text is 201 characters, at most 200: text too long\n"
		if code != 1 || out != "" || errs != want {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
		after, _ := os.ReadFile(path)
		if !bytes.Equal(before, after) {
			t.Fatalf("%v changed the file", args)
		}
	}
	if code, _, errs := runCmd(t, path, "edit", "1", atLimit); code != 0 {
		t.Fatalf("edit at the limit: code=%d err=%q", code, errs)
	}
}

func TestStatsBars(t *testing.T) {
	setClock(t, 2026, time.March, 12)
	t.Setenv("COLUMNS", "")
	path := filepath.Join(t.TempDir(), "todos.json")
	for i := 0; i < 30; i++ {
		runCmd(t, path, "add", "t")
	}
	runCmd(t, path, "done", "1")
	// width 20: label 7 + 2 + count 2 + 1 leaves 8 cells; 1 of 30 rounds up to 1.
	_, out, _ := runCmd(t, path, "stats", "--width", "20")
	want := "total    30\ndone      1 █\nopen     29 ███████\noverdue   0\n"
	if out != want {
		t.Fatalf("got %q want %q", out, want)
	}
}

func TestHelpUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"help"}, &out, &errb, "x"); code != 0 || out.String() != usage || errb.Len() != 0 {
		t.Errorf("help: code %d, out %q, err %q", code, out.String(), errb.String())
	}
}

func TestHelpEveryCommand(t *testing.T) {
	for _, c := range commands {
		if c.hidden {
			continue
		}
		var out, errb bytes.Buffer
		if code := run([]string{"help", c.name}, &out, &errb, "x"); code != 0 || errb.Len() != 0 {
			t.Errorf("help %s: code %d, err %q", c.name, code, errb.String())
		}
		want := []string{"usage: todo " + c.synopsis + "\n"}
		want = append(want, c.desc...)
		want = append(want, c.flags...)
		for _, w := range want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("help %s: %q lacks %q", c.name, out.String(), w)
			}
		}
	}
}

func TestHelpErrors(t *testing.T) {
	for _, args := range [][]string{{"help", "nosuch"}, {"help", "__ids"}, {"help", "add", "list"}} {
		want := 1 // an unknown command exits like the dispatcher
		if len(args) > 2 {
			want = 2
		}
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb, "x"); code != want || out.Len() != 0 || strings.Count(errb.String(), "\n") != 1 || !strings.HasPrefix(errb.String(), "todo: ") {
			t.Errorf("%v: code %d, out %q, err %q", args, code, out.String(), errb.String())
		}
	}
}
