package ai

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

func mustBuild(t *testing.T, in TaskInput, vision bool) (string, string) {
	t.Helper()
	sys, prompt, err := BuildTaskPrompt(in, vision)
	if err != nil {
		t.Fatalf("BuildTaskPrompt(%s): %v", in.Task, err)
	}
	return sys, prompt
}

func assertContains(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("prompt is missing %q", sub)
		}
	}
}

func assertNotContains(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Errorf("prompt must not contain %q", sub)
		}
	}
}

func assertOrder(t *testing.T, s string, parts ...string) {
	t.Helper()
	last := -1
	for _, p := range parts {
		i := strings.Index(s, p)
		if i < 0 {
			t.Errorf("missing %q", p)
			return
		}
		if i < last {
			t.Errorf("%q appears out of order", p)
		}
		last = i
	}
}

func TestSystemPrompt(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskTitles
	sys, _ := mustBuild(t, in, false)
	assertContains(t, sys,
		"Greek creators", "Never invent numbers", "Greeklish", "τόνοι", "ALL CAPS take no accents",
		"exactly ONE JSON object", "first 3-5 words")
}

func TestBuildTitlesPrompt(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskTitles
	in.Instructions = "Μην χρησιμοποιείς emoji."
	in.Tone = "ζεστός, οικογενειακός"
	in.Videos = []model.Video{{Title: "Παστίτσιο όπως της γιαγιάς", Views: 88000, Performance: 4.2, DurationSec: 900}}
	_, p := mustBuild(t, in, false)
	assertContains(t, p,
		"## Channel", "Name: Μαγειρεύοντας με την Έλενα", "Handle: @mageirevontasmetinelena", "Niche: food",
		"Subscribers: 184,000", "Median views per video: 21,000",
		"Current title (31 characters): \"κοτοπουλο στο φουρνο με πατατες\"",
		"Format: Long-form, duration 12:14", "0.59x the channel median views (underperforming)",
		"[FAIL, high impact] Greek accents: 0 of 5 words accented -> Fix: Write proper Greek with τόνους",
		"[WARN, medium impact] Title length: 31 characters",
		"Thumbnail 5.5/10",
		"Παστίτσιο όπως της γιαγιάς",
		"TASK: Write 6 title variants", "TITLE RULES", "OUTPUT LANGUAGE: Greek",
		"TONE: ζεστός, οικογενειακός", "EXTRA INSTRUCTIONS FROM THE STRATEGIST", "Μην χρησιμοποιείς emoji.",
		`{"titles":[{"text":"...","angle":`)
	// Passing checks are not listed; tags/description audits are not relevant here.
	assertNotContains(t, p, "Keyword front-loaded", "Tag count", "DESCRIPTION RULES")
	assertOrder(t, p, "## Channel", "## Video", "## Current audit", "TASK:", "OUTPUT LANGUAGE", "Return exactly one JSON object")

	in.Count = 3
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "Write 3 title variants")
}

func TestBuildDescriptionPrompt(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskDescription
	_, p := mustBuild(t, in, false)
	assertContains(t, p,
		"Canonical socials (the ONLY URLs to use",
		"instagram: https://www.instagram.com/elena.cooks.gr",
		"tiktok: https://www.tiktok.com/@elenacooksgr",
		"email: mailto:collab@elenacooks.gr",
		"Official links (channel About section)", "https://elenacooks.gr",
		"Chapters found in the current description (keep VERBATIM)",
		"  01:15 Το μαρινάρισμα", "  08:10 Ψήσιμο και σερβίρισμα",
		"DESCRIPTION RULES", "copy them VERBATIM", "do NOT create any",
		"Description length: 182 characters", "Canonical socials: 1 of 4 present",
		`"hashtags":["#...","#...","#..."]`)
	// Socials are listed in the canonical display order.
	assertOrder(t, p, "instagram: https://www.instagram.com", "tiktok: https://", "facebook: https://", "email: mailto:")

	in.Video.Description = "Χωρίς χρονόσημα εδώ."
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "Chapters found in the current description: none (do not create timestamps)")
}

func TestBuildTagsPrompt(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskTags
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "Current tags (2, 17 characters): κοτόπουλο, συνταγή", "TAG RULES", "<= 480 characters", "Greeklish", "Tag count: 2 tags")

	in.Video.TagsKnown, in.Video.Tags = false, nil
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "Current tags: unknown")
}

func TestBuildThumbnailPrompt(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskThumbnail
	in.ThumbImage = []byte{0xff, 0xd8, 0xff}
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "## Current thumbnail", "The image exists but this model cannot see it",
		"contrast at phone size 0.12", "clutter 0.71", "text coverage 22%", "dominant colors #7a5c3e #d9c9a8",
		"You cannot see the current image", `set "aiScore" to null`, "THUMBNAIL CONCEPT RULES", "16:9", "Do NOT write the words of the text in the prompt", `"textOptions"`, `"textStyle"`)

	_, p = mustBuild(t, in, true)
	assertContains(t, p, "The image is attached to this message", "The current thumbnail image is attached: critique what you actually see")
	assertNotContains(t, p, "You cannot see the current image")
}

func TestBuildLinksAndFullPrompts(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskLinks
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "canonical socials are the source of truth", "https://instagram.com/elena_cooks_old", "Never invent a URL")

	in.Task = model.TaskFull
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "5 titles", "TITLE RULES", "DESCRIPTION RULES", "TAG RULES", "THUMBNAIL CONCEPT RULES",
		"Title 3.8/10", "Description 5.2/10", "Tags 2.4/10", "Links 3.1/10", `"thumbnail":{"critique"`)
}

