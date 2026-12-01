package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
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
	if want := "1  [x] buy milk\n2  [ ] walk dog\n"; code != 0 || out != want {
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
	// A directory in place of the file's parent makes Load/Save fail.
	bad := filepath.Join(path, "sub.json")
	if code, _, errs := runCmd(t, bad, "list"); code != 1 || errs == "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}
