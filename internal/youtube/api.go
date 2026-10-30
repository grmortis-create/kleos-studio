package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

// apiBase is the Data API v3 root (overridable in tests).
var apiBase = "https://www.googleapis.com/youtube/v3"

// Quota costs of the Data API v3 methods we use.
var quotaCost = map[string]int{
	"channels.list":      1,
	"videos.list":        1,
	"playlistItems.list": 1,
	"search.list":        100,
	"videos.update":      50,
	"thumbnails.set":     50,
}

// videoParts are the parts requested for every video.
const videoParts = "snippet,statistics,contentDetails,status,liveStreamingDetails"

// apiGet calls GET {apiBase}/{resource} with the API key, counts quota units
// and decodes the JSON body into out.
func (c *Client) apiGet(ctx context.Context, method, resource string, q url.Values, out any) error {
	if c.cfg.APIKey == "" {
		return ErrNoAPIKey
	}
	q.Set("key", c.cfg.APIKey)
	h := http.Header{}
	h.Set("Accept", "application/json")
	h.Set("User-Agent", "KleosStudio/1.0 (+youtube data api)")
	res, err := c.send(ctx, http.MethodGet, apiBase+"/"+resource+"?"+q.Encode(), nil, h, sendOpts{retries: 2})
	if err != nil {
		c.noteError(err)
		return fmt.Errorf("youtube %s: %w", method, err)
	}
	if res.status >= 400 {
		e := parseAPIError(method, res.status, res.body)
		if !errors.Is(e, ErrQuotaExceeded) {
			c.countAPI(method, quotaCost[method])
		}
		c.noteError(e)
		return e
	}
	c.countAPI(method, quotaCost[method])
	if err := json.Unmarshal(res.body, out); err != nil {
		return fmt.Errorf("youtube %s: decode: %w", method, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// API shapes (https://developers.google.com/youtube/v3/docs)
// ---------------------------------------------------------------------------

type apiThumb struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type apiThumbs map[string]apiThumb

func (t apiThumbs) best() string {
	for _, k := range []string{"maxres", "standard", "high", "medium", "default"} {
		if th, ok := t[k]; ok && th.URL != "" {
			return th.URL
		}
	}
	return ""
}

type apiChannel struct {
	ID      string `json:"id"`
	Snippet struct {
		Title           string    `json:"title"`
		Description     string    `json:"description"`
		CustomURL       string    `json:"customUrl"`
		PublishedAt     string    `json:"publishedAt"`
		Thumbnails      apiThumbs `json:"thumbnails"`
		Country         string    `json:"country"`
		DefaultLanguage string    `json:"defaultLanguage"`
	} `json:"snippet"`
	Statistics struct {
		ViewCount             string `json:"viewCount"`
		SubscriberCount       string `json:"subscriberCount"`
		HiddenSubscriberCount bool   `json:"hiddenSubscriberCount"`
		VideoCount            string `json:"videoCount"`
	} `json:"statistics"`
	BrandingSettings struct {
		Channel struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			Keywords    string `json:"keywords"`
			Country     string `json:"country"`
		} `json:"channel"`
		Image struct {
			BannerExternalURL string `json:"bannerExternalUrl"`
		} `json:"image"`
	} `json:"brandingSettings"`
	ContentDetails struct {
		RelatedPlaylists struct {
			Uploads string `json:"uploads"`
		} `json:"relatedPlaylists"`
	} `json:"contentDetails"`
}

type apiChannelList struct {
	Items         []apiChannel `json:"items"`
	NextPageToken string       `json:"nextPageToken"`
}

type apiVideo struct {
	ID      string `json:"id"`
	Snippet struct {
		PublishedAt          string    `json:"publishedAt"`
		ChannelID            string    `json:"channelId"`
		Title                string    `json:"title"`
		Description          string    `json:"description"`
		Thumbnails           apiThumbs `json:"thumbnails"`
		ChannelTitle         string    `json:"channelTitle"`
		Tags                 []string  `json:"tags"`
		CategoryID           string    `json:"categoryId"`
		LiveBroadcastContent string    `json:"liveBroadcastContent"`
		DefaultLanguage      string    `json:"defaultLanguage"`
		DefaultAudioLanguage string    `json:"defaultAudioLanguage"`
	} `json:"snippet"`
	ContentDetails struct {
		Duration   string `json:"duration"`
		Dimension  string `json:"dimension"`
		Definition string `json:"definition"`
		Caption    string `json:"caption"`
	} `json:"contentDetails"`
	Status struct {
		UploadStatus  string `json:"uploadStatus"`
		PrivacyStatus string `json:"privacyStatus"`
		PublishAt     string `json:"publishAt"`
		MadeForKids   bool   `json:"madeForKids"`
	} `json:"status"`
	Statistics struct {
		ViewCount    string `json:"viewCount"`
		LikeCount    string `json:"likeCount"`
		CommentCount string `json:"commentCount"`
	} `json:"statistics"`
	LiveStreamingDetails *struct {
		ActualStartTime    string `json:"actualStartTime"`
		ActualEndTime      string `json:"actualEndTime"`
		ScheduledStartTime string `json:"scheduledStartTime"`
		ConcurrentViewers  string `json:"concurrentViewers"`
	} `json:"liveStreamingDetails"`
}

type apiVideoList struct {
	Items         []apiVideo `json:"items"`
	NextPageToken string     `json:"nextPageToken"`
}

type apiPlaylistItems struct {
	Items []struct {
		ContentDetails struct {
			VideoID          string `json:"videoId"`
			VideoPublishedAt string `json:"videoPublishedAt"`
		} `json:"contentDetails"`
	} `json:"items"`
	NextPageToken string `json:"nextPageToken"`
}

type apiSearchList struct {
	Items []struct {
		ID struct {
			Kind      string `json:"kind"`
			ChannelID string `json:"channelId"`
			VideoID   string `json:"videoId"`
		} `json:"id"`
		Snippet struct {
			ChannelID   string    `json:"channelId"`
			Title       string    `json:"title"`
			Description string    `json:"description"`
			Thumbnails  apiThumbs `json:"thumbnails"`
		} `json:"snippet"`
	} `json:"items"`
	NextPageToken string `json:"nextPageToken"`
}

// ---------------------------------------------------------------------------
// resolve / channel
// ---------------------------------------------------------------------------

func (c *Client) apiResolve(ctx context.Context, ref channelRef) (string, error) {
	switch ref.kind {
	case refID:
		return ref.value, nil
	case refHandle, refUser:
		q := url.Values{"part": {"id"}}
		if ref.kind == refHandle {
			q.Set("forHandle", "@"+ref.value)
		} else {
			q.Set("forUsername", ref.value)
		}
		var out apiChannelList
		if err := c.apiGet(ctx, "channels.list", "channels", q, &out); err != nil {
			return "", err
		}
		if len(out.Items) > 0 && IsChannelID(out.Items[0].ID) {
			return out.Items[0].ID, nil
		}
		// legacy usernames / unusual handles: the public resolver knows more
		return c.klResolve(ctx, ref)
	case refVideo:
		var out apiVideoList
		if err := c.apiGet(ctx, "videos.list", "videos", url.Values{"part": {"snippet"}, "id": {ref.value}}, &out); err != nil {
			return "", err
		}
		if len(out.Items) == 0 {
			return "", fmt.Errorf("%w: video %s", ErrNotFound, ref.value)
		}
		return out.Items[0].Snippet.ChannelID, nil
	case refAmbiguous:
		if id, err := c.apiResolve(ctx, channelRef{refHandle, ref.value}); err == nil {
			return id, nil
		} else if fallbackable(err) {
			return "", err
		}
		return c.apiResolve(ctx, channelRef{refVideo, ref.value})
	default: // /c/ custom URLs have no API lookup (search.list would cost 100 units)
		return c.klResolve(ctx, ref)
	}
}

func (c *Client) apiChannel(ctx context.Context, id string) (*model.Creator, error) {
	var (
		out      apiChannelList
		apiErr   error
		about    *aboutInfo
		aboutErr error
		wg       sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		apiErr = c.apiGet(ctx, "channels.list", "channels", url.Values{
			"part": {"snippet,statistics,brandingSettings,contentDetails"}, "id": {id},
		}, &out)
	}()
	go func() {
		defer wg.Done()
		// The Data API does not expose the About links: scrape them keyless.
		about, aboutErr = c.klLinks(ctx, id)
	}()
	wg.Wait()
	if apiErr != nil {
		return nil, apiErr
	}
	if len(out.Items) == 0 {
		return nil, fmt.Errorf("%w: channel %s", ErrNotFound, id)
	}
	if aboutErr != nil {
		c.noteError(aboutErr)
	}
	return creatorFromAPI(out.Items[0], about), nil
}

func creatorFromAPI(ch apiChannel, about *aboutInfo) *model.Creator {
	cr := &model.Creator{
		ChannelID:   ch.ID,
		Title:       ch.Snippet.Title,
		Description: ch.Snippet.Description,
		Country:     strings.ToUpper(ch.Snippet.Country),
		AvatarURL:   ch.Snippet.Thumbnails.best(),
		BannerURL:   ch.BrandingSettings.Image.BannerExternalURL,
		TotalViews:  num(ch.Statistics.ViewCount),
		VideoCount:  num(ch.Statistics.VideoCount),
		Keywords:    SplitKeywords(ch.BrandingSettings.Channel.Keywords),
		Links:       []model.SocialLink{},
	}
	if !ch.Statistics.HiddenSubscriberCount {
		cr.Subscribers = num(ch.Statistics.SubscriberCount)
	}
	if cr.Country == "" {
		cr.Country = strings.ToUpper(ch.BrandingSettings.Channel.Country)
	}
	if cr.Description == "" {
		cr.Description = ch.BrandingSettings.Channel.Description
	}
	if ch.Snippet.CustomURL != "" {
		cr.Handle = normalizeHandle(ch.Snippet.CustomURL)
	}
	if t, ok := parseYTTime(ch.Snippet.PublishedAt); ok {
		cr.JoinedAt = &t
	}
	if about != nil {
		// the About panel keeps the handle's original capitalization
		if about.Handle != "" && strings.EqualFold(about.Handle, cr.Handle) || cr.Handle == "" {
			cr.Handle = about.Handle
		}
		cr.Links = append(cr.Links, about.Links...)
		if cr.Country == "" {
			cr.Country = about.Country
		}
	}
	cr.Emails = channelEmails(cr.Description, cr.Links)
	return cr
}

// ---------------------------------------------------------------------------
// videos
// ---------------------------------------------------------------------------

func videoFromAPI(av apiVideo) model.Video {
	v := model.Video{
		ID:              av.ID,
		ChannelID:       av.Snippet.ChannelID,
		Title:           av.Snippet.Title,
		Description:     av.Snippet.Description,
		Tags:            append([]string{}, av.Snippet.Tags...),
		TagsKnown:       true,
		DurationSec:     ParseISODuration(av.ContentDetails.Duration),
		Views:           num(av.Statistics.ViewCount),
		Likes:           num(av.Statistics.LikeCount),
		Comments:        num(av.Statistics.CommentCount),
		ThumbnailURL:    av.Snippet.Thumbnails.best(),
		CategoryID:      av.Snippet.CategoryID,
		DefaultLanguage: av.Snippet.DefaultLanguage,
		AudioLanguage:   av.Snippet.DefaultAudioLanguage,
		HasCaptions:     av.ContentDetails.Caption == "true",
		MadeForKids:     av.Status.MadeForKids,
		Privacy:         av.Status.PrivacyStatus,
		FetchedAt:       time.Now().UTC(),
	}
	if t, ok := parseYTTime(av.Status.PublishAt); ok {
		v.PublishAt = &t
	}
	if t, ok := parseYTTime(av.Snippet.PublishedAt); ok {
		v.PublishedAt = t
	}
	lbc := av.Snippet.LiveBroadcastContent
	v.IsLive = (lbc != "" && lbc != "none") || av.LiveStreamingDetails != nil
	if v.ThumbnailURL == "" {
		v.ThumbnailURL = "https://i.ytimg.com/vi/" + av.ID + "/hqdefault.jpg"
	}
	return v
}

// apiVideos fetches full metadata for ids (batches of 50), preserving order.
func (c *Client) apiVideos(ctx context.Context, ids []string) ([]apiVideo, error) {
	byID := map[string]apiVideo{}
	for start := 0; start < len(ids); start += 50 {
		end := min(start+50, len(ids))
		var out apiVideoList
		if err := c.apiGet(ctx, "videos.list", "videos", url.Values{
			"part": {videoParts}, "id": {strings.Join(ids[start:end], ",")},
		}, &out); err != nil {
			return nil, err
		}
		for _, v := range out.Items {
			byID[v.ID] = v
		}
	}
	res := make([]apiVideo, 0, len(ids))
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			res = append(res, v)
		}
	}
	return res, nil
}

