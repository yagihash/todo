package todo

import (
	"reflect"
	"testing"
)

func TestMatches(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		words []string
		want  bool
	}{
		{"no words", "anything", nil, true},
		{"empty words", "anything", []string{"", ""}, true},
		{"substring", "buy milk", []string{"mil"}, true},
		{"ascii case", "Buy MILK", []string{"milk", "BUY"}, true},
		{"all words needed", "buy milk", []string{"buy", "eggs"}, false},
		{"order free", "buy milk", []string{"milk", "buy"}, true},
		{"non-ascii case", "Äpfel kaufen", []string{"äPFEL"}, true},
		{"non-ascii case reverse", "äpfel", []string{"Ä"}, true},
		{"strasse", "STRASSE", []string{"strasse"}, true},
		{"sharp s not ss", "straße", []string{"strasse"}, false},
		{"full-width differs", "abc", []string{"ＡＢＣ"}, false},
		{"full-width differs reverse", "ＡＢＣ", []string{"abc"}, false},
		{"full-width same", "ＡＢＣ", []string{"ＡＢＣ"}, true},
		{"hiragana", "ひらがなを書く", []string{"がな"}, true},
		{"katakana", "コーヒーを買う", []string{"ヒー"}, true},
		{"kanji", "牛乳を買う", []string{"牛乳"}, true},
		{"mixed", "Go言語のtodoアプリ", []string{"言語の", "TODO"}, true},
		{"hiragana not katakana", "ひらがな", []string{"ヒラガナ"}, false},
		{"katakana not hiragana", "カタカナ", []string{"かたかな"}, false},
		{"japanese miss", "牛乳を買う", []string{"卵"}, false},
		{"japanese words all", "牛乳を買う", []string{"牛乳", "卵"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Matches(Task{Text: tt.text}, tt.words...); got != tt.want {
				t.Errorf("Matches(%q, %q) = %v, want %v", tt.text, tt.words, got, tt.want)
			}
		})
	}
}

func TestFind(t *testing.T) {
	l := &List{}
	for _, s := range []string{"Buy milk", "牛乳を買う", "walk the dog", "MILK shake"} {
		if _, err := l.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	texts := func(ts []Task) []string {
		var out []string
		for _, x := range ts {
			out = append(out, x.Text)
		}
		return out
	}
	if got, want := texts(l.Find("milk")), []string{"Buy milk", "MILK shake"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Find(milk) = %q, want %q", got, want)
	}
	if got, want := texts(l.Find("牛乳")), []string{"牛乳を買う"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Find(牛乳) = %q, want %q", got, want)
	}
	if got := l.Find("nothing"); len(got) != 0 {
		t.Errorf("Find(nothing) = %v, want none", got)
	}
	if got := l.Find(); len(got) != 4 {
		t.Errorf("Find() returned %d tasks, want 4", len(got))
	}
}
