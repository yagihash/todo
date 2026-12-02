package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	loc := time.FixedZone("test", 0)
	oldLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = oldLocal })

	// A missing save file.
	fakeNow(t, time.Date(2026, 1, 2, 15, 4, 5, 0, loc))
	code, out, e := runCmd(t, path, "backup")
	if code != 1 || out != "" || strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1 {
		t.Fatalf("missing: %d %q %q", code, out, e)
	}

	runCmd(t, path, "add", "one")
	want := path + ".20260102-150405.bak"
	code, out, e = runCmd(t, path, "backup")
	if code != 0 || out != want+"\n" || e != "" {
		t.Fatalf("backup: %d %q %q", code, out, e)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatal(err)
	}

	// The same second.
	code, out, e = runCmd(t, path, "backup")
	if code != 1 || out != "" || strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1 {
		t.Fatalf("same second: %d %q %q", code, out, e)
	}

	// A later one; the list is newest first.
	fakeNow(t, time.Date(2026, 1, 3, 1, 2, 3, 0, loc))
	if code, _, e := runCmd(t, path, "backup"); code != 0 {
		t.Fatal(e)
	}
	code, out, e = runCmd(t, path, "backup", "--list")
	wantList := "2026-01-03 01:02:03  " + path + ".20260103-010203.bak\n" +
		"2026-01-02 15:04:05  " + want + "\n"
	if code != 0 || out != wantList || e != "" {
		t.Fatalf("list: %d %q %q, want %q", code, out, e, wantList)
	}

	// No backups: no lines.
	other := filepath.Join(t.TempDir(), "todos.json")
	if code, out, e := runCmd(t, other, "backup", "--list"); code != 0 || out != "" || e != "" {
		t.Fatalf("empty list: %d %q %q", code, out, e)
	}

	// Usage errors.
	for _, args := range [][]string{{"backup", "x"}, {"backup", "--list", "x"}, {"backup", "--bogus"}} {
		if code, out, _ := runCmd(t, path, args...); code != 2 || out != "" {
			t.Errorf("%v: %d %q, want 2", args, code, out)
		}
	}
}

func TestRestoreBackupCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	fakeNow(t, time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local))
	runCmd(t, path, "add", "one")
	_, bak, _ := runCmd(t, path, "backup")
	bak = strings.TrimSpace(bak)
	runCmd(t, path, "add", "two")

	code, out, e := runCmd(t, path, "restore-backup", bak)
	if code != 0 || out != "" || e != "" {
		t.Fatalf("restore: %d %q %q", code, out, e)
	}
	if code, out, _ := runCmd(t, path, "list", "--no-summary"); code != 0 || out != "1  [ ] one\n" {
		t.Fatalf("after restore: %d %q", code, out)
	}

	// A missing and an invalid file leave the list alone.
	bad := filepath.Join(t.TempDir(), "bad.bak")
	if err := os.WriteFile(bad, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{filepath.Join(t.TempDir(), "none.bak"), bad} {
		code, out, e := runCmd(t, path, "restore-backup", f)
		if code != 1 || out != "" || strings.Count(e, "todo:") != 1 || strings.Count(e, "\n") != 1 {
			t.Errorf("%s: %d %q %q", f, code, out, e)
		}
	}
	if _, out, _ := runCmd(t, path, "list", "--no-summary"); out != "1  [ ] one\n" {
		t.Fatalf("list changed: %q", out)
	}

	for _, args := range [][]string{{"restore-backup"}, {"restore-backup", bak, "x"}} {
		if code, out, _ := runCmd(t, path, args...); code != 2 || out != "" {
			t.Errorf("%v: %d %q, want 2", args, code, out)
		}
	}
}
