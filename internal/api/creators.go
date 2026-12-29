package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"kleos/internal/audit"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/settings"
	"kleos/internal/socials"
	"kleos/internal/store"
)

// summarize trims heavy fields for list responses.
func summarize(c model.Creator) model.Creator {
	c.Scores.ChannelElement.Checks = nil
	if len(c.Scores.TopIssues) > 5 {
		c.Scores.TopIssues = c.Scores.TopIssues[:5]
	}
	if r := []rune(c.Description); len(r) > 280 {
		c.Description = string(r[:280]) + "…"
	}
	return c
}

func summarizeAll(cs []model.Creator) []model.Creator {
	out := make([]model.Creator, len(cs))
	for i, c := range cs {
		out[i] = summarize(c)
	}
	return out
}

// lightVideo drops per-check details (lists).
func lightVideo(v model.Video) model.Video {
	if v.Scores != nil {
		sc := *v.Scores
		for _, el := range []*model.ElementScore{&sc.Title, &sc.Description, &sc.Tags, &sc.Thumbnail, &sc.Links} {
			el.Checks = nil
		}
		v.Scores = &sc
	}
	if r := []rune(v.Description); len(r) > 400 {
		v.Description = string(r[:400]) + "…"
	}
	return v
}

func (s *Server) listCreators(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.CreatorFilter{Status: q.Get("status"), Source: q.Get("source"), Query: q.Get("q"), Category: q.Get("category"),
		Sort: q.Get("sort"), Limit: queryInt(r, "limit", 0), Offset: queryInt(r, "offset", 0)}
	switch q.Get("tracked") {
	case "1", "true":
		t := true
		f.Tracked = &t
	case "0", "false":
		t := false
		f.Tracked = &t
	}
	cs, err := s.Store.ListCreators(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, summarizeAll(cs))
}

type addCreatorReq struct {
	Input    string          `json:"input"`
	Tracked  *bool           `json:"tracked"`
	Status   string          `json:"status"`
	Category string          `json:"category"`
	Labels   []string        `json:"labels"`
	Goals    *model.FixGoals `json:"goals"`
	Audit    *bool           `json:"audit"`
	Videos   int             `json:"videos"`  // uploads to audit (remembered for re-audits)
	Content  string          `json:"content"` // videos | shorts | both (remembered for re-audits)
}

// rememberPlan stores the audit size and content type the user chose for c.
func (s *Server) rememberPlan(r *http.Request, c *model.Creator, videos int, content string) {
	content = model.NormalizeContent(content)
	if videos > settings.MaxVideosPerAudit {
		videos = settings.MaxVideosPerAudit
	}
	if (videos <= 0 || videos == c.AuditVideos) && (content == "" || content == c.AuditContent) {
		return
	}
	if videos > 0 {
		c.AuditVideos = videos
	}
	if content != "" {
		c.AuditContent = content
	}
	_ = s.Store.SaveCreator(r.Context(), c)
}

func (s *Server) addCreator(w http.ResponseWriter, r *http.Request) {
	var in addCreatorReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	tracked := in.Tracked == nil || *in.Tracked
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	c, existed, err := s.Audit.Resolve(ctx, in.Input, audit.AddOptions{Tracked: tracked, Source: "manual", Status: in.Status,
		Category: in.Category, Labels: in.Labels, Goals: in.Goals})
	if err != nil {
		fail(w, err)
		return
	}
	if !existed {
		s.activity(r, "creator.added", "Added "+c.Title, c.ID, "")
	}
	s.rememberPlan(r, c, in.Videos, in.Content)
	resp := map[string]any{"creator": c, "existed": existed}
	if in.Audit == nil || *in.Audit {
		job := s.startAudit(r, c, audit.Options{})
		resp["job"] = job
	}
	ok(w, resp)
}

func (s *Server) startAudit(r *http.Request, c *model.Creator, opts audit.Options) model.Job {
	user := userName(r)
	id := c.ID
	title := c.Title
	return s.Jobs.Start("audit", "Audit · "+title, model.Job{CreatorID: id, CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		cr, err := s.Audit.AuditCreator(ctx, id, opts, ctl.Progress)
		if err != nil {
			return nil, err
		}
		s.activityAs(user, "audit.done", fmt.Sprintf("Audited %s · score %.1f (%d videos)", cr.Title, cr.Scores.Overall, cr.Scores.VideosAnalyzed), cr.ID, "")
		s.afterAudit(cr, user)
		s.syncAfterAudit(ctx, cr, user)
		return map[string]any{"creatorId": cr.ID, "overall": cr.Scores.Overall, "videos": cr.Scores.VideosAnalyzed}, nil
	})
}

