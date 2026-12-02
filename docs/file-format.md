# The save file format

`todo` keeps the list in one JSON file: `todo/todos.json` under the user config
directory (`os.UserConfigDir`), or the file named by `TODO_FILE`. This page
describes what `internal/todo/store.go` reads and writes. The file is
written by `todo`; edit it by hand only when no `todo` is running, because a
file that breaks the rules below is an error and is never repaired.

## Example

This file loads with `todo list` (the example was checked with
`TODO_FILE=example.json todo list`):

```json
{
  "next_id": 9,
  "tasks": [
    {
      "id": 2,
      "text": "walk the dog",
      "done": false,
      "tags": [
        "home",
        "pets"
      ]
    },
    {
      "id": 3,
      "text": "pay rent",
      "done": false,
      "tags": [
        "money"
      ],
      "priority": "high",
      "due": "2026-12-01"
    },
    {
      "id": 4,
      "text": "write report",
      "done": false,
      "note": "draft for Monday\nsend it to the team",
      "due": "2026-12-09"
    },
    {
      "id": 5,
      "text": "water plants",
      "done": true,
      "priority": "low"
    }
  ],
  "archived": [
    {
      "id": 1,
      "text": "buy milk",
      "done": true
    }
  ],
  "trash": [
    {
      "id": 7,
      "text": "old idea",
      "done": false,
      "removed_at": "2026-12-01T09:30:00Z"
    }
  ]
}
```

`todo list` prints:

```console
$ todo list
2  [ ] walk the dog #home #pets
3 ![ ] pay rent (due 2026-12-01 OVERDUE) #money
4  [ ] write report (due 2026-12-09)
5 .[x] water plants
4 tasks, 1 done
```

(`OVERDUE` depends on the day it is run. A trashed task is dropped when it was
removed 30 days or more ago, so the `trash` entry above is gone after
2026-12-31 and the file still loads.)

## Top level

The file is a JSON object:

| Field | Type | Meaning |
| --- | --- | --- |
| `next_id` | number | The ID the next new task gets. Always written. Required in an object: it must be positive, at most 2147483647, and greater than every task ID in `tasks`, `archived` and `trash`. |
| `tasks` | array of tasks | The open and done tasks, in the order of the list (the order `todo list` shows, as changed by `todo move`). IDs need not increase. Always written, as `[]` when empty. |
| `archived` | array of tasks | Tasks moved by `todo archive`, in the order they were archived. Omitted when empty. |
| `trash` | array of trashed tasks | Tasks removed with `todo remove`. Omitted when empty. `todo trash` shows them oldest removal first, whatever the order in the file. |

## Task

Each element of `tasks` and `archived` is an object:

