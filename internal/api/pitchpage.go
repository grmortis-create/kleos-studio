package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"kleos/internal/ai"
	"kleos/internal/audit"
	"kleos/internal/brands"
	"kleos/internal/cloud"
	"kleos/internal/insights"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/report"
	"kleos/internal/store"
)

// Channel analysis pages: a page with charts for a lead, from public data, to
// send with the pitch. The same job works for one creator or for many.

const (
	pitchAuditMaxAge = 14 * 24 * time.Hour // an older check is done again first
	pitchLinkTTL     = 7 * 24 * time.Hour  // the online copy deletes itself after this time
)

type pitchReq struct {
	IDs     []int64 `json:"ids"` // bulk only
	Lang    string  `json:"lang"`
	Offer   string  `json:"offer"`
	Publish bool    `json:"publish"`
	// Shorts on the page: "" or "auto" = the newest finished job of this creator, "none" = no Shorts,
	// else the id of a clip job.
	ClipJobID string `json:"clipJobId"`
	ShortsURL string `json:"shortsUrl"` // where the creator downloads all the Shorts
	// Retention adds the section "where the video can lose viewers" (one video in detail). It is
	// off by default: the agency keeps it for creators who already work with it.
	Retention bool `json:"retention"`
}

func (in *pitchReq) normalize() {
	if in.Lang != "en" {
		in.Lang = "el"
	}
	in.Offer = strings.TrimSpace(in.Offer)
	in.ShortsURL = strings.TrimSpace(in.ShortsURL)
	if u, err := url.Parse(in.ShortsURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		in.ShortsURL = "" // only a web address
	}
	if r := []rune(in.Offer); len(r) > 600 {
		in.Offer = string(r[:600])
	}
}

// pitchPageOut adds the private link, while it still works.
func (s *Server) pitchPageOut(p model.PitchPage) model.PitchPage {
	if p.LinkID != "" && p.LinkKey != "" {
		p.ExpiresAt = p.CreatedAt.Add(pitchLinkTTL)
		if time.Now().Before(p.ExpiresAt) {
			p.URL = cloud.URL(s.cloudClient().BaseURL, p.LinkID, p.LinkKey)
		}
	}
	return p
}

// pitchCard is the preview of the private link in Instagram, WhatsApp or
// Messenger, so that the creator sees a known picture and not a strange link:
// the channel name and the thumbnail of the video of the Shorts (else of the
// newest video). It holds only public data: the card is not encrypted.
func pitchCard(c *model.Creator, vids, long []model.Video, shortsFrom string, shorts []report.PitchShort, lang, agency string) *cloud.Card {
	n := 0
	for _, sh := range shorts {
		if !sh.Trailer {
			n++
		}
	}
	var v *model.Video
	for i := range vids {
		if shortsFrom != "" && vids[i].ID == shortsFrom {
			v = &vids[i]
			break
		}
	}
	if v == nil && len(long) > 0 {
		v = &long[0]
	}
	card := &cloud.Card{Site: agency, Lang: lang}
	if card.Site == "" {
		card.Site = "ViewForge"
	}
	if lang == "en" {
		card.Title = c.Title + ": your channel analysis"
		card.Description = "Titles, descriptions, tags and links for your videos, with the before and after."
		if n > 0 {
			card.Title = fmt.Sprintf("%s: your channel analysis and %d Shorts", c.Title, n)
			if v != nil {
				card.Description += fmt.Sprintf(" And %d ready Shorts from “%s”.", n, clip(v.Title, 70))
			}
		}
	} else {
		card.Title = c.Title + ": η ανάλυση του καναλιού σου"
		card.Description = "Τίτλοι, περιγραφές, tags και links για τα βίντεό σου, με το πριν και το μετά."
		if n > 0 {
			card.Title = fmt.Sprintf("%s: η ανάλυση του καναλιού σου και %d Shorts", c.Title, n)
			if v != nil {
				card.Description += fmt.Sprintf(" Μαζί %d έτοιμα Shorts από το «%s».", n, clip(v.Title, 70))
			}
		}
	}
	switch {
	case v != nil && strings.HasPrefix(v.ThumbnailURL, "https://i.ytimg.com/"):
		card.Image, _, _ = strings.Cut(v.ThumbnailURL, "?")
	case v != nil && v.ID != "":
		card.Image = "https://i.ytimg.com/vi/" + v.ID + "/hqdefault.jpg"
	case strings.HasPrefix(c.AvatarURL, "https://"):
		card.Image = c.AvatarURL
	}
	return card
}

