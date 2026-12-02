// Package benchutil holds what the benchmarks of internal/todo and
// internal/tui share. It is imported only from test files.
package benchutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sizes are the list sizes the benchmarks run with.
var Sizes = []int{1000, 100000}

// File writes a file of n tasks that look like real use (tags, a priority, a
// due date, some Japanese text) and returns its path. Writing the JSON
// directly keeps building the 100000-task fixture fast. It is called only
// from benchmarks, so tests do not pay for it.
func File(b *testing.B, n int) string {
	b.Helper()
	tags := []string{"work", "home", "urgent", "shopping"}
	prios := []string{"high", "low", ""}
	var sb strings.Builder
	fmt.Fprintf(&sb, `{"next_id":%d,"tasks":[`, n+1)
	for i := range n {
		if i > 0 {
			sb.WriteByte(',')
		}
		text := fmt.Sprintf("write the report for project %d and send it to the team", i)
		if i%3 == 0 {
			text = fmt.Sprintf("牛乳を買う %d (スーパーで)", i)
		}
		fmt.Fprintf(&sb, `{"id":%d,"text":%q,"done":%t,"tags":[%q,%q]`, i+1, text, i%10 == 0, tags[i%4], tags[(i+1)%4])
		if p := prios[i%3]; p != "" {
			fmt.Fprintf(&sb, `,"priority":%q`, p)
		}
		fmt.Fprintf(&sb, `,"due":"2030-%02d-%02d"}`, 1+i%12, 1+i%28)
	}
	sb.WriteString("]}")
	path := filepath.Join(b.TempDir(), "todo.json")
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	return path
}
