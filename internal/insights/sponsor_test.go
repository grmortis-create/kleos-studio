package insights

import (
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

func sponsorInput() SponsorInput {
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	c := &model.Creator{Title: "Μαρία", Handle: "@maria", Category: "gaming", Country: "GR", Subscribers: 96700, TotalViews: 5000000, VideoCount: 300}
	var videos []model.Video
	// Ten long videos: the newest have more views.
	for i := 0; i < 10; i++ {
		videos = append(videos, model.Video{ID: "v" + string(rune('a'+i)), Title: "Βίντεο", Views: int64(2000 - i*100), PublishedAt: now.AddDate(0, 0, -5-i*3), Privacy: "public"})
	}
	videos = append(videos,
		model.Video{ID: "new", Views: 999999, PublishedAt: now.AddDate(0, 0, -1), Privacy: "public"},            // too new to count
		model.Video{ID: "live", Views: 999999, IsLive: true, PublishedAt: now.AddDate(0, 0, -5)},                // a live stream
		model.Video{ID: "hidden", Views: 999999, Privacy: "unlisted", PublishedAt: now.AddDate(0, 0, -5)},       // not public
		model.Video{ID: "sh", Views: 300, IsShort: true, PublishedAt: now.AddDate(0, 0, -6), Privacy: "public"}) // a Short
	curve := func(start float64) []youtube.RetentionPoint {
		var out []youtube.RetentionPoint
		for i := 1; i <= 100; i++ {
			out = append(out, youtube.RetentionPoint{At: float64(i) / 100, Watching: start - float64(i)*0.005})
		}
		return out
	}
	v := int64(1000)
	var channel []model.VideoDay
	for i := 0; i < 90; i++ {
		channel = append(channel, model.VideoDay{Day: now.AddDate(0, 0, -3-i).Format(dayLayout), Views: &v})
	}
	return SponsorInput{Creator: c, Videos: videos, Channel: channel, LastDay: now.AddDate(0, 0, -3).Format(dayLayout),
		AgeGender: []youtube.AgeGenderRow{{Age: "age18-24", Gender: "male", Percent: 60}, {Age: "age25-34", Gender: "female", Percent: 40}},
		Countries: []youtube.CountryRow{{Country: "GR", Views: 90}, {Country: "CY", Views: 10}},
		Traffic:   []youtube.NamedViews{{Name: "YT_SEARCH", Views: 60}, {Name: "ADVERTISING", Views: 40}},
		Curves:    [][]youtube.RetentionPoint{curve(0.9), curve(0.7)}, CurveSecs: []int{600, 800}, Now: now}
}

func TestBuildSponsorFacts(t *testing.T) {
	f := BuildSponsorFacts(sponsorInput())
	if len(f.LatestVideos) != 10 || f.LatestVideos[0].Views != 2000 {
		t.Fatalf("latest %+v", f.LatestVideos)
	}
	// New, live and unlisted videos do not count: (2000+...+1100)/10.
	if f.AvgViews != 1550 || f.MedianViews != 1550 || f.MinViews != 1100 || f.MaxViews != 2000 {
		t.Fatalf("views %d %d %d %d", f.AvgViews, f.MedianViews, f.MinViews, f.MaxViews)
	}
	if f.ViewsTrend <= 0 {
		t.Fatalf("the newer videos have more views: %f", f.ViewsTrend)
	}
	if f.AvgShortViews != 300 || f.Views28 != 28000 || f.Views90 != 90000 {
		t.Fatalf("shorts %d, 28 days %d, 90 days %d", f.AvgShortViews, f.Views28, f.Views90)
	}
	if f.AdShare != 0.4 || len(f.Ages) != 2 || f.Ages[0].Name != "18-24" || f.Countries[0].Name != "GR" {
		t.Fatalf("audience %+v", f)
	}
	if len(f.Slots) != 8 || f.Slots[0].ID != "M1" || f.Slots[0].AtSec != 60 || f.Slots[1].AtSec != 120 || f.Slots[2].ID != "S1" {
		t.Fatalf("slots %+v", f.Slots)
	}
	// At 50% of the video: (0.65 + 0.45) / 2 = 55% of 1,550 viewers, at 350 s.
	s := f.Slots[5]
	if s.Share != 0.5 || s.Audience < 0.549 || s.Audience > 0.551 || s.AtSec != 350 || s.Viewers < 850 || s.Viewers > 855 {
		t.Fatalf("slot %+v", s)
	}
}

func TestSponsorPromptAndParse(t *testing.T) {
	f := BuildSponsorFacts(sponsorInput())
	sys, p := SponsorPrompt(f, SponsorBrief{Brand: "Trade Republic", Product: "broker", Lang: "el", CPM: 10, Agency: "ViewForge"})
	for _, want := range []string{"Greek", "Never invent", "the price for one integrated sponsorship in one long video is 16 EUR"} {
		if !strings.Contains(strings.ToLower(sys), strings.ToLower(want)) {
			t.Errorf("system has no %q", want)
		}
	}
	for _, want := range []string{"Trade Republic", "Average: 1550", "IMPORTANT: 40%", "S4: at 50% of the video", "about 852 viewers", "Age: 18-24 60%", "paid ads 40%", "YouTube search 60%"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt has no %q:\n%s", want, p)
		}
	}
	// Without a CPM, the AI writes no price.
	sys, _ = SponsorPrompt(f, SponsorBrief{Brand: "X", Product: "y", Lang: "en"})
	if !strings.Contains(sys, "[PRICE]") || !strings.Contains(sys, "English") {
		t.Errorf("no price: %s", sys)
	}

	r, err := ParseSponsorPitch("Here: "+`{"subject":"Θέμα","email":"Γεια σας","whyFit":[" α ",""],"placements":[{"slot":"s2","name":"Κύρια","why":"γ","script":"δ","viewers":1},{"slot":"S9","name":"bogus"}],"talkingPoints":["ε"],"caveats":["ζ"]}`, f)
	if err != nil {
		t.Fatal(err)
	}
	if r.Subject != "Θέμα" || len(r.WhyFit) != 1 || len(r.Placements) != 1 || r.Placements[0].ID != "S2" || r.Placements[0].Viewers != f.Slots[3].Viewers {
		t.Fatalf("pitch %+v", r)
	}
	if _, err := ParseSponsorPitch(`{"subject":"x"}`, f); err == nil {
		t.Fatal("an answer without an e-mail must fail")
	}
}

// A fixed moment does not count in a video that is too short for it.
func TestSponsorSlotsShortVideos(t *testing.T) {
	in := sponsorInput()
	in.CurveSecs = []int{200, 200}
	f := BuildSponsorFacts(in)
	if f.Slots[0].ID != "S1" {
		t.Fatalf("slots %+v", f.Slots)
	}
}
