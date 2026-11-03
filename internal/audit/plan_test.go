package audit

import (
	"testing"
	"time"

	"kleos/internal/model"
	"kleos/internal/settings"
)

func TestPlanPrecedence(t *testing.T) {
	set := settings.Defaults()
	set.VideosPerAudit, set.AuditContent = 30, model.ContentBoth
	c := &model.Creator{}

	if n, k := Plan(c, set, Options{}); n != 30 || k != model.ContentBoth {
		t.Errorf("studio default: %d %s", n, k)
	}
	c.AuditVideos, c.AuditContent = 12, model.ContentShorts
	if n, k := Plan(c, set, Options{}); n != 12 || k != model.ContentShorts {
		t.Errorf("creator preference: %d %s", n, k)
	}
	if n, k := Plan(c, set, Options{MaxVideos: 50, Content: "long"}); n != 50 || k != model.ContentVideos {
		t.Errorf("explicit options: %d %s", n, k)
	}
	if n, _ := Plan(c, set, Options{MaxVideos: 900}); n != settings.MaxVideosPerAudit {
		t.Errorf("max is capped at settings.MaxVideosPerAudit, got %d", n)
	}
	set.AuditContent = ""
	if _, k := Plan(&model.Creator{}, set, Options{}); k != model.ContentBoth {
		t.Errorf("empty settings fall back to both, got %s", k)
	}
}

func TestListFor(t *testing.T) {
	if o := ListFor(model.ContentVideos, 30); o.IncludeShorts || o.ShortsOnly || o.Max != 30 {
		t.Errorf("videos: %+v", o)
	}
	if o := ListFor(model.ContentShorts, 30); !o.IncludeShorts || !o.ShortsOnly {
		t.Errorf("shorts: %+v", o)
	}
	if o := ListFor(model.ContentBoth, 30); !o.IncludeShorts || o.ShortsOnly {
		t.Errorf("both: %+v", o)
	}
}

func TestLastAuditSet(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 10, d, 12, 0, 0, 0, time.UTC) }
	videos := []model.Video{
		{ID: "long1", PublishedAt: day(1)},
		{ID: "short1", IsShort: true, PublishedAt: day(5)},
		{ID: "long2", PublishedAt: day(9)},
		{ID: "short2", IsShort: true, PublishedAt: day(7)},
		{ID: "long3", PublishedAt: day(3)},
	}
	ids := func(vs []model.Video) string {
		s := ""
		for _, v := range vs {
			s += v.ID + " "
		}
		return s
	}
	c := &model.Creator{}
	if got := lastAuditSet(c, videos); len(got) != len(videos) {
		t.Errorf("old audits keep every stored video, got %s", ids(got))
	}
	c.Scores.Content, c.Scores.VideosAnalyzed = model.ContentShorts, 0
	if got := ids(lastAuditSet(c, videos)); got != "short2 short1 " {
		t.Errorf("shorts: %s", got)
	}
	c.Scores.Content, c.Scores.VideosAnalyzed = model.ContentVideos, 2
	if got := ids(lastAuditSet(c, videos)); got != "long2 long3 " {
		t.Errorf("newest 2 long videos: %s", got)
	}
	c.Scores.Content, c.Scores.VideosAnalyzed = model.ContentBoth, 3
	if got := ids(lastAuditSet(c, videos)); got != "long2 short2 short1 " {
		t.Errorf("both: %s", got)
	}
	if videos[0].ID != "long1" {
		t.Error("lastAuditSet must not reorder the input")
	}
}

func TestNormalizeContent(t *testing.T) {
	for in, want := range map[string]string{
		"videos": model.ContentVideos, "Long": model.ContentVideos, "normal": model.ContentVideos,
		"shorts": model.ContentShorts, " Short ": model.ContentShorts,
		"both": model.ContentBoth, "all": model.ContentBoth,
		"": "", "live": "",
	} {
		if got := model.NormalizeContent(in); got != want {
			t.Errorf("NormalizeContent(%q) = %q, want %q", in, got, want)
		}
	}
}
