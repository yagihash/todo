package main

import (
	"strings"

	"github.com/yagihash/todo/internal/todo"
)

// command describes one command of todo. The usage text and the completion
// scripts are both built from commands, so that they cannot differ.
type command struct {
	name     string
	synopsis string              // the command as shown in the usage, with its arguments
	desc     []string            // the description, one entry per line
	flags    []string            // the flags the command accepts
	args     []string            // the words that complete the first argument, if fixed
	cmdArg   bool                // the first argument is a command name
	ids      bool                // the first argument is a task ID, completed from the list
	idsFrom  string              // "trash" to complete the IDs from the trash instead of the list
	idArgs   []string            // the words that complete the argument after the ID
	flagVals map[string][]string // the words that complete the value of a flag
	files    bool                // the arguments are file names
	listSubs []string            // the subcommands whose argument is the name of a named list
	hidden   bool                // a helper for the scripts: not in the usage or the completions
}

// idsCommand is the hidden command that the scripts call to list the tasks.
const idsCommand = "__ids"

// listsCommand is the hidden command that the scripts call to list the names
// of the named lists.
const listsCommand = "__lists"

// idsTrash is the argument of idsCommand that lists the trashed tasks.
const idsTrash = "trash"

var shells = []string{"bash", "zsh", "fish"}