func (s *Server) getCreator(w http.ResponseWriter, r *http.Request) {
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
	ok(w, c)
}

type patchCreatorReq struct {
	Tracked  *bool                `json:"tracked"`
	Status   *string              `json:"status"`
	Labels   []string             `json:"labels"`
	Notes    *string              `json:"notes"`
	Goals    *model.FixGoals      `json:"goals"`
	Socials  *model.SocialProfile `json:"socials"`
	Category *string              `json:"category"`
	OwnerID  *int64               `json:"ownerId"`
	Emails   []string             `json:"emails"`
	// Audit plan: 0 / "" = studio default.
	AuditVideos  *int    `json:"auditVideos"`
	AuditContent *string `json:"auditContent"`
	// Agreement: what the agency may change (all = everything).
	Agreement *agreementPatch `json:"agreement"`
	// The creator agreed that the agency sends their numbers to sponsors.
	SponsorOK *bool `json:"sponsorOk"`
}

type agreementPatch struct {
	All         bool     `json:"all"`
	Fields      []string `json:"fields"`
	ThumbAlerts bool     `json:"thumbAlerts"`
	Note        string   `json:"note"`
}

var agreementFields = map[string]bool{"title": true, "description": true, "tags": true, "thumbnail": true}

func (s *Server) patchCreator(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in patchCreatorReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	rescore := false
	if in.Tracked != nil {
		c.Tracked = *in.Tracked
	}
	if in.SponsorOK != nil && *in.SponsorOK != c.SponsorOK {
		c.SponsorOK = *in.SponsorOK
		what := "withdrew"
		if c.SponsorOK {
			what = "gave"
		}
		s.activity(r, "sponsor.consent", c.Title+" "+what+" the OK for sponsors", c.ID, "")
	}
	if in.Status != nil && *in.Status != c.Status {
		old := c.Status
		c.Status = *in.Status
		if c.Status == model.StatusClient {
			c.Tracked = true
		}
		s.activity(r, "lead.status", fmt.Sprintf("%s moved from %s to %s", c.Title, old, c.Status), c.ID, "")
	}
	if in.Labels != nil {
		c.Labels = in.Labels
	}
	if in.Notes != nil {
		c.Notes = *in.Notes
	}
	if in.Goals != nil {
		c.Goals = *in.Goals
	}
	if in.Socials != nil {
		clean := model.SocialProfile{}
		for p, u := range *in.Socials {
			u = strings.TrimSpace(u)
			if u == "" {
				continue
			}
			if p == model.PlatEmail && !strings.HasPrefix(u, "mailto:") && strings.Contains(u, "@") {
				u = "mailto:" + u
			} else if p != model.PlatEmail && !strings.Contains(u, "://") {
				u = "https://" + u
			}
			clean[p] = u
		}
		c.Socials = clean
		rescore = true
	}
	if in.Category != nil {
		c.Category = *in.Category
	}
	if in.OwnerID != nil {
		c.OwnerID = *in.OwnerID
	}
	if in.Emails != nil {
		c.Emails = in.Emails
	}
	if in.AuditVideos != nil {
		c.AuditVideos = min(max(*in.AuditVideos, 0), 200)
	}
	if in.AuditContent != nil {
		c.AuditContent = model.NormalizeContent(*in.AuditContent)
	}
	if a := in.Agreement; a != nil {
		if a.All {
			c.Agreement = nil
		} else {
			ag := &model.Agreement{Fields: []string{}, ThumbAlerts: a.ThumbAlerts, Note: strings.TrimSpace(a.Note)}
			for _, f := range a.Fields {
				if agreementFields[f] && !ag.Allows(f) {
					ag.Fields = append(ag.Fields, f)
				}
			}
			if ag.Allows("thumbnail") {
				ag.ThumbAlerts = false // the agency fixes the thumbnail itself
			}
			c.Agreement = ag
		}
	}
	if err := s.Store.SaveCreator(r.Context(), c); err != nil {
		fail(w, err)
		return
	}
	s.Audit.InvalidateContext(c.ID)
	if rescore && c.LastAuditAt != nil {
		if rc, err := s.Audit.Rescore(r.Context(), c.ID); err == nil {
			c = rc
		}
	}
	s.Hub.Publish(jobs.Event{Type: "creator", Data: map[string]any{"id": c.ID}})
	ok(w, c)
}

