// Package config reads the user's settings file, todo/config.json under the
// user config directory, and applies the environment over it.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/yagihash/todo/internal/todo"
)

// MaxSize is the largest config file that is read, in bytes (64 KiB).
const MaxSize = 64 << 10

// Languages accepted for the lang setting.
const (
	LangJA = "ja"
	LangEN = "en"
)

// Config holds the settings. An empty File, Lang or List means "not set":
// the caller uses its own default.
type Config struct {
	File    string // absolute path of the save file
	Lang    string // "ja", "en" or ""
	List    string // name of the default list, or ""
	NoColor bool
	Hooks   bool // default false
}

// fileFormat is the JSON shape. Pointers tell "absent" from "empty".
type fileFormat struct {
	File    *string `json:"file"`
	Lang    *string `json:"lang"`
	List    *string `json:"list"`
	NoColor *bool   `json:"no_color"`
	Hooks   *bool   `json:"hooks"`
}

// Path returns the default config file path: todo/config.json under
// os.UserConfigDir().
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "todo", "config.json"), nil
}

// Load reads the config file at the default path. A missing file gives the
// defaults.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	return LoadFile(path)
}

// LoadFile reads the config file at path. A missing file gives the defaults.
// Errors are single-line and do not start with "todo:".
func LoadFile(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, oneLine(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxSize+1))
	if err != nil {
		return Config{}, oneLine(err)
	}
	if len(data) > MaxSize {
		return Config{}, fmt.Errorf("config file %s is larger than %d KiB", path, MaxSize>>10)
	}
	return parse(data, path)
}

func parse(data []byte, path string) (Config, error) {
	var raw fileFormat
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("config file %s: %s", path, strings.TrimPrefix(oneLine(err).Error(), "json: "))
	}
	if _, err := dec.Token(); err != io.EOF {
		return Config{}, fmt.Errorf("config file %s: unexpected data after the JSON object", path)
	}
	var c Config
	if raw.File != nil {
		if err := checkFile(*raw.File); err != nil {
			return Config{}, fmt.Errorf("config file %s: field %q: %s", path, "file", oneLine(err))
		}
		c.File = *raw.File
	}
	if raw.Lang != nil {
		if err := checkLang(*raw.Lang); err != nil {
			return Config{}, fmt.Errorf("config file %s: field %q: %s", path, "lang", oneLine(err))
		}
		c.Lang = *raw.Lang
	}
	if raw.List != nil {
		if err := todo.CheckListName(*raw.List); err != nil {
			return Config{}, fmt.Errorf("config file %s: field %q: %s", path, "list", oneLine(err))
		}
		c.List = *raw.List
	}
	if raw.NoColor != nil {
		c.NoColor = *raw.NoColor
	}
	if raw.Hooks != nil {
		c.Hooks = *raw.Hooks
	}
	return c, nil
}

// ApplyEnv returns c with the environment applied over it. lookup reads one
// variable (os.LookupEnv fits). TODO_FILE, TODO_LANG and TODO_LIST win over
// the file when non-empty and valid; NO_COLOR wins when non-empty. Empty
// values are ignored. Errors name the variable.
func ApplyEnv(c Config, lookup func(string) (string, bool)) (Config, error) {
	get := func(name string) string {
		v, _ := lookup(name)
		return v
	}
	if v := get("TODO_FILE"); v != "" {
		if err := checkFile(v); err != nil {
			return Config{}, fmt.Errorf("TODO_FILE: %s", oneLine(err))
		}
		c.File = v
	}
	if v := get("TODO_LANG"); v != "" {
		if err := checkLang(v); err != nil {
			return Config{}, fmt.Errorf("TODO_LANG: %s", oneLine(err))
		}
		c.Lang = v
	}
	if v := get("TODO_LIST"); v != "" {
		if err := todo.CheckListName(v); err != nil {
			return Config{}, fmt.Errorf("TODO_LIST: %s", oneLine(err))
		}
		c.List = v
	}
	if get("NO_COLOR") != "" {
		c.NoColor = true
	}
	return c, nil
}

func checkFile(p string) error {
	if !filepath.IsAbs(p) {
		return fmt.Errorf("%q is not an absolute path", p)
	}
	return nil
}

func checkLang(l string) error {
	if l != LangJA && l != LangEN {
		return fmt.Errorf("%q is not %q or %q", l, LangJA, LangEN)
	}
	return nil
}

// oneLine returns err with line breaks folded into spaces.
func oneLine(err error) error {
	s := err.Error()
	if !strings.ContainsAny(s, "\r\n") {
		return err
	}
	return errors.New(strings.Join(strings.Fields(s), " "))
}