var commands = []command{
	{name: "add", synopsis: "add TEXT...", desc: []string{"add a task"}},
	{
		name:     "list",
		synopsis: "list [--open|--done] [--tag TAG]... [--prio P] [--sort prio] [--no-summary]",
		desc: []string{
			"list all tasks, only the open ones or only the done ones;",
			"--tag TAG shows only tasks with the tag (repeat it to require all);",
			"--prio P shows only tasks of priority high, normal or low;",
			"--sort prio shows high, then normal, then low;",
			"a high task is marked ! and a low one . before its checkbox;",
			"a due date is shown as (due YYYY-MM-DD), with OVERDUE added for an open task due before today;",
			"--overdue shows only open tasks due before today;",
			"--due-before DATE shows only tasks due before DATE (as in due);",
			"--archived shows the archived tasks (not with --open, --done, --overdue or --due-before);",
			"--no-summary leaves out the summary line",
		},
		flags: []string{"--open", "--done", "--tag", "--prio", "--sort", "--overdue", "--due-before", "--archived", "--no-summary"},
	},
	{name: "archive", synopsis: "archive", desc: []string{"move every done task to the archive"}},
	{name: "done", ids: true, synopsis: "done ID", desc: []string{"mark a task as done"}},
	{name: "remove", ids: true, synopsis: "remove ID", desc: []string{"remove a task (it stays in the trash for 30 days)"}},
	{name: "trash", synopsis: "trash", desc: []string{"list the removed tasks with the date they were removed"}},
	{name: "restore", ids: true, idsFrom: idsTrash, synopsis: "restore ID", desc: []string{"put a task from the trash back in the list"}},
	{name: "purge", synopsis: "purge", desc: []string{"empty the trash for good"}},
	{name: "edit", ids: true, synopsis: "edit ID TEXT...", desc: []string{"change the text of a task"}},
	{name: "move", ids: true, synopsis: "move ID POS", desc: []string{"move a task to line POS of the list (counted from 1)"}},
	{name: "tag", ids: true, synopsis: "tag ID TAG...", desc: []string{"add tags to a task"}},
	{name: "untag", ids: true, synopsis: "untag ID TAG...", desc: []string{"remove tags from a task"}},
	{
		name:     "note",
		ids:      true,
		synopsis: "note ID [--text TEXT]",
		desc: []string{
			"set the note of a task to TEXT, or to what is read from",
			"standard input; an empty TEXT clears it",
		},
		flags: []string{"--text"},
	},
	{name: "show", ids: true, synopsis: "show ID", desc: []string{"show a task with its note"}},
	{name: "prio", ids: true, synopsis: "prio ID P", desc: []string{"set the priority of a task to high, normal or low"}},
	{
		name:     "find",
		synopsis: "find WORD...",
		desc: []string{
			"show the tasks whose text contains every WORD, ignoring case;",
			"exits with 1 and prints nothing when no task matches",
		},
	},
	{
		name:     "due",
		ids:      true,
		synopsis: "due ID DATE|--clear",
		desc: []string{
			"set the due date of a task: YYYY-MM-DD, today, tomorrow, +Nd or",
			"mon to sun (the next such day); --clear removes it",
		},
		flags: []string{"--clear"},
	},
	{
		name:     "repeat",
		ids:      true,
		synopsis: "repeat ID RULE|--off",
		desc: []string{
			"make a task repeat: RULE is daily, weekly, monthly or every Nd (N from 1 to 365),",
			"as two words or one quoted argument; when it is done, the next one is added;",
			"--off turns repeating off",
		},
		flags:  []string{"--off"},
		idArgs: []string{"daily", "weekly", "monthly", "every"},
	},
	{
		name:     "stats",
		synopsis: "stats [--json] [--width N]",
		desc: []string{
			"count the tasks: total, done, open, overdue and per tag;",
			"--json prints one JSON object instead of a table;",
			"--width N (20 to 1000) sizes the bars, default COLUMNS or 80",
		},
		flags: []string{"--json", "--width"},
	},
	{
		name:     "export",
		synopsis: "export [--format F]",
		desc: []string{
			"write the list to standard output as json (the default), csv, md or todotxt",
		},
		flags:    []string{"--format"},
		flagVals: map[string][]string{"--format": todo.ExportFormats},
	},
	{
		name:     "import",
		synopsis: "import FILE [--format F]",
		desc: []string{
			"add the tasks of FILE; the format (json, csv, md or todotxt) comes from the",
			"extension (.json, .csv, .md, .txt) or from --format;",
			"a task whose text is already in the list is skipped, the others get new IDs;",
			"prints imported N, skipped M; on an error nothing is added",
		},
		flags:    []string{"--format"},
		flagVals: map[string][]string{"--format": todo.ExportFormats},
		files:    true,
	},
	{
		name:     "backup",
		synopsis: "backup [--list]",
		desc: []string{
			"copy the save file to <file>.YYYYMMDD-HHMMSS.bak and print its path (the 10 newest are kept);",
			"--list shows the backups, newest first, with their dates",
		},
		flags: []string{"--list"},
	},
	{name: "restore-backup", synopsis: "restore-backup FILE", desc: []string{"replace the save file with a backup"}},
	{
		name:     "doctor",
		synopsis: "doctor [--fix]",
		desc: []string{
			"list the problems of the save file, one per line as CODE: MESSAGE (fixable);",
			"prints no problems and exits with 0 when there are none, exits with 1 otherwise;",
			"--fix repairs the fixable ones (next_id, file mode, extra backups) and prints fixed CODE: MESSAGE",
		},
		flags: []string{"--fix"},
	},
	{
		name:     "lists",
		synopsis: "lists [new|rename|delete]",
		desc: []string{
			"lists shows the lists with their open and done tasks, the selected one marked *;",
			"lists new NAME creates an empty list; lists rename OLD NEW renames one;",
			"lists delete NAME [--force] deletes one (--force if it still has tasks);",
			"the default list cannot be renamed or deleted",
		},
		flags:    []string{"--force"},
		args:     []string{"new", "rename", "delete"},
		listSubs: []string{"rename", "delete"},
	},
	{name: "tui", synopsis: "tui", desc: []string{"browse and tick off tasks in the terminal"}},
	{name: "help", synopsis: "help [COMMAND]", desc: []string{"show the usage, or the help of one command"}, cmdArg: true},
	{name: "version", synopsis: "version", desc: []string{"print the version of todo"}},
	{name: "man", synopsis: "man", desc: []string{"print the man page in roff (todo man | man -l -)"}},
	{name: "completion", synopsis: "completion SHELL", desc: []string{"print the completion script of bash, zsh or fish"}, args: shells},
	{
		name:     "__ids",
		synopsis: "__ids",
		desc: []string{
			"helper for the completion scripts, not meant for people:",
			"print the ID and the text of each task (of each trashed task with",
			"the argument trash), separated by a tab",
		},
		hidden: true,
	},
	{
		name:     "__lists",
		synopsis: "__lists",
		desc:     []string{"helper for the completion scripts, not meant for people: print the names of the named lists"},
		hidden:   true,
	},
}

