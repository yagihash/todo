package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func abs(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(t.TempDir(), name)
}

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMissingFile(t *testing.T) {
	c, err := LoadFile(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || c != (Config{}) {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestFields(t *testing.T) {
	f := abs(t, "x.json")
	body := `{"file":` + jsonStr(f) + `,"lang":"ja","list":"work","no_color":true,"hooks":true}`
	c, err := LoadFile(write(t, body))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{File: f, Lang: "ja", List: "work", NoColor: true, Hooks: true}
	if c != want {
		t.Fatalf("got %+v want %+v", c, want)
	}
	for _, tc := range []struct {
		body string
		want Config
	}{
		{`{}`, Config{}},
		{`{"lang":"en"}`, Config{Lang: "en"}},
		{`{"list":"a-1"}`, Config{List: "a-1"}},
		{`{"no_color":true}`, Config{NoColor: true}},
		{`{"hooks":false}`, Config{}},
		{`{"hooks":true}`, Config{Hooks: true}},
	} {
		got, err := LoadFile(write(t, tc.body))
		if err != nil || got != tc.want {
			t.Errorf("%s: got %+v, %v", tc.body, got, err)
		}
	}
}

func jsonStr(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}

func TestInvalid(t *testing.T) {
	for _, tc := range []struct{ body, field string }{
		{`{"lang":"fr"}`, `"lang"`},
		{`{"lang":""}`, `"lang"`},
		{`{"list":"Bad Name"}`, `"list"`},
		{`{"list":"default"}`, `"list"`},
		{`{"list":""}`, `"list"`},
		{`{"file":"rel/path.json"}`, `"file"`},
		{`{"file":""}`, `"file"`},
		{`{"bogus":1}`, `bogus`},
		{`{"hooks":"yes"}`, `hooks`},
		{`{"lang":"en"} {}`, `unexpected`},
		{`{`, `config file`},
	} {
		p := write(t, tc.body)
		_, err := LoadFile(p)
		if err == nil {
			t.Errorf("%s: no error", tc.body)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, tc.field) || !strings.Contains(msg, p) {
			t.Errorf("%s: error %q lacks %s or the file", tc.body, msg, tc.field)
		}
		if strings.ContainsAny(msg, "\r\n") || strings.HasPrefix(msg, "todo:") {
			t.Errorf("%s: bad error shape %q", tc.body, msg)
		}
	}
}

func TestTooLarge(t *testing.T) {
	pad := strings.Repeat(" ", MaxSize)
	if _, err := LoadFile(write(t, `{}`+pad)); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("got %v", err)
	}
	// Exactly MaxSize bytes is fine.
	if _, err := LoadFile(write(t, `{}`+pad[:MaxSize-2])); err != nil {
		t.Fatal(err)
	}
}

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestEnvOverrides(t *testing.T) {
	f1, f2 := abs(t, "a.json"), abs(t, "b.json")
	base := Config{File: f1, Lang: "ja", List: "work"}
	got, err := ApplyEnv(base, env(map[string]string{
		"TODO_FILE": f2, "TODO_LANG": "en", "TODO_LIST": "home", "NO_COLOR": "1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{File: f2, Lang: "en", List: "home", NoColor: true}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestEnvEmptyAndAbsent(t *testing.T) {
	base := Config{File: abs(t, "a.json"), Lang: "ja", List: "work", NoColor: true}
	for _, m := range []map[string]string{
		nil,
		{"TODO_FILE": "", "TODO_LANG": "", "TODO_LIST": "", "NO_COLOR": ""},
	} {
		got, err := ApplyEnv(base, env(m))
		if err != nil || got != base {
			t.Errorf("%v: got %+v, %v", m, got, err)
		}
	}
	// An empty NO_COLOR does not switch colour on.
	got, _ := ApplyEnv(Config{}, env(map[string]string{"NO_COLOR": ""}))
	if got.NoColor {
		t.Error("empty NO_COLOR set NoColor")
	}
}

func TestEnvInvalid(t *testing.T) {
	for k, v := range map[string]string{
		"TODO_FILE": "rel.json", "TODO_LANG": "fr", "TODO_LIST": "Bad",
	} {
		_, err := ApplyEnv(Config{}, env(map[string]string{k: v}))
		if err == nil || !strings.HasPrefix(err.Error(), k+":") || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: got %v", k, err)
		}
	}
}

func TestPath(t *testing.T) {
	p, err := Path()
	if err != nil {
		t.Skip(err)
	}
	if !strings.HasSuffix(p, filepath.Join("todo", "config.json")) {
		t.Fatal(p)
	}
}
