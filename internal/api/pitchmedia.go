package api

import (
	"context"
	"encoding/base64"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"html/template"

	"kleos/internal/audit"
	"kleos/internal/creative"
	"kleos/internal/model"
	"kleos/internal/report"
	"kleos/internal/socials"
)

// The parts of the channel analysis page that show the work: the rating of the videos
// before and after our changes, and the Shorts that we made.

const (
	pitchRatedMax      = 6       // videos in the before / after section
	pitchShortsMax     = 8       // Shorts on the page (the trailer comes extra)
	pitchPreviewSecs   = 3.0     // length of the moving picture of a Short
	pitchMediaBudget   = 1100000 // bytes of pictures and videos in the page (the page can be 2 MB)
	pitchMaxHTML       = 1700000 // above this size the small videos are removed
	pitchShortPosterAt = 2.0     // second of the picture of a Short
)

func normTitle(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// pitchRated rates the videos of the examples before and after our proposal. It uses the
// same engine as the studio, so the numbers are the ones that the studio shows.
func (s *Server) pitchRated(ctx context.Context, c *model.Creator, long []model.Video, ex *report.PitchExamples, socialLinks map[string]string, lang, user string) []report.PitchRated {
	if ex == nil || s.Audit == nil {
		return nil
	}
	byTitle := map[string]model.Video{}
	for _, v := range long {
		byTitle[normTitle(v.Title)] = v
	}
	type item struct {
		v     model.Video
		title string
		desc  string
		tags  []string
	}
	items := map[string]*item{}
	var order []string
	get := func(v model.Video) *item {
		it := items[v.ID]
		if it == nil {
			it = &item{v: v}
			items[v.ID] = it
			order = append(order, v.ID)
		}
		return it
	}
	for _, t := range ex.Titles {
		if v, ok := byTitle[normTitle(t.Old)]; ok && strings.TrimSpace(t.New) != "" {
			get(v).title = strings.TrimSpace(t.New)
		}
	}
	if ex.Video != "" {
		if v, ok := byTitle[normTitle(ex.Video)]; ok {
			it := get(v)
			it.desc = strings.TrimSpace(ex.Description)
			it.tags = ex.Tags
		}
	}
	// Every video gets a full proposal: the videos with only a new title get a description and
	// tags from the AI, and every description gets the official links of the channel.
	var need []model.Video
	newTitles := map[string]string{}
	for _, id := range order {
		if it := items[id]; it.desc == "" {
			need = append(need, it.v)
			newTitles[id] = firstNonEmpty(it.title, it.v.Title)
		}
	}
	props := s.pitchProposals(ctx, need, newTitles, socialLinks, lang, user)
	for _, id := range order {
		it := items[id]
		if p, ok := props[id]; ok {
			it.desc = p.Description
			if len(p.Tags) > 0 {
				it.tags = p.Tags
			}
		}
		if len(socialLinks) > 0 {
			base := firstNonEmpty(it.desc, it.v.Description)
			if fixed := socials.Fix(base, model.SocialProfile(socialLinks), nil, lang); fixed.Changed {
				it.desc = fixed.Description
			}
		}
	}
	var out []report.PitchRated
	for _, id := range order {
		it := items[id]
		base := audit.Draft{CreatorID: c.ID, VideoID: it.v.ID}
		cur := it.v.Scores
		if cur == nil {
			sc, err := s.Audit.Preview(ctx, base)
			if err != nil {
				continue
			}
			cur = &sc
		}
		d := base
		if it.title != "" {
			t := it.title
			d.Title = &t
		}
		if it.desc != "" {
			de := it.desc
			d.Description = &de
		}
		if len(it.tags) > 0 {
			d.Tags = it.tags
		}
		after, err := s.Audit.Preview(ctx, d)
		if err != nil || after.Overall <= cur.Overall {
			continue // only an improvement goes on the page
		}
		r := report.PitchRated{Old: it.v.Title, New: it.title, Thumb: it.v.ThumbnailURL, Before: cur.Overall, After: after.Overall}
		if it.title != "" {
			r.Elements = append(r.Elements, report.PitchRatedElement{Key: model.ElTitle, Before: cur.Title.Score, After: after.Title.Score})
		}
		if it.desc != "" {
			r.Elements = append(r.Elements, report.PitchRatedElement{Key: model.ElDescription, Before: cur.Description.Score, After: after.Description.Score})
		}
		if len(it.tags) > 0 && cur.Tags.Available {
			r.Elements = append(r.Elements, report.PitchRatedElement{Key: model.ElTags, Before: cur.Tags.Score, After: after.Tags.Score})
		}
		if it.desc != "" && after.Links.Score > cur.Links.Score {
			r.Elements = append(r.Elements, report.PitchRatedElement{Key: model.ElLinks, Before: cur.Links.Score, After: after.Links.Score})
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].After-out[i].Before > out[j].After-out[j].Before })
	if len(out) > pitchRatedMax {
		out = out[:pitchRatedMax]
	}
	return out
}

