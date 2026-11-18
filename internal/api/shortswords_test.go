package api

import (
	"strings"
	"testing"
)

func TestShortsWordsRule(t *testing.T) {
	rule := shortsWordsRule([]string{" Kuki ", "", "Cookie Dough"})
	for _, want := range []string{"in the OUTPUT LANGUAGE", "do not replace them with a translation", "cookies", "Write these names exactly like this: Kuki, Cookie Dough."} {
		if !strings.Contains(rule, want) {
			t.Errorf("no %q in %q", want, rule)
		}
	}
	if strings.Contains(shortsWordsRule(nil), "these names") {
		t.Error("no names, no list")
	}
}
