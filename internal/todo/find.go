package todo

import "strings"

// Matches reports whether the text of t contains every one of words as a
// substring. Only the text is searched, not notes or tags.
//
// The rules are:
//   - Each word is matched as a plain substring of the text; there are no
//     wildcards or regular expressions, and the order of the words does not
//     matter.
//   - Case is ignored for every letter that has case, including non-ASCII
//     ones: "Ä" matches "ä" and "STRASSE" matches "strasse". Case is folded
//     rune by rune (Unicode lower case), so "ß" does not match "SS".
//   - Full-width and half-width letters are different: "ＡＢＣ" does not match
//     "abc".
//   - Japanese text (hiragana, katakana, kanji, mixed with ASCII) matches by
//     substring too. Hiragana and katakana are different: "ひらがな" does not
//     match "ヒラガナ".
//   - Empty words are ignored. With no words, or only empty words, every task
//     matches.
func Matches(t Task, words ...string) bool {
	text := strings.ToLower(t.Text)
	for _, w := range words {
		if !strings.Contains(text, strings.ToLower(w)) {
			return false
		}
	}
	return true
}

// Find returns the tasks of the list that Matches the words, in list order.
// It returns a copy, so changing the result does not change the list. The
// matching rules are those of Matches: every word must be a substring of the
// text, case is ignored (also for non-ASCII letters), full-width and
// half-width letters differ, hiragana and katakana differ, and with no words
// (or only empty words) every task matches.
func (l *List) Find(words ...string) []Task {
	var found []Task
	for _, t := range l.Tasks() {
		if Matches(t, words...) {
			found = append(found, t)
		}
	}
	return found
}
