package todo

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func doctorFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "todos.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func codes(t *testing.T, path string) []string {
	t.Helper()
	ps, err := Check(path)
	if err != nil {
		t.Fatal(err)
	}
	var c []string
	for _, p := range ps {
		if strings.ContainsAny(p.Safe, "\n\x1b") || p.Safe == "" {
			t.Errorf("unsafe or empty message %q", p.Safe)
		}
		c = append(c, p.Code)
	}
	slices.Sort(c)
	return c
}

func wantCodes(t *testing.T, path string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := codes(t, path); !slices.Equal(got, want) {
		t.Errorf("codes = %v, want %v", got, want)
	}
}

const healthyDoc = `{"next_id": 3, "tasks": [{"id": 1, "text": "a"}, {"id": 2, "text": "b"}]}`

func makeBackups(t *testing.T, path string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s.20240101-0000%02d.bak", path, i)
		if err := os.WriteFile(name, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCheckHealthy(t *testing.T) {
	wantCodes(t, doctorFile(t, healthyDoc))
	wantCodes(t, doctorFile(t, `[{"id": 1, "text": "old"}]`))
}

func TestCheckMissing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "none", "todos.json")
	wantCodes(t, p)
	if _, err := os.Stat(filepath.Dir(p)); err == nil {
		t.Error("Check created the directory")
	}
}

func TestCheckNotJSON(t *testing.T) {
	wantCodes(t, doctorFile(t, "{not json"), ProblemNotJSON)
}

func TestCheckInvalidFormat(t *testing.T) {
	wantCodes(t, doctorFile(t, `"text"`), ProblemInvalidFormat)
}

func TestCheckDuplicateID(t *testing.T) {
	wantCodes(t, doctorFile(t, `{"next_id": 5, "tasks": [{"id": 1, "text": "a"}], "archived": [{"id": 1, "text": "b"}]}`), ProblemDuplicateID)
}

func TestCheckBadID(t *testing.T) {
	wantCodes(t, doctorFile(t, `{"next_id": 5, "tasks": [{"id": 0, "text": "a"}]}`), ProblemBadID)
}

func TestCheckNextID(t *testing.T) {
	p := doctorFile(t, `{"next_id": 2, "tasks": [{"id": 1, "text": "a"}], "trash": [{"id": 4, "text": "t", "removed_at": "2026-01-01T00:00:00Z"}]}`)
	ps, _ := Check(p)
	if len(ps) != 1 || ps[0].Code != ProblemNextID || !ps[0].Fixable {
		t.Errorf("problems = %+v", ps)
	}
}

func TestCheckMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes are not checked on Windows")
	}
	p := doctorFile(t, healthyDoc)
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, p, ProblemMode)
	if err := os.Chmod(p, 0o400); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, p)
}

func TestCheckInvalidTask(t *testing.T) {
	wantCodes(t, doctorFile(t, `{"next_id": 2, "tasks": [{"id": 1, "text": "a", "priority": "urgent"}]}`), ProblemInvalidTask)
}

func TestCheckNextIDRange(t *testing.T) {
	wantCodes(t, doctorFile(t, `{"next_id": 4000000000, "tasks": [{"id": 1, "text": "a"}]}`), ProblemNextIDRange)
}

func TestCheckUnreadable(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("cannot make a file unreadable")
	}
	p := doctorFile(t, healthyDoc)
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, p, ProblemUnreadable)
}

func TestFixModeOnlyNarrows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes are not checked on Windows")
	}
	p := doctorFile(t, healthyDoc)
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := Fix(p); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o400 {
		t.Errorf("mode = %v, want 0400", fi.Mode().Perm())
	}
}

func TestCheckLockFile(t *testing.T) {
	p := doctorFile(t, healthyDoc)
	if err := os.Mkdir(p+".lock", 0o700); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, p, ProblemLockFile)
}

func TestCheckBackups(t *testing.T) {
	p := doctorFile(t, healthyDoc)
	makeBackups(t, p, MaxBackups)
	wantCodes(t, p)
	makeBackups(t, p, MaxBackups+3)
	wantCodes(t, p, ProblemBackups)
	// Names that do not match the pattern are not counted.
	q := doctorFile(t, healthyDoc)
	for i := 0; i < MaxBackups+3; i++ {
		os.WriteFile(fmt.Sprintf("%s.x%d.bak", q, i), nil, 0o600)
	}
	wantCodes(t, q)
}

func TestCheckSeveral(t *testing.T) {
	p := doctorFile(t, `{"next_id": 1, "tasks": [{"id": 2, "text": "a"}, {"id": 2, "text": "b"}]}`)
	makeBackups(t, p, MaxBackups+1)
	wantCodes(t, p, ProblemDuplicateID, ProblemNextID, ProblemBackups)
}

func TestFix(t *testing.T) {
	p := doctorFile(t, `{"next_id": 1, "tasks": [{"id": 2, "text": "a"}]}`)
	makeBackups(t, p, MaxBackups+2)
	want := []string{ProblemNextID, ProblemBackups}
	if runtime.GOOS != "windows" {
		os.Chmod(p, 0o666)
		want = append(want, ProblemMode)
	}
	fixed, err := Fix(p)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range fixed {
		got = append(got, f.Code)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("fixed = %v, want %v", got, want)
	}
	wantCodes(t, p)
	l, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := l.Add("new"); err != nil || got.ID != 3 {
		t.Errorf("new ID = %d, %v; want 3", got.ID, err)
	}
	if b, _ := Backups(p); len(b) != MaxBackups {
		t.Errorf("%d backups left", len(b))
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %v", fi.Mode().Perm())
		}
	}
}

func TestFixKeepsOtherProblems(t *testing.T) {
	p := doctorFile(t, `{"next_id": 1, "tasks": [{"id": 2, "text": "a"}, {"id": 2, "text": "b"}]}`)
	if _, err := Fix(p); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, p, ProblemDuplicateID)
	if ps, _ := Check(p); slices.ContainsFunc(ps, func(p Problem) bool { return p.Fixable }) {
		t.Errorf("fixable problems left: %+v", ps)
	}
}

func TestFixLeavesUnparsableAlone(t *testing.T) {
	const bad = "{not json"
	p := doctorFile(t, bad)
	makeBackups(t, p, MaxBackups+1)
	if _, err := Fix(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != bad {
		t.Errorf("file changed: %q", b)
	}
	wantCodes(t, p, ProblemNotJSON)
}

func TestFixMissingAndHealthy(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "todos.json")
	if fixed, err := Fix(p); err != nil || len(fixed) != 0 {
		t.Errorf("missing: %v, %v", fixed, err)
	}
	if _, err := os.Stat(filepath.Dir(p)); err == nil {
		t.Error("Fix created the directory")
	}
	h := doctorFile(t, healthyDoc)
	if fixed, err := Fix(h); err != nil || len(fixed) != 0 {
		t.Errorf("healthy: %v, %v", fixed, err)
	}
	if b, _ := os.ReadFile(h); string(b) != healthyDoc {
		t.Error("healthy file rewritten")
	}
}

func TestFixLockFileDirectory(t *testing.T) {
	p := doctorFile(t, `{"next_id": 1, "tasks": [{"id": 2, "text": "a"}]}`)
	os.Mkdir(p+".lock", 0o700)
	if _, err := Fix(p); err == nil {
		t.Error("want an error")
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), `"next_id": 1`) {
		t.Errorf("file changed: %s", b)
	}
}
