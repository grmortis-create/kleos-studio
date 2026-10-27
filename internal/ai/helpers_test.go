package ai

import (
	"sync"
	"testing"
	"time"

	"kleos/internal/model"
)

// fakeStore is an in-memory Store.
type fakeStore struct {
	mu     sync.Mutex
	cfgs   map[string]model.AIProviderConfig
	events []model.AIUsageEvent
}

func newFakeStore(cfgs ...model.AIProviderConfig) *fakeStore {
	s := &fakeStore{cfgs: map[string]model.AIProviderConfig{}}
	for _, c := range cfgs {
		s.cfgs[c.ID] = c
	}
	return s
}

func (s *fakeStore) LoadProviderConfigs() (map[string]model.AIProviderConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]model.AIProviderConfig{}
	for k, v := range s.cfgs {
		out[k] = v
	}
	return out, nil
}

func (s *fakeStore) SaveProviderConfig(cfg model.AIProviderConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfgs[cfg.ID] = cfg
	return nil
}

func (s *fakeStore) RecordUsage(ev model.AIUsageEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

func (s *fakeStore) usage() []model.AIUsageEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]model.AIUsageEvent(nil), s.events...)
}

// newTestManager returns a manager with detection marked done (no CLI or
// network probing) and the given fake detections.
func newTestManager(t *testing.T, store Store, dets map[string]detection) *Manager {
	t.Helper()
	m := newManager(store)
	for id, d := range dets {
		if d.At.IsZero() {
			d.At = time.Now()
		}
		m.det[id] = d
	}
	m.detectOnce.Do(func() { close(m.detected) })
	return m
}

// greekFixture is a realistic Greek cooking channel + video + audit.
func greekFixture() TaskInput {
	last := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	creator := &model.Creator{
		ID: 7, ChannelID: "UCabc123", Handle: "@mageirevontasmetinelena", Title: "Μαγειρεύοντας με την Έλενα",
		Language: "el", GreekRatio: 0.94, Country: "GR", Category: "food",
		Subscribers: 184000, VideoCount: 412, MedianViews: 21000, UploadsPerWeek: 1.5, LastUploadAt: &last,
		Keywords:    []string{"συνταγές", "μαγειρική", "εύκολες συνταγές", "syntages"},
		Description: "Εύκολες, οικονομικές συνταγές για κάθε μέρα. Νέο βίντεο κάθε Τρίτη και Παρασκευή.",
		Socials: model.SocialProfile{
			model.PlatInstagram: "https://www.instagram.com/elena.cooks.gr",
			model.PlatTikTok:    "https://www.tiktok.com/@elenacooksgr",
			model.PlatFacebook:  "https://www.facebook.com/elenacooksgr",
			model.PlatEmail:     "mailto:collab@elenacooks.gr",
		},
		Links: []model.SocialLink{
			{Platform: model.PlatWebsite, URL: "https://elenacooks.gr", Label: "Συνταγές σε κείμενο", Source: "about"},
			{Platform: model.PlatInstagram, URL: "https://instagram.com/elena_cooks_old", Source: "about"},
		},
		Emails: []string{"collab@elenacooks.gr"},
	}
	video := &model.Video{
		ID: "dQw4w9WgXcQ", CreatorID: 7, ChannelID: "UCabc123",
		Title:       "κοτοπουλο στο φουρνο με πατατες",
		Description: "Σήμερα φτιάχνουμε κοτόπουλο στο φούρνο με πατάτες λεμονάτες!\n\n00:00 Εισαγωγή\n01:15 Το μαρινάρισμα\n04:30 Οι πατάτες\n08:10 Ψήσιμο και σερβίρισμα\n\nInstagram: https://instagram.com/elena_cooks_old\n\n#συνταγές",
		Tags:        []string{"κοτόπουλο", "συνταγή"},
		TagsKnown:   true,
		PublishedAt: time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC),
		DurationSec: 734, Views: 12400, Likes: 610, Comments: 48,
		Performance: 0.59, EngagementRate: 0.053, DefaultLanguage: "el",
		Thumb: &model.ThumbMetrics{Width: 1280, Height: 720, CustomLikely: true, Brightness: 0.41, Contrast: 0.16,
			MobileContrast: 0.12, Colorfulness: 38, Saturation: 0.36, Sharpness: 0.5, Clutter: 0.71,
			TextCoverage: 0.22, FaceCount: 0, SubjectFocus: 0.33, DominantColors: []string{"#7a5c3e", "#d9c9a8"}},
	}
	scores := &model.VideoScores{
		Overall: 4.6, Band: model.BandSerious,
		Title: model.ElementScore{Element: model.ElTitle, Score: 3.8, Available: true, Band: model.BandCritical,
			Summary: "Keyword present but no accents and no hook", Checks: []model.Check{
				{ID: "title.length", Label: "Title length", Status: model.CheckWarn, Impact: model.ImpactMedium, Detail: "31 characters", Fix: "Use 40-70 characters"},
				{ID: "title.accents", Label: "Greek accents", Status: model.CheckFail, Impact: model.ImpactHigh, Detail: "0 of 5 words accented", Fix: "Write proper Greek with τόνους"},
				{ID: "title.keyword_front", Label: "Keyword front-loaded", Status: model.CheckPass, Impact: model.ImpactHigh},
			}},
		Description: model.ElementScore{Element: model.ElDescription, Score: 5.2, Available: true, Band: model.BandSerious, Checks: []model.Check{
			{ID: "desc.length", Label: "Description length", Status: model.CheckFail, Impact: model.ImpactHigh, Detail: "182 characters", Fix: "Write at least 1,000 characters"},
		}},
		Tags: model.ElementScore{Element: model.ElTags, Score: 2.4, Available: true, Band: model.BandCritical, Checks: []model.Check{
			{ID: "tags.count", Label: "Tag count", Status: model.CheckFail, Impact: model.ImpactMedium, Detail: "2 tags", Fix: "Use 10-20 tags"},
		}},
		Thumbnail: model.ElementScore{Element: model.ElThumbnail, Score: 5.5, Available: true, Band: model.BandSerious, Checks: []model.Check{
			{ID: "thumb.mobile_contrast", Label: "Contrast at phone size", Status: model.CheckFail, Impact: model.ImpactHigh, Detail: "0.12", Fix: "Raise contrast"},
		}},
		Links: model.ElementScore{Element: model.ElLinks, Score: 3.1, Available: true, Band: model.BandCritical, Checks: []model.Check{
			{ID: "links.canonical", Label: "Canonical socials", Status: model.CheckFail, Impact: model.ImpactHigh, Detail: "1 of 4 present, 1 outdated", Fix: "Add the canonical socials block"},
		}},
	}
	return TaskInput{Creator: creator, Video: video, Scores: scores, Language: "auto"}
}
