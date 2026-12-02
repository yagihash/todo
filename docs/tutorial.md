# Tutorial: your first session with todo

This walks through one session, command by command. Every output below was
printed by `todo` built from `main`, run with a fresh `TODO_FILE`, on
2026-12-02. Dates that depend on today (`+7d`, `OVERDUE`) are as of that day.

## Install

```sh
go install github.com/yagihash/todo/cmd/todo@latest
```

This puts `todo` in `$(go env GOPATH)/bin`; make sure that directory is in your
`PATH`.

## Add tasks

`todo add` saves a task and prints it: its ID, a checkbox and the text.

```console
$ todo add "buy milk"
1  [ ] buy milk
$ todo add "walk dog"
2  [ ] walk dog
$ todo add "pay rent"
3  [ ] pay rent
$ todo add "write report"
4  [ ] write report
$ todo add "water plants"
5  [ ] water plants
```

## List

```console
$ todo list
1  [ ] buy milk
2  [ ] walk dog
3  [ ] pay rent
4  [ ] write report
5  [ ] water plants
5 tasks, 0 done
```

With no tasks, `todo list` prints nothing.

## Mark a task done, edit its text

```console
$ todo done 1
1  [x] buy milk
$ todo edit 2 "walk the dog"
2  [ ] walk the dog
```

## Tags

A tag is lowercase letters, digits and `-`. `todo tag` prints the task, and
`todo list` shows the tags after the text.

```console
$ todo tag 2 home pets
2  [ ] walk the dog
$ todo tag 3 money
3  [ ] pay rent
$ todo list --tag pets
2  [ ] walk the dog #home #pets
1 task, 0 done
```

## Priority

A high priority task is marked `!` and a low one `.`, just before the checkbox.

```console
$ todo prio 3 high
3  [ ] pay rent
$ todo prio 5 low
5  [ ] water plants
$ todo list
1  [x] buy milk
2  [ ] walk the dog #home #pets
3 ![ ] pay rent #money
4  [ ] write report
5 .[ ] water plants
5 tasks, 1 done
```

## Due dates

`todo due ID DATE` takes `YYYY-MM-DD`, `today`, `tomorrow`, `+Nd` or
`mon` … `sun`. An open task due before today is shown as `OVERDUE`.

```console
$ todo due 3 2026-12-01
task 3 is due 2026-12-01
$ todo due 4 +7d
task 4 is due 2026-12-09
$ todo list --overdue
3 ![ ] pay rent (due 2026-12-01 OVERDUE) #money
1 task, 0 done
```

## Notes

A note is free text kept with a task. `todo list` does not print it; `todo show`
does, indented. Without `--text`, the note is read from standard input.

```console
$ todo note 4 --text "draft for Monday"
saved the note of task 4
$ todo show 4
4  [ ] write report (due 2026-12-09)
    draft for Monday
```

## Find

`todo find` matches words in the text, ignoring case. It exits with 1 when
nothing matches.

```console
$ todo find dog
2  [ ] walk the dog #home #pets
$ todo find nothing
$ echo $?
1
```

## Remove, trash and restore

`todo remove` moves a task to the trash, where it stays for 30 days.
`todo trash` lists it with the day it was removed, and `todo restore` puts it
back at the end of the list with the same ID.

```console
$ todo remove 5
5  [ ] water plants
$ todo trash
5  2026-12-02  water plants
$ todo restore 5
5  [ ] water plants
```

`todo purge` empties the trash for good.

## Archive

`todo archive` moves every done task out of the list. Archived tasks keep their
IDs, which are not reused.

```console
$ todo archive
archived 1 task
$ todo list --archived
1  [x] buy milk
1 task, 1 done
$ todo list
2  [ ] walk the dog #home #pets
3 ![ ] pay rent (due 2026-12-01 OVERDUE) #money
4  [ ] write report (due 2026-12-09)
5 .[ ] water plants
4 tasks, 0 done
```

## Stats

```console
$ todo stats
total    4
done     0
open     4 █████████████████████████████████████████████████████████████████████
overdue  1 █████████████████
#home    1 █████████████████
#money   1 █████████████████
#pets    1 █████████████████
```

The bars fit the width of the terminal (`--width N` or `COLUMNS` set it; the
default is 80). `todo stats --json` prints the same counts as one JSON object:

```console
$ todo stats --json
{"total":4,"done":0,"open":4,"overdue":1,"tags":[{"tag":"home","count":1},{"tag":"money","count":1},{"tag":"pets","count":1}]}
```

## The terminal UI

`todo tui` opens a screen to browse and change the list; every change is saved
at once. The main keys:

| Key | Action |
| --- | --- |
| `j` / `k` (or down / up) | move the cursor |
| space | toggle done |
| `a` | add a task (enter saves, esc cancels) |
| `e` | edit the task under the cursor |
| `d` | remove it (asks `y` to confirm; it goes to the trash) |
| `/` | search; esc clears the filter |
| `?` | show all keys |
| `q` | quit |

## Where the list is kept: `TODO_FILE`

By default the list is the file `todo/todos.json` under your user config
directory. Set `TODO_FILE` to use another file, for example one list per
project:

```console
$ TODO_FILE=./groceries.json todo add "eggs"
1  [ ] eggs
```

See [the file format](file-format.md) for what is in the file.