// refineAPIVideos fixes IsShort (duration <= 180 s + /shorts/ check) and
// IsLive (premieres have liveStreamingDetails too; the keyless player tells
// streams from premieres) without spending quota.
func (c *Client) refineAPIVideos(ctx context.Context, raw []apiVideo, vids []model.Video, shortsKnownFalse bool) {
	_ = forEach(ctx, len(vids), videoConcurrency, func(i int) {
		v := &vids[i]
		if !shortsKnownFalse && v.DurationSec > 0 && v.DurationSec <= 180 && !v.IsLive {
			if short, err := c.isShort(ctx, v.ID); err == nil {
				v.IsShort = short
			}
		}
		lsd := raw[i].LiveStreamingDetails
		if lsd != nil && raw[i].Snippet.LiveBroadcastContent == "none" {
			if p, err := c.klPlayer(ctx, v.ID); err == nil {
				v.IsLive = p.IsLiveContent
			}
		}
	})
}

func (c *Client) apiListVideos(ctx context.Context, channelID string, opts ListOptions) ([]model.Video, error) {
	max := opts.Max
	uploads := "UU" + channelID[2:]
	playlist := uploads
	longOnly := false
	shortsList := false
	if opts.ShortsOnly {
		opts.IncludeShorts = true
		// UUSH = the channel's Shorts only.
		playlist, shortsList = "UUSH"+channelID[2:], true
	} else if !opts.IncludeShorts && !opts.IncludeLive {
		// UULF = long-form uploads only (no Shorts, no streams): saves filtering.
		playlist, longOnly = "UULF"+channelID[2:], true
	}
	var out []model.Video
	pageToken := ""
	maxPages := min(4+max/50*3, 40)
	for pages := 0; len(out) < max && pages < maxPages; pages++ {
		var pl apiPlaylistItems
		q := url.Values{"part": {"contentDetails"}, "playlistId": {playlist}, "maxResults": {"50"}}
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		err := c.apiGet(ctx, "playlistItems.list", "playlistItems", q, &pl)
		if err != nil {
			if (longOnly || shortsList) && errors.Is(err, ErrNotFound) && pages == 0 {
				playlist, longOnly, shortsList, pageToken = uploads, false, false, ""
				pages = -1
				continue
			}
			if errors.Is(err, ErrNotFound) && pages == 0 {
				return nil, fmt.Errorf("%w: uploads of channel %s", ErrNotFound, channelID)
			}
			if len(out) > 0 && !fallbackable(err) {
				break
			}
			return nil, err
		}
		ids := make([]string, 0, len(pl.Items))
		for _, it := range pl.Items {
			if IsVideoID(it.ContentDetails.VideoID) {
				ids = append(ids, it.ContentDetails.VideoID)
			}
		}
		raw, err := c.apiVideos(ctx, ids)
		if err != nil {
			return nil, err
		}
		vids := make([]model.Video, len(raw))
		for i, av := range raw {
			vids[i] = videoFromAPI(av)
		}
		if shortsList {
			for i := range vids {
				vids[i].IsShort = true
			}
		} else {
			c.refineAPIVideos(ctx, raw, vids, longOnly)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for i, v := range vids {
			if raw[i].Status.PrivacyStatus == "private" {
				continue
			}
			if !opts.IncludeLive && (v.IsLive || raw[i].Snippet.LiveBroadcastContent == "upcoming") {
				continue
			}
			if !opts.IncludeShorts && v.IsShort {
				continue
			}
			if opts.ShortsOnly && !v.IsShort {
				continue
			}
			out = append(out, v)
			if len(out) >= max {
				break
			}
		}
		if opts.Progress != nil {
			opts.Progress(min(len(out), max), max)
		}
		pageToken = pl.NextPageToken
		if pageToken == "" {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt.After(out[j].PublishedAt) })
	if opts.Progress != nil {
		opts.Progress(len(out), len(out))
	}
	return out, nil
}

func (c *Client) apiGetVideo(ctx context.Context, id string) (*model.Video, error) {
	raw, err := c.apiVideos(ctx, []string{id})
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: video %s", ErrNotFound, id)
	}
	vids := []model.Video{videoFromAPI(raw[0])}
	c.refineAPIVideos(ctx, raw, vids, false)
	return &vids[0], nil
}