func (s *Server) deleteCreator(w http.ResponseWriter, r *http.Request) {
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
	s.deletePitchLinks(r.Context(), id)
	if err := s.Store.DeleteCreator(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	s.Audit.InvalidateContext(id)
	s.activity(r, "creator.deleted", "Removed "+c.Title, 0, "")
	ok(w, map[string]any{"ok": true})
}

func (s *Server) bulkCreators(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs    []int64 `json:"ids"`
		Action string  `json:"action"` // track | untrack | status | delete | audit
		Status string  `json:"status"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	var jobsStarted []model.Job
	for _, id := range in.IDs {
		c, err := s.Store.GetCreator(r.Context(), id)
		if err != nil {
			continue
		}
		switch in.Action {
		case "track":
			c.Tracked = true
		case "untrack":
			c.Tracked = false
		case "status":
			c.Status = in.Status
			if in.Status == model.StatusClient {
				c.Tracked = true
			}
		case "delete":
			_ = s.Store.DeleteCreator(r.Context(), id)
			continue
		case "audit":
			jobsStarted = append(jobsStarted, s.startAudit(r, c, audit.Options{}))
			continue
		default:
			writeErr(w, http.StatusBadRequest, "unknown action %q", in.Action)
			return
		}
		_ = s.Store.SaveCreator(r.Context(), c)
	}
	s.Hub.Publish(jobs.Event{Type: "creator", Data: map[string]any{"bulk": true}})
	ok(w, map[string]any{"ok": true, "jobs": jobsStarted})
}

func (s *Server) auditCreator(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		MaxVideos int    `json:"maxVideos"`
		Content   string `json:"content"` // videos | shorts | both
	}
	_ = decode(r, &in)
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	s.rememberPlan(r, c, in.MaxVideos, in.Content)
	ok(w, s.startAudit(r, c, audit.Options{}))
}

func (s *Server) rescoreCreator(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.Audit.Rescore(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, c)
}

func (s *Server) creatorVideos(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	f := store.VideoFilter{CreatorID: id, Sort: r.URL.Query().Get("sort"), Limit: queryInt(r, "limit", 0)}
	switch r.URL.Query().Get("shorts") {
	case "1":
		t := true
		f.Shorts = &t
	case "0":
		t := false
		f.Shorts = &t
	}
	vs, err := s.Store.ListVideos(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	if r.URL.Query().Get("full") != "1" {
		for i := range vs {
			vs[i] = lightVideo(vs[i])
		}
	}
	ok(w, vs)
}

func (s *Server) creatorHistory(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	days := queryInt(r, "days", 180)
	sn, err := s.Store.Snapshots(r.Context(), id, time.Now().AddDate(0, 0, -days))
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, sn)
}

func (s *Server) creatorKeywords(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	vs, err := s.Store.ListVideos(r.Context(), store.VideoFilter{CreatorID: id})
	if err != nil {
		fail(w, err)
		return
	}
	kws := scoring.Keywords(vs, queryInt(r, "limit", 60))
	if kws == nil {
		kws = []model.KeywordStat{}
	}
	// Tag coverage: share of videos with tags, average tag count, Greeklish usage.
	withTags, totalTags := 0, 0
	for _, v := range vs {
		if len(v.Tags) > 0 {
			withTags++
			totalTags += len(v.Tags)
		}
	}
	avg := 0.0
	if withTags > 0 {
		avg = float64(totalTags) / float64(withTags)
	}
	ok(w, map[string]any{"keywords": kws, "videos": len(vs), "videosWithTags": withTags, "avgTags": avg})
}

func (s *Server) creatorLinks(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	rep, err := s.Audit.Links(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, rep)
}

func (s *Server) fixLinksPreview(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Lang string `json:"lang"`
	}
	_ = decode(r, &in)
	fixes, err := s.Audit.FixLinks(r.Context(), id, in.Lang)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, fixes)
}

func (s *Server) checkLinks(w http.ResponseWriter, r *http.Request) {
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
	user := userName(r)
	job := s.Jobs.Start("links", "Link check · "+c.Title, model.Job{CreatorID: id, CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		vs, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: id})
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		var urls []string
		for _, l := range c.Links {
			if !seen[l.URL] {
				seen[l.URL] = true
				urls = append(urls, l.URL)
			}
		}
		for _, u := range c.Socials {
			if strings.HasPrefix(u, "http") && !seen[u] {
				seen[u] = true
				urls = append(urls, u)
			}
		}
		for _, v := range vs {
			for _, l := range socials.Extract(v.Description) {
				if strings.HasPrefix(l.URL, "http") && !seen[l.URL] {
					seen[l.URL] = true
					urls = append(urls, l.URL)
				}
			}
		}
		ctl.Progress(0.1, fmt.Sprintf("Checking %d links", len(urls)))
		res := s.Links.Check(ctx, urls)
		if err := s.Store.SaveLinkHealth(ctx, res); err != nil {
			return nil, err
		}
		broken := 0
		for _, h := range res {
			if !h.OK {
				broken++
			}
		}
		ctl.Progress(0.9, "Re-scoring")
		if _, err := s.Audit.Rescore(ctx, id); err != nil {
			return nil, err
		}
		s.activityAs(user, "links.checked", fmt.Sprintf("Checked %d links of %s · %d broken", len(urls), c.Title, broken), id, "")
		return map[string]any{"checked": len(urls), "broken": broken}, nil
	})
	ok(w, job)
}

func (s *Server) creatorSuggestions(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	sg, err := s.Store.ListSuggestions(r.Context(), store.SuggestionFilter{CreatorID: id, Task: r.URL.Query().Get("task"), Limit: queryInt(r, "limit", 200)})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, sg)
}

func (s *Server) creatorChanges(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	ch, err := s.Store.ListChanges(r.Context(), "", id, 200)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, ch)
}

// ---------------------------------------------------------------------------
// videos
// ---------------------------------------------------------------------------

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v, err := s.Store.GetVideo(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	c, err := s.Store.GetCreator(r.Context(), v.CreatorID)
	if err != nil {
		fail(w, err)
		return
	}
	sg, _ := s.Store.ListSuggestions(r.Context(), store.SuggestionFilter{VideoID: id, Limit: 100})
	ch, _ := s.Store.ListChanges(r.Context(), id, 0, 50)
	// neighbours for prev/next navigation (newest first)
	vs, _ := s.Store.ListVideos(r.Context(), store.VideoFilter{CreatorID: v.CreatorID})
	var prev, next string
	for i := range vs {
		if vs[i].ID == id {
			if i > 0 {
				prev = vs[i-1].ID
			}
			if i+1 < len(vs) {
				next = vs[i+1].ID
			}
			break
		}
	}
	ok(w, map[string]any{"video": v, "creator": summarize(*c), "suggestions": sg, "changes": ch, "prevId": prev, "nextId": next})
}

func (s *Server) refreshVideo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v, err := s.Store.GetVideo(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	job := s.Jobs.Start("refresh", "Refresh · "+v.Title, model.Job{CreatorID: v.CreatorID, VideoID: id, CreatedBy: userName(r)},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			ctl.Progress(0.2, "Reading video")
			nv, err := s.Audit.RefreshVideo(ctx, id)
			if err != nil {
				return nil, err
			}
			s.Hub.Publish(jobs.Event{Type: "video", Data: map[string]any{"id": id}})
			overall := 0.0
			if nv.Scores != nil {
				overall = nv.Scores.Overall
			}
			return map[string]any{"videoId": id, "overall": overall}, nil
		})
	ok(w, job)
}

func (s *Server) videoThumbnail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	b, err := s.Audit.Thumbs().CachedImage(r.Context(), id)
	if err != nil || len(b) == 0 {
		http.Redirect(w, r, "https://i.ytimg.com/vi/"+id+"/hqdefault.jpg", http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(b))
	if r.URL.Query().Get("v") != "" {
		// Versioned address (changes with every new picture): cache it long.
		w.Header().Set("Cache-Control", "private, max-age=86400")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=60")
	}
	_, _ = w.Write(b)
}

func (s *Server) recordChange(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v, err := s.Store.GetVideo(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Field        string `json:"field"`
		NewValue     string `json:"newValue"`
		SuggestionID int64  `json:"suggestionId"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	old := ""
	switch in.Field {
	case "title":
		old = v.Title
	case "description":
		old = v.Description
	case "tags":
		old = strings.Join(v.Tags, ", ")
	case "thumbnail":
		old = v.ThumbnailURL
	default:
		writeErr(w, http.StatusBadRequest, "unknown field %q", in.Field)
		return
	}
	ch := &model.Change{VideoID: id, CreatorID: v.CreatorID, Field: in.Field, OldValue: old, NewValue: in.NewValue,
		SuggestionID: in.SuggestionID, User: userName(r)}
	if err := s.Store.AddChange(r.Context(), ch); err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "change.recorded", fmt.Sprintf("Recorded a new %s for “%s”", in.Field, v.Title), v.CreatorID, id)
	ok(w, ch)
}

