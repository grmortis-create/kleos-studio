package api

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

func TestParsePitchExamples(t *testing.T) {
	long := []model.Video{{Title: "ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ"}, {Title: "Πως να ξεπεράσεις τον χωρισμό"}}
	got, err := parsePitchExamples(`Here: {"patterns":["a","b","c","d"],
	 "titles":[{"old":"ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ","new":"Πήγα σε ΟΛΑ τα viral μαγαζιά της Αθήνας","why":"x"},
	           {"old":"A title that the channel does not have","new":"Invented","why":"y"},
	           {"old":"πως να ξεπερασεις τον χωρισμο","new":"Πώς να ξεπεράσεις έναν χωρισμό","why":""}],
	 "video":"Not a real video","description":"Πήγα σε όλα...","tags":["viral μαγαζιά αθήνα","cholidou"],"about":"Το κανάλι"}`, long)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Patterns) != 3 || len(got.Titles) != 2 {
		t.Fatalf("patterns %d, titles %+v", len(got.Patterns), got.Titles)
	}
	// The old title is the real one of the channel, also when the AI wrote it without accents.
	if got.Titles[1].Old != "Πως να ξεπεράσεις τον χωρισμό" {
		t.Errorf("old title %q", got.Titles[1].Old)
	}
	if got.Video != long[0].Title {
		t.Errorf("an unknown video becomes the latest one: %q", got.Video)
	}
	if _, err := parsePitchExamples(`{"titles":[{"old":"nothing","new":"x"}]}`, long); err == nil {
		t.Error("an answer without a usable example must fail")
	}
	if _, err := parsePitchExamples("no json", long); err == nil {
		t.Error("no JSON must fail")
	}
}

func TestPitchPrompt(t *testing.T) {
	c := &model.Creator{Title: "Cholidou", Handle: "@cholidou_maria", Subscribers: 63800}
	sys, prompt := pitchPrompt(c, []model.Video{{Title: "Τίτλος", Views: 5, Description: "a\nb"}}, map[string]string{"tiktok": "https://www.tiktok.com/@cholidouu"}, "el")
	for _, want := range []string{"Never invent", "Greek", "[e-mail]", "Για συνεργασίες"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system has no %q", want)
		}
	}
	for _, want := range []string{"Cholidou", "tiktok: https://www.tiktok.com/@cholidouu", "Τίτλος | 5 views", "a / b"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt has no %q", want)
		}
	}
}
