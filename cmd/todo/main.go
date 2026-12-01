// Command todo is a simple todo list for the command line.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/yagihash/todo/internal/todo"
	"github.com/yagihash/todo/internal/tui"
)

const usage = `usage: todo <command> [arguments]

commands:
  add TEXT...      add a task
  list [--open|--done] [--no-summary]
                   list all tasks, only the open ones or only the done ones;
                   --no-summary leaves out the summary line
  done ID          mark a task as done
  remove ID        remove a task
  edit ID TEXT...  change the text of a task
  move ID POS      move a task to line POS of the list (counted from 1)
  tui              browse and tick off tasks in the terminal
`

// runTUI runs the terminal UI for the list until the user quits. Tests replace
// it so that no terminal is needed.
var runTUI = func(l *todo.List, path string) error {
	_, err := tea.NewProgram(tui.New(l, path)).Run()
	return err
}

func main() {
	os.Exit(start(os.Args[1:], os.Stdout, os.Stderr, todo.DefaultPath))
}

// start finds the path of the list with defaultPath and runs the command
// against it. An error of defaultPath is printed like any other error.
func start(args []string, stdout, stderr io.Writer, defaultPath func() (string, error)) int {
	path, err := defaultPath()
	if err != nil {
		return fail(stderr, err)
	}
	return run(args, stdout, stderr, path)
}

// run executes one command against the list stored at path and returns the
// exit code: 0 on success, 1 on an error, 2 when no command is given.
func run(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "add":
		return add(args[1:], stdout, stderr, path)
	case "list":
		return list(args[1:], stdout, stderr, path)
	case "done":
		return done(args[1:], stdout, stderr, path)
	case "remove":
		return remove(args[1:], stdout, stderr, path)
	case "edit":
		return edit(args[1:], stdout, stderr, path)
	case "move":
		return move(args[1:], stdout, stderr, path)
	case "tui":
		return tuiCmd(args[1:], stderr, path)
	default:
		fmt.Fprintf(stderr, "todo: unknown command %q\n", args[0])
		return 1
	}
}

func format(t todo.Task) string { return formatWidth(t, 0) }

// formatWidth formats a task with its ID right-aligned to width.
func formatWidth(t todo.Task, width int) string {
	mark := " "
	if t.Done {
		mark = "x"
	}
	return fmt.Sprintf("%*d  [%s] %s", width, t.ID, mark, todo.Safe(t.Text))
}

// idWidth returns the number of digits of the largest ID in tasks.
func idWidth(tasks []todo.Task) int {
	w := 0
	for _, t := range tasks {
		if n := len(strconv.Itoa(t.ID)); n > w {
			w = n
		}
	}
	return w
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
	return 1
}

func add(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) == 0 {
		return fail(stderr, fmt.Errorf("add: missing text"))
	}
	var t todo.Task
	err := todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.Add(strings.Join(args, " "))
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

func list(args []string, stdout, stderr io.Writer, path string) int {
	var open, doneOnly, noSummary bool
	for _, a := range args {
		switch {
		case a == "--open":
			open = true
		case a == "--done":
			doneOnly = true
		case a == "--no-summary":
			noSummary = true
		case strings.HasPrefix(a, "-"):
			return fail(stderr, fmt.Errorf("list: unknown flag %q", a))
		default:
			return fail(stderr, fmt.Errorf("list: unexpected argument %q", a))
		}
	}
	if open && doneOnly {
		return fail(stderr, fmt.Errorf("list: --open and --done cannot be used together"))
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	tasks := l.Tasks()
	if open || doneOnly {
		var shown []todo.Task
		for _, t := range tasks {
			if t.Done == doneOnly {
				shown = append(shown, t)
			}
		}
		w := idWidth(shown)
		for _, t := range shown {
			fmt.Fprintln(stdout, formatWidth(t, w))
		}
		return 0
	}
	n := 0
	w := idWidth(tasks)
	for _, t := range tasks {
		fmt.Fprintln(stdout, formatWidth(t, w))
		if t.Done {
			n++
		}
	}
	if len(tasks) > 0 && !noSummary {
		word := "tasks"
		if len(tasks) == 1 {
			word = "task"
		}
		fmt.Fprintf(stdout, "%d %s, %d done\n", len(tasks), word, n)
	}
	return 0
}

func done(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) != 1 {
		return fail(stderr, fmt.Errorf("done: expected exactly one ID"))
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fail(stderr, fmt.Errorf("done: invalid ID %q", args[0]))
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.SetDone(id, true)
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

func remove(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) != 1 {
		return fail(stderr, fmt.Errorf("remove: expected exactly one ID"))
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fail(stderr, fmt.Errorf("remove: invalid ID %q", args[0]))
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.Remove(id)
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

func edit(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) < 2 {
		return fail(stderr, fmt.Errorf("edit: expected an ID and the new text"))
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fail(stderr, fmt.Errorf("edit: invalid ID %q", args[0]))
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.Edit(id, strings.Join(args[1:], " "))
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

// errUnchanged stops Update before it saves when move changes nothing.
var errUnchanged = errors.New("unchanged")

func move(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) != 2 {
		return fail(stderr, fmt.Errorf("move: expected an ID and a position"))
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fail(stderr, fmt.Errorf("move: invalid ID %q", args[0]))
	}
	pos, err := strconv.Atoi(args[1])
	if err != nil {
		return fail(stderr, fmt.Errorf("move: invalid position %q", args[1]))
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		before := l.Tasks()
		if t, err = l.Move(id, pos); err != nil {
			return err
		}
		if slices.Equal(before, l.Tasks()) {
			return errUnchanged // already there: do not rewrite the file
		}
		return nil
	})
	if err != nil && !errors.Is(err, errUnchanged) {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

func tuiCmd(args []string, stderr io.Writer, path string) int {
	if len(args) != 0 {
		return fail(stderr, fmt.Errorf("tui: unexpected argument %q", args[0]))
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	if err := runTUI(l, path); err != nil {
		return fail(stderr, err)
	}
	return 0
}
