// Package audit orchestrates a channel audit: read channel and videos from
// YouTube, analyze thumbnails, check links, score everything and store it.
package audit

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"kleos/internal/analysis"
	"kleos/internal/jobs"
	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/settings"
	"kleos/internal/socials"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

// Service runs audits. Safe for concurrent use.
type Service struct {
	st     *store.Store
	cfg    *settings.Manager
	thumbs *analysis.ThumbAnalyzer
	links  *analysis.LinkChecker
	hub    *jobs.Hub
	http   *http.Client

	ytMu sync.RWMutex
	yt   *youtube.Client

	ctxMu    sync.Mutex
	ctxCache map[int64]cachedCtx

	// ReviewHook, when set, may add AI thumbnail reviews to fresh videos
	// during an audit (wired by the app; it checks the settings itself).
	ReviewHook func(ctx context.Context, c *model.Creator, videos []model.Video, progress func(done, total int))
}

type cachedCtx struct {
	at      time.Time
	creator *model.Creator
	videos  []model.Video
	health  map[string]model.LinkHealth
}

// New creates the service.
func New(st *store.Store, cfg *settings.Manager, thumbs *analysis.ThumbAnalyzer, links *analysis.LinkChecker, hub *jobs.Hub, httpClient *http.Client) *Service {
	s := &Service{st: st, cfg: cfg, thumbs: thumbs, links: links, hub: hub, http: httpClient, ctxCache: map[int64]cachedCtx{}}
	s.rebuildYouTube(cfg.Get())
	cfg.OnChange(func(set settings.Settings) {
		s.rebuildYouTube(set)
		s.InvalidateContext(0)
	})
	return s
}

func (s *Service) rebuildYouTube(set settings.Settings) {
	c := youtube.New(youtube.Config{
		APIKey: set.YouTubeAPIKey, Mode: set.YouTubeMode, Region: set.Region, Lang: set.Language,
		HTTP: s.http, YtDlpPath: "yt-dlp",
	})
	s.ytMu.Lock()
	s.yt = c
	s.ytMu.Unlock()
}

// YouTube returns the current YouTube client.
func (s *Service) YouTube() *youtube.Client {
	s.ytMu.RLock()
	defer s.ytMu.RUnlock()
	return s.yt
}

// Thumbs returns the thumbnail analyzer.
func (s *Service) Thumbs() *analysis.ThumbAnalyzer { return s.thumbs }

// Progress reports audit progress.
type Progress func(p float64, msg string)

func noop(float64, string) {}

// AddOptions configures a new creator.
type AddOptions struct {
	Tracked  bool
	Source   string
	Status   string
	Category string
	Labels   []string
	Goals    *model.FixGoals
}

// Resolve finds or creates the creator for an input (URL, @handle, id).
// existed is true when the creator was already in the database.
func (s *Service) Resolve(ctx context.Context, input string, opts AddOptions) (c *model.Creator, existed bool, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, false, errors.New("enter a channel URL, @handle or channel id")
	}
	yt := s.YouTube()
	chID, err := yt.ResolveChannel(ctx, input)
	if err != nil {
		return nil, false, fmt.Errorf("could not find a YouTube channel for %q: %w", input, err)
	}
	if existing, err := s.st.GetCreatorByChannel(ctx, chID); err == nil {
		changed := false
		if opts.Tracked && !existing.Tracked {
			existing.Tracked = true
			changed = true
		}
		if opts.Goals != nil {
			existing.Goals = *opts.Goals
			changed = true
		}
		if changed {
			if err := s.st.SaveCreator(ctx, existing); err != nil {
				return nil, true, err
			}
		}
		return existing, true, nil
	}
	ch, err := yt.GetChannel(ctx, chID)
	if err != nil {
		return nil, false, fmt.Errorf("read channel: %w", err)
	}
	ch.ID = 0
	ch.ChannelID = chID
	ch.Tracked = opts.Tracked
	ch.Source = firstNonEmpty(opts.Source, "manual")
	ch.Status = firstNonEmpty(opts.Status, model.StatusLead)
	if opts.Tracked && opts.Status == "" {
		ch.Status = model.StatusClient
	}
	ch.Category = opts.Category
	ch.Labels = opts.Labels
	if opts.Goals != nil {
		ch.Goals = *opts.Goals
	} else {
		ch.Goals = model.FixGoals{Titles: true, Descriptions: true, Tags: true, Thumbnails: true, Links: true, Priority: "normal"}
	}
	ch.Socials = defaultSocials(ch.Links)
	ch.GreekRatio = scoring.GreekRatio(ch.Title + " " + ch.Description)
	if err := s.st.SaveCreator(ctx, ch); err != nil {
		return nil, false, err
	}
	return ch, false, nil
}

