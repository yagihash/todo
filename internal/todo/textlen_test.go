package todo

import (
	"errors"
	"strings"
	"testing"
)

func TestTextLength(t *testing.T) {
	atLimit := strings.Repeat("あ", MaxTextLen) // runes, not bytes: 3 bytes each
	over := atLimit + "a"

	var l List
	if _, err := l.Add(atLimit); err != nil {
		t.Fatalf("Add at the limit: %v", err)
	}
	if _, err := l.Add("  " + atLimit + "  "); err != nil {
		t.Fatalf("Add at the limit with spaces around: %v", err)
	}
	if _, err := l.Add(over); !errors.Is(err, ErrTextTooLong) {
		t.Fatalf("Add over the limit: err = %v, want ErrTextTooLong", err)
	}
	if got := len(l.Tasks()); got != 2 {
		t.Fatalf("%d tasks, want 2: a refused Add must not add", got)
	}

	if _, err := l.Edit(1, atLimit[:3]); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Edit(1, atLimit); err != nil {
		t.Fatalf("Edit at the limit: %v", err)
	}
	if _, err := l.Edit(1, over); !errors.Is(err, ErrTextTooLong) {
		t.Fatalf("Edit over the limit: err = %v, want ErrTextTooLong", err)
	}
	if got := l.Tasks()[0].Text; got != atLimit {
		t.Fatalf("text changed by a refused Edit: %q", got)
	}
}

func TestLoadKeepsLongText(t *testing.T) {
	long := strings.Repeat("x", MaxTextLen+50)
	path := writeRaw(t, `{"next_id":2,"tasks":[{"id":1,"text":"`+long+`","done":false}]}`)
	l, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := l.Tasks()[0].Text; got != long {
		t.Fatalf("text = %q", got)
	}
	if _, err := l.Edit(1, long); !errors.Is(err, ErrTextTooLong) {
		t.Fatalf("Edit with the same long text: %v", err)
	}
	if _, err := l.Edit(1, "short"); err != nil {
		t.Fatal(err)
	}
}
