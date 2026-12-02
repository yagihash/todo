package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRepeatSetAndOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "water plants")
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"daily"}, "1  [ ] water plants [daily]\n"},
		{[]string{"every", "3d"}, "1  [ ] water plants [every 3d]\n"},
		{[]string{"every 10d"}, "1  [ ] water plants [every 10d]\n"},
		{[]string{"monthly"}, "1  [ ] water plants [monthly]\n"},
	} {
		code, out, errs := runCmd(t, path, append([]string{"repeat", "1"}, tt.args...)...)
		if code != 0 || out != tt.want || errs != "" {
			t.Errorf("%v: code=%d out=%q err=%q", tt.args, code, out, errs)
		}
	}
	code, out, _ := runCmd(t, path, "list")
	if want := "1  [ ] water plants [monthly]\n1 task, 0 done\n"; code != 0 || out != want {
		t.Errorf("list: code=%d out=%q", code, out)
	}
	code, out, _ = runCmd(t, path, "show", "1")
	if want := "1  [ ] water plants [monthly]\n"; code != 0 || out != want {
		t.Errorf("show: code=%d out=%q", code, out)
	}
	code, out, _ = runCmd(t, path, "repeat", "1", "--off")
	if code != 0 || out != "1  [ ] water plants\n" {
		t.Errorf("off: code=%d out=%q", code, out)
	}
	_, out, _ = runCmd(t, path, "list")
	if strings.Contains(out, "[monthly]") {
		t.Errorf("list after off: %q", out)
	}
}

func TestRepeatUsageErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	before, _ := os.ReadFile(path)
	for _, args := range [][]string{
		{"repeat"},
		{"repeat", "1"},
		{"repeat", "x", "daily"},
		{"repeat", "1", "--bogus"},
		{"repeat", "1", "daily", "--off"},
	} {
		code, out, errs := runCmd(t, path, args...)
		if code != 2 || out != "" || !strings.Contains(errs, "usage:") {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Error("file changed")
	}
}

func TestRepeatErrorsLeaveFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	before, _ := os.ReadFile(path)
	for _, args := range [][]string{
		{"repeat", "1", "hourly"},
		{"repeat", "1", "every", "0d"},
		{"repeat", "1", "every", "366d"},
		{"repeat", "1", "daily", "extra"},
		{"repeat", "9", "daily"},
		{"repeat", "9", "--off"},
	} {
		code, out, errs := runCmd(t, path, args...)
		if code != 1 || out != "" || strings.Count(errs, "todo:") != 1 || strings.Count(errs, "\n") != 1 {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
		after, _ := os.ReadFile(path)
		if string(before) != string(after) {
			t.Errorf("%v: file changed", args)
		}
	}
}

func TestRepeatMarkIsSafe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "repeat", "1", "weekly")
	b, _ := os.ReadFile(path)
	// A hand-edited rule with a control character is rejected by Load, so the
	// mark can only hold a valid rule; check that list still prints it plainly.
	_, out, _ := runCmd(t, path, "list", "--no-summary")
	if out != "1  [ ] a [weekly]\n" {
		t.Errorf("out=%q file=%s", out, b)
	}
}

func TestDoneRepeatingPrintsNext(t *testing.T) {
	setClock(t, 2026, time.January, 31)
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "rent")
	runCmd(t, path, "tag", "1", "home")
	runCmd(t, path, "due", "1", "2026-01-31")
	runCmd(t, path, "repeat", "1", "monthly")
	code, out, _ := runCmd(t, path, "done", "1")
	want := "1  [x] rent\nnext: 2  [ ] rent (due 2026-02-28) #home [monthly]\n"
	if code != 0 || out != want {
		t.Fatalf("code=%d out=%q want %q", code, out, want)
	}
	// Done again: nothing is added and nothing more is printed.
	code, out, _ = runCmd(t, path, "done", "1")
	if code != 0 || out != "1  [x] rent\n" {
		t.Errorf("again: code=%d out=%q", code, out)
	}
	// A task with a due date and a day rule.
	runCmd(t, path, "add", "stretch")
	runCmd(t, path, "due", "3", "2026-03-01")
	runCmd(t, path, "repeat", "3", "every", "3d")
	code, out, _ = runCmd(t, path, "done", "3")
	want = "3  [x] stretch\nnext: 4  [ ] stretch (due 2026-03-04) [every 3d]\n"
	if code != 0 || out != want {
		t.Errorf("code=%d out=%q want %q", code, out, want)
	}
}