| Field | Type | Omitted when | Notes |
| --- | --- | --- | --- |
| `id` | number | never | Positive, at most 2147483646, unique across `tasks`, `archived` and `trash`. |
| `text` | string | never | Not empty after trimming; at most 200 characters when added or edited (a longer text in a file still loads). |
| `done` | boolean | never | |
| `tags` | array of strings | the task has no tags | Sorted, no duplicates, at most 10. Each tag is 1 to 32 characters of lowercase letters, digits and `-`, not starting or ending with `-`. |
| `priority` | string | the priority is normal | `"high"` or `"low"`. `"normal"` is also accepted on read and kept as no priority. Any other value is an error. |
| `note` | string | there is no note | Valid UTF-8, at most 4096 bytes; lines are separated by `\n`. |
| `due` | string | there is no due date | A date as `YYYY-MM-DD`. |
| `repeat` | string | the task does not repeat | `"daily"`, `"weekly"`, `"monthly"` or `"every Nd"` with N from 1 to 365 (see [Repeating tasks](#repeating-tasks)). Any other value is an error. |

Tags that are in the wrong order are sorted on load, and an empty `tags` array
is read as no tags.

An element of `trash` is a task with one more field:

| Field | Type | Notes |
| --- | --- | --- |
| `removed_at` | string | When the task was removed, as an RFC 3339 time (`2026-12-01T09:30:00Z`). The task is dropped from the trash 30 days after it. |

## Dates

A due date is a JSON string `YYYY-MM-DD`: a calendar day with no time and no
time zone (`todo` compares it with today in the local time zone). A day that
does not exist (`2026-02-30`) or any other form is an error that names the
task; `null` is read as no due date. `removed_at` is the only time of day in
the file.

## Repeating tasks

A task with a `repeat` rule adds its next task when it becomes done: a task that
was not done is set to done. The new task goes right after it in the list and
has a new ID, the same text, tags, priority, note and `repeat`, is not done, and
has the next due date. Marking the task not done and then done again adds
another task; marking a done task done again adds none. The library does this
in `SetDone`; the file only keeps the rule. If no ID is left, or the next date
would be after the year 9999, the task is not marked done and nothing changes.

The next due date is one step after the task's due date, or one step after
today (in the local time zone) when the task has no due date.

| Rule | Step |
| --- | --- |
| `daily` | 1 day |
| `weekly` | 7 days |
| `every Nd` | N days; N is 1 to 365, written without a leading zero |
| `monthly` | the same day of the next month |

Days are counted on the calendar, so a daylight saving change does not shift
them. For `monthly`, a month that is shorter than the day takes its last day:
January 31 gives February 28 (February 29 in a leap year), and December 31
gives January 31. The clamped day is not remembered, because the step starts
from the due date of the task being done: January 31 gives February 28, and
that task gives March 28, not March 31.

Rules are lowercase with single spaces. A file with another rule is an error
that names the task.

## Older formats

- A file that is a plain JSON array of tasks (the first format) is still read.
  It has no `next_id`: new tasks get IDs after the largest one in the file. The
  first save writes the object format.
- An object without `archived` or `trash` has an empty archive and trash.
- Tasks without `tags`, `priority`, `note`, `due` or `repeat` have none of them.

A file that is valid JSON but neither an array nor an object, or that breaks a
rule above, is an error naming the file. A missing file is an empty list.

## IDs are never reused

`next_id` is the counter. `todo add` gives it out and adds one, and `todo`
saves it, so the ID of a task that was removed, purged, expired from the trash
or archived is not given to a new task, also across runs. Archived and trashed
tasks keep their IDs; an ID must be unique across `tasks`, `archived` and
`trash` together, and `next_id` must be greater than all of them. The largest
ID is 2147483646; after that `todo add` fails.

## The lock file

Commands that change the list take an exclusive lock (`flock`) on a file named
like the list with `.lock` added (`todos.json.lock`), in the same directory, for
the whole read, change and save. The lock file is created by those commands,
stays afterwards and is always empty; it can be removed when no `todo` is
running. If the lock is not free after 5 seconds, the command fails and the
file is not changed. `todo list` takes no lock. On Windows no lock is taken.

## How Save writes

`todo` never edits the file in place:

1. The directory is created with mode 0700 if it is missing.
2. The whole file is written to a temporary file named `.todos-*.tmp` in the
   same directory (mode 0600), as JSON indented by two spaces and ending with a
   newline.
3. The temporary file is synced to disk (fsync) and closed.
4. It is renamed over the real file, which is atomic, so a reader sees the old
   or the new file, never half of one. If a step fails, the temporary file is
   removed.
5. The directory is synced so that the rename survives a crash (not on
   Windows). If only this step fails, the new file is in place and the error
   says so.

If the file is a symbolic link, the link is followed (a chain of links to its
end, even to a missing file, which is then created, with its directory) and the
file at the end is replaced; the link stays a link. The temporary file and the
lock file are next to that target, not next to the link. A loop of links is an
error.

## Export formats

`todo.Export` writes the open list (`tasks`; not the archive or the trash) in
one of four formats. These are for other tools; they are not the save file.
`todo.Import` reads them back (see below). Every format keeps the order of the list and ends each
line with `\n`.

- `json`: an array of objects with `id`, `text`, `done`, `tags` (an array,
  `[]` for none), `priority` (`high`, `normal` or `low`), `note` (`""` for
  none) and `due` (`YYYY-MM-DD`, `""` for none), indented by two spaces. An
  empty list is `[]`. There is no `next_id` and no archive.
- `csv`: the header `id,text,done,tags,priority,due,note`, then one row per
  task, quoted by `encoding/csv` where a field holds a comma, a quote or a
  newline. Tags are joined with a space, `done` is `true` or `false`, priority
  is `normal` for the default, and `due` is `YYYY-MM-DD` or empty. No BOM.
- `md`: one line per task, `- [ ] text` or `- [x] text`, then ` #tag` for each
  tag and ` (due YYYY-MM-DD)` when set. Text is passed through `Safe`. Notes
  are not written.
- `todotxt`: the [todo.txt](https://github.com/todotxt/todo.txt) convention,
  one line per task: `x ` when done, then `(A)` for high priority or `(C)` for
  low (none for normal), the text, ` +tag` for each tag and ` due:YYYY-MM-DD`
  when set. Text is passed through `Safe`, so a newline inside it cannot start
  a second line. Notes are not written. Dates of creation and completion are not
  written, as they are not kept.

`md` and `todotxt` write the text as is after `Safe` (which only replaces
control and invisible characters), so it is not escaped. A text that starts with `x ` or `(A) `, or that
holds ` +word`, ` @word`, a `key:value` word or markdown characters, is read
back as markup (a done mark, a priority, a tag, a due date, and so on) by
a todo.txt or markdown reader, including `todo.Import`. `json` and `csv` write
the text and the notes without `Safe`; quoting is left to the encoder.

## Named lists

Next to the default save file there can be named lists, one file each, in the
same format: `lists/NAME.json` in the directory of the default file. A name is
1 to 32 characters out of lowercase ASCII letters (`a-z`), digits and hyphens,
and does not start with a hyphen. `default` is reserved for the default file.
`todo.Lists` gives `default` first, then the others sorted by name, with the
number of open tasks of each; files in `lists/` that are not `*.json` or whose
name is not valid are ignored. `todo.RenameList` and `todo.DeleteList` take the
lock of the list (as `Update` does) and remove its `.lock` file; renaming to a
name in use is an error and changes nothing.

## Import formats

`todo.Import` reads one of the four export formats from a reader and adds the
tasks to the end of the open list. It is all or nothing: on any error the list
is unchanged, and the error names the 1-based line (`line 3: ...`). At most
10 MiB is read; more is an error. A UTF-8 BOM at the start is skipped, `\r\n`
is read as `\n`, and input that is not valid UTF-8 is an error.

- `json`: an array of objects as written by `json`. `text` is needed; `done`,
  `tags`, `priority`, `note` and `due` may be missing. The line of an error is
  the line where the task starts. Unknown keys are ignored.
- `csv`: a header row, then one row per task. Columns are found by name, in any
  order; `text` is needed, and `done` (`true` or `false`), `tags` (separated by
  spaces), `priority`, `due` and `note` may be missing. Quoted fields may hold
  commas, newlines and `""`. Broken quoting is an error. Blank lines are
  skipped.
- `md`: lines `- [ ] text` or `- [x] text`, then optional ` #tag` words and an
  optional ` (due YYYY-MM-DD)` at the end, as `md` writes them. Blank lines are
  skipped; any other line is an error. Priority and note are not in this format
  and are not set.
- `todotxt`: `x ` for done, `(A)` for high priority and `(C)` for low (any other
  letter is normal), the text, then ` +tag` words and ` due:YYYY-MM-DD` at the
  end. Blank lines are skipped. The note is not set. A text that itself starts
  with `x ` or `(A) `, or ends in a word like `+abc` (todotxt) or `#abc` (md),
  does not read back as it was: that part becomes the flag, priority or tag.
  In `md` and `todotxt` a trailing word that looks like a tag or due marker but
  is not valid (`#Bob`, `+Foo`, `due:xyz`, ` (due soon)`) stays in the text; the
  due part may come before or after the tags. An empty `csv` input (no header)
  is an error, as is an empty `json` input.

In every format the text is trimmed and checked as `Add` does (not empty, at
most 200 characters), tags as `Tag` does (at most 10), the priority as
`SetPriority` does, the note as `SetNote` does and the due date must be
`YYYY-MM-DD`. A value that fails is an error.

Tasks get new IDs from the list's counter (`next_id` only grows); IDs in the
input are ignored. **Duplicates:** a task whose text is exactly equal to the
text of a task already in the open list (done or not; not the archive or the
trash), or of an earlier task in the same input, is skipped, and counted as
skipped. `Import` returns the number added and the number skipped.