func (s *Server) scorePreview(w http.ResponseWriter, r *http.Request) {
	var d audit.Draft
	if err := decode(r, &d); err != nil {
		fail(w, err)
		return
	}
	sc, err := s.Audit.Preview(r.Context(), d)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, sc)
}

func (s *Server) methodology(w http.ResponseWriter, r *http.Request) {
	rules := append(scoring.Methodology(), reviewRules()...)
	for i := range rules {
		if rules[i].Fix == "" {
			rules[i].Fix = scoring.RuleFix(rules[i].ID)
		}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		order := map[string]int{model.ElTitle: 0, model.ElThumbnail: 1, model.ElDescription: 2, model.ElTags: 3, model.ElLinks: 4, model.ElChannel: 5}
		return order[rules[i].Element] < order[rules[j].Element]
	})
	ok(w, map[string]any{"rules": rules, "weights": s.Settings.Get().Weights, "defaultWeights": scoring.DefaultWeights(), "version": scoring.Version})
}

// ---------------------------------------------------------------------------
// suggestions
// ---------------------------------------------------------------------------

func (s *Server) listSuggestions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var cid int64
	fmt.Sscan(q.Get("creatorId"), &cid)
	sg, err := s.Store.ListSuggestions(r.Context(), store.SuggestionFilter{VideoID: q.Get("videoId"), CreatorID: cid,
		BatchID: q.Get("batchId"), Task: q.Get("task"), Status: q.Get("status"), Limit: queryInt(r, "limit", 200)})
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, sg)
}