// taskTargets returns the AI for a task. The texts here are public, so if the
// agency did not choose an AI for this task, the other ready AIs take over when
// the first one fails or is at its limit.
func (s *Server) taskTargets(ctx context.Context, task string) []model.AITarget {
	targets := s.defaultTargets(ctx, task)
	if len(targets) == 0 {
		return nil
	}
	if t, chosen := s.Settings.Get().Routing[task]; chosen && t.Provider != "" {
		return targets
	}
	for _, p := range s.readyTextProviders(ctx) {
		if p.ID != targets[0].Provider {
			targets = append(targets, model.AITarget{Provider: p.ID, Model: p.DefaultModel})
		}
	}
	return targets
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// pitchVideoText is what ViewForge knows about the content of the example video:
// its transcript in blocks, and the facts that it measures in the transcript.
type pitchVideoText struct {
	Video    model.Video
	Blocks   []textBlock
	Signals  []string
	Duration time.Duration
	Auto     bool
}

// clipWords shortens a text at the end of a word.
func clipWords(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexAny(cut, " .,;"); i > n/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;") + "…"
}

// pitchPrompt asks the AI for the examples of the page. Only public data goes out.
func pitchPrompt(c *model.Creator, long []model.Video, socials map[string]string, lang string, vt *pitchVideoText) (string, string) {
	language := "Greek"
	contact := "📩 Για συνεργασίες: [e-mail]"
	if lang == "en" {
		language, contact = "English", "📩 Business: [e-mail]"
	}
	sys := "You are a YouTube optimization expert for Greek creators. You write examples of improvements for a page that an agency sends to a creator before they work together.\n" +
		"Rules:\n" +
		"- Use only the data given. Never invent numbers, places, products, events, people or times that the data does not show.\n" +
		"- Keep the voice, the energy and the humour of the creator. A better title is not a boring title.\n" +
		"- Write like the creator writes: in the first person when the titles are in the first person (\"Πήγα\", \"δοκίμασα\"), simple and direct. No marketing words such as \"must-watch\", \"hidden gems\", \"εξερευνούμε\", \"ανακαλύψτε\".\n" +
		"- Write in " + language + ". Greek must have the correct accents. Write a title in normal case, with capitals for one word at most, for emphasis.\n" +
		"- A title has 30 to 70 characters and starts with the words that people search for.\n" +
		`- "patterns": 2 or 3 short sentences about which kinds of videos get the most views on this channel and which get the least, from the lists of views. Name the kinds of videos.` + "\n" +
		`- "titles": exactly 3 entries. "old" is the exact title of one of the latest or weakest videos given. "new" is a better title for the same video. "why" is one short sentence.` + "\n" +
		`- "tags": 8 to 12 tags for the example video: the main search phrase first, then Greek and Greeklish forms, the name of the channel last.` + "\n" +
		`- "about": a channel description of 80 to 130 words: who the channel is for, what it posts, when if the data says it, and a line for business contact with [e-mail].` + "\n"
	if vt != nil {
		sys += `- "video": the exact title of the EXAMPLE VIDEO. "description": a full description for it, from its TRANSCRIPT. Two opening sentences that say what really happens in the video, with its main search phrase. Name the places, foods and products that the creator really visits or tries, in the order of the video, only when the transcript says the name clearly. The transcript is automatic, so a name can be wrong: if a name looks broken, describe the place without the name. Then 5 to 8 chapters, one per line, as "mm:ss Title": the first is "00:00", and each other time is the [mm:ss] of the transcript block where that part starts. Then the socials as the full links given. Then the line "` + contact + `". Then 2 or 3 hashtags. 120 to 220 words.` + "\n" +
			`- "retention": 2 to 4 moments of the EXAMPLE VIDEO where viewers can leave, from the transcript and the MEASURED facts: for example a long start before the topic of the title begins, a long part without speech or with music only, a long talk away from the topic, or a long end after the content. "start" and "end" are [mm:ss] times of transcript blocks. "what": what happens there, from the transcript, in one or two short sentences (at most 35 words). "why": why viewers leave at such a moment, in one short sentence. "fix": what to change in the next video, in one short sentence. Write to the creator with respect: it is advice, not a criticism. Do not invent a moment that the transcript does not show.` + "\n"
	} else {
		sys += `- "video": the exact title of the first latest video. "description": a full description for it: two opening sentences about this video with its main search phrase. You have no transcript, so write NO chapters and NO times, and name no place or product that the title and description do not show. Then the socials as the full links given. Then the line "` + contact + `". Then 2 or 3 hashtags. 100 to 180 words.` + "\n" +
			`- "retention": an empty list.` + "\n"
	}
	sys += `Return only JSON: {"patterns":[],"titles":[{"old":"","new":"","why":""}],"video":"","description":"","tags":[],"about":"","retention":[{"start":"","end":"","what":"","why":"","fix":""}]}`

	var b strings.Builder
	fmt.Fprintf(&b, "Channel: %s (%s)\nTopic: %s\nSubscribers: %d\nUploads per week: %.1f\nChannel description now: %s\n", c.Title, c.Handle, c.Category, c.Subscribers, c.UploadsPerWeek, clip(c.Description, 400))
	b.WriteString("Socials, correct links:\n")
	keys := make([]string, 0, len(socials))
	for k := range socials {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "- %s: %s\n", k, socials[k])
	}
	b.WriteString("\nLATEST VIDEOS (newest first):\n")
	for i, v := range long {
		if i >= 5 {
			break
		}
		fmt.Fprintf(&b, "%d. %s | %d views | %s\n   Description: %s\n   Tags: %s\n", i+1, v.Title, v.Views, v.PublishedAt.Format("2006-01-02"), clip(strings.ReplaceAll(v.Description, "\n", " / "), 500), strings.Join(v.Tags, ", "))
	}
	byViews := append([]model.Video(nil), long...)
	sort.SliceStable(byViews, func(i, j int) bool { return byViews[i].Views > byViews[j].Views })
	b.WriteString("\nMOST VIEWED:\n")
	for i, v := range byViews {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&b, "- %s | %d views\n", v.Title, v.Views)
	}
	var year []model.Video
	for _, v := range long {
		if age := time.Since(v.PublishedAt); age <= 365*24*time.Hour && age >= 14*24*time.Hour {
			year = append(year, v)
		}
	}
	sort.SliceStable(year, func(i, j int) bool { return year[i].Views < year[j].Views })
	b.WriteString("\nLEAST VIEWED IN THE LAST YEAR:\n")
	for i, v := range year {
		if i >= 6 {
			break
		}
		fmt.Fprintf(&b, "- %s | %d views\n", v.Title, v.Views)
	}
	if vt != nil {
		fmt.Fprintf(&b, "\nEXAMPLE VIDEO: %s | length %s | %d views\n", vt.Video.Title, clock(vt.Duration), vt.Video.Views)
		if len(vt.Signals) > 0 {
			b.WriteString("MEASURED in the transcript:\n")
			for _, s := range vt.Signals {
				b.WriteString("- " + s + "\n")
			}
		}
		b.WriteString("TRANSCRIPT (automatic captions, [mm:ss] is where each block starts):\n")
		for _, bl := range vt.Blocks {
			fmt.Fprintf(&b, "[%s] %s\n", clock(bl.Start), bl.Text)
		}
	}
	return sys, b.String()
}

