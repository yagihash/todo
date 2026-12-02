// Command todo is a simple todo list for the command line.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/yagihash/todo/internal/todo"
	"github.com/yagihash/todo/internal/tui"
)

// runTUI runs the terminal UI for the list until the user quits. Tests replace
// it so that no terminal is needed.
var runTUI = func(l *todo.List, path string) error {
	_, err := tea.NewProgram(tui.New(l, path)).Run()
	return err
}

// now is the clock of due and trash. Tests replace it so that no test depends on the
// real time.
var now = time.Now

func main() {
	os.Exit(start(os.Args[1:], os.Stdout, os.Stderr, todo.DefaultPath))
}

// listEnv is the environment variable that selects the list when --list is not
// given.
const listEnv = "TODO_LIST"

// start finds the path of the default list with defaultPath, picks the list
// (--list NAME before the command, else $TODO_LIST, else the default) and runs
// the command against it. An error of defaultPath is printed like any other
// error.
func start(args []string, stdout, stderr io.Writer, defaultPath func() (string, error)) int {
	todo.AutoBackup = os.Getenv("TODO_AUTOBACKUP") == "1"
	name, set := os.Getenv(listEnv), false
	if len(args) > 0 && (args[0] == "--list" || strings.HasPrefix(args[0], "--list=")) {
		set = true
		if v, ok := strings.CutPrefix(args[0], "--list="); ok {
			name, args = v, args[1:]
		} else if len(args) < 2 {
			fmt.Fprintln(stderr, "todo: --list needs a list name")
			return 2
		} else {
			name, args = args[1], args[2:]
		}
	}
	path, err := defaultPath()
	if err != nil {
		return fail(stderr, err)
	}
	if len(args) > 0 {
		switch args[0] {
		case "help", "version", "man", "completion", "__lists":
			return run(args, stdout, stderr, path)
		case "lists":
			// lists works on the default file and marks the selected list.
			if name == "" {
				name = todo.DefaultListName
			}
			if name != todo.DefaultListName {
				if _, err := todo.ListPath(path, name); err != nil {
					return fail(stderr, err)
				}
			}
			return listsCmd(args[1:], stdout, stderr, path, name)
		}
	}
	if (set || name != "") && name != todo.DefaultListName {
		if path, err = todo.ListPath(path, name); err != nil {
			return fail(stderr, err)
		}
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
	case "archive":
		return archive(args[1:], stdout, stderr, path)
	case "done":
		return done(args[1:], stdout, stderr, path)
	case "remove":
		return remove(args[1:], stdout, stderr, path)
	case "trash":
		return trash(args[1:], stdout, stderr, path)
	case "restore":
		return restore(args[1:], stdout, stderr, path)
	case "purge":
		return purge(args[1:], stdout, stderr, path)
	case "edit":
		return edit(args[1:], stdout, stderr, path)
	case "move":
		return move(args[1:], stdout, stderr, path)
	case "tag":
		return tagCmd("tag", args[1:], stdout, stderr, path)
	case "untag":
		return tagCmd("untag", args[1:], stdout, stderr, path)
	case "note":
		return noteCmd(args[1:], stdout, stderr, path)
	case "show":
		return show(args[1:], stdout, stderr, path)
	case "prio":
		return prio(args[1:], stdout, stderr, path)
	case "find":
		return find(args[1:], stdout, stderr, path)
	case "due":
		return due(args[1:], stdout, stderr, path)
	case "repeat":
		return repeatCmd(args[1:], stdout, stderr, path)
	case "stats":
		return stats(args[1:], stdout, stderr, path)
	case "export":
		return exportCmd(args[1:], stdout, stderr, path)
	case "import":
		return importCmd(args[1:], stdout, stderr, path)
	case "backup":
		return backupCmd(args[1:], stdout, stderr, path)
	case "restore-backup":
		return restoreBackupCmd(args[1:], stdout, stderr, path)
	case "doctor":
		return doctorCmd(args[1:], stdout, stderr, path)
	case "tui":
		return tuiCmd(args[1:], stderr, path)
	case "__ids":
		return ids(args[1:], stdout, path)
	case "__lists":
		return listNames(stdout, path)
	case "lists":
		// start calls listsCmd itself, to tell it which list is selected;
		// here path is taken as the default file.
		return listsCmd(args[1:], stdout, stderr, path, todo.DefaultListName)
	case "help":
		return help(args[1:], stdout, stderr)
	case "version":
		return versionCmd(args[1:], stdout, stderr)
	case "man":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "todo: man: expected no arguments")
			return 2
		}
		fmt.Fprint(stdout, manText())
		return 0
	case "completion":
		return completion(args[1:], stdout, stderr)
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

// formatListLine formats a task for list: formatWidth followed by its due date
// (when today is not nil) and its tags as
// " #a #b". The second space between the ID and the checkbox is the priority
// mark: "!" for high, "." for low, a space for normal.
func formatListLine(t todo.Task, width int, today *todo.Date) string {
	s := formatWidth(t, width)
	if m := prioMark(t.Priority); m != " " {
		i := strings.Index(s, "  [")
		s = s[:i+1] + m + s[i+2:]
	}
	if today != nil && !t.Due.IsZero() {
		s += " (due " + t.Due.String()
		if t.Overdue(*today) {
			s += " " + overdueMark
		}
		s += ")"
	}
	for _, tag := range t.Tags {
		s += " #" + tag
	}
	if today != nil {
		s += repeatMark(t)
	}
	return s
}