// synopsisWidth is the width of the column of synopses in the usage text.
const synopsisWidth = 15

// usageText builds the usage text from commands.
func usageText() string {
	var b strings.Builder
	b.WriteString("usage: todo [--list NAME] <command> [arguments]\n\ncommands:\n")
	indent := strings.Repeat(" ", 2+synopsisWidth+2)
	for _, c := range commands {
		if c.hidden {
			continue
		}
		b.WriteString("  " + c.synopsis)
		for i, d := range c.desc {
			switch {
			case i == 0 && len(c.synopsis) <= synopsisWidth:
				b.WriteString(strings.Repeat(" ", synopsisWidth-len(c.synopsis)+2))
			case i == 0:
				b.WriteString("\n" + indent)
			default:
				b.WriteString(indent)
			}
			b.WriteString(d + "\n")
		}
	}
	return b.String()
}

var usage = usageText()

func commandNames() []string {
	var names []string
	for _, c := range commands {
		if c.hidden {
			continue
		}
		names = append(names, c.name)
	}
	return names
}

// completionScript returns the completion script of shell, or false if the
// shell is unknown.
func completionScript(shell string) (string, bool) {
	switch shell {
	case "bash":
		return bashScript(), true
	case "zsh":
		return zshScript(), true
	case "fish":
		return fishScript(), true
	}
	return "", false
}

// idsArg is what follows idsCommand (or the helper that calls it) for c: a
// space and the argument, or nothing.
func idsArg(c command) string {
	if c.idsFrom == "" {
		return ""
	}
	return " " + c.idsFrom
}

// argWords returns the words that complete the first argument of c.
func argWords(c command) []string {
	if c.cmdArg {
		return commandNames()
	}
	return c.args
}

// helpText builds the help of the non-hidden command name from commands, or
// reports false if there is none.
func helpText(name string) (string, bool) {
	for _, c := range commands {
		if c.hidden || c.name != name {
			continue
		}
		var b strings.Builder
		b.WriteString("usage: todo " + c.synopsis + "\n")
		for _, d := range c.desc {
			b.WriteString(d + "\n")
		}
		if len(c.flags) > 0 {
			b.WriteString("flags: " + words(c.flags) + "\n")
		}
		return b.String(), true
	}
	return "", false
}

func words(w []string) string { return strings.Join(w, " ") }

// arms writes one case arm per command that has flags or fixed arguments.
// body returns the text of the arm of c.
func arms(b *strings.Builder, body func(c command) string) {
	for _, c := range commands {
		if len(c.flags) == 0 && len(argWords(c)) == 0 && !c.ids && !c.files && len(c.idArgs) == 0 {
			continue
		}
		b.WriteString("    " + c.name + ")\n" + body(c) + "      ;;\n")
	}
}

