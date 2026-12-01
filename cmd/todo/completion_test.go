package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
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
		if !strings.Contains(usage, "  "+c.synopsis) {
			t.Errorf("usage lacks %q", c.synopsis)
		}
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
		{"todo ", "add list done remove edit move tui completion"},
		{"todo l", "list"},
		{"todo a", "add"},
		{"todo list --", "--open --done --no-summary"},
		{"todo list --n", "--no-summary"},
		{"todo completion ", "bash zsh fish"},
		{"todo completion z", "zsh"},
		{"todo completion bash ", ""},
		{"todo add ", ""},
		{"todo add --", ""},
		{"todo edit 1 ", ""},
	}
	for _, tt := range tests {
		w := strings.Split(tt.line, " ")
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
