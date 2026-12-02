package todo

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func histSetup(t *testing.T) string {
	t.Helper()
	History = true
	t.Cleanup(func() { History = false; HistoryWarn = nil })
	return filepath.Join(t.TempDir(), "todo.json")
}

func addTask(t *testing.T, p, title string) {
	t.Helper()
	if err := Update(p, func(l *List) error { _, err := l.Add(title); return err }); err != nil {
		t.Fatal(err)
	}
}

func raw(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestUndoRedo(t *testing.T) {
	p := histSetup(t)
	addTask(t, p, "a")
	first := raw(t, p)
	addTask(t, p, "b")
	second := raw(t, p)
	addTask(t, p, "c")
	third := raw(t, p)
	for i := 0; i < 2; i++ {
		if err := Undo(p); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(raw(t, p), first) {
		t.Fatal("two undos did not give the first file")
	}
	if err := Redo(p); err != nil || !bytes.Equal(raw(t, p), second) {
		t.Fatalf("redo: %v", err)
	}
	if err := Redo(p); err != nil || !bytes.Equal(raw(t, p), third) {
		t.Fatalf("redo: %v", err)
	}
	if err := Redo(p); !errors.Is(err, ErrNothingToRedo) {
		t.Fatalf("got %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := Undo(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file should be gone: %v", err)
	}
	if err := Undo(p); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("got %v", err)
	}
}

func TestNewChangeDropsRedo(t *testing.T) {
	p := histSetup(t)
	addTask(t, p, "a")
	addTask(t, p, "b")
	if err := Undo(p); err != nil {
		t.Fatal(err)
	}
	addTask(t, p, "c")
	if err := Redo(p); !errors.Is(err, ErrNothingToRedo) {
		t.Fatalf("got %v", err)
	}
}

func TestHistoryLimit(t *testing.T) {
	p := histSetup(t)
	addTask(t, p, "t") // change 1; the next 100 edit its title, so the file stays small
	for i := 1; i < 101; i++ {
		if err := Update(p, func(l *List) error { _, err := l.Edit(1, fmt.Sprint("t", i)); return err }); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 100; i++ {
		if err := Undo(p); err != nil {
			t.Fatalf("undo %d: %v", i, err)
		}
	}
	if err := Undo(p); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("got %v", err)
	}
	for i := 0; i < 100; i++ {
		if err := Redo(p); err != nil {
			t.Fatalf("redo %d: %v", i, err)
		}
	}
}

func TestUndoRefusesForeignChange(t *testing.T) {
	p := histSetup(t)
	addTask(t, p, "a")
	l, _ := Load(p)
	l.Add("x")
	if err := l.Save(p); err != nil {
		t.Fatal(err)
	}
	before := raw(t, p)
	if err := Undo(p); !errors.Is(err, ErrHistoryChanged) {
		t.Fatalf("got %v", err)
	}
	if !bytes.Equal(raw(t, p), before) {
		t.Fatal("file changed")
	}
}

func TestHistoryConcurrent(t *testing.T) {
	p := histSetup(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); addTask(t, p, "x") }()
	}
	wg.Wait()
	j, err := readJournal(p + ".history")
	if err != nil || len(j.entries) != 20 {
		t.Fatalf("%v %d", err, len(j.entries))
	}
	for i, e := range j.entries {
		if i > 0 && !bytes.Equal(e.Before, j.entries[i-1].After) {
			t.Fatalf("entry %d out of order", i)
		}
	}
	if !bytes.Equal(j.entries[19].After, raw(t, p)) {
		t.Fatal("last entry is not the file")
	}
	fi, _ := os.Stat(p + ".history")
	if fi.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestCorruptJournal(t *testing.T) {
	p := histSetup(t)
	addTask(t, p, "a")
	if err := os.WriteFile(p+".history", []byte("garbage{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Undo(p); err == nil {
		t.Fatal("undo on garbage should fail")
	}
	var warned error
	HistoryWarn = func(err error) { warned = err }
	addTask(t, p, "b")
	if warned == nil {
		t.Fatal("no warning")
	}
	l, err := Load(p)
	if err != nil || len(l.Tasks()) != 2 {
		t.Fatalf("%v", err)
	}
	if err := Undo(p); err != nil {
		t.Fatalf("the journal should be usable again: %v", err)
	}
}

func TestHistoryDisabled(t *testing.T) {
	p := filepath.Join(t.TempDir(), "todo.json")
	addTask(t, p, "a")
	if _, err := os.Stat(p + ".history"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("journal written: %v", err)
	}
}

func TestNoChangeNoEntry(t *testing.T) {
	p := histSetup(t)
	addTask(t, p, "a")
	if err := Update(p, func(*List) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := Update(p, func(*List) error { return errors.New("no") }); err == nil {
		t.Fatal("want error")
	}
	j, _ := readJournal(p + ".history")
	if len(j.entries) != 1 {
		t.Fatalf("%d entries", len(j.entries))
	}
}