// pitchAnswer is the JSON answer of the AI.
type pitchAnswer struct {
	report.PitchExamples
	Retention []struct {
		Start string `json:"start"`
		End   string `json:"end"`
		What  string `json:"what"`
		Why   string `json:"why"`
		Fix   string `json:"fix"`
	} `json:"retention"`
}

// parsePitchExamples reads the answer of the AI and keeps only what is safe to
// show: real titles of the channel, and times that the transcript has.
func parsePitchExamples(text string, long []model.Video, vt *pitchVideoText) (*report.PitchExamples, error) {
	var in pitchAnswer
	if err := firstJSON(text, &in); err != nil {
		return nil, fmt.Errorf("channel analysis: %w", err)
	}
	known := map[string]string{}
	for _, v := range long {
		known[brands.Fold(strings.TrimSpace(v.Title))] = v.Title
	}
	out := &report.PitchExamples{}
	for _, p := range in.Patterns {
		if p = clip(p, 300); p != "" && len(out.Patterns) < 3 {
			out.Patterns = append(out.Patterns, p)
		}
	}
	for _, tt := range in.Titles {
		old, ok := known[brands.Fold(strings.TrimSpace(tt.Old))]
		if !ok || strings.TrimSpace(tt.New) == "" || len(out.Titles) >= 3 {
			continue // a title that the channel does not have is an invention
		}
		out.Titles = append(out.Titles, report.PitchTitle{Old: old, New: clip(tt.New, 100), Why: clip(tt.Why, 200)})
	}
	var starts []time.Duration
	var dur time.Duration
	switch {
	case vt != nil:
		out.Video = vt.Video.Title
		for _, bl := range vt.Blocks {
			starts = append(starts, bl.Start)
		}
		dur = vt.Duration
	default:
		if video, ok := known[brands.Fold(strings.TrimSpace(in.Video))]; ok {
			out.Video = video
		} else if len(long) > 0 {
			out.Video = long[0].Title
		}
	}
	// A time that the transcript does not have is an invention: it goes.
	out.Description = clip(fixChapters(in.Description, starts, dur), 3000)
	out.FromTranscript = vt != nil
	for _, tag := range in.Tags {
		if tag = clip(tag, 60); tag != "" && len(out.Tags) < 15 {
			out.Tags = append(out.Tags, tag)
		}
	}
	out.About = clip(in.About, 1500)
	if vt != nil {
		for _, m := range in.Retention {
			from, ok1 := parseClock(m.Start)
			to, ok2 := parseClock(m.End)
			if !ok1 || !ok2 || to <= from || to > dur+5*time.Second || !nearStart(from, starts) || strings.TrimSpace(m.What) == "" || len(out.Moments) >= 4 {
				continue
			}
			out.Moments = append(out.Moments, report.PitchMoment{From: from, To: to, What: clipWords(m.What, 400), Why: clipWords(m.Why, 300), Fix: clipWords(m.Fix, 300)})
		}
		sort.SliceStable(out.Moments, func(i, j int) bool { return out.Moments[i].From < out.Moments[j].From })
		out.Length = dur
	}
	if len(out.Titles) == 0 && out.Description == "" {
		return nil, errors.New("channel analysis: the AI answer has no usable example")
	}
	return out, nil
}

