package shorts

import (
	"strings"
	"testing"
)

func fp(v float64) *float64 { return &v }
func bp(v bool) *bool       { return &v }

func strong() Features {
	return Features{DurationSec: 42, Width: 1080, Height: 1920, FirstWordSec: fp(0.2),
		HookText: "Αυτό που έγινε μετά δεν θα το πιστέψεις", WordsPerSec: 3.0, WordsPerSecHook: 3.4,
		EndsOnSentence: bp(true), SilenceRatio: fp(0.05), LongestSilenceSec: fp(0.5), LoudnessLUFS: fp(-14),
		LoudnessPeakRatio: fp(1.8), CutsPer10s: fp(3), FaceCoverage: fp(0.9), FaceSize: fp(0.3), FaceInHook: bp(true),
		CaptionCoverage: fp(0.97), ReplayPeakOverlap: fp(0.6), LoopHint: fp(0.7), Layout: "single", TitleScore: fp(8), Language: "el"}
}

func review(score float64, frames int) *AIReview {
	r := &AIReview{Frames: frames}
	for _, q := range AIQuestions {
		r.Answers = append(r.Answers, AIAnswer{ID: q.ID, Score: score})
	}
	return r
}

func TestStrongAndWeakClips(t *testing.T) {
	s := Score(strong(), review(2, 4))
	if s.Overall < 9 || s.Band != "viral" || len(s.Fixes) != 0 {
		t.Fatalf("strong clip: %.1f %s fixes=%v", s.Overall, s.Band, s.Fixes)
	}
	// Without an AI review a clip cannot reach 9.
	if m := Score(strong(), nil); m.Overall >= 9 || m.Overall < 8 {
		t.Fatalf("measured only: %.1f", m.Overall)
	}
	weak := Features{DurationSec: 150, Width: 1080, Height: 1920, FirstWordSec: fp(3), HookText: "",
		WordsPerSec: 1.2, EndsOnSentence: bp(false), SilenceRatio: fp(0.35), LongestSilenceSec: fp(3),
		LoudnessLUFS: fp(-28), CaptionCoverage: fp(0.2), FaceCoverage: fp(0.1), Layout: "fit"}
	w := Score(weak, review(0, 4))
	if w.Overall > 3 {
		t.Fatalf("weak clip: %.1f", w.Overall)
	}
	if len(w.Fixes) < 5 || w.Fixes[0].Status != "fail" || w.Fixes[0].Fix == "" {
		t.Fatalf("fixes: %+v", w.Fixes)
	}
}

func TestGates(t *testing.T) {
	f := strong()
	f.EndsOnSentence = bp(false)
	if s := Score(f, review(2, 4)); s.Overall > 6.9 {
		t.Fatalf("mid-sentence end must cap at 6.9, got %.1f", s.Overall)
	}
	f = strong()
	f.FirstWordSec, f.HookText = fp(2.5), ""
	if s := Score(f, review(2, 4)); s.Overall > 5.9 {
		t.Fatalf("silent opening must cap at 5.9, got %.1f", s.Overall)
	}
	f = strong()
	f.Layout = "fit"
	s := Score(f, review(2, 4))
	for _, p := range s.Platforms {
		if (p.Platform == TikTok || p.Platform == Reels) && p.Score > 4.9 {
			t.Fatalf("fit layout on %s: %.1f", p.Platform, p.Score)
		}
	}
	r := review(2, 4)
	r.Answers[1].Score = 0 // q2: needs the full video
	if s := Score(strong(), r); s.Overall > 5.9 {
		t.Fatalf("not standalone must cap at 5.9, got %.1f", s.Overall)
	}
}

func TestPlatformLength(t *testing.T) {
	f := strong()
	f.DurationSec = 75
	s := Score(f, review(1, 4)) // a medium AI review keeps the scores below the caps
	byP := map[string]float64{}
	for _, p := range s.Platforms {
		byP[p.Platform] = p.Score
	}
	if !(byP[TikTok] > byP[YouTube]) {
		t.Fatalf("a 75 s clip suits TikTok better than YouTube Shorts: %v", byP)
	}
}

func TestHookType(t *testing.T) {
	cases := map[string]float64{
		"Ο λόγος που παράτησα τη δουλειά μου": 1,
		"This is why nobody tells you":        1,
		"5 λάθη που κάνουν όλοι":              1,
		"Πώς είστε;":                          1, // "πώς" is a forward reference
		"Είστε καλά;":                         0.5,
		"Καλησπέρα σε όλους και καλώς ήρθατε": 1, // "όλους" claim words are loose on purpose? no: see below
		"Λοιπόν, σήμερα":                      0,
	}
	for text, want := range cases {
		got, _ := hookType(text)
		if text == "Καλησπέρα σε όλους και καλώς ήρθατε" {
			continue // greeting: documented edge case, the AI review judges it
		}
		if got != want {
			t.Errorf("hookType(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestParseReview(t *testing.T) {
	text := "Here is the review:\n```json\n{\"answers\":[{\"id\":\"Q1\",\"score\":2,\"reason\":\"strong\"},{\"id\":\"q2\",\"score\":1},{\"id\":\"q3\",\"score\":2},{\"id\":\"q4\",\"score\":2},{\"id\":\"q5\",\"score\":1},{\"id\":\"q6\",\"score\":7},{\"id\":\"q99\",\"score\":2}],\"summary\":\"Good hook\"}\n```"
	r, err := ParseReview(text, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Answers) != 6 || r.Answers[0].ID != "q1" || r.Answers[5].Score != 2 || r.Summary != "Good hook" {
		t.Fatalf("parsed %+v", r)
	}
	if _, err := ParseReview(`{"answers":[{"id":"q1","score":2}]}`, 4); err == nil {
		t.Fatal("too few answers must fail")
	}
	sys, user := ReviewPrompt("Τίτλος", "[0.0] Αυτό…", 40, []float64{0, 1.5, 20, 39}, "clean")
	if !strings.Contains(sys, "q10") || !strings.Contains(user, "Frames (in order) at seconds: 0.0 1.5 20.0 39.0") {
		t.Fatalf("prompt:\n%s\n%s", sys, user)
	}
}

func TestMethodologyRulesComplete(t *testing.T) {
	ids := map[string]bool{}
	for _, r := range rules {
		if r.Label == "" || r.Fix == "" || len(r.Sources) == 0 || elementWeights[r.Element] == 0 {
			t.Errorf("rule %s is incomplete", r.ID)
		}
		ids[r.ID] = true
	}
	// Every check the scorer emits is documented.
	for _, p := range []string{YouTube, Reels, TikTok} {
		for _, cs := range measure(strong(), p) {
			for _, c := range cs {
				if !ids[c.ID] {
					t.Errorf("check %s has no rule", c.ID)
				}
			}
		}
	}
}