// repeatMark returns the mark of a task with a repeat rule, a space and the
// rule in brackets as in " [every 3d]", or "" for a task without one.
func repeatMark(t todo.Task) string {
	if t.Repeat == "" {
		return ""
	}
	return " [" + todo.Safe(t.Repeat) + "]"
}

// overdueMark is printed by list after the due date of an overdue task.
const overdueMark = "OVERDUE"

// prioMark returns the mark of list for a priority.
func prioMark(p string) string {
	switch p {
	case todo.PriorityHigh:
		return "!"
	case todo.PriorityLow:
		return "."
	}
	return " "
}

// prioRank orders priorities for --sort prio: high, normal, low.
func prioRank(p string) int {
	switch p {
	case todo.PriorityHigh:
		return 0
	case todo.PriorityLow:
		return 2
	}
	return 1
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
	var open, doneOnly, noSummary, overdueOnly, archived bool
	var dueBefore string
	var haveDueBefore bool
	var tags []string
	var prioFilter string
	var sortPrio bool
	usageErr := func(err error) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
		fmt.Fprint(stderr, usage)
		return 2
	}
	addTag := func(v string) error {
		tag, err := todo.NormalizeTag(v)
		if err != nil {
			return err
		}
		tags = append(tags, tag)
		return nil
	}
	setListOpt := func(name, v string) error {
		if name == "--sort" {
			if v != "prio" {
				return fmt.Errorf("list: --sort %q: use prio", v)
			}
			sortPrio = true
			return nil
		}
		switch v {
		case todo.PriorityHigh, todo.PriorityNormal, todo.PriorityLow:
			prioFilter = v
			return nil
		}
		return fmt.Errorf("list: --prio %q: use high, normal or low", v)
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--open":
			open = true
		case a == "--done":
			doneOnly = true
		case a == "--no-summary":
			noSummary = true
		case a == "--archived":
			archived = true
		case a == "--overdue":
			overdueOnly = true
		case a == "--due-before":
			if i+1 >= len(args) {
				return usageErr(fmt.Errorf("list: --due-before needs a value"))
			}
			i++
			dueBefore, haveDueBefore = args[i], true
		case strings.HasPrefix(a, "--due-before="):
			dueBefore, haveDueBefore = strings.TrimPrefix(a, "--due-before="), true
		case a == "--tag":
			if i+1 >= len(args) {
				return usageErr(fmt.Errorf("list: --tag needs a value"))
			}
			i++
			if err := addTag(args[i]); err != nil {
				return usageErr(fmt.Errorf("list: %w", err))
			}
		case strings.HasPrefix(a, "--tag="):
			if err := addTag(strings.TrimPrefix(a, "--tag=")); err != nil {
				return usageErr(fmt.Errorf("list: %w", err))
			}
		case a == "--prio" || a == "--sort":
			if i+1 >= len(args) {
				return usageErr(fmt.Errorf("list: %s needs a value", a))
			}
			i++
			if err := setListOpt(a, args[i]); err != nil {
				return usageErr(err)
			}
		case strings.HasPrefix(a, "--prio=") || strings.HasPrefix(a, "--sort="):
			name, v, _ := strings.Cut(a, "=")
			if err := setListOpt(name, v); err != nil {
				return usageErr(err)
			}
		case strings.HasPrefix(a, "-"):
			return fail(stderr, fmt.Errorf("list: unknown flag %q", a))
		default:
			return fail(stderr, fmt.Errorf("list: unexpected argument %q", a))
		}
	}
	if open && doneOnly {
		return fail(stderr, fmt.Errorf("list: --open and --done cannot be used together"))
	}
	if archived && (open || doneOnly || overdueOnly || haveDueBefore) {
		return usageErr(fmt.Errorf("list: --archived cannot be used with --open, --done, --overdue or --due-before"))
	}
	t0 := now()
	today, err := todo.ParseDue("today", t0)
	if err != nil {
		return fail(stderr, fmt.Errorf("list: %w", err))
	}
	var before todo.Date
	if haveDueBefore {
		if before, err = todo.ParseDue(dueBefore, t0); err != nil {
			return fail(stderr, fmt.Errorf("list: --due-before: %w", err))
		}
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	tasks := l.Tasks()
	if archived {
		tasks = l.Archived()
	}
	if overdueOnly || haveDueBefore {
		var shown []todo.Task
		for _, t := range tasks {
			if overdueOnly && !t.Overdue(today) {
				continue
			}
			if haveDueBefore && (t.Due.IsZero() || t.Due.Compare(before) >= 0) {
				continue
			}
			shown = append(shown, t)
		}
		tasks = shown
	}
	if len(tags) > 0 {
		var shown []todo.Task
		for _, t := range tasks {
			if hasAll(t.Tags, tags) {
				shown = append(shown, t)
			}
		}
		tasks = shown
	}
	if prioFilter != "" {
		var shown []todo.Task
		for _, t := range tasks {
			if prioMark(t.Priority) == prioMark(prioFilter) {
				shown = append(shown, t)
			}
		}
		tasks = shown
	}
	if sortPrio {
		slices.SortStableFunc(tasks, func(a, b todo.Task) int {
			return prioRank(a.Priority) - prioRank(b.Priority)
		})
	}
	if open || doneOnly {
		var shown []todo.Task
		for _, t := range tasks {
			if t.Done == doneOnly {
				shown = append(shown, t)
			}
		}
		w := idWidth(shown)
		for _, t := range shown {
			fmt.Fprintln(stdout, formatListLine(t, w, &today))
		}
		return 0
	}
	n := 0
	w := idWidth(tasks)
	for _, t := range tasks {
		fmt.Fprintln(stdout, formatListLine(t, w, &today))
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

// hasAll reports whether have contains every tag in want.
func hasAll(have, want []string) bool {
	for _, w := range want {
		if !slices.Contains(have, w) {
			return false
		}
	}
	return true
}

// find prints the tasks whose text contains every word, as list does, using
// the matching of todo.List.Find. It exits 0 when something matched and 1,
// without any output, when nothing did. No word or an unknown flag (an
// argument that starts with "-", before "--") is a usage error (exit 2).
func find(args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(err error) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
		fmt.Fprint(stderr, usage)
		return 2
	}
	var words []string
	for i, a := range args {
		if a == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		if len(a) > 1 && strings.HasPrefix(a, "-") {
			return usageErr(fmt.Errorf("find: unknown flag %q", a))
		}
		words = append(words, a)
	}
	if !slices.ContainsFunc(words, func(w string) bool { return w != "" }) {
		return usageErr(fmt.Errorf("find: expected at least one word"))
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	today, err := todo.ParseDue("today", now())
	if err != nil {
		return fail(stderr, fmt.Errorf("find: %w", err))
	}
	found := l.Find(words...)
	w := idWidth(found)
	for _, t := range found {
		fmt.Fprintln(stdout, formatListLine(t, w, &today))
	}
	if len(found) == 0 {
		return 1
	}
	return 0
}

// errNothingToArchive ends the update of archive without a save.
var errNothingToArchive = errors.New("nothing to archive")

// archive moves every done task to the archive. Arguments are a usage error.
func archive(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "todo:", todo.Safe(fmt.Sprintf("archive: unexpected argument %q", args[0])))
		fmt.Fprint(stderr, usage)
		return 2
	}
	n := 0
	err := todo.Update(path, func(l *todo.List) error {
		n = len(l.Archive())
		if n == 0 {
			return errNothingToArchive
		}
		return nil
	})
	if err != nil && !errors.Is(err, errNothingToArchive) {
		return fail(stderr, err)
	}
	word := "tasks"
	if n == 1 {
		word = "task"
	}
	fmt.Fprintf(stdout, "archived %d %s\n", n, word)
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
	var next *todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		before := len(l.Tasks())
		if t, err = l.SetDone(id, true); err != nil {
			return err
		}
		// A repeating task adds the next one right after itself.
		if tasks := l.Tasks(); len(tasks) > before {
			for i, x := range tasks {
				if x.ID == id && i+1 < len(tasks) {
					n := tasks[i+1]
					next = &n
				}
			}
		}
		return nil
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	if next != nil {
		today, err := todo.ParseDue("today", now())
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintln(stdout, "next: "+formatListLine(*next, 0, &today))
	}
	return 0
}

