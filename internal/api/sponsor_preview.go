package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"kleos/internal/brands"
	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// Sponsors for a channel that is not connected: the best brands from its public
// numbers. The agency shows them to the creator as a reason to connect. Each result
// uses one channel, and no brand gets a pitch before the creator connects and agrees.

const previewBrands = 80

type previewBrand struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Website        string   `json:"website,omitempty"`
	Category       string   `json:"category,omitempty"`
	Greek          bool     `json:"greek"`
	Proof          string   `json:"proof,omitempty"`
	ProofText      string   `json:"proofText,omitempty"`
	SourceURL      string   `json:"sourceUrl,omitempty"`
	Year           int      `json:"year,omitempty"`
	Channels       int      `json:"channels"`
	Videos         int      `json:"videos"`
	TopChannel     string   `json:"topChannel,omitempty"`
	TopSubscribers int64    `json:"topSubscribers,omitempty"`
	Score          int      `json:"score"`
	Reasons        []string `json:"reasons"`
	Warnings       []string `json:"warnings,omitempty"`
	Regulated      bool     `json:"regulated,omitempty"`
	OwnDeal        bool     `json:"ownDeal,omitempty"`
}

type sponsorPreview struct {
	CreatorID    int64              `json:"creatorId"`
	Title        string             `json:"title"`
	AvatarURL    string             `json:"avatarUrl,omitempty"`
	Handle       string             `json:"handle,omitempty"`
	Topic        string             `json:"topic"`
	TopicGuessed bool               `json:"topicGuessed,omitempty"`
	Connected    bool               `json:"connected"`
	Facts        model.SponsorFacts `json:"facts"`
	Brands       []previewBrand     `json:"brands"`
	MessageEl    string             `json:"messageEl"`
	MessageEn    string             `json:"messageEn"`
	picks        []model.Brand      // the brands of the message, for the analysis page
}

// publicVideos returns what is public about the videos of a channel: the saved
// videos with the newest numbers from YouTube. If YouTube does not answer, the
// saved videos are enough.
func (s *Server) publicVideos(ctx context.Context, c *model.Creator) []model.Video {
	vids, _ := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID})
	yt := s.Audit.YouTube()
	if yt == nil || c.ChannelID == "" {
		return vids
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	live, err := yt.ListVideos(ctx, c.ChannelID, youtube.ListOptions{Max: 30, SkipComments: true, ListOnly: true})
	if err != nil {
		return vids
	}
	index := make(map[string]int, len(vids))
	for i, v := range vids {
		index[v.ID] = i
	}
	for _, v := range live {
		if i, ok := index[v.ID]; ok {
			vids[i].Views, vids[i].Title = v.Views, v.Title
		} else {
			vids = append(vids, v)
		}
	}
	return vids
}

// buildSponsorPreview makes the best brands of one channel.
func (s *Server) buildSponsorPreview(ctx context.Context, c *model.Creator) (*sponsorPreview, error) {
	s.brandSeedOnce.Do(func() { _ = brands.SeedResearch(context.Background(), s.Store) })
	p := &sponsorPreview{CreatorID: c.ID, Title: c.Title, AvatarURL: c.AvatarURL, Handle: c.Handle, Topic: c.Category, Brands: []previewBrand{}}
	if accs, err := s.Store.ListYouTubeAccounts(ctx); err == nil {
		for _, a := range accs {
			if a.ChannelID == c.ChannelID {
				p.Connected = true
			}
		}
	}
	vids := s.publicVideos(ctx, c)
	var facts model.SponsorFacts
	done := false
	if p.Connected {
		if f, err := s.sponsorFacts(ctx, c, false); err == nil {
			facts, done = f, true
		}
	}
	if !done {
		facts = insights.BuildSponsorFacts(insights.SponsorInput{Creator: c, Videos: vids})
		facts.PublicOnly = !p.Connected
	}
	if strings.TrimSpace(p.Topic) == "" {
		if t := brands.GuessTopic(vids); t != "" {
			p.Topic, p.TopicGuessed = t, true
			facts.Category = t
		}
	}
	p.Facts = facts

	list, err := s.Store.ListBrands(ctx)
	if err != nil {
		return nil, err
	}
	scores := make(map[int64]model.BrandMatch, len(list))
	keep := make([]model.Brand, 0, len(list))
	for _, b := range list {
		if b.Status == model.BrandNo {
			continue
		}
		scores[b.ID] = brands.MatchBrand(b, facts)
		keep = append(keep, b)
	}
	rank := func(b model.Brand) int {
		switch brands.ProofOf(b) {
		case "videos":
			return 0
		case model.ProofCampaign:
			return 1
		case model.ProofClient:
			return 2
		case model.ProofWeak:
			return 3
		}
		return 4
	}
	sort.SliceStable(keep, func(i, j int) bool {
		a, b := keep[i], keep[j]
		if x, y := scores[a.ID].Score, scores[b.ID].Score; x != y {
			return x > y
		}
		if x, y := rank(a), rank(b); x != y {
			return x < y
		}
		return a.Name < b.Name
	})
	for i, b := range keep {
		if i >= previewBrands {
			break
		}
		m := scores[b.ID]
		p.Brands = append(p.Brands, previewBrand{ID: b.ID, Name: b.Name, Website: b.Website, Category: b.Category, Greek: b.Greek, Proof: brands.ProofOf(b), ProofText: b.Proof, SourceURL: b.SourceURL, Year: b.Year,
			Channels: b.Channels, Videos: b.Videos, TopChannel: b.TopChannel, TopSubscribers: b.TopSubscribers, Score: m.Score, Reasons: m.Reasons, Warnings: m.Warnings,
			Regulated: brands.IsRegulated(b.Category), OwnDeal: brands.OwnDeal(b, c.ChannelID)})
	}
	picks := brands.Pick(keep, c.ChannelID, 6)
	p.picks = picks
	agency := s.Settings.Get().AgencyName
	p.MessageEl = brands.ProspectMessage("el", c.Title, facts, picks, agency)
	p.MessageEn = brands.ProspectMessage("en", c.Title, facts, picks, agency)
	return p, nil
}

// GET /api/creators/{id}/sponsor-preview
func (s *Server) sponsorPreview(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	p, err := s.buildSponsorPreview(r.Context(), c)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, p)
}
