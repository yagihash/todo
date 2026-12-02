package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func script(t *testing.T, shell string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if code := run([]string{"completion", shell}, &out, &errb, ""); code != 0 {
		t.Fatalf("completion %s: exit %d: %s", shell, code, errb.String())
	}
	if errb.Len() != 0 {
		t.Fatalf("completion %s: stderr %q", shell, errb.String())
	}
	return out.String()
}

func TestCompletionErrors(t *testing.T) {
	for _, args := range [][]string{{"completion"}, {"completion", "powershell"}, {"completion", "bash", "zsh"}} {
		var out, errb bytes.Buffer
		if code := run(args, &out, &errb, ""); code != 1 {
			t.Errorf("%v: exit %d, want 1", args, code)
		}
		msg := errb.String()
		if out.Len() != 0 || strings.Count(msg, "todo:") != 1 || strings.Count(msg, "\n") != 1 {
			t.Errorf("%v: stdout %q stderr %q", args, out.String(), msg)
		}
		for _, s := range []string{"bash", "zsh", "fish"} {
			if !strings.Contains(msg, s) {
				t.Errorf("%v: %q does not name %s", args, msg, s)
			}
		}
	}
}

func TestUsageMentionsEveryCommand(t *testing.T) {
	for _, c := range commands {
		if c.hidden {
			continue
		}
		if !strings.Contains(usage, "  "+c.synopsis) {
			t.Errorf("usage lacks %q", c.synopsis)
		}
	}
}

func TestUsageHidesIDs(t *testing.T) {
	if strings.Contains(usage, "__ids") {
		t.Errorf("usage mentions __ids:\n%s", usage)
	}
	for _, shell := range shells {
		if !regexp.MustCompile(`__ids( \S+)? 2>/dev/null`).MatchString(script(t, shell)) {
			t.Errorf("%s script does not call __ids", shell)
		}
	}
}

func writeList(t *testing.T, texts ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	for _, x := range texts {
		if code, _, e := runCmd(t, path, "add", x); code != 0 {
			t.Fatalf("add: %s", e)
		}
	}
	return path
}

func TestIDsHelper(t *testing.T) {
	long := strings.Repeat("あ", 200)
	path := writeList(t, "first", "bell\a and\ttab\nline", "\u202eevil\u2028x", long)
	if code, _, e := runCmd(t, path, "done", "1"); code != 0 {
		t.Fatal(e)
	}
	if code, _, e := runCmd(t, path, "move", "4", "1"); code != 0 {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(path)
	code, out, errs := runCmd(t, path, "__ids")
	if code != 0 || errs != "" {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines: %q", len(lines), out)
	}
	wantIDs := []string{"4", "1", "2", "3"}
	for i, l := range lines {
		id, text, ok := strings.Cut(l, "\t")
		if !ok || id != wantIDs[i] || strings.ContainsAny(text, "\t\a\n\u2028\u202e") {
			t.Errorf("line %d = %q", i, l)
		}
	}
	if got := []rune(strings.SplitN(lines[0], "\t", 2)[1]); len(got) != idTextWidth || got[len(got)-1] != '…' {
		t.Errorf("long text not cut: %d runes", len(got))
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("__ids changed the file")
	}
}

func TestIDsHelperQuiet(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.json")
	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(empty, nil, 0o600)
	os.WriteFile(bad, []byte("{not json"), 0o600)
	for name, path := range map[string]string{
		"missing": filepath.Join(dir, "missing.json"), "empty": empty, "invalid": bad,
		"unreadable": dir, "empty list": writeList(t),
	} {
		code, out, errs := runCmd(t, path, "__ids")
		if code != 0 || out != "" || errs != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errs)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("__ids created the file")
	}
}

func TestIDsHelp(t *testing.T) {
	_, out, _ := runCmd(t, "", "__ids", "--help")
	if !strings.Contains(out, "not meant for people") {
		t.Errorf("help = %q", out)
	}
}

func syntaxCheck(t *testing.T, shell string, args ...string) {
	t.Helper()
	exe, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s is not installed; its script was not checked", shell)
	}
	f := filepath.Join(t.TempDir(), "todo."+shell)
	if err := os.WriteFile(f, []byte(script(t, shell)), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(exe, append(args, f)...).CombinedOutput(); err != nil {
		t.Fatalf("%s rejects the script: %v\n%s", shell, err, out)
	}
}