// pitchVideo reads the transcript of the example video and measures it. It
// returns nil if the video has no public captions.
func (s *Server) pitchVideo(ctx context.Context, long []model.Video, lang string) *pitchVideoText {
	yt := s.Audit.YouTube()
	if yt == nil {
		return nil
	}
	for i, v := range long {
		if i >= 3 {
			break // the newest videos only: they show how the creator works now
		}
		if v.DurationSec < 90 {
			continue
		}
		tctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		tr, err := yt.Transcript(tctx, v.ID, "el")
		cancel()
		if err != nil || tr == nil || len(tr.Lines) < 10 {
			continue
		}
		dur := time.Duration(v.DurationSec) * time.Second
		return &pitchVideoText{Video: v, Blocks: transcriptBlocks(tr.Lines, dur), Signals: transcriptSignals(tr.Lines, dur, lang), Duration: dur, Auto: tr.Auto}
	}
	return nil
}

// pitchExamples asks the AI for the examples. Without an AI, the page has the rules alone.
func (s *Server) pitchExamples(ctx context.Context, c *model.Creator, long []model.Video, socials map[string]string, lang, user string) (*report.PitchExamples, string) {
	targets := s.taskTargets(ctx, model.TaskChannelBrief)
	if len(targets) == 0 {
		return nil, "No AI is connected, so the page has the rules without examples"
	}
	if len(long) == 0 {
		return nil, "The channel has no long videos for examples"
	}
	vt := s.pitchVideo(ctx, long, lang)
	sys, prompt := pitchPrompt(c, long, socials, lang, vt)
	var last error
	for _, t := range targets {
		resp, err := s.AI.Complete(ctx, ai.Request{Provider: t.Provider, Model: t.Model, System: sys, Prompt: prompt, JSON: true, MaxTokens: 6000, Task: model.TaskChannelBrief, User: user})
		if err == nil {
			ex, perr := parsePitchExamples(resp.Text, long, vt)
			if perr == nil {
				note := ""
				if vt == nil {
					note = "The newest videos have no public captions, so the description example has no chapters and the page has no moments where viewers can leave"
				}
				return ex, note
			}
			err = perr
		}
		last = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, "The AI did not answer, so the page has the rules without examples: " + clip(last.Error(), 160)
}

// makePitchPage makes the page of one creator, and its private link if asked.
func (s *Server) makePitchPage(ctx context.Context, c *model.Creator, in pitchReq, user string, progress func(float64, string)) (*model.PitchPage, error) {
	if c.ChannelID == "" {
		return nil, errors.New("this creator has no YouTube channel")
	}
	if c.LastAuditAt == nil || c.Scores.VideosAnalyzed == 0 || time.Since(*c.LastAuditAt) > pitchAuditMaxAge {
		progress(0.02, "Checking the videos of "+c.Title)
		cr, err := s.Audit.AuditCreator(ctx, c.ID, audit.Options{}, func(p float64, m string) { progress(0.02+0.55*p, m) })
		if err != nil {
			return nil, fmt.Errorf("check of the videos: %w", err)
		}
		s.afterAudit(cr, user)
		c = cr
	}
	vids, err := s.Store.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID})
	if err != nil {
		return nil, err
	}
	var long []model.Video
	for _, v := range vids {
		if !v.IsShort && !v.IsLive && !v.PublishedAt.IsZero() && (v.Privacy == "" || v.Privacy == "public") {
			long = append(long, v)
		}
	}
	sort.SliceStable(long, func(i, j int) bool { return long[i].PublishedAt.After(long[j].PublishedAt) })
	facts := insights.BuildSponsorFacts(insights.SponsorInput{Creator: c, Videos: vids})
	problems := insights.ChannelLinkProblems(c.Links)

	// The socials for the examples: the creator's, with the broken links corrected.
	socials := map[string]string{}
	for k, v := range c.Socials {
		if v != "" && !strings.HasPrefix(v, "mailto:") {
			socials[k] = v
		}
	}
	for _, p := range problems {
		if p.Target != "" && p.Correct != "" {
			socials[p.Target] = p.Correct
		}
	}

	progress(0.65, "Reading the latest videos and writing the examples for "+c.Title)
	ex, note := s.pitchExamples(ctx, c, long, socials, in.Lang, user)
	if ex != nil && !in.Retention {
		ex.Moments, ex.Length = nil, 0 // the detailed viewer-loss section is an extra for clients
	}
	set := s.Settings.Get()
	progress(0.72, "Writing descriptions and tags for the videos before and after")
	rated := s.pitchRated(ctx, c, long, ex, socials, in.Lang, user)
	cl := s.cloudClient()
	online := in.Publish && cl.Configured()
	var shorts []report.PitchShort
	var webFiles []string
	shortsFrom := "" // the video that the Shorts come from
	if in.ClipJobID != "none" {
		if cj := s.shortsJobFor(ctx, c, long, in.ClipJobID); cj != nil {
			shortsFrom = cj.VideoID
			progress(0.76, "Preparing the Shorts for the page")
			var done func()
			shorts, webFiles, done = s.pitchShorts(ctx, cj, online, func(p float64, m string) { progress(0.76+0.08*p, m) })
			defer done()
		}
	}
	page := &model.PitchPage{CreatorID: c.ID, Lang: in.Lang, WithAI: ex != nil, AINote: note}
	var linkID, linkKey string
	if in.Publish {
		if !cl.Configured() {
			page.LinkError = "The online pages are not set up: open Settings → Online pages"
		} else if id, key, err := cloud.NewLink(); err != nil {
			page.LinkError = err.Error()
		} else {
			linkID, linkKey = id, key
			// The videos go online first: the page shows a player only for a video that is online.
			n, failed := 0, 0
			for i, f := range webFiles {
				if f == "" {
					shorts[i].LocalSrc = ""
					continue
				}
				progress(0.85+0.1*float64(i)/float64(len(webFiles)), fmt.Sprintf("Uploading the Short %d of %d", i+1, len(webFiles)))
				b, err := os.ReadFile(f)
				if err == nil {
					err = cl.PutMedia(ctx, id, key, n+1, b)
				}
				if err != nil {
					log.Printf("pitch page: upload of Short %d: %v", i+1, err)
					shorts[i].LocalSrc = "" // online, a Short without its video shows its picture
					failed++
					continue
				}
				n++
				shorts[i].Media = n
			}
			if failed > 0 {
				page.AINote = strings.TrimSpace(page.AINote + fmt.Sprintf(" %d Short(s) could not go online, so the page shows only their picture.", failed))
			}
		}
	}
	html, err := report.RenderPitch(report.PitchData{Creator: c, Videos: vids, Facts: facts, Links: problems, Examples: ex,
		Rated: rated, Shorts: shorts, ShortsURL: in.ShortsURL,
		Offer: in.Offer, Agency: set.AgencyName, Email: set.AgencyEmail, Website: set.AgencyWebsite, Lang: in.Lang})
	if err != nil {
		if linkID != "" {
			_ = cl.Delete(ctx, linkID)
		}
		return nil, err
	}
	if linkID != "" {
		progress(0.96, "Making the private link")
		card := pitchCard(c, vids, long, shortsFrom, shorts, in.Lang, set.AgencyName)
		if err := cl.PutPage(ctx, linkID, linkKey, html, card); err != nil {
			page.LinkError = clip(err.Error(), 200)
			_ = cl.Delete(ctx, linkID) // removes the videos too
		} else {
			page.LinkID, page.LinkKey = linkID, linkKey
		}
	}
	removed, err := s.Store.SavePitchPage(ctx, page, html)
	if err != nil {
		return nil, err
	}
	for _, old := range removed {
		if old.LinkID != "" {
			_ = s.cloudClient().Delete(ctx, old.LinkID)
		}
	}
	s.activityAs(user, "pitch.page", "Channel analysis page · "+c.Title, c.ID, "")
	out := s.pitchPageOut(*page)
	return &out, nil
}

