package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeSave(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

const goodSave = `{"next_id": 3, "tasks": [{"id": 1, "text": "a"}, {"id": 2, "text": "b"}]}`

func TestDoctorHealthyAndMissing(t *testing.T) {
	for name, path := range map[string]string{
		"healthy": writeSave(t, goodSave, 0o600),
		"missing": filepath.Join(t.TempDir(), "none.json"),
	} {
		code, out, errs := runCmd(t, path, "doctor")
		if code != 0 || out != "no problems\n" || errs != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errs)
		}
	}
}

func TestDoctorDuplicateID(t *testing.T) {
	path := writeSave(t, `{"next_id": 3, "tasks": [{"id": 1, "text": "a"}, {"id": 1, "text": "b"}]}`, 0o600)
	code, out, errs := runCmd(t, path, "doctor")
	if code != 1 || errs != "" || !strings.HasPrefix(out, "duplicate-id: ") || strings.Contains(out, "(fixable)") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
	code, out, _ = runCmd(t, path, "doctor", "--fix")
	if code != 1 || !strings.HasPrefix(out, "duplicate-id: ") {
		t.Errorf("--fix: exit %d, stdout %q", code, out)
	}
}

func TestDoctorFixNextID(t *testing.T) {
	path := writeSave(t, `{"next_id": 1, "tasks": [{"id": 1, "text": "a"}, {"id": 2, "text": "b"}]}`, 0o600)
	code, out, errs := runCmd(t, path, "doctor")
	if code != 1 || errs != "" || !strings.HasPrefix(out, "next-id: ") || !strings.HasSuffix(out, " (fixable)\n") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
	code, out, errs = runCmd(t, path, "doctor", "--fix")
	if code != 0 || errs != "" || !strings.HasPrefix(out, "fixed next-id: ") || strings.Count(out, "\n") != 2 {
		t.Fatalf("--fix: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if code, out, _ := runCmd(t, path, "doctor"); code != 0 || out != "no problems\n" {
		t.Errorf("after fix: exit %d, stdout %q", code, out)
	}
	if code, out, _ := runCmd(t, path, "list"); code != 0 || !strings.Contains(out, "a") || !strings.Contains(out, "b") {
		t.Errorf("list after fix: exit %d, stdout %q", code, out)
	}
}

func TestDoctorMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not checked on Windows")
	}
	path := writeSave(t, goodSave, 0o600)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runCmd(t, path, "doctor")
	if code != 1 || !strings.HasPrefix(out, "mode: ") || !strings.HasSuffix(out, " (fixable)\n") {
		t.Fatalf("exit %d, stdout %q", code, out)
	}
	if code, out, _ := runCmd(t, path, "doctor", "--fix"); code != 0 || !strings.HasPrefix(out, "fixed mode: ") {
		t.Fatalf("--fix: exit %d, stdout %q", code, out)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode after fix: %v, %v", fi, err)
	}
}

func TestDoctorUsageErrors(t *testing.T) {
	path := writeSave(t, goodSave, 0o600)
	for _, args := range [][]string{{"doctor", "x"}, {"doctor", "--nope"}, {"doctor", "--fix", "x"}} {
		code, out, errs := runCmd(t, path, args...)
		if code != 2 || out != "" || !strings.HasPrefix(errs, "todo: ") || strings.Count(errs, "\n") != 1 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
}
