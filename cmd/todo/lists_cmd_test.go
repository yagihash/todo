package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yagihash/todo/internal/todo"
)

// snapshot returns the names and contents of all files under dir.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() && !strings.HasSuffix(p, ".lock") {
			b, _ := os.ReadFile(p)
			m[p] = string(b)
		}
		return nil
	})
	return m
}

func TestListsOutput(t *testing.T) {
	dir := t.TempDir()
	for _, a := range [][]string{
		{"add", "a"}, {"add", "b"}, {"done", "1"},
		{"--list", "work", "add", "x"},
		{"--list", "home", "add", "y"}, {"--list", "home", "done", "1"},
		{"--list", "home", "add", "z"},
	} {
		if code, _, e := startIn(t, dir, "", a...); code != 0 {
			t.Fatalf("%v: %d %s", a, code, e)
		}
	}
	want := "* default  1 open  1 done\n  home     1 open  1 done\n  work     1 open  0 done\n"
	if code, out, e := startIn(t, dir, "", "lists"); code != 0 || out != want || e != "" {
		t.Errorf("%d %q %q", code, out, e)
	}
	want = "  default  1 open  1 done\n* home     1 open  1 done\n  work     1 open  0 done\n"
	if code, out, _ := startIn(t, dir, "", "--list", "home", "lists"); code != 0 || out != want {
		t.Errorf("--list home: %d %q", code, out)
	}
	if _, out, _ := startIn(t, dir, "work", "lists"); !strings.Contains(out, "* work ") {
		t.Errorf("TODO_LIST: %q", out)
	}
	if code, _, e := startIn(t, dir, "Bad Name", "lists"); code != 1 || !strings.HasPrefix(e, "todo: ") {
		t.Errorf("bad selected: %d %q", code, e)
	}
}

func TestListsNewRenameDelete(t *testing.T) {
	dir := t.TempDir()
	if code, out, e := startIn(t, dir, "", "lists", "new", "work"); code != 0 || out != "" || e != "" {
		t.Fatalf("new: %d %q %q", code, out, e)
	}
	if count(t, filepath.Join(dir, "lists", "work.json")) != 0 {
		t.Error("new list is not empty")
	}
	startIn(t, dir, "", "--list", "work", "add", "x")
	if code, _, _ := startIn(t, dir, "", "lists", "rename", "work", "job"); code != 0 {
		t.Fatalf("rename: %d", code)
	}
	if count(t, filepath.Join(dir, "lists", "job.json")) != 1 {
		t.Error("renamed list lost its task")
	}
	if code, _, e := startIn(t, dir, "", "lists", "delete", "job"); code != 1 || strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1 {
		t.Errorf("delete with tasks: %d %q", code, e)
	}
	if code, _, _ := startIn(t, dir, "", "lists", "delete", "job", "--force"); code != 0 {
		t.Errorf("delete --force: %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "lists", "job.json")); err == nil {
		t.Error("job still exists")
	}
	startIn(t, dir, "", "lists", "new", "empty")
	if code, _, _ := startIn(t, dir, "", "lists", "delete", "empty"); code != 0 {
		t.Errorf("delete empty: %d", code)
	}
}

func TestListsFailuresLeaveFiles(t *testing.T) {
	dir := t.TempDir()
	startIn(t, dir, "", "add", "d")
	startIn(t, dir, "", "--list", "work", "add", "w")
	startIn(t, dir, "", "lists", "new", "empty")
	before := snapshot(t, dir)
	for _, tt := range []struct {
		code int
		args []string
	}{
		{1, []string{"lists", "new", "work"}},
		{1, []string{"lists", "new", "default"}},
		{1, []string{"lists", "new", "Bad Name"}},
		{1, []string{"lists", "rename", "default", "x"}},
		{1, []string{"lists", "rename", "work", "default"}},
		{1, []string{"lists", "rename", "work", "empty"}},
		{1, []string{"lists", "rename", "nope", "x"}},
		{1, []string{"lists", "rename", "work", "Bad"}},
		{1, []string{"lists", "delete", "default"}},
		{1, []string{"lists", "delete", "default", "--force"}},
		{1, []string{"lists", "delete", "work"}},
		{1, []string{"lists", "delete", "nope"}},
		{2, []string{"lists", "new"}},
		{2, []string{"lists", "new", "a", "b"}},
		{2, []string{"lists", "rename", "work"}},
		{2, []string{"lists", "rename", "a", "b", "c"}},
		{2, []string{"lists", "delete"}},
		{2, []string{"lists", "delete", "a", "b"}},
		{2, []string{"lists", "bogus"}},
		{2, []string{"lists", "--bogus"}},
		{2, []string{"lists", "--force"}},
		{2, []string{"lists", "new", "x", "--force"}},
		{2, []string{"lists", "extra"}},
	} {
		code, out, e := startIn(t, dir, "", tt.args...)
		if code != tt.code || out != "" || !strings.HasPrefix(e, "todo: ") {
			t.Errorf("%v: %d %q %q", tt.args, code, out, e)
		}
		if tt.code == 1 && (strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1) {
			t.Errorf("%v: not one line: %q", tt.args, e)
		}
	}
	after := snapshot(t, dir)
	if len(before) != len(after) {
		t.Errorf("files changed: %v -> %v", before, after)
	}
	for p, c := range before {
		if after[p] != c {
			t.Errorf("%s changed", p)
		}
	}
}

func TestListsDeleteKeepsListWithOnlyArchive(t *testing.T) {
	dir := t.TempDir()
	def := filepath.Join(dir, "todos.json")
	p, _ := todo.ListPath(def, "old")
	if err := todo.Update(p, func(l *todo.List) error {
		l.Add("a")
		l.Done(1)
		l.Archive()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := startIn(t, dir, "", "lists", "delete", "old"); code != 1 {
		t.Errorf("delete list with archive: %d", code)
	}
}