// POST /api/creators/{id}/pitch-page {lang, offer, publish}
func (s *Server) createPitchPage(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in pitchReq
	_ = decode(r, &in)
	in.normalize()
	c, err := s.Store.GetCreator(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	user := userName(r)
	job := s.Jobs.Start("pitch_page", "Channel analysis page · "+trimRunes(c.Title, 40), model.Job{CreatorID: c.ID, CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		p, err := s.makePitchPage(ctx, c, in, user, ctl.Progress)
		if err != nil {
			return nil, err
		}
		ctl.Progress(1, "The page is ready")
		return map[string]any{"pageId": p.ID, "url": p.URL}, nil
	})
	ok(w, job)
}

// POST /api/pitch-pages/bulk {ids, lang, offer, publish}: one page for each creator.
func (s *Server) bulkPitchPages(w http.ResponseWriter, r *http.Request) {
	var in pitchReq
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	in.normalize()
	in.ShortsURL, in.ClipJobID = "", "auto" // one link or one job cannot fit many creators
	if len(in.IDs) == 0 {
		writeErr(w, http.StatusBadRequest, "choose at least one creator")
		return
	}
	if len(in.IDs) > 100 {
		writeErr(w, http.StatusBadRequest, "choose 100 creators or fewer")
		return
	}
	user := userName(r)
	ids := append([]int64(nil), in.IDs...)
	job := s.Jobs.Start("pitch_page", fmt.Sprintf("Channel analysis pages · %d creators", len(ids)), model.Job{CreatedBy: user}, func(ctx context.Context, ctl *jobs.Ctl) (any, error) {
		type failure struct {
			CreatorID int64  `json:"creatorId"`
			Title     string `json:"title"`
			Error     string `json:"error"`
		}
		made := 0
		var failed []failure
		for i, id := range ids {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			base, part := float64(i)/float64(len(ids)), 1/float64(len(ids))
			step := func(p float64, m string) { ctl.Progress(base+part*p, fmt.Sprintf("%d of %d · %s", i+1, len(ids), m)) }
			c, err := s.Store.GetCreator(ctx, id)
			if err == nil {
				_, err = s.makePitchPage(ctx, c, in, user, step)
			}
			if err != nil {
				title := fmt.Sprint(id)
				if c != nil {
					title = c.Title
				}
				failed = append(failed, failure{CreatorID: id, Title: title, Error: clip(err.Error(), 200)})
				continue
			}
			made++
		}
		ctl.Progress(1, fmt.Sprintf("%d pages ready", made))
		return map[string]any{"made": made, "failed": failed}, nil
	})
	ok(w, job)
}

// GET /api/creators/{id}/pitch-pages
func (s *Server) listPitchPages(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	list, err := s.Store.ListPitchPages(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	for i := range list {
		list[i] = s.pitchPageOut(list[i])
	}
	ok(w, list)
}

// GET /api/pitch-pages/{id}/view (download=1, format=pdf)
func (s *Server) viewPitchPage(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	p, html, err := s.Store.GetPitchPage(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	name := fmt.Sprintf("viewforge-analysis-%d", p.CreatorID)
	if c, err := s.Store.GetCreator(r.Context(), p.CreatorID); err == nil && c.ChannelID != "" {
		name = "viewforge-analysis-" + c.ChannelID
	}
	s.sendReport(w, r, html, name)
}

// DELETE /api/pitch-pages/{id}: the page and its online copy.
func (s *Server) deletePitchPage(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	p, _, err := s.Store.GetPitchPage(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	if p.LinkID != "" {
		_ = s.cloudClient().Delete(r.Context(), p.LinkID)
	}
	if err := s.Store.DeletePitchPage(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

// deletePitchLinks removes the online copies of a creator's pages.
func (s *Server) deletePitchLinks(ctx context.Context, creatorID int64) {
	list, err := s.Store.ListPitchPages(ctx, creatorID)
	if err != nil {
		return
	}
	for _, p := range list {
		if p.LinkID != "" {
			_ = s.cloudClient().Delete(ctx, p.LinkID)
		}
	}
}
