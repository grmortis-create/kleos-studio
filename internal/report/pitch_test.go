package report

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"kleos/internal/insights"
	"kleos/internal/model"
)

func pitchSample() PitchData {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	var vids []model.Video
	for i := 0; i < 14; i++ {
		vids = append(vids, model.Video{ID: fmt.Sprintf("v%d", i), Title: fmt.Sprintf("ΠΗΓΑ ΣΤΟ ΜΕΡΟΣ %d", i), Views: int64(50000 + i*9000), PublishedAt: now.AddDate(0, 0, -7*(i+1)),
			DurationSec: 900, Description: "Αν σας άρεσε πατήστε like\nInstagram: name", TagsKnown: true, Tags: []string{"vlog"}, ThumbnailURL: "https://i.ytimg.com/vi/x/hqdefault.jpg"})
	}
	vids = append(vids, model.Video{ID: "s1", Title: "Short", IsShort: true, Views: 200000, PublishedAt: now.AddDate(0, 0, -2)})
	c := &model.Creator{Title: "Cholidou", Handle: "@cholidou_maria", Subscribers: 63800, TotalViews: 10116395, VideoCount: 91,
		Scores: model.ChannelScores{Overall: 5.9, Title: 6.4, Description: 4.1, Tags: 5.9, Thumbnail: 8.7, Links: 1.9, Channel: 6.2,
			TopIssues:      []model.IssueAgg{{CheckID: "links.plain_handles", Count: 70, Total: 77}, {CheckID: "title.keyword_front", Count: 84, Total: 91}, {CheckID: "tags.first", Count: 69, Total: 69}, {CheckID: "description.length", Count: 91, Total: 91, Fix: "Write more"}},
			ChannelElement: model.ElementScore{Checks: []model.Check{{ID: "channel.email", Status: "warn"}, {ID: "channel.about_length", Status: "warn", Detail: "11 words - very short"}, {ID: "channel.thumb_text_style", Status: "warn"}}}}}
	links := insights.ChannelLinkProblems([]model.SocialLink{
		{Label: "TIKTOK", Source: "about", URL: "https://l.instagram.com/?u=https%3A%2F%2Fwww.tiktok.com%2F%40cholidouu%3F_t%3Dx"},
		{Label: "INSTAGRAM", Source: "about", URL: "https://www.instagram.com/cholidou_maria/profilecard/?igsh=abc"},
	})
	return PitchData{Creator: c, Videos: vids, Facts: model.SponsorFacts{AvgViews: 120900, UploadsPerMonth: 7.3, AvgShortViews: 65801}, Links: links,
		Brands: []PitchBrand{{Name: "Myprotein", Category: "γυμναστική"}}, OwnDeals: []string{"About You"}, Offer: "Ο πρώτος μήνας είναι δωρεάν.",
		Agency: "Agency", Email: "hi@agency.gr", Lang: "el", Now: now}
}