func bashScript() string {
	var b strings.Builder
	b.WriteString(`# bash completion for todo
_todo() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local off=0 lst=()
  COMPREPLY=()
  if [ "${COMP_WORDS[1]}" = "--list" ] && [ "$COMP_CWORD" -gt 2 ]; then
    off=2
    lst=(--list "${COMP_WORDS[2]}")
  fi
  local cw=$((COMP_CWORD-off))
  if [ "${COMP_WORDS[1]}" = "--list" ] && [ "$COMP_CWORD" -eq 2 ]; then
    local name
    for name in $("${COMP_WORDS[0]}" ` + listsCommand + ` 2>/dev/null); do
      case "$name" in "$cur"*) COMPREPLY+=("$name") ;; esac
    done
    return 0
  fi
  if [ "$cw" -eq 1 ]; then
    COMPREPLY=($(compgen -W "` + words(commandNames()) + `" -- "$cur"))
    if [ "$off" -eq 0 ] && [[ "--list" == "$cur"* ]]; then
      COMPREPLY+=(--list)
    fi
    return 0
  fi
  case "${COMP_WORDS[1+off]}" in
`)
	arms(&b, func(c command) string {
		var s string
		for _, f := range c.flags {
			if v := c.flagVals[f]; len(v) > 0 {
				s += `      if [ "${COMP_WORDS[COMP_CWORD-1]}" = "` + f + `" ]; then
        COMPREPLY=($(compgen -W "` + words(v) + `" -- "$cur"))
        return 0
      fi
`
			}
		}
		if len(c.flags) > 0 {
			s += `      COMPREPLY=($(compgen -W "` + words(c.flags) + `" -- "$cur"))` + "\n"
		}
		if c.files {
			s += `      case "$cur" in
        -*) ;;
        *) COMPREPLY=($(compgen -f -- "$cur")) ;;
      esac
`
		}
		if len(argWords(c)) > 0 {
			s += `      if [ "$cw" -eq 2 ]; then
        COMPREPLY=($(compgen -W "` + words(argWords(c)) + `" -- "$cur"))
      fi
`
		}
		if c.ids {
			s += `      if [ "$cw" -eq 2 ]; then
        COMPREPLY=($(compgen -W "$("${COMP_WORDS[0]}" "${lst[@]}" ` + idsCommand + idsArg(c) + ` 2>/dev/null | cut -f1)" -- "$cur"))
      fi
`
		}
		if len(c.listSubs) > 0 {
			s += `      if [ "$cw" -eq 3 ]; then
        case "${COMP_WORDS[2+off]}" in
          ` + strings.Join(c.listSubs, "|") + `)
            COMPREPLY=($(compgen -W "$("${COMP_WORDS[0]}" ` + listsCommand + ` 2>/dev/null)" -- "$cur"))
            ;;
        esac
      fi
`
		}
		if len(c.idArgs) > 0 {
			s += `      if [ "$COMP_CWORD" -eq 3 ]; then
        COMPREPLY=($(compgen -W "` + words(c.idArgs) + `" -- "$cur"))
      fi
`
		}
		return s
	})
	b.WriteString(`  esac
  return 0
}
complete -F _todo todo
`)
	return b.String()
}

func zshScript() string {
	var b strings.Builder
	b.WriteString(`#compdef todo
# zsh completion for todo
_todo_ids() {
  local -a ids
  local line text
  for line in ${(f)"$("${words[1]}" "${lst[@]}" ` + idsCommand + ` $1 2>/dev/null)"}; do
    text=${line#*$'\t'}
    text=${text//\\/\\\\}
    ids+=("${line%%$'\t'*}:${text//:/\\:}")
  done
  _describe -t ids 'task' ids
}
_todo() {
  local off=0
  local -a lst
  if [[ $words[2] == --list ]] && (( CURRENT > 3 )); then
    off=2
    lst=(--list $words[3])
  fi
  if [[ $words[2] == --list ]] && (( CURRENT == 3 )); then
    local -a names
    names=(${(f)"$("${words[1]}" ` + listsCommand + ` 2>/dev/null)"})
    compadd -a names
    return
  fi
  if (( CURRENT - off == 2 )); then
    compadd -- ` + words(commandNames()) + `
    if (( off == 0 )); then
      compadd -- --list
    fi
    return
  fi
  case "${words[2+off]}" in
`)
	arms(&b, func(c command) string {
		var s string
		for _, f := range c.flags {
			if v := c.flagVals[f]; len(v) > 0 {
				s += `      if [ "$words[CURRENT-1]" = "` + f + `" ]; then
        compadd -- ` + words(v) + `
        return
      fi
`
			}
		}
		if c.files {
			s += "      if [[ $words[CURRENT] == -* ]]; then\n        compadd -- " + words(c.flags) + "\n      else\n        _files\n      fi\n"
		} else if len(c.flags) > 0 {
			s += "      compadd -- " + words(c.flags) + "\n"
		}
		if len(argWords(c)) > 0 {
			s += "      if (( CURRENT - off == 3 )); then\n        compadd -- " + words(argWords(c)) + "\n      fi\n"
		}
		if c.ids {
			s += "      if (( CURRENT - off == 3 )); then\n        _todo_ids" + idsArg(c) + "\n      fi\n"
		}
		if len(c.listSubs) > 0 {
			s += "      if (( CURRENT - off == 4 )) && [[ $words[3+off] == (" + strings.Join(c.listSubs, "|") + ") ]]; then\n" +
				"        compadd -- ${(f)\"$(\"${words[1]}\" " + listsCommand + " 2>/dev/null)\"}\n      fi\n"
		}
		if len(c.idArgs) > 0 {
			s += "      if (( CURRENT == 4 )); then\n        compadd -- " + words(c.idArgs) + "\n      fi\n"
		}
		return s
	})
	b.WriteString(`  esac
}
if [ "$funcstack[1]" = "_todo" ]; then
  _todo "$@"
else
  compdef _todo todo
fi
`)
	return b.String()
}