// ---------------------------------------------------------------------------
// search / trending
// ---------------------------------------------------------------------------

// apiChannelsByID loads snippet + statistics for channel ids (batches of 50).
func (c *Client) apiChannelsByID(ctx context.Context, ids []string) (map[string]apiChannel, error) {
	res := map[string]apiChannel{}
	for start := 0; start < len(ids); start += 50 {
		end := min(start+50, len(ids))
		var out apiChannelList
		if err := c.apiGet(ctx, "channels.list", "channels", url.Values{
			"part": {"snippet,statistics"}, "id": {strings.Join(ids[start:end], ",")},
		}, &out); err != nil {
			return nil, err
		}
		for _, ch := range out.Items {
			res[ch.ID] = ch
		}
	}
	return res, nil
}

func hitFromAPI(ch apiChannel, source, query string) ChannelHit {
	h := ChannelHit{
		ChannelID:   ch.ID,
		Title:       ch.Snippet.Title,
		AvatarURL:   ch.Snippet.Thumbnails.best(),
		Description: ch.Snippet.Description,
		VideoCount:  num(ch.Statistics.VideoCount),
		Source:      source,
		Query:       query,
		Country:     strings.ToUpper(ch.Snippet.Country),
	}
	if !ch.Statistics.HiddenSubscriberCount {
		h.Subscribers = num(ch.Statistics.SubscriberCount)
	}
	if ch.Snippet.CustomURL != "" {
		h.Handle = normalizeHandle(ch.Snippet.CustomURL)
	}
	return h
}

