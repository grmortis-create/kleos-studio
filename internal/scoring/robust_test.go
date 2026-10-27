package scoring

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

func TestNoPanicsOnOddInput(t *testing.T) {
	odd := []string{
		"", " ", "😀😀😀", "\x00\xff", "#", "##", "!!!???", strings.Repeat("α", 6000), strings.Repeat("https://a.gr/ ", 400),
		"00:00\n00:00\n00:00", "ΑΑΑΑ ΒΒΒΒ", "a.b", ":::", "1:2:3:4:5", "Τ", "ϊ", "ΐΰ",
	}
	ctx := ctxFor(greekCreator(), goodGreekVideo(), badVideo())
	for _, s := range odd {
		v := model.Video{ID: "odd", Title: s, Description: s, Tags: []string{s, s}, TagsKnown: true, IsShort: len(s)%2 == 0,
			Thumb: &model.ThumbMetrics{DHash: s, DominantColors: []string{s, "#zzz", "#fff"}, Width: 1, Height: 0, TextBoxes: []model.Box{{X: 2, Y: 2}}}}
		s1 := ScoreVideo(&v, ctx)
		s2 := ScoreVideo(&v, nil)
		for _, sc := range []model.VideoScores{s1, s2} {
			if sc.Overall < 1 || sc.Overall > 10 {
				t.Errorf("overall %v for %q", sc.Overall, s)
			}
		}
		_ = Keywords([]model.Video{v}, 5)
		_ = Greeklish(s)
		_ = GreeklishVariants(s)
		_ = DetectLanguage(s)
		_ = ParseChapters(s)
	}
	_ = ScoreChannel(&model.Creator{}, []model.Video{{}}, nil)
}

func TestEnglishChannel(t *testing.T) {
	c := &model.Creator{Title: "Tech Daily", Handle: "@techdaily", Language: "en",
		Socials: model.SocialProfile{model.PlatX: "https://x.com/techdaily"}}
	v := model.Video{ID: "e1", TagsKnown: true, DurationSec: 720,
		Title:       "iPhone 17 Pro review: 7 things nobody tells you",
		Description: "My honest iPhone 17 Pro review after two weeks: battery, camera and the 7 things nobody tells you about Apple's new phone.\n\n00:00 Intro\n01:30 Design\n04:00 Camera\n08:00 Battery\n\nSubscribe for weekly tech reviews!\nhttps://x.com/techdaily\n#iphone17pro #review",
		Tags:        []string{"iphone 17 pro review", "iphone 17 pro", "apple", "tech daily", "iphone review"}}
	s := ScoreVideo(&v, ctxFor(c))
	for _, es := range []model.ElementScore{s.Title, s.Description, s.Tags} {
		for _, ch := range es.Checks {
			if strings.HasSuffix(ch.ID, ".accents") || strings.HasSuffix(ch.ID, ".script") || ch.ID == "tags.variants" {
				t.Errorf("Greek-only rule %s applied to an English video", ch.ID)
			}
		}
	}
	if kf := check(t, s.Title, "title.keyword_front"); kf.Status != model.CheckPass || !strings.Contains(strings.ToLower(kf.Detail), "iphone") {
		t.Errorf("keyword_front %+v", kf)
	}
	if s.Title.Score < 8 || s.Tags.Score < 8 {
		t.Errorf("english video title %v tags %v (%v %v)", s.Title.Score, s.Tags.Score, ids(s.Title), ids(s.Tags))
	}
}