// defaultSocials builds the canonical profile from official About links
// (redirect wrappers and tracking codes removed).
func defaultSocials(links []model.SocialLink) model.SocialProfile {
	p, _ := socials.CleanProfile(model.SocialProfile{}, links, nil)
	return p
}

// repairSocials cleans the canonical socials (wrapped / tracked links, links
// stored under the wrong platform) and fills missing platforms from About
// links and from handles the creator writes as plain text.
func repairSocials(c *model.Creator, videos []model.Video) {
	descs := make([]string, 0, len(videos))
	for i := range videos {
		descs = append(descs, videos[i].Description)
	}
	if p, changed := socials.CleanProfile(c.Socials, c.Links, descs); changed {
		c.Socials = p
	}
}

// Options controls an audit.
type Options struct {
	MaxVideos    int    // 0 = creator preference, then settings default
	Content      string // videos | shorts | both; "" = creator preference, then settings default
	CheckLinks   *bool  // nil = settings default
	SkipChannel  bool   // do not refresh channel metadata
	SkipComments bool   // keyless: skip the per-video comment count request (faster quick audits)
}

// Plan returns how many uploads an audit of c reads, and which kind.
func Plan(c *model.Creator, set settings.Settings, opts Options) (max int, content string) {
	max = opts.MaxVideos
	if max <= 0 {
		max = c.AuditVideos
	}
	if max <= 0 {
		max = set.VideosPerAudit
	}
	if max > settings.MaxVideosPerAudit {
		max = settings.MaxVideosPerAudit
	}
	content = model.NormalizeContent(opts.Content)
	if content == "" {
		content = model.NormalizeContent(c.AuditContent)
	}
	if content == "" {
		content = model.NormalizeContent(set.AuditContent)
	}
	if content == "" {
		content = model.ContentBoth
	}
	return max, content
}

// ListFor maps a content choice to YouTube list options.
func ListFor(content string, max int) youtube.ListOptions {
	switch content {
	case model.ContentVideos:
		return youtube.ListOptions{Max: max}
	case model.ContentShorts:
		return youtube.ListOptions{Max: max, IncludeShorts: true, ShortsOnly: true}
	}
	return youtube.ListOptions{Max: max, IncludeShorts: true}
}

// ContentNoun names the uploads of a content choice for progress messages.
func ContentNoun(content string) string {
	switch content {
	case model.ContentVideos:
		return "long videos"
	case model.ContentShorts:
		return "Shorts"
	}
	return "uploads"
}