// repeatCmd sets or clears the repeat rule of a task: repeat ID RULE or
// repeat ID --off. RULE is one argument ("every 3d") or several that are
// joined with a space (every 3d). A missing ID or rule, an ID that is not a
// number, both a rule and --off or an unknown flag is a usage error (exit 2).
// An invalid rule or an unknown ID exits with 1 and leaves the file as it was.
func repeatCmd(args []string, stdout, stderr io.Writer, path string) int {
	var pos []string
	off := false
	for _, a := range args {
		switch {
		case a == "--off":
			off = true
		case strings.HasPrefix(a, "--"):
			return usageFail(stderr, fmt.Sprintf("repeat: unknown flag %q", a))
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) == 0 {
		return usageFail(stderr, "repeat: expected an ID")
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return usageFail(stderr, fmt.Sprintf("repeat: invalid ID %q", pos[0]))
	}
	if off && len(pos) > 1 {
		return usageFail(stderr, "repeat: a rule and --off cannot be used together")
	}
	if !off && len(pos) < 2 {
		return usageFail(stderr, "repeat: expected a rule or --off")
	}
	rule := strings.Join(pos[1:], " ")
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		if off {
			t, err = l.ClearRepeat(id)
		} else {
			t, err = l.SetRepeat(id, rule)
		}
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	today, err := todo.ParseDue("today", now())
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, formatListLine(t, 0, &today))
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

// usageFail prints the error and the usage and returns 2.
func usageFail(stderr io.Writer, msg string) int {
	fmt.Fprintln(stderr, "todo:", todo.Safe(msg))
	fmt.Fprint(stderr, usage)
	return 2
}

// trash lists the removed tasks, oldest removal first, with the local date of
// the removal. An empty trash prints nothing. Arguments are a usage error.
func trash(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) > 0 {
		return usageFail(stderr, fmt.Sprintf("trash: unexpected argument %q", args[0]))
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	tr := l.Trash()
	tasks := make([]todo.Task, len(tr))
	for i, t := range tr {
		tasks[i] = t.Task
	}
	w := idWidth(tasks)
	loc := now().Location()
	for _, t := range tr {
		fmt.Fprintf(stdout, "%*d  %s  %s\n", w, t.ID, t.RemovedAt.In(loc).Format("2006-01-02"), todo.Safe(t.Text))
	}
	return 0
}

// restore puts a trashed task back and prints it like add. A missing or
// non-numeric ID is a usage error; an unknown ID is an error (exit 1).
func restore(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) != 1 {
		return usageFail(stderr, "restore: expected exactly one ID")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return usageFail(stderr, fmt.Sprintf("restore: invalid ID %q", args[0]))
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.Restore(id)
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

// purge empties the trash and prints how many tasks it dropped.
func purge(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) > 0 {
		return usageFail(stderr, fmt.Sprintf("purge: unexpected argument %q", args[0]))
	}
	n := 0
	err := todo.Update(path, func(l *todo.List) error {
		n = l.Purge()
		return nil
	})
	if err != nil {
		return fail(stderr, err)
	}
	word := "tasks"
	if n == 1 {
		word = "task"
	}
	fmt.Fprintf(stdout, "purged %d %s\n", n, word)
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

// tagCmd runs tag or untag: the first argument is the ID, the rest are tags.
// A missing ID, a missing tag or an ID that is not a number is a usage error:
// the message and the usage go to stderr and the exit code is 2.
func tagCmd(name string, args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(err error) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
		fmt.Fprint(stderr, usage)
		return 2
	}
	if len(args) < 2 {
		return usageErr(fmt.Errorf("%s: expected an ID and at least one tag", name))
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return usageErr(fmt.Errorf("%s: invalid ID %q", name, args[0]))
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		if name == "tag" {
			t, err = l.Tag(id, args[1:]...)
		} else {
			t, err = l.Untag(id, args[1:]...)
		}
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, format(t))
	return 0
}

// prio sets the priority of a task: prio ID high|normal|low. A missing
// argument or an ID that is not a number is a usage error (exit 2).
func prio(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "todo: prio: expected an ID and high, normal or low")
		fmt.Fprint(stderr, usage)
		return 2
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "todo: prio: invalid ID %q\n", todo.Safe(args[0]))
		fmt.Fprint(stderr, usage)
		return 2
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.SetPriority(id, args[1])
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
		if reflect.DeepEqual(before, l.Tasks()) {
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

// help prints the usage, or the help of one command, on standard output.
// An unknown command or too many arguments exit with 2.
func help(args []string, stdout, stderr io.Writer) int {
	switch len(args) {
	case 0:
		fmt.Fprint(stdout, usage)
		return 0
	case 1:
		text, ok := helpText(args[0])
		if !ok {
			fmt.Fprintf(stderr, "todo: unknown command %q\n", todo.Safe(args[0]))
			return 2
		}
		fmt.Fprint(stdout, text)
		return 0
	}
	fmt.Fprintln(stderr, "todo: help: expected at most one command")
	return 2
}

func completion(args []string, stdout, stderr io.Writer) int {
	names := strings.Join(shells, ", ")
	if len(args) != 1 {
		return fail(stderr, fmt.Errorf("completion: expected one shell (%s)", names))
	}
	script, ok := completionScript(args[0])
	if !ok {
		return fail(stderr, fmt.Errorf("completion: unknown shell %q (expected one of %s)", args[0], names))
	}
	fmt.Fprint(stdout, script)
	return 0
}

// listNames is the helper of the completion scripts: it prints the names of
// the named lists, one per line, and nothing when they cannot be listed. path
// must be the default file, so start gives it the default path for __lists.
func listNames(stdout io.Writer, path string) int {
	infos, err := todo.Lists(path)
	if err != nil {
		return 0
	}
	for _, i := range infos[1:] {
		fmt.Fprintln(stdout, i.Name)
	}
	return 0
}

// idTextWidth is the number of runes of a task that ids prints.
const idTextWidth = 60

// ids is the helper of the completion scripts. It prints the ID and the text
// of each task as ID<TAB>text, in the order of the list, with the text made
// safe and cut to one line. It only reads the file, and prints nothing and
// succeeds when the file cannot be read, so that a broken file does not spoil
// the completion.
func ids(args []string, stdout io.Writer, path string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		for _, c := range commands {
			if c.name == idsCommand {
				fmt.Fprintf(stdout, "usage: todo %s\n%s\n", c.name, strings.Join(c.desc, "\n"))
			}
		}
		return 0
	}
	l, err := todo.Load(path)
	if err != nil {
		return 0
	}
	tasks := l.Tasks()
	if len(args) == 1 && args[0] == idsTrash {
		tasks = nil
		for _, t := range l.Trash() {
			tasks = append(tasks, t.Task)
		}
	}
	for _, t := range tasks {
		fmt.Fprintf(stdout, "%d\t%s\n", t.ID, oneLine(t.Text))
	}
	return 0
}

