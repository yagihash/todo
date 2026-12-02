package todo

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ExportFormats are the names Export knows, in the order to show them.
var ExportFormats = []string{"json", "csv", "md", "todotxt"}

// ErrUnknownFormat is wrapped by the error Export returns for a format name
// that is not in ExportFormats.
var ErrUnknownFormat = errors.New("unknown export format")

// Export writes the open tasks of l (not the archive or the trash) to w in the
// given format, one of ExportFormats. See docs/file-format.md for each format.
// An unknown format is an error wrapping ErrUnknownFormat that names it, and
// nothing is written.
func Export(w io.Writer, l *List, format string) error {
	var write func(io.Writer, []Task) error
	switch format {
	case "json":
		write = exportJSON
	case "csv":
		write = exportCSV
	case "md":
		write = exportMarkdown
	case "todotxt":
		write = exportTodoTxt
	default:
		return fmt.Errorf("%w %q (known: %s)", ErrUnknownFormat, format, strings.Join(ExportFormats, ", "))
	}
	return write(w, l.Tasks())
}

func exportPriority(p string) string {
	if p == "" {
		return PriorityNormal
	}
	return p
}

type exportTask struct {
	ID       int      `json:"id"`
	Text     string   `json:"text"`
	Done     bool     `json:"done"`
	Tags     []string `json:"tags"`
	Priority string   `json:"priority"`
	Note     string   `json:"note"`
	Due      string   `json:"due"`
}

func exportJSON(w io.Writer, tasks []Task) error {
	out := make([]exportTask, 0, len(tasks))
	for _, t := range tasks {
		tags := t.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, exportTask{t.ID, t.Text, t.Done, tags, exportPriority(t.Priority), t.Note, dueString(t.Due)})
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func dueString(d Date) string {
	if d.IsZero() {
		return ""
	}
	return d.String()
}

func exportCSV(w io.Writer, tasks []Task) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"id", "text", "done", "tags", "priority", "due", "note"}); err != nil {
		return err
	}
	for _, t := range tasks {
		rec := []string{
			fmt.Sprint(t.ID), t.Text, fmt.Sprint(t.Done), strings.Join(t.Tags, " "),
			exportPriority(t.Priority), dueString(t.Due), t.Note,
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func exportMarkdown(w io.Writer, tasks []Task) error {
	bw := bufio.NewWriter(w)
	for _, t := range tasks {
		box := "[ ]"
		if t.Done {
			box = "[x]"
		}
		fmt.Fprintf(bw, "- %s %s", box, Safe(t.Text))
		for _, tag := range t.Tags {
			fmt.Fprintf(bw, " #%s", tag)
		}
		if !t.Due.IsZero() {
			fmt.Fprintf(bw, " (due %s)", t.Due)
		}
		bw.WriteByte('\n')
	}
	return bw.Flush()
}

func exportTodoTxt(w io.Writer, tasks []Task) error {
	bw := bufio.NewWriter(w)
	for _, t := range tasks {
		if t.Done {
			bw.WriteString("x ")
		}
		switch t.Priority {
		case PriorityHigh:
			bw.WriteString("(A) ")
		case PriorityLow:
			bw.WriteString("(C) ")
		}
		bw.WriteString(Safe(t.Text))
		for _, tag := range t.Tags {
			fmt.Fprintf(bw, " +%s", tag)
		}
		if !t.Due.IsZero() {
			fmt.Fprintf(bw, " due:%s", t.Due)
		}
		bw.WriteByte('\n')
	}
	return bw.Flush()
}
