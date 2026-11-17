package ai

import (
	"errors"
	"testing"
)

func TestIsLoginError(t *testing.T) {
	for msg, want := range map[string]bool{
		"ai: claude-cli: Failed to authenticate: this login reached its time limit and cannot be renewed. Run `claude auth login` to sign in again": true,
		"Not logged in · Please run /login":                     true,
		"ai: claude-cli: exit 1: rate limit reached":            false,
		"ai: gemini: HTTP 429: You exceeded your current quota": false,
	} {
		if got := isLoginError(errors.New(msg)); got != want {
			t.Errorf("%q: %v", msg, got)
		}
	}
}
