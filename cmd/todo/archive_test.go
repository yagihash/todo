package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archiveSetup(t *testing.T, texts []string, done ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, x := range texts {
		if code, _, errs := runCmd(t, path, "add", x); code != 0 {
			t.Fatalf("add: %d %q", code, errs)
		}
	}
	for _, id := range done {
		if code, _, errs := runCmd(t, path, "done", id); code != 0 {
			t.Fatalf("done: %d %q", code, errs)
		}
	}
	return path
}

func TestArchiveCounts(t *testing.T) {
	tests := []struct {
		name  string
		texts []string
		done  []string
		want  string
		left  string
	}{
		{"none", []string{"a", "b"}, nil, "archived 0 tasks\n", "1  [ ] a\n2  [ ] b\n2 tasks, 0 done\n"},
		{"one", []string{"a", "b"}, []string{"2"}, "archived 1 task\n", "1  [ ] a\n1 task, 0 done\n"},
		{"three", []string{"a", "b", "c", "d"}, []string{"1", "2", "4"}, "archived 3 tasks\n", "3  [ ] c\n1 task, 0 done\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := archiveSetup(t, tt.texts, tt.done...)
			code, out, errs := runCmd(t, path, "archive")
			if code != 0 || out != tt.want || errs != "" {
				t.Fatalf("archive: code=%d out=%q err=%q", code, out, errs)
			}
			if code, out, _ := runCmd(t, path, "list"); code != 0 || out != tt.left {
				t.Fatalf("list: code=%d out=%q want %q", code, out, tt.left)
			}
		})
	}
}

func TestArchiveNoneLeavesFile(t *testing.T) {
	path := archiveSetup(t, []string{"a"})
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	runCmd(t, path, "archive")
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("file changed: %q -> %q (%v)", before, after, err)
	}
}

func TestArchiveFileContents(t *testing.T) {
	path := archiveSetup(t, []string{"a", "b"}, "1")
	runCmd(t, path, "archive")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, `"archived"`) || strings.Count(s, `"text"`) != 2 {
		t.Fatalf("file: %s", s)
	}
}

func TestArchiveUsage(t *testing.T) {
	path := archiveSetup(t, []string{"a"}, "1")
	code, out, errs := runCmd(t, path, "archive", "1")
	if code != 2 || out != "" || !strings.HasPrefix(errs, "todo: archive: unexpected argument") || !strings.Contains(errs, "usage:") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if _, out, _ := runCmd(t, path, "list"); out != "1  [x] a\n1 task, 1 done\n" {
		t.Fatalf("list changed: %q", out)
	}
}

func TestListArchived(t *testing.T) {
	path := archiveSetup(t, []string{"a", "b", "c"}, "1", "3")
	runCmd(t, path, "tag", "3", "home")
	runCmd(t, path, "prio", "1", "high")
	runCmd(t, path, "due", "1", "2030-01-02")
	runCmd(t, path, "archive")
	runCmd(t, path, "add", "d")

	code, out, errs := runCmd(t, path, "list", "--archived")
	want := "1 ![x] a (due 2030-01-02)\n3  [x] c #home\n2 tasks, 2 done\n"
	if code != 0 || out != want || errs != "" {
		t.Fatalf("code=%d out=%q err=%q want %q", code, out, errs, want)
	}
	if _, out, _ := runCmd(t, path, "list", "--archived", "--no-summary"); out != "1 ![x] a (due 2030-01-02)\n3  [x] c #home\n" {
		t.Fatalf("no-summary: %q", out)
	}
	if _, out, _ := runCmd(t, path, "list", "--archived", "--tag", "home"); out != "3  [x] c #home\n1 task, 1 done\n" {
		t.Fatalf("tag: %q", out)
	}
	if _, out, _ := runCmd(t, path, "list", "--archived", "--prio", "high"); out != "1 ![x] a (due 2030-01-02)\n1 task, 1 done\n" {
		t.Fatalf("prio: %q", out)
	}
	if _, out, _ := runCmd(t, path, "list"); out != "2  [ ] b\n4  [ ] d\n2 tasks, 0 done\n" {
		t.Fatalf("plain list: %q", out)
	}
}

func TestListArchivedEmpty(t *testing.T) {
	path := archiveSetup(t, []string{"a"})
	for _, args := range [][]string{{"list", "--archived"}, {"list", "--archived", "--no-summary"}} {
		if code, out, e := runCmd(t, path, args...); code != 0 || out != "" || e != "" {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, e)
		}
	}
}

func TestListArchivedUsage(t *testing.T) {
	path := archiveSetup(t, []string{"a"}, "1")
	for _, f := range [][]string{{"--open"}, {"--done"}, {"--overdue"}, {"--due-before", "tomorrow"}, {"--due-before=tomorrow"}} {
		code, out, errs := runCmd(t, path, append([]string{"list", "--archived"}, f...)...)
		if code != 2 || out != "" || strings.Count(errs, "todo:") != 1 || !strings.Contains(errs, "usage:") {
			t.Errorf("%v: code=%d out=%q err=%q", f, code, out, errs)
		}
	}
}

func TestArchivedIDsAreGone(t *testing.T) {
	path := archiveSetup(t, []string{"a", "b"}, "1")
	runCmd(t, path, "archive")
	for _, args := range [][]string{{"done", "1"}, {"edit", "1", "x"}, {"remove", "1"}} {
		code, out, errs := runCmd(t, path, args...)
		if code != 1 || out != "" || strings.Count(errs, "todo:") != 1 || strings.Count(errs, "\n") != 1 {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
	}
	if _, out, _ := runCmd(t, path, "list", "--archived"); out != "1  [x] a\n1 task, 1 done\n" {
		t.Fatalf("archive changed: %q", out)
	}
}
