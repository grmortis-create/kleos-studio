package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/insights"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/youtube"
)

// Sponsors: the real numbers of each connected channel, for the agency to find
// sponsors for it, and an AI pitch for one brand. Each channel stays on its own:
// YouTube's rules forbid combining the data of different channels, so this
// file makes no totals and no comparison over channels.

// sponsorCurves is how many latest long videos give the audience per moment.
const sponsorCurves = 6

// sponsorFacts makes the facts of one channel. withCurves also reads the
// retention of the latest videos, for the placement.
func (s *Server) sponsorFacts(ctx context.Context, c *model.Creator, withCurves bool) (model.SponsorFacts, error) {
	vids, rows, last, err := s.channelOf(ctx, c)
	if err != nil {
		return model.SponsorFacts{}, err
	}
	end, err := time.Parse("2006-01-02", last)
	if err != nil {
		return model.SponsorFacts{}, err
	}
	aud := s.channelAudience(ctx, c.ChannelID, end)
	in := insights.SponsorInput{Creator: c, Videos: vids, Rows: rows, Channel: s.channelRows(ctx, c.ChannelID, end), LastDay: last,
		AgeGender: aud.AgeGender, Countries: aud.Countries, Traffic: aud.Traffic, Devices: aud.Devices, Content: aud.Content}
	if withCurves {
		s.addSponsorCurves(ctx, c.ChannelID, vids, &in)
	}
	return insights.BuildSponsorFacts(in), nil
}

func (s *Server) addSponsorCurves(ctx context.Context, channelID string, vids []model.Video, in *insights.SponsorInput) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	tok, err := s.syncer().Token(ctx, channelID)
	if err != nil {
		return
	}
	end := time.Now().UTC().AddDate(0, 0, -2)
	long := make([]model.Video, 0, len(vids))
	for _, v := range vids {
		if !v.IsShort && !v.IsLive && !v.PublishedAt.IsZero() && v.PublishedAt.Before(end) && v.DurationSec > 0 {
			long = append(long, v)
		}
	}
	sort.SliceStable(long, func(i, j int) bool { return long[i].PublishedAt.After(long[j].PublishedAt) })
	for _, v := range long {
		if len(in.Curves) >= sponsorCurves {
			break
		}
		pts, err := youtube.Retention(ctx, tok, v.ID, v.PublishedAt, end)
		if err != nil || len(pts) == 0 {
			continue
		}
		in.Curves = append(in.Curves, pts)
		in.CurveSecs = append(in.CurveSecs, v.DurationSec)
	}
}

type sponsorChannel struct {
	CreatorID   int64               `json:"creatorId"`
	Title       string              `json:"title"`
	AvatarURL   string              `json:"avatarUrl,omitempty"`
	ChannelName string              `json:"channelName"`
	SponsorOK   bool                `json:"sponsorOk"`
	Category    string              `json:"category"`
	Facts       *model.SponsorFacts `json:"facts,omitempty"`
	Problem     string              `json:"problem,omitempty"`
}

// GET /api/sponsors: each connected channel with its own numbers.
func (s *Server) sponsorChannels(w http.ResponseWriter, r *http.Request) {
	accs, err := s.Store.ListYouTubeAccounts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	out := []sponsorChannel{}
	for _, a := range accs {
		c, err := s.Store.GetCreatorByChannel(r.Context(), a.ChannelID)
		if err != nil {
			continue
		}
		row := sponsorChannel{CreatorID: c.ID, Title: c.Title, AvatarURL: c.AvatarURL, ChannelName: a.ChannelName, SponsorOK: c.SponsorOK, Category: c.Category}
		f, err := s.sponsorFacts(r.Context(), c, false)
		if err != nil {
			row.Problem = err.Error()
		} else {
			row.Facts = &f
		}
		out = append(out, row)
	}
	ok(w, out)
}

// GET /api/creators/{id}/sponsor-pitches
func (s *Server) sponsorPitches(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	list, err := s.Store.ListSponsorPitches(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, list)
}

// DELETE /api/sponsor-pitches/{id}
func (s *Server) deleteSponsorPitch(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.Store.DeleteSponsorPitch(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// POST /api/creators/{id}/sponsor-pitch {brand, product, website, goal, lang, cpm}
func (s *Server) createSponsorPitch(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Brand   string  `json:"brand"`
		Product string  `json:"product"`
		Website string  `json:"website"`
		Goal    string  `json:"goal"`
		Lang    string  `json:"lang"`
		CPM     float64 `json:"cpm"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.Brand, in.Product = strings.TrimSpace(in.Brand), strings.TrimSpace(in.Product)
	if in.Brand == "" || in.Product == "" {
		writeErr(w, http.StatusBadRequest, "write the name of the brand and what it sells")
		return
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if !c.SponsorOK {
		writeErr(w, http.StatusBadRequest, "%s has not agreed yet - get the creator's OK first, then turn on the switch on this page", c.Title)
		return
	}
	targets := s.defaultTargets(r.Context(), model.TaskSponsor)
	if len(targets) == 0 {
		writeErr(w, http.StatusBadRequest, "no AI is connected yet - open AI Hub and connect Claude, OpenAI, DeepSeek, Gemini or a CLI")
		return
	}
	target := targets[0]
	if in.Lang != "en" {
		in.Lang = "el"
	}
	set := s.Settings.Get()
	brief := insights.SponsorBrief{Brand: in.Brand, Product: in.Product, Website: strings.TrimSpace(in.Website), Goal: strings.TrimSpace(in.Goal), Lang: in.Lang, CPM: in.CPM,
		Agency: set.AgencyName, AgencyEmail: set.AgencyEmail}
	user := userName(r)
	job := s.Jobs.Start("ai", "Sponsor pitch · "+trimRunes(c.Title, 30)+" · "+trimRunes(in.Brand, 30), model.Job{CreatorID: c.ID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			ctl.Progress(0.1, "Reading the numbers of the channel")
			facts, err := s.sponsorFacts(ctx, c, true)
			if err != nil {
				return nil, err
			}
			if len(facts.LatestVideos) == 0 {
				return nil, errors.New("this channel has no long videos yet in ViewForge - run a check of its videos first")
			}
			ctl.Progress(0.4, "Writing the pitch with "+target.Provider)
			sys, prompt := insights.SponsorPrompt(facts, brief)
			resp, err := s.AI.Complete(ctx, ai.Request{Provider: target.Provider, Model: target.Model, System: sys, Prompt: prompt, JSON: true, Task: model.TaskSponsor, User: user})
			if err != nil {
				return nil, err
			}
			p, err := insights.ParseSponsorPitch(resp.Text, facts)
			if err != nil {
				return nil, err
			}
			p.CreatorID, p.At, p.Brand, p.Product, p.Website, p.Goal, p.Lang, p.CPM = c.ID, time.Now().UTC(), brief.Brand, brief.Product, brief.Website, brief.Goal, brief.Lang, brief.CPM
			p.Provider, p.Model = resp.Provider, resp.Model
			if brief.CPM > 0 {
				p.Quote = float64(facts.AvgViews) * brief.CPM / 1000
			}
			if err := s.Store.SaveSponsorPitch(context.Background(), p); err != nil {
				return nil, err
			}
			s.activityAs(user, "sponsor.pitch", "Sponsor pitch for "+brief.Brand+" · "+c.Title, c.ID, "")
			ctl.Progress(1, "Pitch ready")
			return map[string]any{"pitchId": p.ID}, nil
		})
	ok(w, job)
}