func fishScript() string {
	var b strings.Builder
	b.WriteString("# fish completion for todo\ncomplete -c todo -f\n")
	b.WriteString(`function __todo_tokens
    set -l t (commandline -opc)[2..-1]
    if test "$t[1]" = --list
        set t $t[3..-1]
    end
    printf '%s\n' $t
end
function __todo_listarg
    set -l t (commandline -opc)[2..-1]
    test "$t[1]" = --list; and echo --list $t[2]
end
function __todo_ids
    command (commandline -opc)[1] (__todo_listarg) ` + idsCommand + ` $argv 2>/dev/null
end
function __todo_use_subcommand
    set -l t (commandline -opc)[2..-1]
    if test "$t[1]" = --list
        test (count $t) -ge 2; or return 1
        set t $t[3..-1]
    end
    test (count $t) -eq 0
end
function __todo_wants_list
    set -l t (commandline -opc)[2..-1]
    test "$t[1]" = --list; and test (count $t) -eq 1
end
function __todo_lists
    command (commandline -opc)[1] ` + listsCommand + ` 2>/dev/null
end
`)
	b.WriteString("complete -c todo -n __todo_use_subcommand -a '" + words(commandNames()) + "'\n")
	b.WriteString("complete -c todo -n __todo_use_subcommand -a '--list'\n")
	b.WriteString("complete -c todo -n __todo_wants_list -x -a '(__todo_lists)'\n")
	for _, c := range commands {
		cond := "__fish_seen_subcommand_from " + c.name
		for _, f := range c.flags {
			b.WriteString("complete -c todo -n '" + cond + "' -l " + strings.TrimPrefix(f, "--"))
			if v := c.flagVals[f]; len(v) > 0 {
				b.WriteString(" -x -a '" + words(v) + "'")
			}
			b.WriteString("\n")
		}
		if c.cmdArg {
			b.WriteString("complete -c todo -n '" + cond + "; and test (count (__todo_tokens)) -eq 1' -a '" + words(argWords(c)) + "'\n")
		} else if len(argWords(c)) > 0 {
			b.WriteString("complete -c todo -n '" + cond + "; and not __fish_seen_subcommand_from " +
				words(argWords(c)) + "' -a '" + words(argWords(c)) + "'\n")
		}
		if c.files {
			b.WriteString("complete -c todo -n '" + cond + "' -F\n")
		}
		if c.ids {
			b.WriteString("complete -c todo -n '" + cond + "; and test (count (__todo_tokens)) -eq 1' -a '(__todo_ids" + idsArg(c) + ")'\n")
		}
		if len(c.listSubs) > 0 {
			b.WriteString("complete -c todo -n '" + cond + "; and __fish_seen_subcommand_from " + words(c.listSubs) +
				"; and test (count (__todo_tokens)) -eq 2' -x -a '(__todo_lists)'\n")
		}
		if len(c.idArgs) > 0 {
			b.WriteString("complete -c todo -n '" + cond + "; and test (count (commandline -opc)) -eq 3' -a '" + words(c.idArgs) + "'\n")
		}
	}
	return b.String()
}
