package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exportList(t *testing.T) string {
	t.Helper()
	path := writeList(t, "buy milk", `call "Bob", now`, "third")
	for _, a := range [][]string{{"done", "1"}, {"tag", "2", "home"}, {"prio", "3", "high"}, {"due", "3", "2026-03-11"}} {
		if code, _, e := runCmd(t, path, a...); code != 0 {
			t.Fatalf("%v: %s", a, e)
		}
	}
	return path
}

func TestExport(t *testing.T) {
	want := map[string]string{
		"json": `[
  {
    "id": 1,
    "text": "buy milk",
    "done": true,
    "tags": [],
    "priority": "normal",
    "note": "",
    "due": ""
  },
  {
    "id": 2,
    "text": "call \"Bob\", now",
    "done": false,
    "tags": [
      "home"
    ],
    "priority": "normal",
    "note": "",
    "due": ""
  },
  {
    "id": 3,
    "text": "third",
    "done": false,
    "tags": [],
    "priority": "high",
    "note": "",
    "due": "2026-03-11"
  }
]
`,
		"csv": `id,text,done,tags,priority,due,note
1,buy milk,true,,normal,,
2,"call ""Bob"", now",false,home,normal,,
3,third,false,,high,2026-03-11,
`,
		"md": `- [x] buy milk
- [ ] call "Bob", now #home
- [ ] third (due 2026-03-11)
`,
		"todotxt": `x buy milk
call "Bob", now +home
(A) third due:2026-03-11
`,
	}
	path := exportList(t)
	before, _ := os.ReadFile(path)
	for format, w := range want {
		for _, args := range [][]string{{"export", "--format", format}, {"export", "--format=" + format}} {
			code, out, errs := runCmd(t, path, args...)
			if code != 0 || out != w || errs != "" {
				t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errs)
			}
		}
	}
	// json is the default.
	if code, out, _ := runCmd(t, path, "export"); code != 0 || out != want["json"] {
		t.Errorf("default: exit %d, stdout %q", code, out)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("export changed the file")
	}
}

func TestExportErrors(t *testing.T) {
	path := exportList(t)
	for _, args := range [][]string{
		{"export", "--format", "xml"},
		{"export", "--format=JSON"},
		{"export", "--format", ""},
		{"export", "--format"},
		{"export", "extra"},
		{"export", "--format", "csv", "extra"},
		{"export", "--nope"},
	} {
		code, out, errs := runCmd(t, path, args...)
		if code != 2 || out != "" || strings.Count(errs, "\n") != 1 || strings.Count(errs, "todo:") != 1 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
	_, _, errs := runCmd(t, path, "export", "--format", "xml")
	if !strings.Contains(errs, `"xml"`) || !strings.Contains(errs, "json, csv, md, todotxt") {
		t.Errorf("stderr %q does not name the format and the valid ones", errs)
	}
}

func TestExportMissingAndBroken(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.json")
	if code, out, errs := runCmd(t, missing, "export"); code != 0 || out != "[]\n" || errs != "" {
		t.Errorf("missing json: exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if code, out, _ := runCmd(t, missing, "export", "--format", "md"); code != 0 || out != "" {
		t.Errorf("missing md: exit %d, stdout %q", code, out)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("export created the file")
	}
	broken := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCmd(t, broken, "export")
	if code != 1 || out != "" || strings.Count(errs, "\n") != 1 || !strings.HasPrefix(errs, "todo: ") {
		t.Errorf("broken: exit %d, stdout %q, stderr %q", code, out, errs)
	}
}