func (s *Server) patchSuggestion(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Status  *string                  `json:"status"`
		Rating  *int                     `json:"rating"`
		Content *model.SuggestionContent `json:"content"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	sg, err := s.Store.GetSuggestion(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if in.Status != nil {
		sg.Status = *in.Status
	}
	if in.Rating != nil {
		sg.Rating = *in.Rating
	}
	if in.Content != nil {
		sg.Content = *in.Content
	}
	if err := s.Store.SaveSuggestion(r.Context(), sg); err != nil {
		fail(w, err)
		return
	}
	s.Hub.Publish(jobs.Event{Type: "suggestion", Data: map[string]any{"id": sg.ID, "videoId": sg.VideoID}})
	ok(w, sg)
}

func (s *Server) deleteSuggestion(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.Store.DeleteSuggestion(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// applySuggestion marks a suggestion as applied and records the changes. When
// publish is true and the channel is connected, the changes go to YouTube.
func (s *Server) applySuggestion(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Fields     []string `json:"fields"` // title | description | tags | thumbnail
		TitleIndex int      `json:"titleIndex"`
		ImageIndex int      `json:"imageIndex"`
		Publish    bool     `json:"publish"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	sg, err := s.Store.GetSuggestion(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if sg.VideoID == "" {
		writeErr(w, http.StatusBadRequest, "this suggestion is not attached to a video")
		return
	}
	pub := publishReq{SuggestionID: sg.ID}
	for _, f := range in.Fields {
		switch f {
		case "title":
			if in.TitleIndex >= 0 && in.TitleIndex < len(sg.Content.Titles) {
				t := sg.Content.Titles[in.TitleIndex].Text
				pub.Title = &t
			}
		case "description":
			if sg.Content.Description != "" {
				d := sg.Content.Description
				pub.Description = &d
			}
		case "tags":
			if len(sg.Content.Tags) > 0 {
				pub.Tags = sg.Content.Tags
			}
		case "thumbnail":
			if in.ImageIndex >= 0 && in.ImageIndex < len(sg.Content.Images) {
				pub.Image = sg.Content.Images[in.ImageIndex].File
			}
		}
	}
	res, err := s.applyChanges(r, sg.VideoID, pub, in.Publish)
	if err != nil {
		fail(w, err)
		return
	}
	sg.Status = model.SugApplied
	_ = s.Store.SaveSuggestion(r.Context(), sg)
	s.Hub.Publish(jobs.Event{Type: "suggestion", Data: map[string]any{"id": sg.ID, "videoId": sg.VideoID}})
	ok(w, res)
}

// marshalRaw is a helper for job results.
func marshalRaw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
