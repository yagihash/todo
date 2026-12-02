package todo

import (
	"bytes"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

func noID(ts []Task) []Task {
	out := make([]Task, len(ts))
	for i, t := range ts {
		t.ID = 0
		out[i] = t
	}
	return out
}

func TestImportRoundTrip(t *testing.T) {
	src := exportList(t)
	for _, f := range ExportFormats {
		var b bytes.Buffer
		if err := Export(&b, src, f); err != nil {
			t.Fatal(err)
		}
		dst := &List{}
		added, skipped, err := Import(&b, dst, f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if added != 6 || skipped != 0 {
			t.Errorf("%s: added %d skipped %d", f, added, skipped)
		}
		want := noID(src.Tasks())
		for i := range want {
			switch f {
			case "md", "todotxt":
				want[i].Text = Safe(want[i].Text)
				want[i].Note = ""
			}
			if f == "md" {
				want[i].Priority = ""
			}
		}
		if f == "todotxt" {
			// "buy<FFFD>x (A) milk" is one line; nothing else changes.
			want[5].Text = Safe(src.Tasks()[5].Text)
		}
		got := noID(dst.Tasks())
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", f, got, want)
		}
		for i, tk := range dst.Tasks() {
			if tk.ID != i+1 {
				t.Errorf("%s: ID %d at %d", f, tk.ID, i)
			}
		}
	}
}

func TestImportIDsAndDuplicates(t *testing.T) {
	l := &List{}
	l.Add("a")
	l.Add("b")
	l.Remove(2) // nextID stays 2
	in := `[{"id":99,"text":"a"},{"id":98,"text":"c"},{"id":97,"text":"c"},{"id":1,"text":"d"}]`
	added, skipped, err := Import(strings.NewReader(in), l, "json")
	if err != nil || added != 2 || skipped != 2 {
		t.Fatalf("%d %d %v", added, skipped, err)
	}
	ts := l.Tasks()
	if len(ts) != 3 || ts[1].ID != 3 || ts[2].ID != 4 || ts[1].Text != "c" {
		t.Errorf("%+v", ts)
	}
	if l.nextID != 4 {
		t.Errorf("nextID %d", l.nextID)
	}
}

func TestImportBad(t *testing.T) {
	long := strings.Repeat("a", MaxTextLen+1)
	cases := []struct {
		name, format, in string
		line             int
	}{
		{"csv quoting", "csv", "text\nok\n\"bad\n", 3},
		{"csv bare quote", "csv", "text\nok\nx\"y\n", 3},
		{"csv bad date", "csv", "text,due\nok,\nbad,2026-02-30\n", 3},
		{"csv bad done", "csv", "text,done\nok,maybe\n", 2},
		{"csv no text column", "csv", "id,name\n1,a\n", 1},
		{"json broken", "json", "[\n{\"text\":\"a\"},\n{\"text\":\n]", 4},
		{"json not array", "json", "{\"text\":\"a\"}", 1},
		{"json bad tag", "json", "[\n{\"text\":\"a\"},\n{\"text\":\"b\",\"tags\":[\"Bad Tag\"]}\n]", 3},
		{"json bad type", "json", "[\n{\"text\":\"a\"},\n{\"text\":5}\n]", 3},
		{"json bad priority", "json", "[{\"text\":\"a\",\"priority\":\"urgent\"}]", 1},
		{"json long text", "json", "[\n{\"text\":\"" + long + "\"}]", 2},
		{"md bad line", "md", "- [ ] a\nnope\n", 2},
		{"md too many tags", "md", "- [ ] a\n- [ ] b #a #b #c #d #e #f #g #h #i #j #k #l #m #n #o #p #q #r #s #t #u #v #w #x #y #z\n", 2},
		{"md empty", "md", "- [ ] a\n- [ ]  \n", 2},
		{"todotxt long", "todotxt", "a\nb\n" + long + "\n", 3},
		{"invalid utf8", "todotxt", "a\nb\xff\n", 2},
	}
	for _, c := range cases {
		l := &List{}
		l.Add("existing")
		before := l.Clone()
		added, skipped, err := Import(strings.NewReader(c.in), l, c.format)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if want := "line " + itoa(c.line) + ":"; !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q lacks %q", c.name, err, want)
		}
		if added != 0 || skipped != 0 || !reflect.DeepEqual(l, before) {
			t.Errorf("%s: list changed: %d %d %+v", c.name, added, skipped, l)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestImportCSV(t *testing.T) {
	in := "\uFEFFid,text,done,tags,priority,due,note\r\n" +
		"1,\"a, \"\"b\"\"\nc\",true,x y,high,2026-01-02,\"n1\r\nn2\"\r\n" +
		"2,日本語,,,,,\r\n"
	l := &List{}
	added, _, err := Import(strings.NewReader(in), l, "csv")
	if err != nil || added != 2 {
		t.Fatal(added, err)
	}
	ts := l.Tasks()
	if ts[0].Text != "a, \"b\"\nc" || !ts[0].Done || !reflect.DeepEqual(ts[0].Tags, []string{"x", "y"}) ||
		ts[0].Priority != PriorityHigh || ts[0].Due.String() != "2026-01-02" || ts[0].Note != "n1\nn2" || ts[1].Text != "日本語" {
		t.Errorf("%+v", ts)
	}
	// a BOM in the other formats too
	if _, _, err := Import(strings.NewReader("\uFEFF- [ ] z\n"), l, "md"); err != nil {
		t.Error(err)
	}
}

func TestImportTooLarge(t *testing.T) {
	l := &List{}
	in := "[" + strings.Repeat(" ", MaxImportSize) + "]"
	added, _, err := Import(strings.NewReader(in), l, "json")
	if !errors.Is(err, ErrImportTooLarge) || added != 0 || len(l.Tasks()) != 0 {
		t.Errorf("%d %v", added, err)
	}
	// exactly at the cap is fine
	in = "[" + strings.Repeat(" ", MaxImportSize-2) + "]"
	if _, _, err := Import(strings.NewReader(in), l, "json"); err != nil {
		t.Error(err)
	}
}

func TestImportUnknownAndReadError(t *testing.T) {
	l := &List{}
	if _, _, err := Import(strings.NewReader(""), l, "xml"); !errors.Is(err, ErrUnknownFormat) {
		t.Error(err)
	}
	if _, _, err := Import(iotest.ErrReader(errors.New("boom")), l, "md"); err == nil {
		t.Error("no error")
	}
}

func TestImportFull(t *testing.T) {
	l := &List{nextID: MaxID - 1}
	_, _, err := Import(strings.NewReader("- [ ] a\n- [ ] b\n"), l, "md")
	if !errors.Is(err, ErrFull) || len(l.Tasks()) != 0 || l.nextID != MaxID-1 {
		t.Errorf("%v %+v", err, l)
	}
}

func TestImportTodoTxtForms(t *testing.T) {
	in := "x (C) done low +a +b due:2026-03-04\r\n\n(B) normal\n(A) fix C# +c\n"
	l := &List{}
	if _, _, err := Import(strings.NewReader(in), l, "todotxt"); err != nil {
		t.Fatal(err)
	}
	ts := l.Tasks()
	if len(ts) != 3 || !ts[0].Done || ts[0].Priority != PriorityLow || ts[0].Text != "done low" ||
		ts[0].Due.String() != "2026-03-04" || !reflect.DeepEqual(ts[0].Tags, []string{"a", "b"}) ||
		ts[1].Priority != "" || ts[2].Text != "fix C#" || ts[2].Priority != PriorityHigh {
		t.Errorf("%+v", ts)
	}
}

func TestImportInvalidTrailersStayInText(t *testing.T) {
	cases := []struct {
		format, in, text string
		tags             []string
		due              string
	}{
		{"md", "- [ ] call #Bob\n", "call #Bob", nil, ""},
		{"md", "- [ ] pay (due soon)\n", "pay (due soon)", nil, ""},
		{"md", "- [ ] pay #a (due 2026-13-45)\n", "pay #a (due 2026-13-45)", nil, ""},
		{"md", "- [ ] pay #a (due 2026-03-04)\n", "pay", []string{"a"}, "2026-03-04"},
		{"md", "- [ ] pay (due 2026-03-04) #a\n", "pay", []string{"a"}, "2026-03-04"},
		{"todotxt", "buy +Foo\n", "buy +Foo", nil, ""},
		{"todotxt", "buy due:xyz\n", "buy due:xyz", nil, ""},
		{"todotxt", "buy +a due:2026-03-04\n", "buy", []string{"a"}, "2026-03-04"},
		{"todotxt", "buy due:2026-03-04 +a\n", "buy", []string{"a"}, "2026-03-04"},
	}
	for _, c := range cases {
		l := &List{}
		if _, _, err := Import(strings.NewReader(c.in), l, c.format); err != nil {
			t.Errorf("%s %q: %v", c.format, c.in, err)
			continue
		}
		got := l.Tasks()[0]
		if got.Text != c.text || !reflect.DeepEqual(got.Tags, c.tags) || got.Due.String() != c.due {
			t.Errorf("%s %q: got text %q tags %v due %q", c.format, c.in, got.Text, got.Tags, got.Due)
		}
	}
}

func TestImportEmptyCSV(t *testing.T) {
	for _, in := range []string{"", "\n"} {
		_, _, err := Import(strings.NewReader(in), &List{}, "csv")
		if !errors.Is(err, ErrInvalidImport) {
			t.Errorf("%q: err %v, want ErrInvalidImport", in, err)
		}
	}
}