func (c *Client) apiSearchChannels(ctx context.Context, query string, max int) ([]ChannelHit, error) {
	var ids []string
	seen := map[string]bool{}
	pageToken := ""
	for pages := 0; len(ids) < max && pages < 4; pages++ {
		q := url.Values{
			"part": {"snippet"}, "type": {"channel"}, "q": {query},
			"maxResults":        {fmt.Sprint(min(50, max-len(ids)))},
			"regionCode":        {c.cfg.Region},
			"relevanceLanguage": {c.cfg.Lang},
		}
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		var out apiSearchList
		if err := c.apiGet(ctx, "search.list", "search", q, &out); err != nil {
			if len(ids) > 0 && !fallbackable(err) {
				break
			}
			return nil, err
		}
		for _, it := range out.Items {
			id := it.ID.ChannelID
			if id == "" {
				id = it.Snippet.ChannelID
			}
			if IsChannelID(id) && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		pageToken = out.NextPageToken
		if pageToken == "" {
			break
		}
	}
	if len(ids) > max {
		ids = ids[:max]
	}
	chans, err := c.apiChannelsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	hits := make([]ChannelHit, 0, len(ids))
	for _, id := range ids {
		if ch, ok := chans[id]; ok {
			hits = append(hits, hitFromAPI(ch, "search", query))
		}
	}
	return hits, nil
}

// trendingCategories are the videoCategoryIds scanned for the GR chart
// ("" = all): music, gaming, entertainment, sports, people & blogs, comedy,
// news, howto & style, science & tech, film.
var trendingCategories = []string{"", "10", "20", "24", "17", "22", "23", "25", "26", "28", "1"}

func (c *Client) apiTrendingChannels(ctx context.Context, max int) ([]ChannelHit, error) {
	type agg struct {
		hits  int
		first int
	}
	counts := map[string]*agg{}
	order := 0
	var lastErr error
	for _, cat := range trendingCategories {
		q := url.Values{"part": {"snippet"}, "chart": {"mostPopular"}, "regionCode": {c.cfg.Region}, "maxResults": {"50"}}
		if cat != "" {
			q.Set("videoCategoryId", cat)
		}
		var out apiVideoList
		if err := c.apiGet(ctx, "videos.list", "videos", q, &out); err != nil {
			if fallbackable(err) || ctx.Err() != nil {
				return nil, err
			}
			lastErr = err // e.g. videoChartNotFound for a category without a chart
			continue
		}
		for _, v := range out.Items {
			id := v.Snippet.ChannelID
			if !IsChannelID(id) {
				continue
			}
			a := counts[id]
			if a == nil {
				a = &agg{first: order}
				counts[id] = a
			}
			a.hits++
			order++
		}
	}
	if len(counts) == 0 && lastErr != nil {
		return nil, lastErr
	}
	ids := make([]string, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := counts[ids[i]], counts[ids[j]]
		if a.hits != b.hits {
			return a.hits > b.hits
		}
		return a.first < b.first
	})
	if len(ids) > max {
		ids = ids[:max]
	}
	chans, err := c.apiChannelsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	hits := make([]ChannelHit, 0, len(ids))
	for _, id := range ids {
		if ch, ok := chans[id]; ok {
			h := hitFromAPI(ch, "trending", "")
			h.Hits = counts[id].hits
			hits = append(hits, h)
		}
	}
	return hits, nil
}