// oneLine makes text safe to print and cuts it to idTextWidth runes. The line
// and paragraph separators, which Safe leaves, count as unsafe here.
func oneLine(text string) string {
	rs := []rune(todo.Safe(text))
	for i, r := range rs {
		if r == '\u2028' || r == '\u2029' {
			rs[i] = '\uFFFD'
		}
	}
	if len(rs) > idTextWidth {
		rs = append(rs[:idTextWidth-1], '…')
	}
	return string(rs)
}

// stdin is where note reads the note from without --text. Tests replace it.
var stdin io.Reader = os.Stdin

// noteReadSlack is how much more than MaxNoteLen note reads from standard
// input, so that trailing newlines do not count against the limit.
const noteReadSlack = 4096

// noteCmd runs note: todo note ID [--text TEXT]. Without --text the note is
// read from standard input up to EOF; an empty TEXT clears the note. A missing
// ID, an ID that is not a number or an unknown flag is a usage error (exit 2).
func noteCmd(args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(err error) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
		fmt.Fprint(stderr, usage)
		return 2
	}
	var idArg string
	var text string
	haveText, haveID := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--text":
			if i+1 >= len(args) {
				return usageErr(fmt.Errorf("note: --text needs a value"))
			}
			i++
			text, haveText = args[i], true
		case strings.HasPrefix(a, "--text="):
			text, haveText = strings.TrimPrefix(a, "--text="), true
		case strings.HasPrefix(a, "-"):
			return usageErr(fmt.Errorf("note: unknown flag %q", a))
		case haveID:
			return usageErr(fmt.Errorf("note: unexpected argument %q", a))
		default:
			idArg, haveID = a, true
		}
	}
	if !haveID {
		return usageErr(fmt.Errorf("note: expected an ID"))
	}
	id, err := strconv.Atoi(idArg)
	if err != nil {
		return usageErr(fmt.Errorf("note: invalid ID %q", idArg))
	}
	if !haveText {
		limit := int64(todo.MaxNoteLen + noteReadSlack)
		b, err := io.ReadAll(io.LimitReader(stdin, limit+1))
		if err != nil {
			return fail(stderr, fmt.Errorf("note: reading standard input: %w", err))
		}
		if int64(len(b)) > limit {
			return fail(stderr, fmt.Errorf("note: the note is longer than %d bytes: %w", todo.MaxNoteLen, todo.ErrNoteTooLong))
		}
		text = string(b)
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		t, err = l.SetNote(id, text)
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	if t.Note == "" {
		fmt.Fprintf(stdout, "cleared the note of task %d\n", t.ID)
	} else {
		fmt.Fprintf(stdout, "saved the note of task %d\n", t.ID)
	}
	return 0
}

