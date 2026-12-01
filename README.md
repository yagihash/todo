# todo

A simple todo app for the command line, written in Go with the standard library only.

## Build and run

```sh
go build -o todo ./cmd/todo
./todo list
```

Or run it directly: `go run ./cmd/todo list`.

## Commands

- `todo add TEXT...` adds a task and prints it.
- `todo list` prints all tasks in ID order.
- `todo done ID` marks a task as done and prints it.
- `todo remove ID` removes a task and prints it.
- `todo edit ID TEXT...` changes the text of a task and prints it.

```console
$ todo add "buy milk"
1  [ ] buy milk
$ todo list
1  [ ] buy milk
$ todo done 1
1  [x] buy milk
$ todo list
1  [x] buy milk
$ todo add "walk dog"
2  [ ] walk dog
$ todo edit 2 "walk the dog"
2  [ ] walk the dog
$ todo remove 1
1  [x] buy milk
$ todo list
2  [ ] walk the dog
```

Errors go to standard error with exit code 1. `todo` with no arguments prints the usage and exits with 2.

## Where the list is kept

The list is saved as JSON in `todo/todos.json` under the user config directory
(`os.UserConfigDir`). Set `TODO_FILE` to use another file.

The file is an object with the tasks and the counter for the next ID, for
example `{"next_id": 3, "tasks": [...]}`. The counter is kept so that the ID of
a removed task is never given to a new one, also across runs. A file in the old
format (a plain array of tasks) is still read and is upgraded the next time the
list is saved.

## Development

```sh
go vet ./... && go test ./...
```