func TestBuildChannelTasks(t *testing.T) {
	in := greekFixture()
	in.Video, in.Scores = nil, nil
	in.Creator.Scores = model.ChannelScores{Overall: 4.9, Band: model.BandSerious, Title: 4.1, Thumbnail: 5.6, Description: 3.9, Tags: 3.2, Links: 2.8, Channel: 6.1,
		VideosAnalyzed: 24, TopIssues: []model.IssueAgg{{Element: "title", Label: "No Greek accents", Impact: "high", Count: 19, Total: 24, Fix: "Write proper Greek"}}}
	in.Videos = []model.Video{
		{Title: "Παστίτσιο όπως της γιαγιάς", Views: 88000, Performance: 4.2, DurationSec: 900},
		{Title: "γρηγορο φαγητο 15 λεπτα", Views: 9000, Performance: 0.43, DurationSec: 41, IsShort: true},
	}
	in.Task = model.TaskChannelStrategy
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "About text:", "## Channel audit (24 videos analysed)", "No Greek accents: 19 of 24 videos",
		"\"Παστίτσιο όπως της γιαγιάς\" | long 15:00 | 88,000 views | 4.20x", "| short 0:41 |",
		"Top 5 priorities", "30-day action plan", `{"text":"the full markdown document"`)

	in.Task = model.TaskOutreach
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "cold pitch e-mail", "<= 180 words", `placeholder "[Όνομα]"`, "Public contact e-mail: collab@elenacooks.gr", "εσείς")
	in.User = "Νίκος Παπαδόπουλος"
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "sender's name: Νίκος Παπαδόπουλος")
	assertNotContains(t, p, "{SENDER}")
}

func TestBuildShortsAndJudge(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskShortsMetadata
	in.Video.IsShort, in.Video.DurationSec = true, 42
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "Format: Short (vertical, <= 3 min), duration 0:42", "each <= 60 characters", "8-12 tags")

	in.Task = model.TaskJudge
	in.Candidates = []model.SuggestionContent{
		{Titles: []model.TitleIdea{{Text: "Κοτόπουλο στον φούρνο με πατάτες: το μυστικό της μαρινάδας"}}},
		{Titles: []model.TitleIdea{{Text: "ΤΟ ΚΑΛΥΤΕΡΟ ΚΟΤΟΠΟΥΛΟ ΕΒΕΡ!!!"}}},
	}
	_, p = mustBuild(t, in, false)
	assertContains(t, p, "## Candidates", "[0]\nTitles:", "[1]\nTitles:", "ΤΟ ΚΑΛΥΤΕΡΟ ΚΟΤΟΠΟΥΛΟ ΕΒΕΡ!!! (29 chars)", `{"winner":0`)
}

func TestBuildTaskPromptErrors(t *testing.T) {
	in := greekFixture()
	cases := []TaskInput{
		{Task: model.TaskTitles},                          // no video
		{Task: model.TaskThumbnailImage, Video: in.Video}, // other package
		{Task: "nope", Video: in.Video},
		{Task: model.TaskChannelStrategy}, // no creator
		{Task: model.TaskJudge, Video: in.Video, Candidates: []model.SuggestionContent{{}}}, // < 2 candidates
	}
	for _, c := range cases {
		if _, _, err := BuildTaskPrompt(c, false); err == nil {
			t.Errorf("task %q: want error", c.Task)
		}
	}
}

func TestResolveLanguage(t *testing.T) {
	el := &model.Creator{Language: "el"}
	en := &model.Creator{Language: "en"}
	mixedGreek := &model.Creator{Language: "mixed", GreekRatio: 0.6}
	mixedEnglish := &model.Creator{Language: "mixed", GreekRatio: 0.1}
	tests := []struct {
		in   TaskInput
		want string
	}{
		{TaskInput{Language: "en", Creator: el}, "en"},
		{TaskInput{Language: "el", Creator: en}, "el"},
		{TaskInput{Language: "auto", Creator: en}, "en"},
		{TaskInput{Creator: el}, "el"},
		{TaskInput{Creator: mixedGreek}, "el"},
		{TaskInput{Creator: mixedEnglish}, "en"},
		{TaskInput{Video: &model.Video{DefaultLanguage: "en-US"}}, "en"},
		{TaskInput{}, "el"},
	}
	for i, tc := range tests {
		if got := ResolveLanguage(tc.in); got != tc.want {
			t.Errorf("case %d: got %s want %s", i, got, tc.want)
		}
	}
	in := greekFixture()
	in.Task, in.Language = model.TaskTitles, "en"
	_, p := mustBuild(t, in, false)
	assertContains(t, p, "OUTPUT LANGUAGE: English")
}

// TestInstructionBudget keeps each task's instruction block under ~1,500
// tokens (about 4 characters per token for English instructions).
func TestInstructionBudget(t *testing.T) {
	for task, def := range taskDefs {
		chars := len(def.Intro) + len(def.Rules) + len(def.Schema)
		tokens := chars / 4
		if tokens > 1500 {
			t.Errorf("%s instructions ~%d tokens, want <= 1500", task, tokens)
		}
		t.Logf("%-17s ~%4d tokens (+ shared system prompt ~%d)", task, tokens, len(systemCore)/4)
	}
}

func TestChapterLines(t *testing.T) {
	desc := "Intro text\n0:00 Αρχή\n1:02:03 Τέλος\n(12:30) Bonus\nVisit 12:30 today\n10:15 - Σάλτσα"
	got := chapterLines(desc)
	want := []string{"0:00 Αρχή", "1:02:03 Τέλος", "(12:30) Bonus", "10:15 - Σάλτσα"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTagsLen(t *testing.T) {
	if n := tagsLen([]string{"κοτόπουλο", "συνταγή φούρνου"}); n != 9+1+15+2 {
		t.Fatalf("tagsLen = %d", n)
	}
}
