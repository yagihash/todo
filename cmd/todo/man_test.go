package main

import (
	"strings"
	"testing"
)

func TestMan(t *testing.T) {
	code, out, errs := runCmd(t, t.TempDir()+"/todos.json", "man")
	if code != 0 || errs != "" {
		t.Fatalf("man: code=%d err=%q", code, errs)
	}
	if !strings.HasPrefix(out, ".TH TODO 1\n") {
		t.Errorf("page starts with %q", out[:min(20, len(out))])
	}
	for _, s := range []string{"NAME", "SYNOPSIS", "COMMANDS", "ENVIRONMENT", "FILES", "TODO_FILE", "todos.json.lock"} {
		if !strings.Contains(out, ".SH "+s+"\n") && !strings.Contains(out, s) {
			t.Errorf("page lacks %s", s)
		}
	}
	for _, s := range []string{"NAME", "SYNOPSIS", "COMMANDS", "ENVIRONMENT", "FILES"} {
		if !strings.Contains(out, ".SH "+s+"\n") {
			t.Errorf("page lacks section %s", s)
		}
	}
	for _, c := range commands {
		if c.hidden {
			if strings.Contains(out, c.name) {
				t.Errorf("page shows hidden command %s", c.name)
			}
			continue
		}
		if !strings.Contains(out, ".B "+roffEscape(c.synopsis)+"\n") {
			t.Errorf("page lacks command %s", c.name)
		}
	}
	if !strings.Contains(out, `\-\-tag TAG`) || strings.Contains(out, "--tag") {
		t.Errorf("flags are not escaped in %q", out)
	}
}

func TestRoffEscape(t *testing.T) {
	for in, want := range map[string]string{
		`--tag`:  `\-\-tag`,
		`a\b`:    `a\eb`,
		`.TH x`:  `\&.TH x`,
		`'quote`: `\&'quote`,
		`x. -y`:  `x. \-y`,
	} {
		if got := roffEscape(in); got != want {
			t.Errorf("roffEscape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestManArgs(t *testing.T) {
	code, out, errs := runCmd(t, t.TempDir()+"/todos.json", "man", "extra")
	if code != 2 || out != "" || strings.Count(errs, "\n") != 1 || !strings.HasPrefix(errs, "todo: ") {
		t.Errorf("man extra: code=%d out=%q err=%q", code, out, errs)
	}
}
