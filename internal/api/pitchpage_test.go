package api

import (
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

func TestParsePitchExamples(t *testing.T) {
	long := []model.Video{{Title: "ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ"}, {Title: "Πως να ξεπεράσεις τον χωρισμό"}}
	got, err := parsePitchExamples(`Here: {"patterns":["a","b","c","d"],
	 "titles":[{"old":"ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ","new":"Πήγα σε ΟΛΑ τα viral μαγαζιά της Αθήνας","why":"x"},
	           {"old":"A title that the channel does not have","new":"Invented","why":"y"},
	           {"old":"πως να ξεπερασεις τον χωρισμο","new":"Πώς να ξεπεράσεις έναν χωρισμό","why":""}],
	 "video":"Not a real video","description":"Πήγα σε όλα...\n00:00 Intro\n[02:15] Invented\n[05:40] Invented","tags":["viral μαγαζιά αθήνα","cholidou"],"about":"Το κανάλι",
	 "retention":[{"start":"00:10","end":"01:00","what":"x"}]}`, long, nil)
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
	// Without a transcript, every time is an invention: no chapters, no moments.
	if strings.Contains(got.Description, "02:15") || strings.Contains(got.Description, "00:00") || len(got.Moments) != 0 || got.FromTranscript {
		t.Errorf("no transcript: %q %+v", got.Description, got.Moments)
	}
	if _, err := parsePitchExamples(`{"titles":[{"old":"nothing","new":"x"}]}`, long, nil); err == nil {
		t.Error("an answer without a usable example must fail")
	}
	if _, err := parsePitchExamples("no json", long, nil); err == nil {
		t.Error("no JSON must fail")
	}
}

func sampleVideoText() *pitchVideoText {
	blocks := []textBlock{{0, "Λοιπόν, σήμερα"}, {30 * time.Second, "πρώτο μαγαζί"}, {60 * time.Second, "δεύτερο"}, {90 * time.Second, "τρίτο"}, {120 * time.Second, "τέλος"}}
	return &pitchVideoText{Video: model.Video{Title: "ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ", Views: 157000}, Blocks: blocks, Duration: 150 * time.Second, Auto: true,
		Signals: []string{"No speech from 01:30 to 02:00 (30 seconds)."}}
}

func TestParseWithTranscript(t *testing.T) {
	long := []model.Video{{Title: "ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ"}}
	vt := sampleVideoText()
	got, err := parsePitchExamples(`{"titles":[{"old":"ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ","new":"Πήγα σε ΟΛΑ τα viral μαγαζιά","why":""}],
	 "description":"Πήγα σε όλα.\n\n00:00 Αρχή\n00:31 Το πρώτο μαγαζί\n[01:00] Το δεύτερο\n09:59 Invented\n02:00 Το τέλος\n\nInstagram: x",
	 "retention":[{"start":"01:30","end":"02:00","what":"Μουσική χωρίς λόγια","why":"y","fix":"z"},{"start":"07:00","end":"08:00","what":"Invented"},{"start":"00:40","end":"00:20","what":"Backwards"}]}`, long, vt)
	if err != nil {
		t.Fatal(err)
	}
	want := "Πήγα σε όλα.\n\n00:00 Αρχή\n00:31 Το πρώτο μαγαζί\n01:00 Το δεύτερο\n02:00 Το τέλος\n\nInstagram: x"
	if got.Description != want {
		t.Errorf("chapters:\n%s\nwant:\n%s", got.Description, want)
	}
	if !got.FromTranscript || got.Video != vt.Video.Title || got.Length != vt.Duration {
		t.Errorf("transcript facts %+v", got)
	}
	if len(got.Moments) != 1 || got.Moments[0].From != 90*time.Second || got.Moments[0].What != "Μουσική χωρίς λόγια" {
		t.Errorf("moments %+v", got.Moments)
	}
}

func TestFixChapters(t *testing.T) {
	starts := []time.Duration{0, 30 * time.Second, 60 * time.Second, 90 * time.Second}
	// Fewer than 3 real chapters: YouTube shows none, so none stay.
	if got := fixChapters("Κείμενο\n00:00 Αρχή\n00:30 Ένα\n05:00 Ψέμα", starts, 2*time.Minute); got != "Κείμενο" {
		t.Errorf("too few: %q", got)
	}
	// The first chapter becomes 00:00, and chapters too close together go.
	if got := fixChapters("00:05 Αρχή\n00:12 Κοντά\n00:30 Ένα\n01:00 Δύο", starts, 2*time.Minute); got != "00:00 Αρχή\n00:30 Ένα\n01:00 Δύο" {
		t.Errorf("first and gap: %q", got)
	}
	// The placeholder lines of an old prompt go too.
	if got := fixChapters("Α\n[time] Πρώτη στάση\nΒ", nil, 0); got != "Α\nΒ" {
		t.Errorf("placeholders: %q", got)
	}
	for in, want := range map[string]time.Duration{"1:34": 94 * time.Second, "[02:15]": 135 * time.Second, "1:02:03": time.Hour + 2*time.Minute + 3*time.Second} {
		if got, ok := parseClock(in); !ok || got != want {
			t.Errorf("parseClock(%q) = %v", in, got)
		}
	}
	if _, ok := parseClock("1:75"); ok {
		t.Error("1:75 is not a time")
	}
}

func TestTranscriptSignals(t *testing.T) {
	lines := []youtube.TranscriptLine{{Start: 12 * time.Second, Text: "Γεια"}, {Start: 20 * time.Second, Text: "[μουσική]"}, {Start: 60 * time.Second, Text: "πάμε"}, {Start: 70 * time.Second, Text: "τέλος"}}
	got := strings.Join(transcriptSignals(lines, 3*time.Minute, "el"), " | ")
	for _, want := range []string{"first words come at 00:12", "No speech from 00:12 to 01:00", "last words come at 01:10, and the video ends at 03:00"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	blocks := transcriptBlocks(lines, 3*time.Minute)
	if len(blocks) != 2 || blocks[0].Start != 12*time.Second || blocks[0].Text != "Γεια [μουσική]" || blocks[1].Text != "πάμε τέλος" {
		t.Errorf("blocks %+v", blocks)
	}
}

func TestPitchPrompt(t *testing.T) {
	c := &model.Creator{Title: "Cholidou", Handle: "@cholidou_maria", Subscribers: 63800}
	long := []model.Video{{Title: "Τίτλος", Views: 5, Description: "a\nb"}}
	sys, prompt := pitchPrompt(c, long, map[string]string{"tiktok": "https://www.tiktok.com/@cholidouu"}, "el", nil)
	for _, want := range []string{"Never invent", "Greek", "[e-mail]", "Για συνεργασίες", "NO chapters", "No marketing words"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system has no %q", want)
		}
	}
	for _, want := range []string{"Cholidou", "tiktok: https://www.tiktok.com/@cholidouu", "Τίτλος | 5 views", "a / b"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt has no %q", want)
		}
	}
	sys, prompt = pitchPrompt(c, long, nil, "el", sampleVideoText())
	for _, want := range []string{"TRANSCRIPT", "retention", "mm:ss"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system with a transcript has no %q", want)
		}
	}
	for _, want := range []string{"EXAMPLE VIDEO: ΠΗΓΑ ΣΕ ΟΛΑ", "length 02:30", "No speech from 01:30", "[00:30] πρώτο μαγαζί"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt with a transcript has no %q", want)
		}
	}
}

func TestParsePitchExamplesExtraText(t *testing.T) {
	long := []model.Video{{Title: "ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ"}}
	answer := `Here it is:
{"titles":[{"old":"ΠΗΓΑ ΣΕ ΟΛΑ ΤΑ VIRAL ΜΑΓΑΖΙΑ ΤΗΣ ΑΘΗΝΑΣ","new":"Πήγα σε ΟΛΑ τα viral μαγαζιά","why":"x"}],"tags":["a"]},
{"note":"a second object that the AI added"} and some words`
	got, err := parsePitchExamples(answer, long, nil)
	if err != nil {
		t.Fatalf("text after the JSON must not break the answer: %v", err)
	}
	if len(got.Titles) != 1 {
		t.Errorf("titles %+v", got.Titles)
	}
}