// show prints a task as list does, then its note, each line indented by 4
// spaces.
func show(args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(err error) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
		fmt.Fprint(stderr, usage)
		return 2
	}
	if len(args) != 1 {
		return usageErr(fmt.Errorf("show: expected exactly one ID"))
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return usageErr(fmt.Errorf("show: invalid ID %q", args[0]))
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	for _, t := range l.Tasks() {
		if t.ID != id {
			continue
		}
		line := formatListLine(t, 0, nil)
		if !t.Due.IsZero() {
			line += " (due " + t.Due.String() + ")"
		}
		line += repeatMark(t)
		fmt.Fprintln(stdout, line)
		if t.Note != "" {
			for _, line := range strings.Split(t.Note, "\n") {
				fmt.Fprintln(stdout, "    "+todo.Safe(line))
			}
		}
		return 0
	}
	return fail(stderr, fmt.Errorf("task %d: %w", id, todo.ErrNotFound))
}

// due sets or clears the due date of a task: due ID DATE or due ID --clear.
// A missing ID or DATE, an ID that is not a number, both DATE and --clear or
// an unknown flag is a usage error (exit 2). An invalid DATE or an unknown ID
// exits with 1 and leaves the file as it was.
func due(args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(err error) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(err.Error()))
		fmt.Fprint(stderr, usage)
		return 2
	}
	var pos []string
	clear := false
	for _, a := range args {
		switch {
		case a == "--clear":
			clear = true
		case strings.HasPrefix(a, "--"):
			return usageErr(fmt.Errorf("due: unknown flag %q", a))
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) == 0 {
		return usageErr(fmt.Errorf("due: expected an ID"))
	}
	id, err := strconv.Atoi(pos[0])
	if err != nil {
		return usageErr(fmt.Errorf("due: invalid ID %q", pos[0]))
	}
	if clear && len(pos) > 1 {
		return usageErr(fmt.Errorf("due: a date and --clear cannot be used together"))
	}
	if !clear && len(pos) < 2 {
		return usageErr(fmt.Errorf("due: expected a date or --clear"))
	}
	if len(pos) > 2 {
		return usageErr(fmt.Errorf("due: unexpected argument %q", pos[2]))
	}
	var date todo.Date
	if !clear {
		if date, err = todo.ParseDue(pos[1], now()); err != nil {
			return fail(stderr, fmt.Errorf("due: %w", err))
		}
	}
	var t todo.Task
	err = todo.Update(path, func(l *todo.List) (err error) {
		if clear {
			t, err = l.ClearDue(id)
		} else {
			t, err = l.SetDue(id, date)
		}
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	if clear {
		fmt.Fprintf(stdout, "cleared the due date of task %d\n", t.ID)
	} else {
		fmt.Fprintf(stdout, "task %d is due %s\n", t.ID, t.Due)
	}
	return 0
}

// stats prints the counts of the tasks (todo.List.Stats) as a table, or as one
// JSON object with --json. Overdue is counted against now, the clock of list.
// An argument other than --json is a usage error (exit 2).
func stats(args []string, stdout, stderr io.Writer, path string) int {
	asJSON := false
	width := statsDefaultWidth()
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--json" {
			asJSON = true
			continue
		}
		var msg string
		if v, ok := strings.CutPrefix(a, "--width="); ok || a == "--width" {
			if !ok {
				if i+1 < len(args) {
					i++
					v = args[i]
				} else {
					v = ""
				}
			}
			if n, err := strconv.Atoi(v); err == nil && n >= statsMinWidth && n <= statsMaxWidth {
				width = n
				continue
			}
			msg = fmt.Sprintf("stats: --width needs an integer from %d to %d, got %q", statsMinWidth, statsMaxWidth, v)
		} else if len(a) > 1 && strings.HasPrefix(a, "-") {
			msg = fmt.Sprintf("stats: unknown flag %q", a)
		} else {
			msg = fmt.Sprintf("stats: unexpected argument %q", a)
		}
		fmt.Fprintln(stderr, "todo:", todo.Safe(msg))
		fmt.Fprint(stderr, usage)
		return 2
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	s := l.Stats(now())
	if asJSON {
		type tagJSON struct {
			Tag   string `json:"tag"`
			Count int    `json:"count"`
		}
		out := struct {
			Total   int       `json:"total"`
			Done    int       `json:"done"`
			Open    int       `json:"open"`
			Overdue int       `json:"overdue"`
			Tags    []tagJSON `json:"tags"`
		}{s.Total, s.Done, s.Open, s.Overdue, []tagJSON{}}
		for _, tc := range s.Tags {
			out.Tags = append(out.Tags, tagJSON{tc.Tag, tc.Count})
		}
		b, err := json.Marshal(out)
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "%s\n", b)
		return 0
	}
	type row struct {
		label string
		n     int
	}
	rows := []row{{"total", s.Total}, {"done", s.Done}, {"open", s.Open}, {"overdue", s.Overdue}}
	for _, tc := range s.Tags {
		rows = append(rows, row{"#" + todo.Safe(tc.Tag), tc.Count})
	}
	lw, nw := 0, 0
	for _, r := range rows {
		lw = max(lw, ansi.StringWidth(r.label))
		nw = max(nw, len(strconv.Itoa(r.n)))
	}
	// The longest bar (count == total) fills what is left of the width after
	// the label, two spaces, the count and one space. A label so long that
	// nothing is left gets no bars.
	barMax := max(width-lw-2-nw-1, 0)
	for _, r := range rows {
		pad := strings.Repeat(" ", lw-ansi.StringWidth(r.label))
		line := fmt.Sprintf("%s%s  %*d", r.label, pad, nw, r.n)
		if r.label != "total" && r.n > 0 && s.Total > 0 && barMax > 0 {
			line += " " + strings.Repeat("█", max(r.n*barMax/s.Total, 1))
		}
		fmt.Fprintln(stdout, line)
	}
	return 0
}

