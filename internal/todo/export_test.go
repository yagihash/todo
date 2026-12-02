package todo

import (
	"bytes"
	"encoding/csv"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func exportList(t *testing.T) *List {
	t.Helper()
	l := &List{}
	must := func(_ Task, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	add := func(text string) {
		t.Helper()
		must(l.Add(text))
	}
	add("plain")
	add("buy milk")
	must(l.Tag(2, "home", "shop"))
	must(l.SetPriority(2, PriorityHigh))
	add("call, \"Bob\"")
	must(l.SetPriority(3, PriorityLow))
	d, err := NewDate(2026, time.December, 24)
	if err != nil {
		t.Fatal(err)
	}
	must(l.SetDue(3, d))
	must(l.SetNote(3, "line one\nline two"))
	add("日本語のタスク")
	must(l.Tag(4, "work"))
	add("finished")
	if err := l.Done(5); err != nil {
		t.Fatal(err)
	}
	add("buy\nx (A) milk")
	return l
}

func TestExport(t *testing.T) {
	want := map[string]string{
		"json": `[
  {
    "id": 1,
    "text": "plain",
    "done": false,
    "tags": [],
    "priority": "normal",
    "note": "",
    "due": ""
  },
  {
    "id": 2,
    "text": "buy milk",
    "done": false,
    "tags": [
      "home",
      "shop"
    ],
    "priority": "high",
    "note": "",
    "due": ""
  },
  {
    "id": 3,
    "text": "call, \"Bob\"",
    "done": false,
    "tags": [],
    "priority": "low",
    "note": "line one\nline two",
    "due": "2026-12-24"
  },
  {
    "id": 4,
    "text": "日本語のタスク",
    "done": false,
    "tags": [
      "work"
    ],
    "priority": "normal",
    "note": "",
    "due": ""
  },
  {
    "id": 5,
    "text": "finished",
    "done": true,
    "tags": [],
    "priority": "normal",
    "note": "",
    "due": ""
  },
  {
    "id": 6,
    "text": "buy\nx (A) milk",
    "done": false,
    "tags": [],
    "priority": "normal",
    "note": "",
    "due": ""
  }
]
`,
		"csv": "id,text,done,tags,priority,due,note\n" +
			"1,plain,false,,normal,,\n" +
			"2,buy milk,false,home shop,high,,\n" +
			"3,\"call, \"\"Bob\"\"\",false,,low,2026-12-24,\"line one\nline two\"\n" +
			"4,日本語のタスク,false,work,normal,,\n" +
			"5,finished,true,,normal,,\n" +
			"6,\"buy\nx (A) milk\",false,,normal,,\n",
		"md": "- [ ] plain\n" +
			"- [ ] buy milk #home #shop\n" +
			"- [ ] call, \"Bob\" (due 2026-12-24)\n" +
			"- [ ] 日本語のタスク #work\n" +
			"- [x] finished\n" +
			"- [ ] buy\uFFFDx (A) milk\n",
		"todotxt": "plain\n" +
			"(A) buy milk +home +shop\n" +
			"(C) call, \"Bob\" due:2026-12-24\n" +
			"日本語のタスク +work\n" +
			"x finished\n" +
			"buy\uFFFDx (A) milk\n",
	}
	l := exportList(t)
	for _, f := range ExportFormats {
		var b bytes.Buffer
		if err := Export(&b, l, f); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if b.String() != want[f] {
			t.Errorf("%s:\ngot  %q\nwant %q", f, b.String(), want[f])
		}
	}
}

func TestExportCSVRoundTrip(t *testing.T) {
	l := exportList(t)
	var b bytes.Buffer
	if err := Export(&b, l, "csv"); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	tasks := l.Tasks()
	if len(recs) != len(tasks)+1 {
		t.Fatalf("%d records for %d tasks", len(recs), len(tasks))
	}
	for i, tk := range tasks {
		due := ""
		if !tk.Due.IsZero() {
			due = tk.Due.String()
		}
		prio := tk.Priority
		if prio == "" {
			prio = "normal"
		}
		want := []string{strconv.Itoa(tk.ID), tk.Text, map[bool]string{true: "true", false: "false"}[tk.Done],
			strings.Join(tk.Tags, " "), prio, due, tk.Note}
		if !reflect.DeepEqual(recs[i+1], want) {
			t.Errorf("row %d: got %q, want %q", i+1, recs[i+1], want)
		}
	}
}

func TestExportEmpty(t *testing.T) {
	want := map[string]string{
		"json":    "[]\n",
		"csv":     "id,text,done,tags,priority,due,note\n",
		"md":      "",
		"todotxt": "",
	}
	for _, f := range ExportFormats {
		var b bytes.Buffer
		if err := Export(&b, &List{}, f); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if b.String() != want[f] {
			t.Errorf("%s: got %q, want %q", f, b.String(), want[f])
		}
	}
}

func TestExportUnknown(t *testing.T) {
	var b bytes.Buffer
	err := Export(&b, &List{}, "xml")
	if !errors.Is(err, ErrUnknownFormat) || !strings.Contains(err.Error(), `"xml"`) {
		t.Errorf("got %v", err)
	}
	if b.Len() != 0 {
		t.Errorf("wrote %q", b.String())
	}
}

func TestExportOnlyOpenTasks(t *testing.T) {
	l := exportList(t)
	l.Archive()
	var b bytes.Buffer
	if err := Export(&b, l, "md"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "finished") {
		t.Errorf("archived task exported: %q", b.String())
	}
}
