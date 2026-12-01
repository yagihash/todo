package todo

import (
	"strings"
	"unicode"
)

// IsControl reports whether r is a C0 control, DEL or a C1 control.
func IsControl(r rune) bool {
	return r < 0x20 || (r >= 0x7f && r <= 0x9f)
}

// isInvisible reports whether r is a bidirectional control or a format
// character that can reorder or hide how a line looks.
func isInvisible(r rune) bool {
	switch {
	case r >= 0x202A && r <= 0x202E, // embeddings and overrides
		r >= 0x2066 && r <= 0x2069,            // isolates
		r == 0x200E, r == 0x200F, r == 0x061C, // direction marks
		r >= 0x200B && r <= 0x200D, // zero width space, ZWNJ, ZWJ
		r == 0x2060, r == 0xFEFF:   // word joiner, BOM
		return true
	}
	return false
}

// joinsEmoji reports whether a zero width joiner between prev and next is
// part of an emoji sequence: a symbol (or an emoji modifier or variation
// selector) before it and a symbol after it.
func joinsEmoji(prev, next rune) bool {
	return (unicode.Is(unicode.So, prev) || unicode.Is(unicode.Sk, prev) || prev == 0xFE0F) &&
		unicode.Is(unicode.So, next)
}

// unsafeAt reports whether rs[i] is a control character or a bidirectional or
// invisible format character that Safe replaces. A zero width joiner that
// joins two emoji is not.
func unsafeAt(rs []rune, i int) bool {
	r := rs[i]
	switch {
	case IsControl(r):
		return true
	case r == 0x200D && i > 0 && i+1 < len(rs) && joinsEmoji(rs[i-1], rs[i+1]):
		return false
	}
	return isInvisible(r)
}

// Safe returns s with each control character and each bidirectional or
// invisible format character replaced by U+FFFD, so that nothing printed can
// act on the terminal or change how a line looks. A zero width joiner that
// joins two emoji is kept. s itself is not changed.
func Safe(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if unsafeAt(rs, i) {
			r = '\uFFFD'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Strip returns the runes of s without the characters that Safe would
// replace, so that input never holds what could not be drawn as it is.
func Strip(s string) []rune {
	rs := []rune(s)
	out := make([]rune, 0, len(rs))
	for i, r := range rs {
		if !unsafeAt(rs, i) {
			out = append(out, r)
		}
	}
	return out
}
