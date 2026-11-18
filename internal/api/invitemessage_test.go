package api

import (
	"strings"
	"testing"
)

// The message tells the creator how to find the channel in Google's list.
func TestInviteMessagePicksTheChannel(t *testing.T) {
	for _, lang := range []string{"el", "en"} {
		msg := inviteMessage(lang, "Hellenic Legends League", "https://example.com/c#x")
		for _, want := range []string{"https://example.com/c#x", "Hellenic Legends League", "6. "} {
			if !strings.Contains(msg, want) {
				t.Errorf("%s message has no %q:\n%s", lang, want, msg)
			}
		}
		if strings.Contains(inviteMessage(lang, "", "l"), "()") {
			t.Errorf("%s: an empty name left empty brackets", lang)
		}
	}
}