const (
	statsMinWidth = 20
	statsMaxWidth = 1000
)

// statsDefaultWidth is the width of the stats bars without --width: COLUMNS
// when it is a valid integer from statsMinWidth to statsMaxWidth, else 80. The standard
// library cannot ask the terminal for its size portably.
func statsDefaultWidth() int {
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n >= statsMinWidth && n <= statsMaxWidth {
		return n
	}
	return 80
}

// exportCmd writes the list to stdout in the format given by --format (json by
// default). Like list, it only reads the file.
func exportCmd(args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(msg string) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(msg))
		return 2
	}
	format := "json"
	for i := 0; i < len(args); i++ {
		a := args[i]
		v, ok := strings.CutPrefix(a, "--format=")
		switch {
		case ok:
		case a == "--format":
			if i+1 >= len(args) {
				return usageErr("export: --format needs a value (" + strings.Join(todo.ExportFormats, ", ") + ")")
			}
			i++
			v = args[i]
		case len(a) > 1 && strings.HasPrefix(a, "-"):
			return usageErr(fmt.Sprintf("export: unknown flag %q", a))
		default:
			return usageErr(fmt.Sprintf("export: unexpected argument %q", a))
		}
		format = v
	}
	if !slices.Contains(todo.ExportFormats, format) {
		return usageErr(fmt.Sprintf("export: unknown format %q (valid: %s)", format, strings.Join(todo.ExportFormats, ", ")))
	}
	l, err := todo.Load(path)
	if err != nil {
		return fail(stderr, err)
	}
	var buf bytes.Buffer
	if err := todo.Export(&buf, l, format); err != nil {
		return fail(stderr, err)
	}
	if _, err := stdout.Write(buf.Bytes()); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// backupCmd copies the save file to a backup named with the current time and
