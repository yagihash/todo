package todo

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func putFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func TestBackupCopiesWithModeAndName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	putFile(t, path, `{"next_id":1,"tasks":[]}`, 0o640)
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.Local)
	got, err := Backup(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := path + ".20260304-050607.bak"; got != want {
		t.Errorf("path = %s, want %s", got, want)
	}
	data, err := os.ReadFile(got)
	if err != nil || string(data) != `{"next_id":1,"tasks":[]}` {
		t.Errorf("content = %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(got)
		if fi.Mode().Perm() != 0o640 {
			t.Errorf("mode = %v, want 0640", fi.Mode().Perm())
		}
	}
}

func TestBackupUsesUTC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	putFile(t, path, "[]", 0o600)
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.FixedZone("x", 9*3600))
	got, err := Backup(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := path + "." + now.UTC().Format("20060102-150405") + ".bak"; got != want {
		t.Errorf("path = %s, want %s", got, want)
	}
}

func TestBackupKeepsTen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todos.json")
	putFile(t, path, "[]", 0o600)
	// Files that do not match the exact pattern must stay.
	others := []string{
		"todos.json.20260101-000000.bak.old",
		"todos.json.2026-01-01.bak",
		"todos.json.20260101-000000.bak2",
		"other.json.20260101-000000.bak",
		"todos.json.lock",
	}
	for _, n := range others {
		putFile(t, filepath.Join(dir, n), "x", 0o600)
	}
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	var made []string
	for i := 0; i < 12; i++ {
		p, err := Backup(path, base.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, p)
	}
	for i, p := range made {
		_, err := os.Stat(p)
		if gone := errors.Is(err, fs.ErrNotExist); gone != (i < 2) {
			t.Errorf("backup %d: removed = %v", i, gone)
		}
	}
	list, err := Backups(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 10 {
		t.Fatalf("%d backups, want 10", len(list))
	}
	for i, b := range list {
		if want := made[11-i]; b.Path != want {
			t.Errorf("list[%d] = %s, want %s", i, b.Path, want)
		}
	}
	if !list[0].Time.Equal(base.Add(11 * time.Minute)) {
		t.Errorf("newest time = %v", list[0].Time)
	}
	for _, n := range others {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s was removed: %v", n, err)
		}
	}
}

func TestBackupSameSecondIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	putFile(t, path, "first", 0o600)
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.Local)
	first, err := Backup(path, now)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, path, "second", 0o600)
	if _, err := Backup(path, now.Add(500*time.Millisecond)); !errors.Is(err, ErrBackupExists) {
		t.Fatalf("err = %v, want ErrBackupExists", err)
	}
	if data, _ := os.ReadFile(first); string(data) != "first" {
		t.Errorf("first backup changed: %q", data)
	}
}

func TestBackupMissingFile(t *testing.T) {
	dir := t.TempDir()
	_, err := Backup(filepath.Join(dir, "sub", "todos.json"), time.Now())
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want fs.ErrNotExist", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); err == nil {
		t.Error("the directory was created")
	}
}

func TestBackupFollowsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(real, "todos.json"), "[]", 0o600)
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(filepath.Join(real, "todos.json"), link); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.Local)
	got, err := Backup(link, now)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(real, "todos.json.20260304-050607.bak"); got != want {
		t.Errorf("path = %s, want %s", got, want)
	}
	list, err := Backups(link)
	if err != nil || len(list) != 1 {
		t.Errorf("Backups = %v, %v", list, err)
	}
}

func TestBackupsNone(t *testing.T) {
	list, err := Backups(filepath.Join(t.TempDir(), "nope", "todos.json"))
	if err != nil || len(list) != 0 {
		t.Errorf("Backups = %v, %v", list, err)
	}
}

func TestRestoreBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	l := &List{}
	if _, err := l.Add("one"); err != nil {
		t.Fatal(err)
	}
	if err := l.Save(path); err != nil {
		t.Fatal(err)
	}
	b, err := Backup(path, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := Update(path, func(l *List) error { _, err := l.Add("two"); return err }); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackup(path, b); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.Tasks()); n != 1 {
		t.Errorf("%d tasks after restore, want 1", n)
	}
	if _, err := os.Stat(b); err != nil {
		t.Errorf("the backup is gone: %v", err)
	}
}

func TestRestoreBackupBrokenChangesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todos.json")
	putFile(t, path, `{"next_id":1,"tasks":[]}`, 0o600)
	broken := filepath.Join(dir, "todos.json.20260101-000000.bak")
	putFile(t, broken, `{not json`, 0o600)
	if err := RestoreBackup(path, broken); err == nil {
		t.Fatal("no error for a broken backup")
	}
	if data, _ := os.ReadFile(path); string(data) != `{"next_id":1,"tasks":[]}` {
		t.Errorf("file changed: %q", data)
	}
	invalid := filepath.Join(dir, "todos.json.20260102-000000.bak")
	putFile(t, invalid, `{"next_id":1,"tasks":[{"id":5,"title":"x"}]}`, 0o600)
	if err := RestoreBackup(path, invalid); !errors.Is(err, ErrInvalidFile) {
		t.Errorf("err = %v, want ErrInvalidFile", err)
	}
	if err := RestoreBackup(path, filepath.Join(dir, "missing.bak")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want fs.ErrNotExist", err)
	}
	if data, _ := os.ReadFile(path); string(data) != `{"next_id":1,"tasks":[]}` {
		t.Errorf("file changed: %q", data)
	}
}

func TestRestoreBackupTakesTheLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no lock on Windows")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "todos.json")
	putFile(t, path, `{"next_id":1,"tasks":[]}`, 0o600)
	b := filepath.Join(dir, "todos.json.20260101-000000.bak")
	putFile(t, b, `{"next_id":1,"tasks":[]}`, 0o600)

	old := LockTimeout
	LockTimeout = 50 * time.Millisecond
	defer func() { LockTimeout = old }()
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error)
	go func() {
		done <- Update(path, func(*List) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	err := RestoreBackup(path, b)
	close(release)
	if uerr := <-done; uerr != nil {
		t.Fatal(uerr)
	}
	if !errors.Is(err, ErrLocked) {
		t.Errorf("err = %v, want ErrLocked", err)
	}
}

func TestBackupKeepsTheNewFileWhenTheClockWentBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "todos.json")
	putFile(t, path, "[]", 0o600)
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < MaxBackups; i++ {
		if _, err := Backup(path, base.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Backup(path, base.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Errorf("the returned backup is gone: %v", err)
	}
	if b, _ := Backups(path); len(b) != MaxBackups {
		t.Errorf("%d backups, want %d", len(b), MaxBackups)
	}
}

func TestRestoreBackupLoadErrorPrefix(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.bak")
	putFile(t, broken, `"text"`, 0o600)
	err := RestoreBackup(filepath.Join(dir, "todos.json"), broken)
	if !errors.Is(err, ErrInvalidFile) || !strings.HasPrefix(err.Error(), "restore "+broken+": ") {
		t.Errorf("error = %v", err)
	}
}

// pinFile makes it impossible to remove the file at path until the test ends,
// or skips the test when the system gives no way to do that: an open handle on
// Windows, the immutable flag (chflags uchg, chattr +i) elsewhere, which
// needs the right to set it.
func pinFile(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		// Go does not open files with FILE_SHARE_DELETE, so the file cannot be
		// removed while it is open.
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return
	}
	set, unset := []string{"chattr", "+i", path}, []string{"chattr", "-i", path}
	if runtime.GOOS == "darwin" {
		set, unset = []string{"chflags", "uchg", path}, []string{"chflags", "nouchg", path}
	}
	if out, err := exec.Command(set[0], set[1:]...).CombinedOutput(); err != nil {
		t.Skipf("cannot make a file unremovable: %s %v: %s", set[0], err, out)
	}
	t.Cleanup(func() { exec.Command(unset[0], unset[1:]...).Run() })
}

func TestBackupRemoveFailureKeepsNewBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "todos.json")
	putFile(t, path, "[]", 0o600)
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	var made []string
	for i := range MaxBackups {
		p, err := Backup(path, base.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, p)
	}
	pinFile(t, made[0])

	newest, err := Backup(path, base.Add(MaxBackups*time.Minute))
	if err == nil || !strings.Contains(err.Error(), "remove the old backup") {
		t.Fatalf("err = %v, want one about removing the old backup", err)
	}
	if want := path + "." + base.Add(MaxBackups*time.Minute).Format(backupTimeLayout) + backupSuffix; newest != want {
		t.Errorf("path = %q, want %q", newest, want)
	}
	if data, rerr := os.ReadFile(newest); rerr != nil || string(data) != "[]" {
		t.Errorf("the new backup: %q, %v", data, rerr)
	}
	// The old backup that could not be removed is still there, and so are the
	// ones that were not asked to go.
	for _, p := range made {
		if _, serr := os.Stat(p); serr != nil {
			t.Errorf("%s: %v", p, serr)
		}
	}
}
