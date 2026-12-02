# todo

A simple todo app for the command line, written in Go. The terminal UI uses [Bubble Tea](https://github.com/charmbracelet/bubbletea); the rest uses the standard library only.

## Build and run

```sh
go build -o todo ./cmd/todo
./todo list
```

Or run it directly: `go run ./cmd/todo list`.

New to todo? [A first session, step by step](docs/tutorial.md). For what the save file holds, see [the file format](docs/file-format.md).

## Commands

- `todo add TEXT...` adds a task and prints it. The text (after leading and trailing white space is trimmed) is at most 200 characters, counted as Unicode code points, not bytes or terminal cells; a longer text prints `todo: text is N characters, at most 200: text too long`, exits with 1 and leaves the file unchanged. `todo edit` has the same limit. Tasks already longer in an existing file still load and show; only a new text for them must fit. Notes and tags have their own limits.
- `todo list` prints all tasks in the order of the list (ID order unless tasks were moved), then a summary line such as `3 tasks, 1 done` (nothing at all when there are no tasks). The IDs are right-aligned to the width of the largest ID printed.
  `todo list --open` prints only the tasks that are not done and `todo list --done` only the done ones, in the same order and without the summary line; nothing is printed when none match. The two flags cannot be combined.
  `todo list --no-summary` leaves out the summary line, so that a script can read one task per line (`todo list --no-summary | wc -l` counts the tasks); it can be combined with `--open` or `--done`, which never print it.
  `todo list` prints the tags of a task after its text as ` #a #b` (sorted). `todo list --tag TAG` (or `--tag=TAG`) shows only the tasks that have the tag; give `--tag` several times to require every tag. A leading `#` is accepted; an invalid tag or a missing value exits with 2. It combines with `--open`, `--done` and `--no-summary`; the summary line counts only the tasks shown, and `--open`/`--done` still print no summary.
  `todo list` marks a task of high priority with `!` and of low priority with `.` in the column just before the checkbox (the second space between the ID and `[`): `1 ![ ] text`, `2 .[x] text`. A normal task prints as before: `3  [ ] text`. `todo list --prio high|normal|low` shows only the tasks with that priority, and `todo list --sort prio` shows high, then normal, then low, keeping the saved order inside each group (the file does not change). A value other than these exits with 2. Both combine with `--open`, `--done`, `--tag` and `--no-summary`.
  `todo list` shows the due date of a task after its text as ` (due YYYY-MM-DD)`, before the tags. An open task due before today also gets the text `OVERDUE` inside the parentheses: ` (due 2026-03-11 OVERDUE)`. A done task is never overdue, and a task due today is not overdue. `todo list --overdue` shows only open tasks due before today. `todo list --due-before DATE` (or `--due-before=DATE`) shows only tasks that have a due date before DATE; DATE is read like the one of `todo due` (`YYYY-MM-DD`, `today`, `tomorrow`, `+Nd`, `mon` to `sun`). Both combine with `--open`, `--done`, `--tag`, `--prio` and each other (all must match); the summary line counts only the tasks shown. An invalid DATE exits with 1; a missing value exits with 2 and prints the usage. Tasks without a due date print as before.
- `todo prio ID high|normal|low` sets the priority of a task and prints it. An invalid value or an unknown ID exits with 1 and changes nothing; a missing argument or an ID that is not a number prints the usage and exits with 2.
- `todo due ID DATE` sets the due date of a task and prints one line with the date as `YYYY-MM-DD`; `todo due ID --clear` removes it. DATE is read in lowercase, with no space, in the local time zone:
  - `YYYY-MM-DD`: that day (a day that does not exist, such as `2026-02-30`, or a year after 9999 is an error)
  - `today`, `tomorrow`
  - `+Nd`: N days after today, N from 0 to 3650, no leading zeros (`+0d` is today)
  - `mon` … `sun`: the next such day after today, never today (on a Monday, `mon` is 7 days away)

  Days are counted on the calendar, so a daylight saving change does not shift them. An invalid date or an unknown ID exits with 1 and changes nothing; a missing ID or date, an ID that is not a number, both a date and `--clear`, or an unknown flag prints the usage and exits with 2. `todo show` prints the due date after the task as `(due YYYY-MM-DD)`.
- `todo done ID` marks a task as done and prints it. When the task repeats (see `todo repeat`), the next task is added and printed on a second line, as `next: ` and the task in the form of `todo list`, with its new ID and due date.
- `todo repeat ID RULE` makes a task repeat and prints it as `todo list` does; `todo repeat ID --off` turns repeating off. RULE is one of `daily`, `weekly` (every 7 days), `monthly` or `every Nd` (every N days, N from 1 to 365 with no leading zero), in lowercase. `every Nd` can be given as two words (`todo repeat 1 every 3d`) or as one quoted argument (`todo repeat 1 "every 3d"`); the other rules are one word. A missing ID or rule, an ID that is not a number, both a rule and `--off`, or an unknown flag prints the usage and exits with 2; an invalid rule or an unknown ID prints one error line, exits with 1 and leaves the file unchanged. `todo list` and `todo show` print a task with a rule with its rule in brackets at the end of the line (after the due date and the tags), as in ` [every 3d]` or ` [monthly]`; a task without a rule prints as before.

  When a repeating task is marked done (`todo done`, or in the terminal UI), a new task is added right after it: a new ID, the same text, tags, priority, note and rule, not done, and the next due date. The next due date is one step after the due date of the task, or after today when it has none. A task that is marked not done and then done again adds another task; marking a done task done again adds none. Days are counted on the calendar. `monthly` keeps the day of the month and moves to the next month; when that month is shorter, it takes the last day of that month (January 31 gives February 28, or 29 in a leap year), and the clamped day is not remembered: the date after January 31 is February 28 and the one after that is March 28, not March 31. If no ID is left or the next date is after the year 9999, `todo done` fails and changes nothing.
- `todo remove ID` removes a task and prints it. The task goes to the trash and stays there for 30 days; after that it is dropped.
- `todo trash` lists the trashed tasks, one per line, with the ID right-aligned, the day it was removed (`YYYY-MM-DD`, local time) and the text, oldest removal first. An empty trash prints nothing. `todo restore ID` puts a trashed task back at the end of the list with its ID and prints it like `add`; an unknown ID is an error (exit 1), a missing or non-numeric ID prints the usage and exits with 2. `todo purge` empties the trash for good and prints `purged N tasks` (`purged 1 task` for one). Purged and expired tasks never get their ID back. The TUI's `d` also moves the task to the trash.
- `todo edit ID TEXT...` changes the text of a task and prints it.
- `todo archive` moves every done task to the archive and prints `archived N tasks` (`archived 1 task` for one; `archived 0 tasks` and no change to the file when none is done). Archived tasks keep their IDs, which are not reused, and no command that takes an ID (`done`, `edit`, `remove`, ...) finds them. Arguments print the usage and exit with 2.
- `todo list --archived` prints the archived tasks in the same format as `todo list`, with the summary line unless `--no-summary`. It cannot be combined with `--open`, `--done`, `--overdue` or `--due-before` (usage, exit 2); `--tag` and `--prio` still filter. `todo list` without `--archived` never shows archived tasks.
- `todo move ID POS` moves a task to line POS of what `todo list` shows (counted from 1) and prints it. POS must be between 1 and the number of tasks; moving a task to the place it already has changes nothing and is not an error.
- `todo tag ID TAG...` adds one or more tags to a task and prints it; `todo untag ID TAG...` removes them. A tag is 1 to 32 characters of lowercase letters, digits and `-`, not starting or ending with `-`; a leading `#` is optional and dropped. A task has at most 10 tags. Tags already there (or missing, for `untag`) are not an error. Nothing changes when a command fails. A missing ID or tag, or an ID that is not a number, prints the usage and exits with 2.
- `todo note ID --text TEXT` saves TEXT as the note of a task; without `--text` the note is read from standard input up to EOF, and `--text ''` clears it. It prints one confirmation line. A note must be valid UTF-8 and at most 4096 bytes (CRLF becomes LF, trailing newlines are dropped); otherwise, or for an unknown ID, nothing changes and it exits with 1. A missing or non-numeric ID, or an unknown flag, prints the usage and exits with 2.
- `todo show ID` prints a task like `todo list` does (ID, done mark, text, tags), followed by its note, each line indented by 4 spaces. Like `todo list`, it prints the priority mark (`!` for high, `.` for low) before the checkbox. `todo list` does not print notes.
- `todo find WORD...` prints the tasks whose text contains every WORD, in the order of the list and in the same format as `todo list` (without the summary line). Only the text is searched, not notes or tags. The rules are: case is ignored (also for non-ASCII letters); each word is matched as a plain substring, with no wildcards or regular expressions, and the order of the words does not matter; full-width and half-width letters are not the same (`ＡＢＣ` does not match `abc`), and neither are hiragana and katakana. It exits with 0 when at least one task matches. When no task matches it prints nothing and exits with 1, so a script can test for a match with `if todo find milk >/dev/null`. No word, or an unknown flag, prints the usage and exits with 2; use `--` before a word that starts with `-`. A read error prints one line on standard error and exits with 1.
- `todo stats` prints a table of counts: one row each for `total`, `done`, `open` and `overdue` (open tasks due before today, by the same clock as `todo list`), then one row per tag as `#tag`, sorted by tag; a task with several tags counts for each. Labels are left-aligned and counts right-aligned, and every row except `total` is followed by a bar of `█`: its length is count/total of the longest bar, rounded down, at least one `█` for a count above 0 and none for 0. The longest bar fills the width left after the label, the count and one space, so no line is longer than the width. The width is `--width N` (or `--width=N`, N an integer from 20 to 1000), else the `COLUMNS` environment variable when it is a valid integer from 20 to 1000, else 80; `--json` ignores it. With no tasks it prints the four rows with 0. `todo stats --json` prints one JSON object and a newline instead: `{"total":3,"done":1,"open":2,"overdue":1,"tags":[{"tag":"home","count":2}]}`; `tags` is `[]` when no task has a tag. Any other argument prints the usage and exits with 2; a read error prints one line on standard error and exits with 1.
- `todo export` writes the list (not the archive or the trash) to standard output; `--format F` (or `--format=F`) picks `json` (the default), `csv`, `md` or `todotxt`. It only reads the file; a missing file is an empty list and a broken one exits with 1. An unknown format or an extra argument prints one line on standard error and exits with 2, with nothing on standard output. Redirect it (`todo export > todos.json`) to keep it; the formats are described in [docs/file-format.md](docs/file-format.md). Examples:

  ```console
  $ todo export --format md
  - [x] buy milk
  - [ ] call "Bob", now #home
  $ todo export --format todotxt
  x buy milk
  call "Bob", now +home
  $ todo export --format csv
  id,text,done,tags,priority,due,note
  1,buy milk,true,,normal,,
  2,"call ""Bob"", now",false,home,normal,,
  $ todo export        # json, same as --format json
  [
    {
      "id": 1,
      "text": "buy milk",
      "done": true,
      ...
  ```
- `todo import FILE [--format F]` adds the tasks of FILE to the list and prints `imported N, skipped M`. The format is read from the extension (`.json`, `.csv`, `.md`, `.txt` for `todotxt`) or set with `--format json|csv|md|todotxt` (or `--format=F`), which wins. An unknown extension without `--format`, a missing FILE, an extra argument or an unknown flag prints one line on standard error and exits with 2 for the usage errors. A task whose text is the same as one in the list, after trimming, is skipped (so is a repeat inside FILE), so importing the same file twice adds nothing the second time. Imported tasks get new IDs; the IDs in FILE are ignored. Any other error (a missing file, a bad line, a file over 10 MiB, an unknown format) prints one line starting with `todo: ` and exits with 1; it is all or nothing, so the save file is not changed. What each format keeps is in [docs/file-format.md](docs/file-format.md). Example:

  ```console
  $ todo export --format csv > todos.csv
  $ todo import todos.csv
  imported 0, skipped 3
  ```
- `todo backup` copies the save file to `<file>.YYYYMMDD-HHMMSS.bak` (UTC) in the same directory, prints the path on one line and exits with 0. At most 10 backups are kept: the oldest are removed. A missing save file, or a second backup in the same second, prints one line on standard error and exits with 1. `todo backup --list` prints the backups, newest first, one per line with the date and the path (nothing when there are none).
- `todo doctor [--fix]` lists the problems of the save file, one per line as `CODE: MESSAGE`, followed by ` (fixable)` when `--fix` can repair it. The lines hold only fixed words and numbers, never text from the file. A healthy or missing file prints `no problems` and exits with 0; when any problem is found it exits with 1. `--fix` repairs the fixable problems, prints `fixed CODE: MESSAGE` for each, then the problems that are left; it exits with 0 when none is left and with 1 otherwise. An error (such as a loop of links) prints one line starting with `todo: ` and exits with 1; an extra argument or an unknown flag exits with 2. The codes:

  | Code | Meaning | Fixable |
  | --- | --- | --- |
  | `not-json` | the file does not parse as JSON | no |
  | `invalid-format` | valid JSON, but not a list of tasks or a todo object | no |
  | `unreadable` | the file cannot be read | no |
  | `bad-id` | a task ID is not positive or is above the limit | no |
  | `duplicate-id` | an ID is used twice (tasks, archive and trash together) | no |
  | `invalid-task` | a task breaks a rule (tags, priority, note) | no |
  | `next-id` | `next_id` is not greater than the largest ID | yes |
  | `next-id-range` | `next_id` is above the limit | no |
  | `mode` | the file is accessible by others (mode wider than 0600) | yes |
  | `lock-file` | the lock file is not a regular file | no |
  | `stale-backups` | more than 10 backups | yes |
- `todo restore-backup FILE` replaces the save file with the backup FILE and exits with 0. A missing or invalid FILE prints one line on standard error and exits with 1 (the save file is not changed); a missing or an extra argument exits with 2. Example:

  ```console
  $ todo backup
  /home/me/.local/share/todo/todos.json.20260102-150405.bak
  $ todo backup --list
  2026-01-02 15:04:05  /home/me/.local/share/todo/todos.json.20260102-150405.bak
  $ todo restore-backup /home/me/.local/share/todo/todos.json.20260102-150405.bak
  ```
- `todo tui` opens a terminal UI to browse, add, edit and remove tasks.
- `todo help` prints the usage on standard output and exits with 0; `todo help COMMAND` prints the synopsis, the description and the flags of one command. An unknown command or more than one argument prints one line on standard error and exits with 2.
- `todo version` prints `todo VERSION` on one line and exits with 0; any argument prints one line on standard error and exits with 2. The version is, in this order: the value set at build time, the module version when installed with `go install github.com/yagihash/todo/cmd/todo@vX`, or `dev`. Since Go 1.24 a build from a git checkout is stamped with a version too, so `dev` appears only for a build without git information (for example `go build` outside a repository or with `-buildvcs=false`). Packagers set it with `go build -ldflags "-X main.version=v1.2.3" -o todo ./cmd/todo`.
- `todo man` prints a man page in roff, built from the same command table as the usage; any argument prints one line on standard error and exits with 2 (see [Man page](#man-page)).
- `todo completion SHELL` prints the completion script of `bash`, `zsh` or `fish` (see [Completion](#completion)).

```console
$ todo add "buy milk"
1  [ ] buy milk
$ todo list
1  [ ] buy milk
1 task, 0 done
$ todo done 1
1  [x] buy milk
$ todo list
1  [x] buy milk
1 task, 1 done
$ todo add "walk dog"
2  [ ] walk dog
$ todo edit 2 "walk the dog"
2  [ ] walk the dog
$ todo tag 2 home #pets
2  [ ] walk the dog
$ todo list --tag pets
2  [ ] walk the dog #home #pets
1 task, 0 done
$ todo untag 2 home
2  [ ] walk the dog
$ todo note 2 --text "the brown one, twice a day"
saved the note of task 2
$ todo show 2
2  [ ] walk the dog
    the brown one, twice a day
$ todo remove 1
1  [x] buy milk
$ todo list
2  [ ] walk the dog
1 task, 0 done
```

```console
$ todo list
 1  [x] buy milk
 2  [ ] walk the dog
 3  [ ] pay rent
 4  [ ] water plants
 5  [ ] read a book
 6  [ ] clean the desk
 7  [ ] book a dentist
 8  [ ] write a letter
 9  [ ] fix the bike
10  [ ] call mom
10 tasks, 1 done
```

```console
$ todo list --no-summary
1  [ ] buy milk
2  [ ] walk the dog
3  [ ] pay rent
$ todo move 3 1
3  [ ] pay rent
$ todo list --no-summary
3  [ ] pay rent
1  [ ] buy milk
2  [ ] walk the dog
```

```console
$ todo list --open
2  [ ] walk the dog
$ todo list --done
$ todo list --open --done
todo: list: --open and --done cannot be used together
```

Errors go to standard error with exit code 1. `todo` with no arguments prints the usage and exits with 2.

## Completion

`todo completion SHELL` prints a completion script. It completes the commands,
the flags of `list`, the formats of `export --format` and `import --format` (and file names for `import`), the shells of `completion`, and the IDs of `done`,
`remove`, `restore` (from the trash), `edit`, `move`, `tag`, `untag` and `repeat` (with the text of each task as the hint, where the
shell shows one), and the rule words after the ID of `repeat`. Load it in the shell you use:

```sh
# bash: add to ~/.bashrc
source <(todo completion bash)

# zsh: add to ~/.zshrc, after compinit
autoload -Uz compinit && compinit
source <(todo completion zsh)

# fish: add to ~/.config/fish/config.fish
todo completion fish | source
```

To load it without running `todo` at every start, save the script instead:

```sh
# zsh: a file named _todo in a directory of $fpath, before compinit
todo completion zsh > ~/.zfunc/_todo     # and: fpath=(~/.zfunc $fpath)

# fish: fish loads every file of this directory
todo completion fish > ~/.config/fish/completions/todo.fish
```

The IDs are read by running `todo` itself, so `todo` must be found in `PATH`.

## Terminal UI

`todo tui` shows the list and lets you move through it. Keys:

- `j` or down, `k` or up: move the cursor.
- ctrl+d, ctrl+u: move the cursor down or up by half the height of the list (at least one task); `g`: go to the first task, `G`: to the last. They stop at the ends, work on the shown tasks while a filter is on, and are typed as text in the input lines. The selected row is marked with `>`; the screen uses no colour.
- `K`, `J`: move the task under the cursor one place up or down and save; the cursor goes with it. Nothing happens at the first or last place.
- space: toggle the done state of the task under the cursor.
- enter: show or hide the note of the task under the cursor, indented below its row. One note is open at a time; a task without a note says so on the message line. Notes are edited on the command line, not here.
- `a`: add a task. Type the text, then enter to add it or esc to cancel.
- `e`: edit the task under the cursor. The text is put in the input line; change it, then enter to save or esc to cancel.
- `d`: remove the task under the cursor. The screen asks `remove 3 "text"? y to confirm`; `y` removes it, any other key cancels.
- `/`: search. A line opens at the bottom; as you type, the list shows only the tasks whose text contains every word (the rules of `todo.Matches`: case is ignored, words may come in any order). enter keeps the filter and returns to the normal keys; esc, while typing or in the list while a filter is on, clears it. While a filter is on, the bottom shows the words, space, `e` and `d` act on the task under the cursor in the filtered view, and `K`/`J` are disabled with a message.
- `?`: show the list of keys in place of the tasks; `?`, esc or `q` closes it (the cursor stays where it was; other keys do nothing, ctrl+c quits).
- `q` or ctrl+c: quit.

The bottom line shows the keys of the current mode, and in the list ends with `?: keys`.

Each row has a one-cell column for the priority between the done box and the text: `!` for high, `.` for low and a space for normal. The TUI only shows it; it does not change or sort by priority.

In the input line of `a` and `e`, backspace deletes the last character, enter
confirms and esc cancels. An empty text, or one over 200 characters, is refused: the message line says why and the input stays open so the text can be shortened. Control characters are not
accepted or shown.

Every change is saved at once, so quitting needs no extra step. `todo tui`
takes no arguments and exits with 0 when you quit.

## Man page

`todo man` prints a man page (roff, man(7) macros) on standard output. It is
built from the same table of commands as the usage and the help. Read it with:

```sh
todo man | man -l -            # Linux
todo man > todo.1; man ./todo.1
```

It is not installed anywhere.

## Where the list is kept

The list is saved as JSON in `todo/todos.json` under the user config directory
(`os.UserConfigDir`). Set `TODO_FILE` to use another file.

### Named lists

Besides the default list, you can keep named lists and pick one for any command:

```sh
todo --list work add buy milk     # --list goes before the command
TODO_LIST=work todo list
```

The list is chosen in this order: `--list NAME`, then the `TODO_LIST` environment variable, then the default list. `--list default` (or an empty or `default` `TODO_LIST`) means the default list. A name is 1 to 32 characters out of `a-z`, `0-9` and `-`, not starting with `-`, and not `default`; anything else prints one `todo:` line and exits with 1 without creating a file. `--list` without a name exits with 2.

A named list is the file `lists/NAME.json` in the directory of the default file (so `TODO_FILE` moves them too). The `lists` directory (mode 0700) and the file are created by the first change; reading a list that does not exist shows an empty list. Each list has its own lock file (`lists/NAME.json.lock`), so commands on different lists never wait for each other. `help`, `version`, `man` and `completion` work with or without `--list`; the completion scripts offer `--list` and the names of the existing lists.

Manage the lists with `todo lists`:

- `todo lists` prints one line per list: the default list first, then the named lists sorted by name, each with its number of open and done tasks (the archive and the trash are not counted). The list picked by `--list` or `TODO_LIST` is marked with `*`.
- `todo lists new NAME` creates an empty list; it is an error (exit 1) if the list already exists.
- `todo lists rename OLD NEW` renames a list; it is an error if NEW exists or OLD does not.
- `todo lists delete NAME` deletes a list. A list that still has tasks (open, done, archived or in the trash) is kept unless you add `--force`.
- The default list cannot be created, renamed or deleted (exit 1). A missing or extra argument, or an unknown subcommand or flag, prints the usage and exits with 2. Every failure leaves the files unchanged. The completion scripts offer the subcommands and, after `rename` and `delete`, the names of the lists.

```console
$ todo lists new work
$ todo --list work add write report
1  [ ] write report
$ todo lists
* default  1 open  1 done
  work     1 open  0 done
$ todo lists delete work
todo: lists delete: list "work" still has 1 task (use --force)
$ todo lists delete work --force
```

Set `TODO_AUTOBACKUP=1` to make a backup (as `todo backup` does, same 10-backup limit) of the existing save file just before each command or `todo tui` change saves it. Any other value, or none, means no backup. If the backup fails, nothing is saved and the command exits with 1. Backups are named by the second, so a second change in the same second keeps the first backup and makes no new one.

The file is an object with the tasks and the counter for the next ID, for
example `{"next_id": 3, "tasks": [...]}`. The counter is kept so that the ID of
a removed task is never given to a new one, also across runs. A file in the old
format (a plain array of tasks) is still read and is upgraded the next time the
list is saved.

A binary built before `todo archive` existed does not know the `archived` array:
when it saves the file it drops that array, and the archived tasks are lost. Do
not mix such a binary with a file that has an archive.

Next to the list there is a file with the same name and `.lock` added
(`todos.json.lock`; when `TODO_FILE` is a symbolic link, next to the file the
link points to, not next to the link, as in [the file format](docs/file-format.md)). It is created by the commands that change the list, stays
after them, and is always empty. It is expected and harmless, and can be
removed when no `todo` is running.

## Several processes at once

Several `todo` processes may be used at the same time, for example `todo add`
in two terminals while `todo tui` is open. `add`, `done`, `remove`, `edit`, `move`, `tag` and `untag`
take a lock on a file next to the list (`todos.json.lock`) for their whole
read, change and save, so no update is lost. `todo list` does not wait for the
lock and never sees a half-written file. If the lock is not free after 5
seconds, the command prints an error and exits with 1, and the list is not
changed. On Windows the lock does nothing, so there simultaneous changes may
still be lost.

## Development

```sh
go vet ./... && go test ./...
```

### Fuzz tests

`go test ./...` only replays the saved inputs under `testdata/fuzz/`. To search for new inputs by hand:

```sh
go test -fuzz FuzzName -fuzztime 30s ./path
```

A nightly workflow (`.github/workflows/fuzz.yml`) does this for every fuzz test. When it fails, it uploads the new inputs as an artifact, to be added under `testdata/fuzz/` as regression inputs.
