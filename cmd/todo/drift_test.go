package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/yagihash/todo/internal/todo"
)

// What the program accepts is read from the source of main.go, not from the
// table of commands that the scripts are built from: a test against the table
// could not notice a command that run handles but the table lacks. The
// commands are the cases of the switch in run, the flags are the "--..."
// strings of main.go. The usage text, which the program prints, is checked
// too, and so are the commands and flags that the scripts offer, by running
// the program with them.

// programSurface returns the commands (without the hidden helper) and the
// flags of main.go.
func programSurface(t *testing.T) (cmds, flags []string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "run" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			idx, ok := sw.Tag.(*ast.IndexExpr)
			if !ok {
				return true
			}
			if x, ok := idx.X.(*ast.Ident); !ok || x.Name != "args" {
				return true
			}
			for _, s := range sw.Body.List {
				cc, ok := s.(*ast.CaseClause)
				if !ok {
					continue
				}
				for _, e := range cc.List {
					if lit, ok := e.(*ast.BasicLit); ok {
						cmds = append(cmds, mustUnquote(t, lit.Value))
					}
				}
			}
			return false
		})
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s := mustUnquote(t, lit.Value); regexp.MustCompile(`^--[a-z][a-z-]*$`).MatchString(s) {
				if !slices.Contains(flags, s) {
					flags = append(flags, s)
				}
			}
		}
		return true
	})
	// The hidden helper and its --help are not meant for people.
	cmds = slices.DeleteFunc(cmds, func(s string) bool { return s == idsCommand || s == listsCommand })
	flags = slices.DeleteFunc(flags, func(s string) bool { return s == "--help" })
	if len(cmds) == 0 {
		t.Fatal("found no commands in run")
	}
	sort.Strings(cmds)
	sort.Strings(flags)
	return cmds, flags
}

func mustUnquote(t *testing.T, s string) string {
	t.Helper()
	u, err := strconv.Unquote(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// offered is what a script completes: the commands, and the flags of each.
type offered struct {
	cmds  []string
	flags map[string][]string
}

var (
	reWords = regexp.MustCompile(`(?:compgen -W "|compadd -- )([^"\n]*)`)
	reArm   = regexp.MustCompile(`(?m)^    (\w+)\)\n((?:      .*\n)*?)      ;;`)
	reFishC = regexp.MustCompile(`__todo_use_subcommand -a '([^']*)'`)
	reFishF = regexp.MustCompile(`__fish_seen_subcommand_from (\w+)' -l (\S+)`)
)

var reFlag = regexp.MustCompile(`--[a-z][a-z-]*`)

func flagsIn(s string) []string {
	var out []string
	for _, w := range reFlag.FindAllString(s, -1) {
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func parseScript(t *testing.T, shell, s string) offered {
	t.Helper()
	o := offered{flags: map[string][]string{}}
	if shell == "fish" {
		m := reFishC.FindStringSubmatch(s)
		if m == nil {
			t.Fatal("fish: no list of commands")
		}
		o.cmds = strings.Fields(m[1])
		for _, m := range reFishF.FindAllStringSubmatch(s, -1) {
			o.flags[m[1]] = append(o.flags[m[1]], "--"+m[2])
		}
	} else {
		m := reWords.FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("%s: no list of commands", shell)
		}
		o.cmds = strings.Fields(m[1])
		for _, m := range reArm.FindAllStringSubmatch(s, -1) {
			if fl := flagsIn(m[2]); len(fl) > 0 {
				o.flags[m[1]] = fl
			}
		}
	}
	sort.Strings(o.cmds)
	return o
}

func diff(a, b []string) []string {
	var d []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			d = append(d, x)
		}
	}
	return d
}

func TestCompletionDoesNotDrift(t *testing.T) {
	stubTUI(t, func(*todo.List, string) error { return nil })
	cmds, flags := programSurface(t)

	// The usage text, which the program prints, names the same commands.
	var usageCmds []string
	for _, l := range strings.Split(usage, "\n") {
		if strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   ") {
			usageCmds = append(usageCmds, strings.Fields(l)[0])
		}
	}
	sort.Strings(usageCmds)
	if !slices.Equal(usageCmds, cmds) {
		t.Errorf("usage lists %v, the program handles %v", usageCmds, cmds)
	}

	for _, shell := range shells {
		o := parseScript(t, shell, script(t, shell))
		if d := diff(cmds, o.cmds); len(d) > 0 {
			t.Errorf("%s: the program has commands the script lacks: %v", shell, d)
		}
		if d := diff(o.cmds, cmds); len(d) > 0 {
			t.Errorf("%s: the script offers commands the program lacks: %v", shell, d)
		}
		var all []string
		for _, fl := range o.flags {
			all = append(all, fl...)
		}
		if d := diff(flags, all); len(d) > 0 {
			t.Errorf("%s: the program has flags the script lacks: %v", shell, d)
		}
		if d := diff(all, flags); len(d) > 0 {
			t.Errorf("%s: the script offers flags the program lacks: %v", shell, d)
		}
		// Run what the script offers: the program must accept it.
		for _, c := range o.cmds {
			var out, errb bytes.Buffer
			run([]string{c}, &out, &errb, t.TempDir()+"/todos.json")
			if strings.Contains(errb.String(), "unknown command") {
				t.Errorf("%s: the script offers %q, which the program does not know", shell, c)
			}
		}
		for c, fl := range o.flags {
			for _, f := range fl {
				var out, errb bytes.Buffer
				run([]string{c, f}, &out, &errb, t.TempDir()+"/todos.json")
				if strings.Contains(errb.String(), "unknown flag") {
					t.Errorf("%s: the script offers %s %s, which the program rejects", shell, c, f)
				}
			}
		}
	}
}
