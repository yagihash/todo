package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsageErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	for _, args := range [][]string{
		{"__ids", "bogus"},
		{"__ids", "trash", "x"},
		{"__ids", "-x"},
		{"list", "--archived", "--open", "--done"},
		{"list", "-x"},
		{"due", "1", "-c"},
		{"due", "1", "-c", "tomorrow"},
		{"restore-backup", "--help"},
		{"restore-backup", "-x"},
		{"restore-backup", "f", "-x"},
		{"archive", "-x"},
		{"trash", "-x"},
		{"purge", "-x"},
		{"prio"},
		{"prio", "x", "high"},
		{"stats", "-x"},
	} {
		code, out, errs := runCmd(t, path, args...)
		if code != 2 || out != "" || !strings.HasPrefix(errs, "todo: ") || !strings.HasSuffix(errs, usage) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
}

func TestIDsArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	if code, out, errs := runCmd(t, path, "__ids", "trash"); code != 0 || out != "" || errs != "" {
		t.Errorf("__ids trash: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if code, out, _ := runCmd(t, path, "__ids"); code != 0 || out != "1\ta\n" {
		t.Errorf("__ids: exit %d, stdout %q", code, out)
	}
}

func TestListArchivedConflictFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	code, _, errs := runCmd(t, path, "list", "--archived", "--open", "--done")
	if code != 2 || !strings.Contains(errs, "--archived cannot be used with") {
		t.Errorf("exit %d, stderr %q", code, errs)
	}
}

func TestShowDueBeforeTags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a")
	runCmd(t, path, "tag", "1", "home")
	runCmd(t, path, "due", "1", "2030-01-02")
	_, list, _ := runCmd(t, path, "list", "--no-summary")
	_, show, _ := runCmd(t, path, "show", "1")
	if want := "1  [ ] a (due 2030-01-02) #home\n"; show != want || list != want {
		t.Errorf("show %q, list %q, want %q", show, list, want)
	}
}

func TestHelpAndVersionSkipPath(t *testing.T) {
	failing := func() (string, error) { return "", errors.New("no path") }
	for _, args := range [][]string{{"version"}, {"help"}, {"help", "list"}} {
		var out, errb bytes.Buffer
		if code := start(args, &out, &errb, failing); code != 0 || out.Len() == 0 || errb.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), errb.String())
		}
	}
	var out, errb bytes.Buffer
	if code := start([]string{"list"}, &out, &errb, failing); code != 1 {
		t.Errorf("list: exit %d", code)
	}
}
