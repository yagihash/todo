package todo

import "testing"

func TestSafe(t *testing.T) {
	tests := []struct{ in, want string }{
		{"buy milk", "buy milk"},
		{"日本語のタスク", "日本語のタスク"},
		{"a\x1b[31mb\nc\td\x7f\u009b", "a�[31mb�c�d��"},
		{"a\u202eb\u202ac\u2066d\u2069e", "a�b�c�d�e"},
		{"a\u200eb\u200fc\u061cd", "a�b�c�d"},
		{"a\u200bb\u200cc\u2060d\ufeffe", "a�b�c�d�e"},
		{"a\u00adb\u034fc\u180ed", "a�b�c�d"},
		{"a\u2061b\u2062c\u2063d\u2064e", "a�b�c�d�e"},
		{"a\U000e0000b\U000e0020c\U000e007fd", "a�b�c�d"},
		{"👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧"},
		{"❤️\u200d🔥", "❤️\u200d🔥"},
		{"👍🏽\u200d🧑", "👍🏽\u200d🧑"},
		{"a\u200db", "a�b"},
		{"\u200d👨", "�👨"},
		{"👨\u200d", "👨�"},
		{"👨\u200d\u200d👩", "👨��👩"},
	}
	for _, tt := range tests {
		if got := Safe(tt.in); got != tt.want {
			t.Errorf("Safe(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSafeLineSeparators(t *testing.T) {
	if got := Safe("a b c"); got != "a�b�c" {
		t.Errorf("Safe = %q", got)
	}
	if got := string(Strip("a b c")); got != "abc" {
		t.Errorf("Strip = %q", got)
	}
}
