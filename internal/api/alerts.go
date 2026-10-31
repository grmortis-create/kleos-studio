package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"kleos/internal/insights"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/store"
)

// "Needs attention": CTR alerts and A/B test ideas from the real YouTube
// data of the connected channels (each channel on its own), with the action
// that the creator's agreement allows.

// alertChannel tells the page which channels have CTR data.
type alertChannel struct {
	CreatorID   int64            `json:"creatorId"`
	CreatorName string           `json:"creatorName"`
	ChannelName string           `json:"channelName"`
	LastDay     string           `json:"lastDay"`
	HasReach    bool             `json:"hasReach"` // impressions / CTR arrived
	Agreement   *model.Agreement `json:"agreement,omitempty"`
}

// GET /api/alerts
func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	list, chans, err := s.computeAlerts(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	open := 0
	for _, a := range list {
		if a.Status == "open" {
			open++
		}
	}
	ok(w, map[string]any{"alerts": list, "open": open, "channels": chans})
}

func (s *Server) computeAlerts(ctx context.Context) ([]model.Alert, []alertChannel, error) {
	accs, err := s.Store.ListYouTubeAccounts(ctx)
	if err != nil {
		return nil, nil, err
	}
	states, _ := s.Store.AlertStates(ctx)
	out := []model.Alert{}
	chans := []alertChannel{}
	for _, acc := range accs {
		if !acc.Analytics || acc.SyncedThrough == "" {
			continue
		}
		c, err := s.Store.GetCreatorByChannel(ctx, acc.ChannelID)
		if err != nil {
			continue
		}
		ch := alertChannel{CreatorID: c.ID, CreatorName: c.Title, ChannelName: acc.ChannelName, LastDay: acc.SyncedThrough, Agreement: c.Agreement}
		vids, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID})
		if err != nil {
			continue
		}
		ids := make([]string, 0, len(vids))
		av := make([]insights.AlertVideo, 0, len(vids))
		for _, v := range vids {
			ids = append(ids, v.ID)
			av = append(av, insights.AlertVideo{ID: v.ID, Title: v.Title, Thumbnail: v.ThumbnailURL, IsShort: v.IsShort})
		}
		end, err := time.Parse("2006-01-02", acc.SyncedThrough)
		if err != nil || len(ids) == 0 {
			chans = append(chans, ch)
			continue
		}
		rows, err := s.Store.VideoDays(ctx, ids, end.AddDate(0, 0, -40).Format("2006-01-02"), acc.SyncedThrough)
		if err != nil {
			continue
		}
		for _, row := range rows {
			if row.Impressions != nil {
				ch.HasReach = true
				break
			}
		}
		chans = append(chans, ch)
		for _, a := range insights.CTRAlerts(av, rows, acc.SyncedThrough) {
			a.CreatorID, a.CreatorName = c.ID, c.Title
			a.Action = alertAction(c.Agreement)
			a.Message = alertMessage(c, a)
			a.Status = "open"
			if st, ok := states[a.ID]; ok {
				a.Status = st.Status
			}
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Status == "open" && out[j].Status != "open" })
	return out, chans, nil
}

// alertAction: what the agency does about a thumbnail alert.
func alertAction(a *model.Agreement) string {
	switch {
	case a.Allows("thumbnail"):
		return model.ActionFixThumbnail
	case a != nil && a.ThumbAlerts:
		return model.ActionTellCreator
	}
	return model.ActionReport
}

