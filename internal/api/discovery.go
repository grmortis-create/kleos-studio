package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"kleos/internal/discovery"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/store"
)

func (s *Server) niches(w http.ResponseWriter, r *http.Request) { ok(w, discovery.Niches) }

func (s *Server) runDiscovery(w http.ResponseWriter, r *http.Request) {
	var p model.DiscoveryParams
	if err := decode(r, &p); err != nil {
		fail(w, err)
		return
	}
	discovery.Defaults(&p)
	if len(discovery.Queries(p)) == 0 && !p.IncludeTrending {
		writeErr(w, http.StatusBadRequest, "choose at least one niche, keyword or the trending charts")
		return
	}
	user := userName(r)
	run := &model.DiscoveryRun{Params: p, Status: model.JobQueued, CreatedBy: user}
	if err := s.Store.SaveDiscoveryRun(r.Context(), run); err != nil {
		fail(w, err)
		return
	}
	label := strings.Join(append(append([]string{}, p.Niches...), p.Keywords...), ", ")
	if p.IncludeTrending {
		label = strings.TrimPrefix(label+", trending", ", ")
	}
	job := s.Jobs.Start("discovery", "Greek Radar · "+trimRunes(label, 60), model.Job{CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		err := s.Discovery.Run(ctx, run, ctl)
		if err != nil {
			run.Status = model.JobError
			_ = s.Store.SaveDiscoveryRun(context.Background(), run)
			return nil, err
		}
		s.activityAs(user, "discovery.done", fmt.Sprintf("Greek Radar scanned %d channels and found %d leads", run.Scanned, run.Found), 0, "")
		return map[string]any{"runId": run.ID, "found": run.Found, "scanned": run.Scanned}, nil
	})
	run.JobID = job.ID
	_ = s.Store.SaveDiscoveryRun(r.Context(), run)
	ok(w, map[string]any{"run": run, "job": job})
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.Store.ListDiscoveryRuns(r.Context(), queryInt(r, "limit", 30))
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, runs)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	run, err := s.Store.GetDiscoveryRun(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	creators := []model.Creator{}
	for _, cid := range run.CreatorIDs {
		if c, err := s.Store.GetCreator(r.Context(), cid); err == nil {
			creators = append(creators, summarize(*c))
		}
	}
	sort.SliceStable(creators, func(i, j int) bool { return creators[i].Opportunity > creators[j].Opportunity })
	ok(w, map[string]any{"run": run, "creators": creators})
}

// leads lists creators that are not (yet) in the workspace, with filters.
func (s *Server) leads(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.CreatorFilter{Status: q.Get("status"), Query: q.Get("q"), Category: q.Get("category"), Sort: firstNonEmpty(q.Get("sort"), "opportunity")}
	if q.Get("all") != "1" {
		t := false
		f.Tracked = &t
	}
	cs, err := s.Store.ListCreators(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	minSubs, _ := strconv.ParseInt(q.Get("minSubs"), 10, 64)
	maxSubs, _ := strconv.ParseInt(q.Get("maxSubs"), 10, 64)
	maxScore, _ := strconv.ParseFloat(q.Get("maxScore"), 64)
	element := q.Get("weak") // element that must be weak (< 6)
	out := []model.Creator{}
	for _, c := range cs {
		if minSubs > 0 && c.Subscribers < minSubs || maxSubs > 0 && c.Subscribers > maxSubs {
			continue
		}
		if maxScore > 0 && c.Scores.Overall > maxScore {
			continue
		}
		if element != "" {
			var v float64
			switch element {
			case model.ElTitle:
				v = c.Scores.Title
			case model.ElThumbnail:
				v = c.Scores.Thumbnail
			case model.ElDescription:
				v = c.Scores.Description
			case model.ElTags:
				v = c.Scores.Tags
			case model.ElLinks:
				v = c.Scores.Links
			}
			if v >= 6 || v == 0 {
				continue
			}
		}
		out = append(out, summarize(c))
	}
	if lim := queryInt(r, "limit", 0); lim > 0 && len(out) > lim {
		out = out[:lim]
	}
	ok(w, out)
}

// exportCreators downloads creators as CSV (Excel opens it with UTF-8 BOM).
// ?scope=leads (default) | workspace | all
func (s *Server) exportCreators(w http.ResponseWriter, r *http.Request) {
	f := store.CreatorFilter{Sort: "opportunity"}
	switch r.URL.Query().Get("scope") {
	case "workspace":
		t := true
		f.Tracked = &t
		f.Sort = "overall"
	case "all":
	default:
		t := false
		f.Tracked = &t
	}
	cs, err := s.Store.ListCreators(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="viewforge-creators.csv"`)
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Name", "Handle", "Channel URL", "Subscribers", "Videos", "Niche", "Status", "Greek %", "Opportunity",
		"Overall", "Titles", "Thumbnails", "Descriptions", "Tags", "Links", "Channel", "Top issue", "E-mails", "Official links", "Last upload", "Last audit"})
	for _, c := range cs {
		links := make([]string, 0, len(c.Links))
		for _, l := range c.Links {
			links = append(links, l.URL)
		}
		top := ""
		if len(c.Scores.TopIssues) > 0 {
			top = c.Scores.TopIssues[0].Label
		}
		day := func(t *time.Time) string {
			if t == nil || t.IsZero() {
				return ""
			}
			return t.Format("2006-01-02")
		}
		f1 := func(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }
		_ = cw.Write([]string{c.Title, c.Handle, "https://www.youtube.com/channel/" + c.ChannelID, strconv.FormatInt(c.Subscribers, 10),
			strconv.FormatInt(c.VideoCount, 10), c.Category, c.Status, strconv.Itoa(int(c.GreekRatio*100 + 0.5)), strconv.Itoa(int(c.Opportunity + 0.5)),
			f1(c.Scores.Overall), f1(c.Scores.Title), f1(c.Scores.Thumbnail), f1(c.Scores.Description), f1(c.Scores.Tags), f1(c.Scores.Links), f1(c.Scores.Channel),
			top, strings.Join(c.Emails, "; "), strings.Join(links, " "), day(c.LastUploadAt), day(c.LastAuditAt)})
	}
	cw.Flush()
}