// prints its path; with --list it prints the existing backups instead, newest
// first. Other arguments are a usage error.
func backupCmd(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "--list") {
		return usageFail(stderr, fmt.Sprintf("backup: unexpected argument %q", args[len(args)-1]))
	}
	if len(args) == 1 {
		list, err := todo.Backups(path)
		if err != nil {
			return fail(stderr, err)
		}
		for _, b := range list {
			fmt.Fprintf(stdout, "%s  %s\n", b.Time.Format("2006-01-02 15:04:05"), todo.Safe(b.Path))
		}
		return 0
	}
	dest, err := todo.Backup(path, now())
	if err != nil {
		if dest == "" {
			return fail(stderr, err)
		}
		// The backup exists; only removing an old one failed.
		fmt.Fprintln(stdout, todo.Safe(dest))
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, todo.Safe(dest))
	return 0
}

// restoreBackupCmd replaces the save file with the backup named by the
// argument. A missing or an extra argument is a usage error.
func restoreBackupCmd(args []string, stdout, stderr io.Writer, path string) int {
	if len(args) == 0 {
		return usageFail(stderr, "restore-backup: missing FILE")
	}
	if len(args) > 1 {
		return usageFail(stderr, fmt.Sprintf("restore-backup: unexpected argument %q", args[1]))
	}
	if err := todo.RestoreBackup(path, args[0]); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// importFormats maps the extension of a file to the format it is read as.
var importFormats = map[string]string{".json": "json", ".csv": "csv", ".md": "md", ".txt": "todotxt"}

// importCmd adds the tasks of FILE to the list, in the format given by --format
// or by the extension of FILE. A wrong number of arguments, an unknown flag
// and an extension with no --format are usage errors; any other error leaves
// the save file unchanged.
func importCmd(args []string, stdout, stderr io.Writer, path string) int {
	usageErr := func(msg string) int {
		fmt.Fprintln(stderr, "todo:", todo.Safe(msg))
		return 2
	}
	var file, format string
	haveFile, haveFormat := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		v, ok := strings.CutPrefix(a, "--format=")
		switch {
		case ok:
			format, haveFormat = v, true
		case a == "--format":
			if i+1 >= len(args) {
				return usageErr("import: --format needs a value (" + strings.Join(todo.ExportFormats, ", ") + ")")
			}
			i++
			format, haveFormat = args[i], true
		case len(a) > 1 && strings.HasPrefix(a, "-"):
			return usageErr(fmt.Sprintf("import: unknown flag %q", a))
		case haveFile:
			return usageErr(fmt.Sprintf("import: unexpected argument %q", a))
		default:
			file, haveFile = a, true
		}
	}
	if !haveFile {
		return usageErr("import: missing FILE")
	}
	if !haveFormat {
		f, ok := importFormats[strings.ToLower(filepath.Ext(file))]
		if !ok {
			return usageErr(fmt.Sprintf("import: cannot tell the format of %q from its extension (use --format %s)", file, strings.Join(todo.ExportFormats, "|")))
		}
		format = f
	}
	in, err := os.Open(file)
	if err != nil {
		return fail(stderr, err)
	}
	defer in.Close()
	var added, skipped int
	err = todo.Update(path, func(l *todo.List) (err error) {
		added, skipped, err = todo.Import(in, l, format)
		return err
	})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "imported %d, skipped %d\n", added, skipped)
	return 0
}

// doctorCmd lists the problems of the save file, and with --fix repairs the
// fixable ones. It prints only the codes and the safe messages of the
// problems. It exits with 1 when a problem is left, and with 2 for a usage
// error.
func doctorCmd(args []string, stdout, stderr io.Writer, path string) int {
	fix := false
	for _, a := range args {
		switch {
		case a == "--fix":
			fix = true
		case len(a) > 1 && strings.HasPrefix(a, "-"):
			fmt.Fprintln(stderr, "todo:", todo.Safe(fmt.Sprintf("doctor: unknown flag %q", a)))
			return 2
		default:
			fmt.Fprintln(stderr, "todo:", todo.Safe(fmt.Sprintf("doctor: unexpected argument %q", a)))
			return 2
		}
	}
	var fixErr error
	if fix {
		var fixed []todo.Problem
		fixed, fixErr = todo.Fix(path)
		for _, p := range fixed {
			fmt.Fprintf(stdout, "fixed %s: %s\n", p.Code, p.Safe)
		}
	}
	problems, err := todo.Check(path)
	if fixErr != nil {
		return fail(stderr, fixErr)
	}
	if err != nil {
		return fail(stderr, err)
	}
	if len(problems) == 0 {
		if !fix {
			fmt.Fprintln(stdout, "no problems")
		} else {
			fmt.Fprintln(stdout, "no problems left")
		}
		return 0
	}
	for _, p := range problems {
		line := p.Code + ": " + p.Safe
		if p.Fixable {
			line += " (fixable)"
		}
		fmt.Fprintln(stdout, line)
	}
	return 1
}

