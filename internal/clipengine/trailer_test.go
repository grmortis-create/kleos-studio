package clipengine

import (
	"strings"
	"testing"
)

func w(word string, start, end float64) TrailerWord { return TrailerWord{word, start, end} }

func TestTrailerCut(t *testing.T) {
	// A sentence ends at 5.1 s: the cut is there.
	got := TrailerCut([]TrailerWord{w("Λοιπόν", 0, 0.6), w("πάμε", 1, 3.2), w("στο", 3.3, 3.9), w("μαγαζί.", 4, 5.1), w("Και", 5.2, 5.5)}, 40)
	if got != 5.25 {
		t.Errorf("sentence end: %v", got)
	}
	// No sentence end before 6.5 s: the first word that ends after 3.6 s.
	if got := TrailerCut([]TrailerWord{w("α", 0, 1), w("β", 1, 3.9), w("γ", 4, 7)}, 40); got != 4.05 {
		t.Errorf("first word: %v", got)
	}
	// No words, and a clip shorter than the fallback.
	if got := TrailerCut(nil, 40); got != 4.75 {
		t.Errorf("fallback: %v", got)
	}
	if got := TrailerCut(nil, 3); got != 3 {
		t.Errorf("short clip: %v", got)
	}
	// The end of a clip is not passed.
	if got := TrailerCut([]TrailerWord{w("τέλος.", 3, 4)}, 4.05); got != 4.05 {
		t.Errorf("clip end: %v", got)
	}
}

func TestTrailerArgs(t *testing.T) {
	args := strings.Join(trailerArgs([]TrailerPiece{{"a.mp4", 4.05}, {"b.mp4", 5.25}}, 1080, 1920, "out.mp4"), " ")
	for _, want := range []string{"-t 4.05 -i a.mp4", "-t 5.25 -i b.mp4", "scale=1080:1920", "afade=t=out:st=3.87:d=0.18", "afade=t=out:st=5.07", "[v0][a0][v1][a1]concat=n=2:v=1:a=1[v][a]", "-movflags +faststart out.mp4"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %q in %s", want, args)
		}
	}
}
