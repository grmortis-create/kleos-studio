package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"

	"kleos/internal/ai"
	"kleos/internal/audit"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/report"
	"kleos/internal/socials"
	"kleos/internal/store"
)

// A client brief takes the weakest videos of a creator, lets an AI rewrite
// their title, description and tags, re-scores everything with the rubric and
// explains which checks improved. The result is a shareable before/after page
// for pitches and onboarding. Nothing is published; every AI answer is also
// stored as a normal suggestion, so it can be applied later.

type briefReq struct {
	VideoIDs     []string        `json:"videoIds"`
	Count        int             `json:"count"`
	Target       *model.AITarget `json:"target"`
	Language     string          `json:"language"` // auto | el | en
	Instructions string          `json:"instructions"`
}

func (s *Server) listBriefs(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	bs, err := s.Store.ListBriefs(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, bs)
}

func (s *Server) getBrief(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	b, err := s.Store.GetBrief(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, b)
}

func (s *Server) deleteBrief(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.Store.DeleteBrief(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// viewBrief renders the client-facing HTML page of a brief.
func (s *Server) viewBrief(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	b, err := s.Store.GetBrief(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), b.CreatorID)
	if err != nil {
		fail(w, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	if lang != "el" && lang != "en" {
		lang = b.Language
	}
	set := s.Settings.Get()
	html, err := report.RenderBrief(report.BriefData{Brief: b, Creator: c, Agency: set.AgencyName, Email: set.AgencyEmail,
		Website: set.AgencyWebsite, Sender: set.AgencySender, Lang: lang})
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="viewforge-brief-%d.html"`, b.ID))
	}
	_, _ = w.Write(html)
}

// pickBriefVideos returns the videos to rewrite: the requested ones, or the
// weakest long-form videos (Shorts only when there are not enough).
func pickBriefVideos(all []model.Video, ids []string, count int) []model.Video {
	if len(ids) > 0 {
		want := map[string]bool{}
		for _, id := range ids {
			want[id] = true
		}
		var out []model.Video
		for _, v := range all {
			if want[v.ID] {
				out = append(out, v)
			}
		}
		return out
	}
	scored := make([]model.Video, 0, len(all))
	for _, v := range all {
		if v.Scores != nil {
			scored = append(scored, v)
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].IsShort != scored[j].IsShort {
			return !scored[i].IsShort // long-form first
		}
		return scored[i].Scores.Overall < scored[j].Scores.Overall
	})
	if len(scored) > count {
		scored = scored[:count]
	}
	return scored
}

func (s *Server) createBrief(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in briefReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if c.LastAuditAt == nil {
		writeErr(w, http.StatusBadRequest, "audit this creator first - the brief compares against the current scores")
		return
	}
	if in.Count <= 0 {
		in.Count = 3
	}
	if in.Count > 6 {
		in.Count = 6
	}
	all, err := s.Store.ListVideos(r.Context(), store.VideoFilter{CreatorID: id})
	if err != nil {
		fail(w, err)
		return
	}
	picked := pickBriefVideos(all, in.VideoIDs, in.Count)
	if len(picked) == 0 {
		writeErr(w, http.StatusBadRequest, "no audited videos to use")
		return
	}
	var target model.AITarget
	if in.Target != nil && in.Target.Provider != "" {
		target = *in.Target
	} else if t := s.defaultTargets(r.Context(), model.TaskFull); len(t) > 0 {
		target = t[0]
	} else {
		writeErr(w, http.StatusBadRequest, "no AI is connected yet - open AI Hub and connect a model (the Claude Code CLI works without a key)")
		return
	}
	lang := in.Language
	if lang != "el" && lang != "en" {
		lang = "el"
		if c.Language == "en" {
			lang = "en"
		}
	}
	user := userName(r)
	b := &model.Brief{CreatorID: c.ID, Language: lang, Status: model.JobRunning, Provider: target.Provider, Model: target.Model, CreatedBy: user,
		Title: fmt.Sprintf("%s · %d example fixes", c.Title, len(picked))}
	if err := s.Store.SaveBrief(r.Context(), b); err != nil {
		fail(w, err)
		return
	}
	job := s.Jobs.Start("brief", "Client brief · "+c.Title, model.Job{CreatorID: c.ID, CreatedBy: user},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			return s.runBrief(ctx, ctl, b, c, picked, target, in.Instructions, user)
		})
	b.JobID = job.ID
	_ = s.Store.SaveBrief(r.Context(), b)
	ok(w, map[string]any{"brief": b, "job": job})
}

func (s *Server) runBrief(ctx context.Context, ctl *jobs.Ctl, b *model.Brief, c *model.Creator, picked []model.Video,
	target model.AITarget, instructions, user string) (any, error) {
	// Re-score first: it repairs the creator's official socials (wrapped or
	// plain-text links), so the AI and the link fix use the correct accounts.
	if fresh, err := s.Audit.Rescore(ctx, c.ID); err == nil {
		c = fresh
	}
	tc, err := s.loadTaskContext(ctx, c.ID, "", false)
	if err != nil {
		return nil, err
	}
	batch := ctl.Job().ID
	items := make([]model.BriefItem, len(picked))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 2)
	done := 0
	var cost float64
	ctl.Progress(0.03, fmt.Sprintf("Rewriting %d videos with %s", len(picked), target.Provider))
	for i := range picked {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			item, c2 := s.briefItem(ctx, c, picked[i], tc.videos, target, b.Language, instructions, user, batch)
			mu.Lock()
			items[i] = item
			cost += c2
			done++
			ctl.Progress(0.05+0.9*float64(done)/float64(len(picked)), fmt.Sprintf("%d/%d videos rewritten", done, len(picked)))
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		b.Status = model.JobCanceled
		_ = s.Store.SaveBrief(context.Background(), b)
		return nil, err
	}
	b.Items = items
	b.CostUSD = cost
	ok := 0
	for _, it := range items {
		if it.Error == "" {
			ok++
			if b.Model == "" {
				b.Model = it.Model
			}
		}
	}
	if ok == 0 {
		b.Status = model.JobError
		_ = s.Store.SaveBrief(context.Background(), b)
		return nil, fmt.Errorf("the AI could not rewrite any video: %s", items[0].Error)
	}
	b.ChannelBefore, b.ChannelAfter = projectChannel(c, items)
	b.Summary = briefSummary(b)
	b.Status = model.JobDone
	if err := s.Store.SaveBrief(context.Background(), b); err != nil {
		return nil, err
	}
	s.activityAs(user, "brief.created", fmt.Sprintf("Created a client brief for %s (%d example fixes)", c.Title, ok), c.ID, "")
	s.Hub.Publish(jobs.Event{Type: "brief", Data: map[string]any{"id": b.ID, "creatorId": c.ID}})
	return map[string]any{"briefId": b.ID, "videos": ok}, nil
}

func scoreMap(sc model.VideoScores) map[string]float64 {
	m := map[string]float64{"overall": sc.Overall}
	for _, el := range []model.ElementScore{sc.Title, sc.Thumbnail, sc.Description, sc.Tags, sc.Links} {
		if el.Available {
			m[el.Element] = el.Score
		}
	}
	return m
}

// briefItem rewrites one video and measures the result. It returns the cost.
func (s *Server) briefItem(ctx context.Context, c *model.Creator, v model.Video, ctxVideos []model.Video, target model.AITarget,
	lang, instructions, user, batch string) (model.BriefItem, float64) {
	item := model.BriefItem{VideoID: v.ID, ThumbnailURL: v.ThumbnailURL, Views: v.Views, DurationSec: v.DurationSec, PublishedAt: v.PublishedAt,
		Provider: target.Provider, Model: target.Model}
	base := audit.Draft{CreatorID: c.ID, VideoID: v.ID}
	before, err := s.Audit.Preview(ctx, base)
	if err != nil {
		item.Error = err.Error()
		return item, 0
	}
	item.Before = model.BriefSide{Title: v.Title, Description: v.Description, Tags: v.Tags, Scores: scoreMap(before)}

	var thumb []byte
	if b, err := s.Audit.Thumbs().CachedImage(ctx, v.ID); err == nil {
		thumb = b
	}
	in := ai.TaskInput{Task: model.TaskFull, Creator: c, Video: &v, Videos: ctxVideos, Scores: &before, ThumbImage: thumb,
		Language: lang, Instructions: instructions, Count: 5, User: user}
	out, err := s.AI.RunTask(ctx, in, target)
	if err != nil {
		item.Error = err.Error()
		item.After = item.Before
		return item, 0
	}
	sg := model.Suggestion{Task: model.TaskFull, VideoID: v.ID, CreatorID: c.ID, Provider: firstNonEmpty(out.Response.Provider, target.Provider),
		Model: firstNonEmpty(out.Response.Model, target.Model), Mode: firstNonEmpty(out.Response.Mode, "api"), Content: out.Content,
		CostUSD: out.Response.CostUSD, LatencyMs: out.Response.LatencyMs, BatchID: batch, CreatedBy: user, Status: model.SugDraft}
	s.rescore(ctx, &sg, &taskContext{creator: c, video: &v, videos: ctxVideos})
	if err := s.Store.SaveSuggestion(context.Background(), &sg); err == nil {
		item.SuggestionID = sg.ID
	}
	item.Provider, item.Model = sg.Provider, sg.Model

	after := base
	newTitle, newDesc, newTags := v.Title, v.Description, v.Tags
	if len(sg.Content.Titles) > 0 {
		newTitle = sg.Content.Titles[0].Text
		if len(sg.Content.Titles) > 1 {
			n := len(sg.Content.Titles)
			if n > 3 {
				n = 3
			}
			item.AltTitles = sg.Content.Titles[1:n]
		}
	}
	if strings.TrimSpace(sg.Content.Description) != "" {
		newDesc = sg.Content.Description
	}
	if len(sg.Content.Tags) > 0 {
		newTags = sg.Content.Tags
	}
	after.Title, after.Description, after.Tags = &newTitle, &newDesc, newTags
	afterScores, err := s.Audit.Preview(ctx, after)
	if err != nil {
		item.Error = err.Error()
		return item, sg.CostUSD
	}
	// A brief must never make an element worse: keep the original version of
	// any part that does not score at least as well as before.
	keep := false
	if afterScores.Title.Score < before.Title.Score {
		newTitle, keep = v.Title, true
	}
	if afterScores.Description.Score*0.2+afterScores.Links.Score*0.15 < before.Description.Score*0.2+before.Links.Score*0.15 {
		newDesc, keep = v.Description, true
	}
	if afterScores.Tags.Available && before.Tags.Available && afterScores.Tags.Score < before.Tags.Score {
		newTags, keep = v.Tags, true
	}
	if keep {
		after.Title, after.Description, after.Tags = &newTitle, &newDesc, newTags
		if sc, err := s.Audit.Preview(ctx, after); err == nil {
			afterScores = sc
		}
	}
	item.After = model.BriefSide{Title: newTitle, Description: newDesc, Tags: newTags, Scores: scoreMap(afterScores)}
	item.Improvements = improvedChecks(before, afterScores)
	item.Thumbnail = sg.Content.Thumbnail
	item.Rationale = sg.Content.Rationale
	return item, sg.CostUSD
}

var statusRank = map[string]int{model.CheckFail: 0, model.CheckWarn: 1, model.CheckPass: 2}

// improvedChecks lists the rubric checks whose status got better.
func improvedChecks(before, after model.VideoScores) []model.CheckChange {
	var out []model.CheckChange
	pairs := [][2]model.ElementScore{{before.Title, after.Title}, {before.Description, after.Description}, {before.Tags, after.Tags}, {before.Links, after.Links}}
	for _, p := range pairs {
		prev := map[string]model.Check{}
		for _, c := range p[0].Checks {
			prev[c.ID] = c
		}
		for _, a := range p[1].Checks {
			b, okb := prev[a.ID]
			rb, ok1 := statusRank[b.Status]
			ra, ok2 := statusRank[a.Status]
			if !okb || !ok1 || !ok2 || ra <= rb {
				continue
			}
			out = append(out, model.CheckChange{CheckID: a.ID, Element: p[1].Element, Label: a.Label, Before: b.Status, After: a.Status,
				Detail: b.Detail, Fix: b.Fix, Impact: a.Impact})
		}
	}
	impact := map[string]int{model.ImpactHigh: 0, model.ImpactMedium: 1, model.ImpactLow: 2}
	sort.SliceStable(out, func(i, j int) bool {
		if impact[out[i].Impact] != impact[out[j].Impact] {
			return impact[out[i].Impact] < impact[out[j].Impact]
		}
		return statusRank[out[i].Before] < statusRank[out[j].Before]
	})
	if out == nil {
		out = []model.CheckChange{}
	}
	return out
}

// projectChannel estimates the channel scores if every video received the
// same average lift as the examples. Thumbnails are not rewritten in a brief,
// so their score stays the same.
func projectChannel(c *model.Creator, items []model.BriefItem) (before, after map[string]float64) {
	sc := c.Scores
	before = map[string]float64{"overall": sc.Overall, "title": sc.Title, "thumbnail": sc.Thumbnail, "description": sc.Description,
		"tags": sc.Tags, "links": sc.Links, "channel": sc.Channel}
	lift := map[string]float64{}
	n := map[string]int{}
	for _, it := range items {
		if it.Error != "" {
			continue
		}
		for k, a := range it.After.Scores {
			if b, ok := it.Before.Scores[k]; ok && b > 0 {
				lift[k] += a - b
				n[k]++
			}
		}
	}
	after = map[string]float64{}
	for k, v := range before {
		after[k] = v
		if n[k] > 0 && v > 0 && k != "thumbnail" && k != "channel" && k != "overall" {
			after[k] = math.Min(10, round1(v+lift[k]/float64(n[k])))
		}
	}
	if n["overall"] > 0 && sc.Overall > 0 {
		// The channel overall is 85% videos + 15% channel-level checks.
		after["overall"] = math.Min(10, round1(sc.Overall+0.85*lift["overall"]/float64(n["overall"])))
	}
	return before, after
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

var elementNames = map[string]map[string]string{
	"el": {"title": "τίτλοι", "description": "περιγραφές", "tags": "tags", "links": "links"},
	"en": {"title": "titles", "description": "descriptions", "tags": "tags", "links": "links"},
}

// briefSummary writes a short, factual summary in the brief language.
func briefSummary(b *model.Brief) string {
	var sumB, sumA float64
	n := 0
	gain := map[string]float64{}
	cnt := map[string]int{}
	for _, it := range b.Items {
		if it.Error != "" {
			continue
		}
		sumB += it.Before.Scores["overall"]
		sumA += it.After.Scores["overall"]
		n++
		for _, k := range []string{"title", "description", "tags", "links"} {
			if a, ok := it.After.Scores[k]; ok {
				gain[k] += a - it.Before.Scores[k]
				cnt[k]++
			}
		}
	}
	if n == 0 {
		return ""
	}
	type kv struct {
		k string
		v float64
	}
	var gains []kv
	for k, v := range gain {
		if cnt[k] > 0 && v/float64(cnt[k]) >= 0.3 {
			gains = append(gains, kv{k, v / float64(cnt[k])})
		}
	}
	sort.Slice(gains, func(i, j int) bool { return gains[i].v > gains[j].v })
	if len(gains) > 2 {
		gains = gains[:2]
	}
	names := elementNames[b.Language]
	var parts []string
	for _, g := range gains {
		parts = append(parts, fmt.Sprintf("%s (+%.1f)", names[g.k], g.v))
	}
	avgB, avgA := sumB/float64(n), sumA/float64(n)
	chB, chA := b.ChannelBefore["overall"], b.ChannelAfter["overall"]
	if b.Language == "el" {
		s := fmt.Sprintf("Ξαναγράψαμε %d βίντεο του καναλιού ως δείγμα. Η μέση βαθμολογία τους ανέβηκε από %.1f σε %.1f (+%.1f).", n, avgB, avgA, avgA-avgB)
		if len(parts) > 0 {
			s += " Τα μεγαλύτερα κέρδη: " + strings.Join(parts, ", ") + "."
		}
		if chA > chB {
			s += fmt.Sprintf(" Με τις ίδιες αλλαγές σε όλο το κανάλι, η συνολική βαθμολογία εκτιμάται από %.1f σε %.1f.", chB, chA)
		}
		return s
	}
	s := fmt.Sprintf("We rewrote %d videos of the channel as a sample. Their average score went from %.1f to %.1f (+%.1f).", n, avgB, avgA, avgA-avgB)
	if len(parts) > 0 {
		s += " Biggest gains: " + strings.Join(parts, ", ") + "."
	}
	if chA > chB {
		s += fmt.Sprintf(" With the same changes on every video, the channel score is estimated to go from %.1f to %.1f.", chB, chA)
	}
	return s
}

// relinkBrief re-applies the social-link fix to the "after" descriptions of a
// brief (no new AI call): plain-text handles become clickable links, wrapped
// or tracked links are cleaned and missing official socials are added. Scores,
// fixed checks, projection and summary are recomputed.
func (s *Server) relinkBrief(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	ctx := r.Context()
	b, err := s.Store.GetBrief(ctx, id)
	if err != nil {
		fail(w, err)
		return
	}
	// Re-scoring also repairs the creator's canonical socials first.
	c, err := s.Audit.Rescore(ctx, b.CreatorID)
	if err != nil {
		fail(w, err)
		return
	}
	linked := 0
	for i := range b.Items {
		it := &b.Items[i]
		if it.Error != "" {
			continue
		}
		// Start from the AI's own text (unless the brief kept the original
		// description), so earlier link fixes do not pile up.
		src := it.After.Description
		var sg *model.Suggestion
		if it.SuggestionID != 0 && it.After.Description != it.Before.Description {
			if s0, err := s.Store.GetSuggestion(ctx, it.SuggestionID); err == nil && strings.TrimSpace(s0.Content.Description) != "" {
				sg, src = s0, s0.Content.Description
			}
		}
		fixed := socials.Fix(src, c.Socials, nil, b.Language)
		if sg != nil && fixed.Description != sg.Content.Description {
			sg.Content.Description = fixed.Description
			_ = s.Store.SaveSuggestion(ctx, sg)
		}
		linked += len(fixed.Linked) + len(fixed.Added) + len(fixed.Cleaned) + len(fixed.Replaced)
		base := audit.Draft{CreatorID: c.ID, VideoID: it.VideoID}
		before, err := s.Audit.Preview(ctx, base)
		if err != nil {
			continue
		}
		desc := fixed.Description
		title := it.After.Title
		after := base
		after.Title, after.Description, after.Tags = &title, &desc, it.After.Tags
		as, err := s.Audit.Preview(ctx, after)
		if err != nil {
			continue
		}
		it.Before.Scores = scoreMap(before)
		it.After.Description = desc
		it.After.Scores = scoreMap(as)
		it.Improvements = improvedChecks(before, as)
	}
	b.ChannelBefore, b.ChannelAfter = projectChannel(c, b.Items)
	b.Summary = briefSummary(b)
	if err := s.Store.SaveBrief(ctx, b); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "brief.relinked", fmt.Sprintf("Updated the social links of a brief for %s (%d link changes)", c.Title, linked), c.ID, "")
	ok(w, map[string]any{"brief": b, "changes": linked})
}