func TestRenderPitch(t *testing.T) {
	d := pitchSample()
	d.Examples = &PitchExamples{Patterns: []string{"Οι εμπειρίες φέρνουν τις περισσότερες προβολές."}, Titles: []PitchTitle{{Old: "ΠΗΓΑ ΣΤΟ ΜΕΡΟΣ 1", New: "Πήγα στο ΠΙΟ περίεργο μέρος", Why: "Πιο ευανάγνωστο"}},
		Video: "ΠΗΓΑ ΣΤΟ ΜΕΡΟΣ 0", Description: "Πήγα <script>x</script>", Tags: []string{"vlog αθήνα"}, About: "Το κανάλι",
		FromTranscript: true, Length: 30 * time.Minute, Moments: []PitchMoment{{From: 0, To: 90 * time.Second, What: "Μεγάλη εισαγωγή", Why: "Ο θεατής δεν βλέπει το θέμα", Fix: "Ξεκίνα με το πρώτο μαγαζί"}}}
	html, err := RenderPitch(d)
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{
		"Ανάλυση καναλιού", "Cholidou", "5,9", "8,7", "63.800 συνδρομητές", "10,1M προβολές", "120.900", "<svg", "μέσος όρος",
		"Πολύ μικρές περιγραφές", "Κανένα βίντεο δεν έχει κεφάλαια", "Σε 70 από τα 77 βίντεο", "εικονίδιο του Instagram", "κάρτα προφίλ",
		"TikTok: https://www.tiktok.com/@cholidouu", "Instagram: https://www.instagram.com/cholidou_maria", "e-mail για συνεργασίες", "μόνο 11 λέξεις",
		"Πήγα στο ΠΙΟ περίεργο μέρος", "Myprotein", "About You", "Πού μπορεί να χάνει θεατές", "0:00–1:30", "Μεγάλη εισαγωγή", "Ξεκίνα με το πρώτο μαγαζί", "πραγματικούς χρόνους", "Ο πρώτος μήνας είναι δωρεάν.", "hi@agency.gr", "5 Νοε 2026",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	// Text from the AI is escaped: it cannot add a script to the page.
	if strings.Contains(s, "<script>x") {
		t.Error("the AI text was not escaped")
	}
	if strings.Contains(s, "<main") {
		t.Error("a <main> element makes the online viewer add its install card")
	}
}

func TestRenderPitchWithoutAI(t *testing.T) {
	d := pitchSample()
	d.Lang = "en"
	html, err := RenderPitch(d)
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	for _, want := range []string{"Channel analysis", "63,800 subscribers", "Write more", "Very short descriptions", "TikTok: https://www.tiktok.com/@cholidouu"} {
		if !strings.Contains(s, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	// A channel with no audit and no videos still gives a page.
	empty := PitchData{Creator: &model.Creator{Title: "New"}, Lang: "el"}
	if _, err := RenderPitch(empty); err != nil {
		t.Fatal(err)
	}
}

func TestNumbers(t *testing.T) {
	if thousands(63800, "el") != "63.800" || thousands(1234567, "en") != "1,234,567" || thousands(999, "el") != "999" {
		t.Error("thousands")
	}
	if short(10116395, "el") != "10,1M" || short(10116395, "en") != "10.1M" {
		t.Error("short")
	}
	if !mostlyCaps("ΠΗΓΑ ΣΤΟ ΣΠΙΤΙ") || mostlyCaps("Πήγα στο ΣΠΙΤΙ μου σήμερα") {
		t.Error("caps")
	}
}

func TestRenderPitchRatedAndShorts(t *testing.T) {
	d := pitchSample()
	d.Rated = []PitchRated{
		{Old: "ΠΗΓΑ ΣΤΟ ΜΕΡΟΣ 1", New: "Πήγα στο ΠΙΟ περίεργο μέρος", Thumb: "https://i.ytimg.com/vi/x/hq.jpg", Before: 4.2, After: 7.9,
			Elements: []PitchRatedElement{{Key: "title", Before: 3.1, After: 8.8}, {Key: "description", Before: 2.0, After: 7.5}}},
		{Old: "Ίδιος τίτλος", Before: 5.5, After: 6.1},
	}
	d.Shorts = []PitchShort{
		{Title: "Trailer", Trailer: true, Seconds: 31, Poster: "data:image/jpeg;base64,/9j/AAAA", Media: 1, LocalSrc: "/api/clips/jobs/j1/trailer.mp4"},
		{Title: "Το πρώτο Short", Score: 8.6, Band: "viral", Seconds: 42, Poster: "data:image/jpeg;base64,/9j/BBBB"},
		{Title: "Το δεύτερο Short", Score: 6.9, Band: "average", Seconds: 40, Poster: "data:image/jpeg;base64,/9j/CCCC"}, // a rating saved before "good"
		{Title: "Το τρίτο Short", Score: 5.4, Band: "average", Seconds: 38, Poster: "data:image/jpeg;base64,/9j/DDDD"},
	}
	d.ShortsURL = "https://drive.google.com/drive/folders/abc"
	html, err := RenderPitch(d)
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	for _, want := range []string{
		"Πριν και μετά: η βαθμολογία των βίντεό σου", "4,2", "7,9", "&#43;3,7", "Πήγα στο ΠΙΟ περίεργο μέρος",
		"Τα Shorts που φτιάξαμε", `data-vf-media="1"`, `<source src="/api/clips/jobs/j1/trailer.mp4"`, `poster="data:image/jpeg;base64,/9j/AAAA"`, `controls`, `src="data:image/jpeg;base64,/9j/BBBB"`,
		"Viral", "8,6", `>Καλό<`, `>Μέτριο<`, "https://drive.google.com/drive/folders/abc", "Κατέβασε όλα τα Shorts",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("the page misses %q", want)
		}
	}
	if strings.Contains(h, "ZgotmplZ") {
		t.Error("the template removed an address")
	}
	// The order that the agency wants: numbers, then the rating before / after, then the Shorts, then the rest.
	a, b, c := strings.Index(h, "Τα νούμερά σου"), strings.Index(h, "Πριν και μετά: η βαθμολογία"), strings.Index(h, "Τα Shorts που φτιάξαμε")
	e := strings.Index(h, "Τι βρήκαμε")
	if !(a < b && b < c && (e < 0 || c < e)) {
		t.Errorf("section order: numbers %d, before/after %d, shorts %d, findings %d", a, b, c, e)
	}
	// English
	d.Lang = "en"
	html, err = RenderPitch(d)
	if err != nil || !strings.Contains(string(html), "Before and after: the rating of your videos") || !strings.Contains(string(html), "Download all the Shorts") {
		t.Errorf("english page: %v", err)
	}
	// Without them nothing shows.
	d.Rated, d.Shorts, d.ShortsURL = nil, nil, ""
	html, _ = RenderPitch(d)
	if strings.Contains(string(html), "Before and after") || strings.Contains(string(html), "The Shorts that we made") {
		t.Error("empty sections must not show")
	}
}