// shortsJobFor finds the clip job whose Shorts go on the page: the one that the user chose, or
// else the newest finished job of the built-in engine for this creator.
func (s *Server) shortsJobFor(ctx context.Context, c *model.Creator, long []model.Video, want string) *model.ClipJob {
	if want != "" && want != "auto" {
		if cj, err := s.Store.GetClipJob(ctx, want); err == nil && cj.Engine == creative.EngineBuiltin && len(cj.Clips) > 0 {
			return cj
		}
		return nil
	}
	vids := map[string]bool{}
	for _, v := range long {
		vids[v.ID] = true
	}
	jobs, err := s.Store.ListClipJobs(ctx, 0, 200)
	if err != nil {
		return nil
	}
	for i := range jobs {
		j := &jobs[i]
		if j.Engine != creative.EngineBuiltin || len(j.Clips) == 0 || creative.MapClipStatus(j.Status) != model.JobDone {
			continue
		}
		if j.CreatorID == c.ID || (j.CreatorID == 0 && vids[j.VideoID]) {
			return j
		}
	}
	return nil
}

func dataURL(mime, path string) (template.URL, int) {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return "", 0
	}
	return template.URL("data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)), len(b)
}

// pitchShorts makes the pictures and the small videos of the best Shorts of a clip job.
func (s *Server) pitchShorts(ctx context.Context, cj *model.ClipJob, progress func(float64, string)) []report.PitchShort {
	if cj == nil || s.ClipEngine == nil {
		return nil
	}
	dir, err := os.MkdirTemp("", "viewforge-pitchshorts-*")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	clips := append([]model.Clip(nil), cj.Clips...)
	score := func(c model.Clip) float64 {
		if c.Rating != nil {
			return c.Rating.Score*10 + c.Score/100
		}
		return c.Score / 100
	}
	sort.SliceStable(clips, func(i, j int) bool { return score(clips[i]) > score(clips[j]) })
	if len(clips) > pitchShortsMax {
		clips = clips[:pitchShortsMax]
	}
	used := 0
	var out []report.PitchShort
	add := func(title, src string, secs float64, rating *model.ClipRating, trailer bool, tag string) {
		poster := filepath.Join(dir, tag+".jpg")
		if err := s.ClipEngine.MakePoster(ctx, src, pitchShortPosterAt, poster); err != nil {
			log.Printf("pitch shorts: %s: %v", tag, err)
			return
		}
		ps := report.PitchShort{Title: title, Seconds: secs, Trailer: trailer}
		var n int
		ps.Poster, n = dataURL("image/jpeg", poster)
		if ps.Poster == "" {
			return
		}
		used += n
		if used < pitchMediaBudget-25000*(len(clips)-len(out)) { // keep room for the next posters
			prev := filepath.Join(dir, tag+".webp")
			if err := s.ClipEngine.MakePreview(ctx, src, pitchPreviewSecs, prev); err == nil {
				if u, n := dataURL("image/webp", prev); u != "" && used+n < pitchMediaBudget {
					ps.Preview = u
					used += n
				}
			}
		}
		if rating != nil {
			ps.Score, ps.Band = rating.Score, rating.Band
		}
		out = append(out, ps)
	}
	// the trailer first: it shows the whole video in a few seconds
	if cj.Trailer != nil {
		if tp := s.trailerPath(cj.ID); fileOK(tp) {
			add("Trailer", tp, cj.Trailer.Seconds, nil, true, "trailer")
		}
	}
	for i, c := range clips {
		progress(float64(i)/float64(len(clips)), "Preparing the Short "+c.Title)
		src := filepath.Join(dir, "clip"+c.ID+".mp4")
		if err := s.downloadClip(ctx, c.ID, src); err != nil {
			log.Printf("pitch shorts: clip %s: %v", c.ID, err)
			continue
		}
		add(c.Title, src, c.EndSec-c.StartSec, c.Rating, false, "s"+c.ID)
		_ = os.Remove(src)
	}
	return out
}

func fileOK(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() > 0
}

// withoutPreviews removes the moving pictures (the still pictures stay), when the page is too large.
func withoutPreviews(in []report.PitchShort) []report.PitchShort {
	out := append([]report.PitchShort(nil), in...)
	for i := range out {
		out[i].Preview = ""
	}
	return out
}
