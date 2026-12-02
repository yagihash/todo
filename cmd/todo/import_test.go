package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportRoundTrip(t *testing.T) {
	src := exportList(t)
	for format, ext := range map[string]string{"json": ".json", "csv": ".csv", "md": ".md", "todotxt": ".txt"} {
		code, out, _ := runCmd(t, src, "export", "--format", format)
		if code != 0 {
			t.Fatalf("%s: export exit %d", format, code)
		}
		file := filepath.Join(t.TempDir(), "in"+ext)
		if err := os.WriteFile(file, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
		dat := filepath.Join(t.TempDir(), "in.dat")
		if err := os.WriteFile(dat, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"import", file},
			{"import", "--format", format, dat},
			{"import", dat, "--format=" + format},
		} {
			dst := filepath.Join(t.TempDir(), "todos.json")
			code, got, errs := runCmd(t, dst, args...)
			if code != 0 || got != "imported 3, skipped 0\n" || errs != "" {
				t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, got, errs)
			}
			if _, again, _ := runCmd(t, dst, args...); again != "imported 0, skipped 3\n" {
				t.Errorf("%v: second import printed %q", args, again)
			}
			if _, exported, _ := runCmd(t, dst, "export", "--format", format); exported != out {
				t.Errorf("%v: round trip gave %q, want %q", args, exported, out)
			}
		}
	}
}

func TestImportErrorsKeepTheFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	path := writeList(t, "one", "two")
	before, _ := os.ReadFile(path)
	for _, args := range [][]string{
		{"import", write("bad.json", "{not json")},
		{"import", write("bad.csv", "id,text,done,tags,priority,due,note\n1,x,maybe,,normal,,\n")},
		{"import", filepath.Join(dir, "missing.json")},
		{"import", write("big.txt", strings.Repeat("a", 10<<20+1))},
		{"import", "--format", "xml", write("ok.json", "[]")},
	} {
		code, out, errs := runCmd(t, path, args...)
		if code != 1 || out != "" || strings.Count(errs, "\n") != 1 || strings.Count(errs, "todo:") != 1 || !strings.HasPrefix(errs, "todo: ") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errs)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Errorf("%v: the save file changed", args)
		}
	}
}

func TestImportUsageErrors(t *testing.T) {
	path := writeList(t, "one")
	before, _ := os.ReadFile(path)
	f := filepath.Join(t.TempDir(), "in.dat")
	os.WriteFile(f, []byte("[]"), 0o600)
	for _, args := range [][]string{
		{"import"},
		{"import", "a.json", "b.json"},
		{"import", "--nope", "a.json"},
		{"import", "--format"},
		{"import", f},
		{"import", "--format", "json"},
	} {
		code, out, errs := runCmd(t, path, args...)
		if code != 2 || out != "" || strings.Count(errs, "\n") != 1 || !strings.HasPrefix(errs, "todo: ") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("the save file changed")
	}
}
