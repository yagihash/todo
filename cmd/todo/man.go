package main

import "strings"

// roffEscape escapes s for a line of man(7) text: backslashes and hyphens are
// escaped, and a line that would start with "." or "'" is protected with \&.
func roffEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\e`)
	s = strings.ReplaceAll(s, "-", `\-`)
	if strings.HasPrefix(s, ".") || strings.HasPrefix(s, "'") {
		s = `\&` + s
	}
	return s
}

// manText builds the man page of todo in roff from commands.
func manText() string {
	var b strings.Builder
	line := func(s string) { b.WriteString(roffEscape(s) + "\n") }
	b.WriteString(".TH TODO 1\n")
	b.WriteString(".SH NAME\n")
	line("todo - a simple todo list on the command line")
	b.WriteString(".SH SYNOPSIS\n.B todo\n.I command\n[arguments]\n")
	b.WriteString(".SH COMMANDS\n")
	for _, c := range commands {
		if c.hidden {
			continue
		}
		b.WriteString(".TP\n.B ")
		line(c.synopsis)
		for _, d := range c.desc {
			line(d)
		}
	}
	b.WriteString(".SH ENVIRONMENT\n")
	b.WriteString(".TP\n.B TODO_FILE\n")
	line("The file the list is kept in, instead of the default one.")
	b.WriteString(".TP\n.B TODO_LIST\n")
	line("The named list to work on, unless --list NAME is given. Empty or default means the default list.")
	b.WriteString(".TP\n.B COLUMNS\n")
	line("The default width of the bars of todo stats, when it is an integer from 20 to 1000.")
	b.WriteString(".SH FILES\n")
	b.WriteString(".TP\n.I todo/todos.json\n")
	line("The list, in JSON, under the user config directory (os.UserConfigDir), unless TODO_FILE is set.")
	b.WriteString(".TP\n.I lists/NAME.json\n")
	line("A named list, in the directory of the default file. Its lock file is lists/NAME.json.lock.")
	b.WriteString(".TP\n.I todos.json.lock\n")
	line("Next to the list: the list's name with .lock added. It is created by the commands that change the list, stays after them, and is always empty.")
	return b.String()
}