// AuditCreator refreshes and scores a creator. It returns the updated creator.
func (s *Service) AuditCreator(ctx context.Context, id int64, opts Options, progress Progress) (*model.Creator, error) {
	if progress == nil {
		progress = noop
	}
	set := s.cfg.Get()
	c, err := s.st.GetCreator(ctx, id)
	if err != nil {
		return nil, err
	}
	yt := s.YouTube()

	if !opts.SkipChannel {
		progress(0.02, "Reading channel "+c.Title)
		ch, err := yt.GetChannel(ctx, c.ChannelID)
		if err != nil {
			return nil, fmt.Errorf("read channel: %w", err)
		}
		mergeChannel(c, ch)
	}

	max, content := Plan(c, set, opts)
	noun := ContentNoun(content)
	progress(0.06, "Listing "+noun)
	lo := ListFor(content, max)
	lo.SkipComments = opts.SkipComments
	lo.Progress = func(done, total int) {
		if total > 0 {
			progress(0.06+0.36*float64(done)/float64(total), fmt.Sprintf("Reading %s %d/%d", noun, done, total))
		}
	}
	videos, err := yt.ListVideos(ctx, c.ChannelID, lo)
	if err != nil {
		return nil, fmt.Errorf("list videos: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	for i := range videos {
		videos[i].CreatorID = c.ID
		videos[i].ChannelID = c.ChannelID
		if videos[i].FetchedAt.IsZero() {
			videos[i].FetchedAt = now
		}
	}

	// Thumbnails
	s.analyzeThumbs(ctx, videos, func(done, total int) {
		progress(0.42+0.26*float64(done)/float64(max1(total)), fmt.Sprintf("Analyzing thumbnails %d/%d", done, total))
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Keep earlier AI thumbnail reviews (they stay valid while the image is the same).
	if old, err := s.st.ListVideos(ctx, store.VideoFilter{CreatorID: c.ID}); err == nil {
		prev := map[string]*model.ThumbReview{}
		for i := range old {
			if old[i].ThumbReview != nil {
				prev[old[i].ID] = old[i].ThumbReview
			}
		}
		for i := range videos {
			if r, ok := prev[videos[i].ID]; ok {
				videos[i].ThumbReview = r
			}
		}
	}
	if s.ReviewHook != nil {
		s.ReviewHook(ctx, c, videos, func(done, total int) {
			progress(0.6+0.1*float64(done)/float64(max1(total)), fmt.Sprintf("AI reviewing thumbnails %d/%d", done, total))
		})
	}

	// Links
	check := set.CheckLinks
	if opts.CheckLinks != nil {
		check = *opts.CheckLinks
	}
	progress(0.7, "Checking links")
	health := s.linkHealth(ctx, c, videos, check)

	progress(0.86, "Scoring")
	enrich(c, videos)
	repairSocials(c, videos)
	s.score(c, videos, health, set.Weights)
	c.Scores.Content = content
	c.LastAuditAt = &now

	progress(0.94, "Saving")
	if err := s.st.SaveVideos(ctx, videos); err != nil {
		return nil, err
	}
	if err := s.st.SaveCreator(ctx, c); err != nil {
		return nil, err
	}
	_ = s.st.AddSnapshot(ctx, snapshotOf(c))
	s.InvalidateContext(c.ID)
	s.hub.Publish(jobs.Event{Type: "creator", Data: map[string]any{"id": c.ID}})
	progress(1, fmt.Sprintf("Audited %d %s - score %.1f", len(videos), noun, c.Scores.Overall))
	return c, nil
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

// mergeChannel copies YouTube-owned fields; user-owned fields are kept.
func mergeChannel(dst, src *model.Creator) {
	if src == nil {
		return
	}
	dst.Handle = firstNonEmpty(src.Handle, dst.Handle)
	dst.Title = firstNonEmpty(src.Title, dst.Title)
	if src.Description != "" {
		dst.Description = src.Description
	}
	dst.Country = firstNonEmpty(src.Country, dst.Country)
	dst.AvatarURL = firstNonEmpty(src.AvatarURL, dst.AvatarURL)
	dst.BannerURL = firstNonEmpty(src.BannerURL, dst.BannerURL)
	if src.Subscribers > 0 {
		dst.Subscribers = src.Subscribers
	}
	if src.TotalViews > 0 {
		dst.TotalViews = src.TotalViews
	}
	if src.VideoCount > 0 {
		dst.VideoCount = src.VideoCount
	}
	if src.JoinedAt != nil {
		dst.JoinedAt = src.JoinedAt
	}
	if len(src.Keywords) > 0 {
		dst.Keywords = src.Keywords
	}
	if len(src.Links) > 0 {
		dst.Links = src.Links
	}
	seen := map[string]bool{}
	var emails []string
	for _, e := range append(append([]string{}, dst.Emails...), src.Emails...) {
		k := strings.ToLower(e)
		if !seen[k] && e != "" {
			seen[k] = true
			emails = append(emails, e)
		}
	}
	dst.Emails = emails
}

func (s *Service) analyzeThumbs(ctx context.Context, videos []model.Video, progress func(done, total int)) {
	if s.thumbs == nil || len(videos) == 0 {
		return
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	sem := make(chan struct{}, 6)
	done := 0
	for i := range videos {
		wg.Add(1)
		go func(v *model.Video) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			_, _ = s.thumbs.Revalidate(ctx, v.ID) // a thumbnail changed in YouTube Studio
			m, err := s.thumbs.AnalyzeVideo(ctx, v.ID, v.ThumbnailURL)
			if err == nil && m != nil {
				v.Thumb = m
			}
			mu.Lock()
			done++
			d := done
			mu.Unlock()
			progress(d, len(videos))
		}(&videos[i])
	}
	wg.Wait()
}

// collectURLs returns unique http(s) URLs of descriptions and About links.
func collectURLs(c *model.Creator, videos []model.Video) []string {
	seen := map[string]bool{}
	var out []string
	add := func(u string) {
		if u == "" || seen[u] || !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	for _, l := range c.Links {
		add(l.URL)
	}
	for _, u := range c.Socials {
		add(u)
	}
	for i := range videos {
		for _, l := range socials.Extract(videos[i].Description) {
			add(l.URL)
		}
	}
	return out
}

func (s *Service) linkHealth(ctx context.Context, c *model.Creator, videos []model.Video, check bool) map[string]model.LinkHealth {
	urls := collectURLs(c, videos)
	health, err := s.st.LinkHealth(ctx, urls, time.Now().Add(-24*time.Hour))
	if err != nil {
		health = map[string]model.LinkHealth{}
	}
	if !check || s.links == nil {
		return health
	}
	var missing []string
	for _, u := range urls {
		if _, ok := health[u]; !ok {
			missing = append(missing, u)
		}
	}
	if len(missing) > 300 {
		missing = missing[:300]
	}
	if len(missing) > 0 {
		cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		fresh := s.links.Check(cctx, missing)
		cancel()
		_ = s.st.SaveLinkHealth(ctx, fresh)
		for k, v := range fresh {
			health[k] = v
		}
	}
	return health
}

// enrich computes performance, engagement, cadence and language.
func enrich(c *model.Creator, videos []model.Video) {
	var longViews, shortViews []int64
	for _, v := range videos {
		if v.IsShort {
			shortViews = append(shortViews, v.Views)
		} else {
			longViews = append(longViews, v.Views)
		}
	}
	medLong, medShort := median(longViews), median(shortViews)
	all := append(append([]int64{}, longViews...), shortViews...)
	c.MedianViews = median(all)
	texts := make([]string, 0, len(videos)+1)
	texts = append(texts, c.Title+" "+c.Description)
	var newest, oldest time.Time
	for i := range videos {
		v := &videos[i]
		med := medLong
		if v.IsShort {
			med = medShort
		}
		if med > 0 {
			v.Performance = math.Round(float64(v.Views)/float64(med)*100) / 100
		}
		if v.Views > 0 {
			v.EngagementRate = float64(v.Likes+v.Comments) / float64(v.Views)
		}
		texts = append(texts, v.Title, firstN(v.Description, 400))
		if v.PublishedAt.After(newest) {
			newest = v.PublishedAt
		}
		if oldest.IsZero() || v.PublishedAt.Before(oldest) {
			oldest = v.PublishedAt
		}
	}
	if !newest.IsZero() {
		n := newest
		c.LastUploadAt = &n
		weeks := newest.Sub(oldest).Hours() / (24 * 7)
		if weeks < 1 {
			weeks = 1
		}
		if len(videos) > 1 {
			c.UploadsPerWeek = math.Round(float64(len(videos))/weeks*10) / 10
		}
	}
	joined := strings.Join(texts, "\n")
	c.GreekRatio = scoring.GreekRatio(joined)
	c.Language = scoring.DetectLanguage(texts...)
}

func firstN(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func median(xs []int64) int64 {
	if len(xs) == 0 {
		return 0
	}
	cp := append([]int64(nil), xs...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	m := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[m]
	}
	return (cp[m-1] + cp[m]) / 2
}

func (s *Service) score(c *model.Creator, videos []model.Video, health map[string]model.LinkHealth, w scoring.Weights) {
	sctx := scoring.NewContext(c, videos, health, w)
	now := time.Now().UTC()
	for i := range videos {
		sc := scoring.ScoreVideo(&videos[i], sctx)
		videos[i].Scores = &sc
		videos[i].AnalyzedAt = &now
	}
	c.Scores = scoring.ScoreChannel(c, videos, sctx)
	c.Opportunity = scoring.Opportunity(c)
}

func snapshotOf(c *model.Creator) model.Snapshot {
	return model.Snapshot{
		CreatorID: c.ID, At: time.Now().UTC(), Subscribers: c.Subscribers, TotalViews: c.TotalViews,
		VideoCount: c.VideoCount, Overall: c.Scores.Overall, Title: c.Scores.Title,
		Description: c.Scores.Description, Tags: c.Scores.Tags, Thumbnail: c.Scores.Thumbnail,
		Links: c.Scores.Links, Channel: c.Scores.Channel,
	}
}

// Rescore re-scores stored videos without fetching (after settings, socials or
// weight changes).
func (s *Service) Rescore(ctx context.Context, id int64) (*model.Creator, error) {
	c, err := s.st.GetCreator(ctx, id)
	if err != nil {
		return nil, err
	}
	videos, err := s.st.ListVideos(ctx, store.VideoFilter{CreatorID: id})
	if err != nil {
		return nil, err
	}
	videos = lastAuditSet(c, videos)
	health := s.linkHealth(ctx, c, videos, false)
	enrich(c, videos)
	repairSocials(c, videos)
	content := c.Scores.Content
	s.score(c, videos, health, s.cfg.Get().Weights)
	c.Scores.Content = content
	if err := s.st.SaveVideos(ctx, videos); err != nil {
		return nil, err
	}
	if err := s.st.SaveCreator(ctx, c); err != nil {
		return nil, err
	}
	s.InvalidateContext(id)
	s.hub.Publish(jobs.Event{Type: "creator", Data: map[string]any{"id": c.ID}})
	return c, nil
}

// lastAuditSet keeps the stored videos that the last audit read: the same kind
// (long-form, Shorts or both) and at most the same number, newest first.
// Older uploads from earlier, larger or different audits stay in the store but
// do not change the channel score.
func lastAuditSet(c *model.Creator, videos []model.Video) []model.Video {
	if c.Scores.Content == "" {
		return videos // audited before the content choice existed
	}
	out := make([]model.Video, 0, len(videos))
	for _, v := range videos {
		switch c.Scores.Content {
		case model.ContentVideos:
			if v.IsShort {
				continue
			}
		case model.ContentShorts:
			if !v.IsShort {
				continue
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt.After(out[j].PublishedAt) })
	if n := c.Scores.VideosAnalyzed; n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}

// RefreshVideo re-reads one video from YouTube, re-analyzes and re-scores it.
func (s *Service) RefreshVideo(ctx context.Context, videoID string) (*model.Video, error) {
	old, err := s.st.GetVideo(ctx, videoID)
	if err != nil {
		return nil, err
	}
	v, err := s.YouTube().GetVideo(ctx, videoID)
	if err != nil {
		return nil, err
	}
	v.CreatorID, v.ChannelID = old.CreatorID, old.ChannelID
	v.FetchedAt = time.Now().UTC()
	if s.thumbs != nil {
		_, _ = s.thumbs.Revalidate(ctx, v.ID)
		if m, err := s.thumbs.AnalyzeVideo(ctx, v.ID, v.ThumbnailURL); err == nil && m != nil {
			v.Thumb = m
		}
	}
	if v.Thumb == nil {
		v.Thumb = old.Thumb
	}
	if err := s.st.SaveVideo(ctx, v); err != nil {
		return nil, err
	}
	if _, err := s.Rescore(ctx, v.CreatorID); err != nil {
		return nil, err
	}
	return s.scoredVideo(ctx, v.CreatorID, videoID)
}

// ApplyPublished updates the stored video right after a publish, without
// waiting for YouTube: the new title, description and tags, and the
// thumbnail image that was uploaded (YouTube's image servers keep the old
// picture for a while). Then it scores the video again. Nil fields stay.
func (s *Service) ApplyPublished(ctx context.Context, videoID string, title, description *string, tags []string, thumb []byte) (*model.Video, error) {
	v, err := s.st.GetVideo(ctx, videoID)
	if err != nil {
		return nil, err
	}
	if title != nil {
		v.Title = *title
	}
	if description != nil {
		v.Description = *description
	}
	if tags != nil {
		v.Tags, v.TagsKnown = append([]string(nil), tags...), true
	}
	if len(thumb) > 0 && s.thumbs != nil {
		_ = s.thumbs.Replace(v.ID, thumb)
		if m, err := s.thumbs.AnalyzeBytes(thumb, analysis.VariantMaxRes); err == nil && m != nil {
			if v.Thumb != nil {
				m.URL = v.Thumb.URL
			}
			m.CustomLikely, m.CustomKnown = true, true // an uploaded image is never an auto frame
			v.Thumb = m
		}
		v.ThumbReview = nil // the AI review described the old picture
	}
	if err := s.st.SaveVideo(ctx, v); err != nil {
		return nil, err
	}
	s.InvalidateContext(v.CreatorID)
	if _, err := s.Rescore(ctx, v.CreatorID); err != nil {
		return nil, err
	}
	return s.scoredVideo(ctx, v.CreatorID, videoID)
}

// FreshThumb makes sure that the stored thumbnail is the one on YouTube now
// (for example after a change in YouTube Studio): it downloads the picture
// again and, when it changed, measures it and scores the video again.
func (s *Service) FreshThumb(ctx context.Context, videoID string) (*model.Video, bool, error) {
	v, err := s.st.GetVideo(ctx, videoID)
	if err != nil {
		return nil, false, err
	}
	if s.thumbs == nil {
		return v, false, nil
	}
	changed, err := s.thumbs.Revalidate(ctx, videoID)
	if err != nil || !changed {
		return v, false, nil // offline or unchanged: keep what we have
	}
	if m, err := s.thumbs.AnalyzeVideo(ctx, v.ID, v.ThumbnailURL); err == nil && m != nil {
		v.Thumb = m
	}
	if err := s.st.SaveVideo(ctx, v); err != nil {
		return nil, false, err
	}
	s.InvalidateContext(v.CreatorID)
	if _, err := s.Rescore(ctx, v.CreatorID); err != nil {
		return nil, false, err
	}
	fresh, err := s.scoredVideo(ctx, v.CreatorID, videoID)
	return fresh, true, err
}

// scoredVideo returns the stored video and scores it on its own when the
// last audit set does not include it (an imported unlisted or new video).
func (s *Service) scoredVideo(ctx context.Context, creatorID int64, videoID string) (*model.Video, error) {
	stored, err := s.st.GetVideo(ctx, videoID)
	if err != nil {
		return nil, err
	}
	if stored.Scores == nil || stored.Scores.Overall == 0 {
		if sc, err := s.Preview(ctx, Draft{CreatorID: creatorID, VideoID: videoID}); err == nil {
			stored.Scores = &sc
			if err := s.st.SaveVideo(ctx, stored); err != nil {
				return nil, err
			}
		}
	}
	return stored, nil
}

// ImportVideo adds one video that an audit cannot see (an unlisted video
// read by its link, or a private one read with the owner's sign-in) to its
// creator, analyzes its thumbnail and scores it. The creator is created
// (tracked) when the channel is not in the studio yet.
func (s *Service) ImportVideo(ctx context.Context, v *model.Video) (*model.Video, error) {
	if v == nil || v.ID == "" || v.ChannelID == "" {
		return nil, errors.New("the video has no id or channel")
	}
	c, err := s.st.GetCreatorByChannel(ctx, v.ChannelID)
	if err != nil {
		c, _, err = s.Resolve(ctx, v.ChannelID, AddOptions{Tracked: true, Source: "import", Status: model.StatusClient})
		if err != nil {
			return nil, fmt.Errorf("add the channel: %w", err)
		}
	}
	v.CreatorID, v.ChannelID = c.ID, c.ChannelID
	if v.FetchedAt.IsZero() {
		v.FetchedAt = time.Now().UTC()
	}
	old, _ := s.st.GetVideo(ctx, v.ID)
	if s.thumbs != nil && v.ThumbnailURL != "" {
		_, _ = s.thumbs.Revalidate(ctx, v.ID)
		if m, err := s.thumbs.AnalyzeVideo(ctx, v.ID, v.ThumbnailURL); err == nil && m != nil {
			v.Thumb = m
		}
	}
	if old != nil {
		if v.Thumb == nil {
			v.Thumb = old.Thumb
		}
		if v.ThumbReview == nil {
			v.ThumbReview = old.ThumbReview
		}
	}
	if err := s.st.SaveVideo(ctx, v); err != nil {
		return nil, err
	}
	s.InvalidateContext(c.ID)
	if _, err := s.Rescore(ctx, c.ID); err != nil {
		return nil, err
	}
	stored, err := s.st.GetVideo(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	// Rescore covers the set of the last audit; a new upload outside it is
	// scored on its own with the channel context.
	if stored.Scores == nil || stored.Scores.Overall == 0 {
		if sc, err := s.Preview(ctx, Draft{CreatorID: c.ID, VideoID: v.ID}); err == nil {
			stored.Scores = &sc
			if err := s.st.SaveVideo(ctx, stored); err != nil {
				return nil, err
			}
		}
	}
	return stored, nil
}

// InvalidateContext drops the cached scoring context (0 = all).
func (s *Service) InvalidateContext(creatorID int64) {
	s.ctxMu.Lock()
	defer s.ctxMu.Unlock()
	if creatorID == 0 {
		s.ctxCache = map[int64]cachedCtx{}
		return
	}
	delete(s.ctxCache, creatorID)
}

func (s *Service) context(ctx context.Context, creatorID int64) (*model.Creator, []model.Video, map[string]model.LinkHealth, error) {
	s.ctxMu.Lock()
	if cc, ok := s.ctxCache[creatorID]; ok && time.Since(cc.at) < 2*time.Minute {
		s.ctxMu.Unlock()
		return cc.creator, cc.videos, cc.health, nil
	}
	s.ctxMu.Unlock()
	c, err := s.st.GetCreator(ctx, creatorID)
	if err != nil {
		return nil, nil, nil, err
	}
	videos, err := s.st.ListVideos(ctx, store.VideoFilter{CreatorID: creatorID})
	if err != nil {
		return nil, nil, nil, err
	}
	health, _ := s.st.LinkHealth(ctx, collectURLs(c, videos), time.Now().Add(-7*24*time.Hour))
	s.ctxMu.Lock()
	s.ctxCache[creatorID] = cachedCtx{at: time.Now(), creator: c, videos: videos, health: health}
	s.ctxMu.Unlock()
	return c, videos, health, nil
}

// Draft is an edited version of a video for live scoring.
type Draft struct {
	CreatorID   int64               `json:"creatorId"`
	VideoID     string              `json:"videoId"`
	Title       *string             `json:"title"`
	Description *string             `json:"description"`
	Tags        []string            `json:"tags"`
	Thumb       *model.ThumbMetrics `json:"thumb"`
}

// Preview scores a draft with the channel context (fast, cached).
func (s *Service) Preview(ctx context.Context, d Draft) (model.VideoScores, error) {
	var c *model.Creator
	var videos []model.Video
	var health map[string]model.LinkHealth
	if d.CreatorID != 0 {
		var err error
		c, videos, health, err = s.context(ctx, d.CreatorID)
		if err != nil {
			return model.VideoScores{}, err
		}
	}
	var v model.Video
	if d.VideoID != "" {
		found := false
		for i := range videos {
			if videos[i].ID == d.VideoID {
				v = videos[i]
				found = true
				break
			}
		}
		if !found {
			if sv, err := s.st.GetVideo(ctx, d.VideoID); err == nil {
				v = *sv
			}
		}
	}
	if v.ID == "" {
		v.ID = "draft"
		v.TagsKnown = true
	}
	if d.Title != nil {
		v.Title = *d.Title
	}
	if d.Description != nil {
		v.Description = *d.Description
	}
	if d.Tags != nil {
		v.Tags = d.Tags
		v.TagsKnown = true
	}
	if d.Thumb != nil {
		v.Thumb = d.Thumb
	}
	if health == nil {
		health = map[string]model.LinkHealth{}
	}
	sctx := scoring.NewContext(c, videos, health, s.cfg.Get().Weights)
	return scoring.ScoreVideo(&v, sctx), nil
}

// LinkFix is the proposed social-link correction of one video.
type LinkFix struct {
	VideoID     string                `json:"videoId"`
	Title       string                `json:"title"`
	Thumbnail   string                `json:"thumbnailUrl"`
	Changed     bool                  `json:"changed"`
	Replaced    []socials.Replacement `json:"replaced"`
	Added       []string              `json:"added"`
	Broken      []string              `json:"broken"`
	Before      string                `json:"before"`
	After       string                `json:"after"`
	ScoreBefore float64               `json:"scoreBefore"`
	ScoreAfter  float64               `json:"scoreAfter"`
}

// FixLinks proposes corrected descriptions for every video of a creator.
func (s *Service) FixLinks(ctx context.Context, creatorID int64, lang string) ([]LinkFix, error) {
	c, videos, health, err := s.context(ctx, creatorID)
	if err != nil {
		return nil, err
	}
	if lang == "" || lang == "auto" {
		lang = "el"
		if c.Language == "en" {
			lang = "en"
		}
	}
	sctx := scoring.NewContext(c, videos, health, s.cfg.Get().Weights)
	out := make([]LinkFix, 0, len(videos))
	for _, v := range videos {
		res := socials.Fix(v.Description, c.Socials, health, lang)
		before := scoring.ScoreLinks(&v, sctx).Score
		after := before
		if res.Changed {
			nv := v
			nv.Description = res.Description
			after = scoring.ScoreLinks(&nv, sctx).Score
		}
		out = append(out, LinkFix{VideoID: v.ID, Title: v.Title, Thumbnail: v.ThumbnailURL, Changed: res.Changed,
			Replaced: res.Replaced, Added: res.Added, Broken: res.Broken, Before: v.Description, After: res.Description,
			ScoreBefore: before, ScoreAfter: after})
	}
	return out, nil
}

// LinkReport summarizes the social links of a creator.
type LinkReport struct {
	Official  []model.SocialLink          `json:"official"`  // About links
	Canonical model.SocialProfile         `json:"canonical"` // what we want in descriptions
	Platforms []PlatformUsage             `json:"platforms"` // per platform usage over videos
	Health    map[string]model.LinkHealth `json:"health"`
	Videos    []VideoLinks                `json:"videos"`
	Emails    []string                    `json:"emails"`
	Score     float64                     `json:"score"`
}

// PlatformUsage is how a platform appears across videos.
type PlatformUsage struct {
	Platform  string   `json:"platform"`
	Canonical string   `json:"canonical"`
	Videos    int      `json:"videos"`  // videos linking this platform
	Correct   int      `json:"correct"` // videos linking the canonical account
	Wrong     int      `json:"wrong"`   // videos linking another account
	Broken    int      `json:"broken"`  // videos with a broken link of this platform
	URLs      []string `json:"urls"`    // distinct URLs used
}

// VideoLinks is the link matrix row of a video.
type VideoLinks struct {
	VideoID     string             `json:"videoId"`
	Title       string             `json:"title"`
	PublishedAt time.Time          `json:"publishedAt"`
	Links       []model.SocialLink `json:"links"`
	Missing     []string           `json:"missing"` // canonical platforms not linked
	Wrong       []string           `json:"wrong"`   // platforms linked to a wrong account
	Broken      []string           `json:"broken"`  // URLs that are broken
	Score       float64            `json:"score"`
}

// Links builds the link report of a creator.
func (s *Service) Links(ctx context.Context, creatorID int64) (*LinkReport, error) {
	c, videos, health, err := s.context(ctx, creatorID)
	if err != nil {
		return nil, err
	}
	rep := &LinkReport{Official: c.Links, Canonical: c.Socials, Health: health, Emails: c.Emails, Score: c.Scores.Links}
	usage := map[string]*PlatformUsage{}
	get := func(p string) *PlatformUsage {
		u, ok := usage[p]
		if !ok {
			u = &PlatformUsage{Platform: p, Canonical: c.Socials[p], URLs: []string{}}
			usage[p] = u
		}
		return u
	}
	for p := range c.Socials {
		get(p)
	}
	for _, v := range videos {
		links := socials.Extract(v.Description)
		row := VideoLinks{VideoID: v.ID, Title: v.Title, PublishedAt: v.PublishedAt, Links: links,
			Missing: []string{}, Wrong: []string{}, Broken: []string{}}
		if v.Scores != nil {
			row.Score = v.Scores.Links.Score
		}
		// Counts are per video: a video with two wrong Instagram links counts once.
		seenPlat := map[string]bool{}
		correctPlat := map[string]bool{}
		wrongPlat := map[string]bool{}
		brokenPlat := map[string]bool{}
		for _, l := range links {
			if l.Platform == model.PlatYouTube || l.Platform == model.PlatEmail {
				continue
			}
			u := get(l.Platform)
			if !contains(u.URLs, l.URL) && len(u.URLs) < 12 {
				u.URLs = append(u.URLs, l.URL)
			}
			seenPlat[l.Platform] = true
			if can, ok := c.Socials[l.Platform]; ok && can != "" {
				if socials.SameTarget(can, l.URL) {
					correctPlat[l.Platform] = true
				} else {
					wrongPlat[l.Platform] = true
				}
			}
			if h, ok := health[l.URL]; ok && !h.OK {
				brokenPlat[l.Platform] = true
				row.Broken = append(row.Broken, l.URL)
			}
		}
		for p := range seenPlat {
			u := get(p)
			u.Videos++
			if correctPlat[p] {
				u.Correct++
			} else if wrongPlat[p] {
				u.Wrong++
				row.Wrong = append(row.Wrong, p)
			}
			if brokenPlat[p] {
				u.Broken++
			}
		}
		sort.Strings(row.Wrong)
		for p := range c.Socials {
			if !seenPlat[p] {
				row.Missing = append(row.Missing, p)
			}
		}
		sort.Strings(row.Missing)
		rep.Videos = append(rep.Videos, row)
	}
	for _, u := range usage {
		rep.Platforms = append(rep.Platforms, *u)
	}
	sort.Slice(rep.Platforms, func(i, j int) bool {
		if rep.Platforms[i].Videos != rep.Platforms[j].Videos {
			return rep.Platforms[i].Videos > rep.Platforms[j].Videos
		}
		return rep.Platforms[i].Platform < rep.Platforms[j].Platform
	})
	if rep.Videos == nil {
		rep.Videos = []VideoLinks{}
	}
	if rep.Platforms == nil {
		rep.Platforms = []PlatformUsage{}
	}
	return rep, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// TagRankTags is how many tags of a video get a daily search rank check:
// the first tags are the main keywords.
const TagRankTags = 5

// CheckTagRanks searches YouTube for the first tags of a video and stores
// the position of the video in each search (0 = not in the first 50).
func (s *Service) CheckTagRanks(ctx context.Context, v *model.Video) ([]model.TagRank, error) {
	day := time.Now().UTC().Format("2006-01-02")
	var out []model.TagRank
	var firstErr error
	for i, tag := range v.Tags {
		if i >= TagRankTags {
			break
		}
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		rank, err := s.YouTube().SearchRank(ctx, tag, v.ID, 50)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if ctx.Err() != nil {
				break
			}
			continue
		}
		out = append(out, model.TagRank{VideoID: v.ID, Tag: tag, Day: day, Rank: rank})
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return out, s.st.SaveTagRanks(ctx, out)
}