// alertMessage is a ready text for the creator, in their language.
func alertMessage(c *model.Creator, a model.Alert) string {
	name := strings.TrimSpace(c.Title)
	short := func(day string) string { // 2026-10-22 -> 22/10
		if t, err := time.Parse("2006-01-02", day); err == nil {
			return t.Format("2/1")
		}
		return day
	}
	pct := func(x float64) string { return strings.Replace(fmt.Sprintf("%.1f", x*100), ".", ",", 1) + "%" }
	if c.Language == "en" {
		ref := "the channel usually gets " + pct(a.Reference)
		if a.Kind == model.AlertCTRDrop {
			ref = "the 4 weeks before it had " + pct(a.Reference)
		}
		if a.Kind == model.AlertABTest {
			return fmt.Sprintf("Hi %s! Your video \"%s\" gets a lot of impressions (%d in 7 days), but its thumbnail CTR is %s, a bit below your usual %s. "+
				"It is a good video for an A/B test: YouTube Studio → Content → the video → Test & compare, with 2-3 thumbnails. We can prepare the thumbnails for you.",
				name, a.Title, a.Impressions, pct(a.CTR), pct(a.Reference))
		}
		return fmt.Sprintf("Hi %s! An update about your video \"%s\": in the last 7 days (%s to %s) its thumbnail had a %s click-through rate on %d impressions, while %s. "+
			"Few viewers click it when they see it. A new thumbnail usually helps: a bigger, more expressive face, stronger contrast and 1-3 words of clear text. "+
			"Or run an A/B test in YouTube Studio → Content → the video → Test & compare. We can prepare 2-3 options for you.",
			name, a.Title, short(a.From), short(a.To), pct(a.CTR), a.Impressions, ref)
	}
	ref := "το κανάλι σου έχει συνήθως " + pct(a.Reference)
	if a.Kind == model.AlertCTRDrop {
		ref = "τις 4 προηγούμενες εβδομάδες είχε " + pct(a.Reference)
	}
	if a.Kind == model.AlertABTest {
		return fmt.Sprintf("Γεια σου %s! Το βίντεο «%s» έχει πολλές εμφανίσεις (%d σε 7 μέρες), αλλά το thumbnail έχει CTR %s, λίγο κάτω από το συνηθισμένο %s του καναλιού σου. "+
			"Είναι καλή ευκαιρία για A/B test: YouTube Studio → Περιεχόμενο → το βίντεο → Test & compare, με 2-3 thumbnails. Αν θες, σου ετοιμάζουμε εμείς τα thumbnails.",
			name, a.Title, a.Impressions, pct(a.CTR), pct(a.Reference))
	}
	return fmt.Sprintf("Γεια σου %s! Μια ενημέρωση για το βίντεο «%s»: τις τελευταίες 7 μέρες (%s έως %s) το thumbnail είχε CTR %s σε %d εμφανίσεις, ενώ %s. "+
		"Λίγοι το πατάνε όταν το βλέπουν. Συνήθως βοηθάει ένα νέο thumbnail: πιο μεγάλο και εκφραστικό πρόσωπο, πιο έντονη αντίθεση και 1-3 λέξεις καθαρό κείμενο. "+
		"Ή κάνε A/B test στο YouTube Studio → Περιεχόμενο → το βίντεο → Test & compare. Αν θες, σου ετοιμάζουμε 2-3 προτάσεις.",
		name, a.Title, short(a.From), short(a.To), pct(a.CTR), a.Impressions, ref)
}

// POST /api/alerts/status {id, status: open|done|dismissed, days}
func (s *Server) alertStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Days   int    `json:"days"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if in.ID == "" || (in.Status != "open" && in.Status != "done" && in.Status != "dismissed") {
		writeErr(w, http.StatusBadRequest, "send an alert id and a status (open, done or dismissed)")
		return
	}
	if in.Days <= 0 {
		in.Days = 14 // the CTR of the new thumbnail needs some days
	}
	if err := s.Store.SetAlertState(r.Context(), in.ID, in.Status, time.Now().AddDate(0, 0, min(in.Days, 90))); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// errAgreement is returned when a publish touches a field that the
// creator's agreement does not include.
func (s *Server) checkAgreement(ctx context.Context, creatorID int64, fields ...string) error {
	c, err := s.Store.GetCreator(ctx, creatorID)
	if err != nil || c.Agreement == nil {
		return nil
	}
	var not []string
	for _, f := range fields {
		if !c.Agreement.Allows(f) {
			not = append(not, f)
		}
	}
	if len(not) == 0 {
		return nil
	}
	return fmt.Errorf("the agreement with %s does not include %s - publish only what it allows, or change the agreement on the creator page", c.Title, strings.Join(not, " and "))
}

// GET /api/videos/{id}/tag-ranks
func (s *Server) videoTagRanks(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := s.Store.TagRanks(r.Context(), v.ID, time.Now().UTC().AddDate(0, 0, -60).Format("2006-01-02"))
	if err != nil {
		fail(w, err)
		return
	}
	type point struct {
		Day  string `json:"day"`
		Rank int    `json:"rank"`
	}
	type tagOut struct {
		Tag     string  `json:"tag"`
		Rank    int     `json:"rank"` // latest
		Prev    int     `json:"prev"` // the check before (0 = none or not ranked)
		Day     string  `json:"day"`
		History []point `json:"history"`
	}
	by := map[string]*tagOut{}
	var order []string
	for _, t := range rows {
		o := by[t.Tag]
		if o == nil {
			o = &tagOut{Tag: t.Tag}
			by[t.Tag] = o
			order = append(order, t.Tag)
		}
		o.Prev = o.Rank
		o.Rank, o.Day = t.Rank, t.Day
		o.History = append(o.History, point{t.Day, t.Rank})
	}
	out := []tagOut{}
	for _, tag := range order {
		out = append(out, *by[tag])
	}
	ok(w, map[string]any{"tags": out, "checkedTags": min(len(v.Tags), 5)})
}

// POST /api/videos/{id}/tag-ranks: check the ranks now.
func (s *Server) checkVideoTagRanks(w http.ResponseWriter, r *http.Request) {
	v, err := s.Store.GetVideo(r.Context(), r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	if len(v.Tags) == 0 {
		writeErr(w, http.StatusBadRequest, "this video has no tags to rank")
		return
	}
	job := s.Jobs.Start("tagranks", "Tag search ranks · "+trimRunes(v.Title, 50), model.Job{CreatorID: v.CreatorID, VideoID: v.ID, CreatedBy: userName(r)},
		func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
			ctl.Progress(0.1, "Searching YouTube for the first tags")
			ranks, err := s.Audit.CheckTagRanks(ctx, v)
			if err != nil {
				return nil, err
			}
			return map[string]any{"ranks": ranks}, nil
		})
	ok(w, job)
}
