package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeNow replaces the clock of main.go for the test.
func fakeNow(t *testing.T, at time.Time) {
	t.Helper()
	old := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = old })
}

func trashSetup(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, x := range []string{"one", "two", "three"} {
		if code, _, e := runCmd(t, path, "add", x); code != 0 {
			t.Fatalf("add: %q", e)
		}
	}
	return path
}

// setRemovedAt rewrites the removal times in the file, so that the test does
// not depend on when remove ran. The times stay well inside the 30 days.
func setRemovedAt(t *testing.T, path string, at map[int]time.Time) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f map[string]json.RawMessage
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	var trash []map[string]any
	if err := json.Unmarshal(f["trash"], &trash); err != nil {
		t.Fatal(err)
	}
	for _, e := range trash {
		e["removed_at"] = at[int(e["id"].(float64))].Format(time.RFC3339)
	}
	if f["trash"], err = json.Marshal(trash); err != nil {
		t.Fatal(err)
	}
	if data, err = json.Marshal(f); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTrashOutput(t *testing.T) {
	path := trashSetup(t)
	for i := 0; i < 7; i++ {
		runCmd(t, path, "add", "x")
	}
	runCmd(t, path, "remove", "10")
	runCmd(t, path, "remove", "2")
	loc := time.FixedZone("test", 9*3600)
	fakeNow(t, time.Date(2026, 1, 1, 0, 0, 0, 0, loc))
	// 23:30 UTC is already the next day at UTC+9.
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-48 * time.Hour)
	first := day.Add(23*time.Hour + 30*time.Minute)
	setRemovedAt(t, path, map[int]time.Time{2: first, 10: first.Add(2 * time.Hour)})
	d1, d2 := first.In(loc).Format("2006-01-02"), first.Add(2*time.Hour).In(loc).Format("2006-01-02")
	code, out, e := runCmd(t, path, "trash")
	if want := " 2  " + d1 + "  two\n10  " + d2 + "  x\n"; code != 0 || out != want || e != "" {
		t.Fatalf("trash: %d %q %q, want %q", code, out, e, want)
	}
	if d1 == first.Format("2006-01-02") {
		t.Fatalf("the test does not tell local time from UTC: %s", d1)
	}
}

func TestTrashEmpty(t *testing.T) {
	path := trashSetup(t)
	if code, out, e := runCmd(t, path, "trash"); code != 0 || out != "" || e != "" {
		t.Fatalf("trash: %d %q %q", code, out, e)
	}
}

func TestTrashSafeText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	runCmd(t, path, "add", "a\x1b[31mb")
	runCmd(t, path, "remove", "1")
	_, out, _ := runCmd(t, path, "trash")
	for _, r := range out {
		if r == 0x1b {
			t.Fatalf("escape in %q", out)
		}
	}
}

func TestRestoreRoundTrip(t *testing.T) {
	path := trashSetup(t)
	runCmd(t, path, "remove", "2")
	code, out, e := runCmd(t, path, "restore", "2")
	if code != 0 || out != "2  [ ] two\n" || e != "" {
		t.Fatalf("restore: %d %q %q", code, out, e)
	}
	if _, out, _ := runCmd(t, path, "list"); out != "1  [ ] one\n3  [ ] three\n2  [ ] two\n3 tasks, 0 done\n" {
		t.Fatalf("list: %q", out)
	}
	if _, out, _ := runCmd(t, path, "trash"); out != "" {
		t.Fatalf("trash: %q", out)
	}
}

func TestRestoreErrors(t *testing.T) {
	path := trashSetup(t)
	for _, tt := range []struct {
		args []string
		code int
	}{
		{[]string{"restore", "9"}, 1},
		{[]string{"restore", "1"}, 1}, // in the list, not in the trash
		{[]string{"restore"}, 2},
		{[]string{"restore", "x"}, 2},
		{[]string{"restore", "1", "2"}, 2},
		{[]string{"trash", "x"}, 2},
		{[]string{"purge", "x"}, 2},
	} {
		code, out, e := runCmd(t, path, tt.args...)
		if code != tt.code || out != "" || e == "" {
			t.Errorf("%v: %d %q %q", tt.args, code, out, e)
		}
		if tt.code == 1 && (len(e) > 0 && e[len(e)-1] != '\n' || countLines(e) != 1) {
			t.Errorf("%v: want a one-line error, got %q", tt.args, e)
		}
	}
}

func countLines(s string) int {
	n := 0
	for _, r := range s {
		if r == '\n' {
			n++
		}
	}
	return n
}

func TestPurge(t *testing.T) {
	path := trashSetup(t)
	if code, out, _ := runCmd(t, path, "purge"); code != 0 || out != "purged 0 tasks\n" {
		t.Fatalf("purge empty: %d %q", code, out)
	}
	runCmd(t, path, "remove", "1")
	if code, out, _ := runCmd(t, path, "purge"); code != 0 || out != "purged 1 task\n" {
		t.Fatalf("purge one: %d %q", code, out)
	}
	runCmd(t, path, "remove", "2")
	runCmd(t, path, "remove", "3")
	if _, out, _ := runCmd(t, path, "purge"); out != "purged 2 tasks\n" {
		t.Fatalf("purge two: %q", out)
	}
	if _, out, _ := runCmd(t, path, "trash"); out != "" {
		t.Fatalf("trash after purge: %q", out)
	}
	if code, _, _ := runCmd(t, path, "restore", "1"); code != 1 {
		t.Fatalf("restore after purge: %d", code)
	}
	// A purged ID is not given again.
	if _, out, _ := runCmd(t, path, "add", "new"); out != "4  [ ] new\n" {
		t.Fatalf("add: %q", out)
	}
}