// listsCmd is todo lists, todo lists new NAME, todo lists rename OLD NEW and
// todo lists delete NAME [--force]. defaultPath is the default file and
// selected the name of the list that --list or TODO_LIST picks, which lists
// marks with a *.
func listsCmd(args []string, stdout, stderr io.Writer, defaultPath string, selected string) int {
	var pos []string
	force := false
	for _, a := range args {
		switch {
		case a == "--force":
			force = true
		case strings.HasPrefix(a, "-") && a != "-":
			return usageFail(stderr, fmt.Sprintf("lists: unrecognized flag %q", a))
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) == 0 {
		if force {
			return usageFail(stderr, "lists: --force goes with delete")
		}
		return listLists(stdout, stderr, defaultPath, selected)
	}
	sub, rest := pos[0], pos[1:]
	want := map[string]int{"new": 1, "rename": 2, "delete": 1}
	n, ok := want[sub]
	switch {
	case !ok:
		return usageFail(stderr, fmt.Sprintf("lists: unknown subcommand %q", sub))
	case len(rest) < n:
		return usageFail(stderr, "lists "+sub+": missing argument")
	case len(rest) > n:
		return usageFail(stderr, fmt.Sprintf("lists %s: unexpected argument %q", sub, rest[n]))
	case force && sub != "delete":
		return usageFail(stderr, "lists: --force goes with delete")
	}
	switch sub {
	case "new":
		return newList(stdout, stderr, defaultPath, rest[0])
	case "rename":
		if err := todo.RenameList(defaultPath, rest[0], rest[1]); err != nil {
			return fail(stderr, fmt.Errorf("lists rename: %w", err))
		}
		return 0
	}
	return deleteList(stderr, defaultPath, rest[0], force)
}

// listLists prints one line per list: a * for the selected one, the name, and
// the number of open and done tasks.
func listLists(stdout, stderr io.Writer, defaultPath, selected string) int {
	infos, err := todo.Lists(defaultPath)
	if err != nil {
		return fail(stderr, err)
	}
	done := make([]int, len(infos))
	nameW, openW, doneW := 0, 1, 1
	for i, in := range infos {
		l, err := todo.Load(in.Path)
		if err != nil {
			return fail(stderr, err)
		}
		for _, t := range l.Tasks() {
			if t.Done {
				done[i]++
			}
		}
		nameW = max(nameW, len(in.Name))
		openW = max(openW, len(strconv.Itoa(in.Open)))
		doneW = max(doneW, len(strconv.Itoa(done[i])))
	}
	for i, in := range infos {
		mark := " "
		if in.Name == selected {
			mark = "*"
		}
		fmt.Fprintf(stdout, "%s %-*s  %*d open  %*d done\n", mark, nameW, todo.Safe(in.Name), openW, in.Open, doneW, done[i])
	}
	return 0
}

// newList creates an empty list file; an existing list is an error.
func newList(stdout, stderr io.Writer, defaultPath, name string) int {
	if err := todo.CheckListName(name); err != nil {
		return fail(stderr, fmt.Errorf("lists new: %w", err))
	}
	p, err := todo.ListPath(defaultPath, name)
	if err != nil {
		return fail(stderr, err)
	}
	err = todo.Update(p, func(*todo.List) error {
		if _, err := os.Lstat(p); err == nil {
			return fmt.Errorf("list %q: %w", name, todo.ErrListExists)
		}
		return nil
	})
	if err != nil {
		return fail(stderr, fmt.Errorf("lists new: %w", err))
	}
	return 0
}

// deleteList deletes a list; one that still has tasks (open, done, archived
// or trashed) needs force.
func deleteList(stderr io.Writer, defaultPath, name string, force bool) int {
	p, err := todo.ListPath(defaultPath, name)
	if err != nil {
		return fail(stderr, fmt.Errorf("lists delete: %w", err))
	}
	if !force {
		l, err := todo.Load(p)
		if err != nil {
			return fail(stderr, fmt.Errorf("lists delete: %w", err))
		}
		if n := len(l.Tasks()) + len(l.Archived()) + len(l.Trash()); n > 0 {
			noun := "tasks"
			if n == 1 {
				noun = "task"
			}
			return fail(stderr, fmt.Errorf("lists delete: list %q still has %d %s (use --force)", name, n, noun))
		}
	}
	if err := todo.DeleteList(defaultPath, name); err != nil {
		return fail(stderr, fmt.Errorf("lists delete: %w", err))
	}
	return 0
}