func TestCompletionSyntax(t *testing.T) {
	t.Run("bash", func(t *testing.T) { syntaxCheck(t, "bash", "-n") })
	t.Run("zsh", func(t *testing.T) { syntaxCheck(t, "zsh", "-n") })
	t.Run("fish", func(t *testing.T) { syntaxCheck(t, "fish", "--no-execute") })
}

func TestBashCompletion(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	f := filepath.Join(t.TempDir(), "todo.bash")
	if err := os.WriteFile(f, []byte(script(t, "bash")), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		line string // the words; the last one is the one being completed
		want string
	}{
		{"todo ", "add list archive done remove trash restore purge edit move tag untag note show prio find due repeat stats export import backup restore-backup doctor lists tui help version man completion --list"},
		{"todo l", "list lists"},
		{"todo a", "add archive"},
		{"todo list --", "--open --done --tag --prio --sort --overdue --due-before --archived --no-summary"},
		{"todo list --n", "--no-summary"},
		{"todo completion ", "bash zsh fish"},
		{"todo help ", "add list archive done remove trash restore purge edit move tag untag note show prio find due repeat stats export import backup restore-backup doctor lists tui help version man completion"},
		{"todo completion z", "zsh"},
		{"todo completion bash ", ""},
		{"todo export --", "--format"},
		{"todo export --format ", "json csv md todotxt"},
		{"todo export --format t", "todotxt"},
		{"todo import --", "--format"},
		{"todo doctor --", "--fix"},
		{"todo import --format ", "json csv md todotxt"},
		{"todo add ", ""},
		{"todo add --", ""},
		{"todo edit 1 ", ""},
		{"todo done ", "1 2 3"},
		{"todo done 2", "2"},
		{"todo remove ", "1 2 3"},
		{"todo restore ", "4"},
		{"todo restore 1", ""},
		{"todo trash ", ""},
		{"todo purge ", ""},
		{"todo edit ", "1 2 3"},
		{"todo tag ", "1 2 3"},
		{"todo untag ", "1 2 3"},
		{"todo tag 1 ", ""},
		{"todo move ", "1 2 3"},
		{"todo move 1 ", ""},
		{"todo repeat ", "1 2 3"},
		{"todo repeat 1 ", "daily weekly monthly every"},
		{"todo repeat 1 w", "weekly"},
		{"todo due ", "1 2 3"},
		// The flag is offered after the ID. At the first argument "todo due --"
		// offers nothing: the IDs replace the flags there (see the pull request).
		{"todo due 1 ", "--clear"},
		{"todo due 1 --", "--clear"},
		{"todo due 1 --c", "--clear"},
		{"todo due 1 x", ""},
	}
	path := writeList(t, "one", "two: with colon", "three")
	runCmd(t, path, "add", "four")
	if code, _, e := runCmd(t, path, "remove", "4"); code != 0 {
		t.Fatal(e)
	}
	wrapper := filepath.Join(t.TempDir(), "todo")
	sh := "#!/bin/sh\nTODO_TEST_AS_MAIN=1 TODO_FILE='" + path + "' exec '" + os.Args[0] + "' \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(sh), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		w := strings.Split(tt.line, " ")
		w[0] = wrapper
		prog := `source "$1"; COMP_WORDS=(` + strings.Join(quoteAll(w), " ") + `); COMP_CWORD=` +
			itoa(len(w)-1) + `; _todo; echo "${COMPREPLY[*]}"`
		out, err := exec.Command(bash, "-c", prog, "bash", f).Output()
		if err != nil {
			t.Fatalf("%q: %v", tt.line, err)
		}
		if got := strings.TrimSpace(string(out)); got != tt.want {
			t.Errorf("%q: COMPREPLY = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func quoteAll(w []string) []string {
	q := make([]string, len(w))
	for i, s := range w {
		q[i] = "'" + s + "'"
	}
	return q
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestZshAndFishCallTheTypedCommand(t *testing.T) {
	if z := script(t, "zsh"); !strings.Contains(z, `"${words[1]}" "${lst[@]}" __ids`) {
		t.Error("zsh does not call the first word")
	}
	if f := script(t, "fish"); !strings.Contains(f, "(commandline -opc)[1] (__todo_listarg) __ids") {
		t.Error("fish does not call the first word")
	}
}

func TestFishHelpRule(t *testing.T) {
	script, _ := completionScript("fish")
	want := "complete -c todo -n '__fish_seen_subcommand_from help; and test (count (__todo_tokens)) -eq 1' -a '" + words(commandNames()) + "'\n"
	if !strings.Contains(script, want) {
		t.Errorf("fish script lacks %q", want)
	}
}
