package youtube

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// keyless channel search
// ---------------------------------------------------------------------------

// parseChannelRenderer reads a search result channelRenderer. YouTube moved
// fields around: "videoCountText" often holds the subscriber count and
// "subscriberCountText" the @handle, so each text is classified by content.
func parseChannelRenderer(cr map[string]any, query string) (ChannelHit, bool) {
	id, _ := cr["channelId"].(string)
	if !IsChannelID(id) {
		return ChannelHit{}, false
	}
	h := ChannelHit{
		ChannelID:   id,
		Title:       text(cr["title"]),
		AvatarURL:   bestImage(cr["thumbnail"]),
		Description: text(cr["descriptionSnippet"]),
		Source:      "search",
		Query:       query,
	}
	for _, k := range []string{"subscriberCountText", "videoCountText"} {
		t := strings.TrimSpace(text(cr[k]))
		low := strings.ToLower(t)
		switch {
		case t == "":
		case strings.HasPrefix(t, "@"):
			h.Handle = t
		case strings.Contains(low, "subscriber"):
			h.Subscribers = ParseCount(t)
		case strings.Contains(low, "video"):
			h.VideoCount = ParseCount(t)
		case k == "subscriberCountText" && strings.IndexFunc(t, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0:
			h.Subscribers = ParseCount(t) // legacy layout: bare "1.2M"
		}
	}
	if h.Handle == "" {
		if base, _ := dig(cr, "navigationEndpoint", "browseEndpoint", "canonicalBaseUrl").(string); strings.HasPrefix(base, "/@") {
			h.Handle = handleFromURL(base)
		}
	}
	return h, true
}

func (c *Client) klSearchChannels(ctx context.Context, query string, max int) ([]ChannelHit, error) {
	resp, err := c.innertube(ctx, "search", map[string]any{"query": query, "params": searchParamChannels})
	if err != nil {
		return nil, err
	}
	var hits []ChannelHit
	seen := map[string]bool{}
	collect := func(v any) string {
		for _, cr := range findAll(v, "channelRenderer") {
			if h, ok := parseChannelRenderer(asMap(cr), query); ok && !seen[h.ChannelID] {
				seen[h.ChannelID] = true
				hits = append(hits, h)
			}
		}
		tok := ""
		for _, ci := range findAll(v, "continuationItemRenderer") {
			if t := continuationToken(ci); t != "" {
				tok = t
			}
		}
		return tok
	}
	tok := collect(dig(resp, "contents"))
	for pages := 0; len(hits) < max && tok != "" && pages < 8; pages++ {
		more, err := c.innertube(ctx, "search", map[string]any{"continuation": tok})
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			break
		}
		before := len(hits)
		tok = collect(continuationItems(more))
		if len(hits) == before {
			break
		}
	}
	if len(hits) > max {
		hits = hits[:max]
	}
	return hits, nil
}

// ---------------------------------------------------------------------------
// keyless trending
// ---------------------------------------------------------------------------

// Regional "explore" destinations (auto-generated topic channels). With
// gl=GR they show Greek news / sports / gaming content.
var trendingTopicChannels = []string{
	"UCYfdidRxbB8Qhf0Nx7ioOYw", // News
	"UCEgdi0XIXXZ-qJOFPf4JSKw", // Sports
	"UCOpNcN46UbXVtpKMrmU4Abg", // Gaming
	"UC-9-kyTW8ZkZNDHQJ6FgpwQ", // Music
	"UCrpQ4p1Ql_hG8rKXIKM1MOQ", // Fashion & Beauty
	"UCtFRv9O2AHqOZjjynzrv-xg", // Learning
}

// trendingQueries are broad searches sorted by view count over this week.
var trendingQueries = map[string][]string{
	"el": {"ελληνικά", "Ελλάδα", "βίντεο", "αστεία", "τραγούδι", "gameplay ελληνικά"},
}

// collectVideoItems finds every video item (any renderer) in a response.
func collectVideoItems(v any, now time.Time) []listItem {
	var out []listItem
	walk(v, func(k string, val any) bool {
		m := asMap(val)
		if m == nil {
			return true
		}
		switch k {
		case "lockupViewModel":
			if it, ok := parseLockup(m, now); ok {
				out = append(out, it)
			}
			return false
		case "videoRenderer", "gridVideoRenderer", "compactVideoRenderer":
			if it, ok := parseVideoRenderer(m, now); ok {
				out = append(out, it)
			}
			return false
		}
		return true
	})
	return out
}

// klTrendingChannels approximates "trending in <region>" without a key. The
// classic Trending page (FEtrending) was retired in 2025 and YouTube Charts
// has no chart for Greece, so it combines the regional topic destinations
// with "most viewed this week" searches, keeps channels publishing in the
// region's language, ranks them by appearances and views, and enriches the
// winners from their About panel (subscribers, country, handle).
func (c *Client) klTrendingChannels(ctx context.Context, max int) ([]ChannelHit, error) {
	now := time.Now()
	type src struct {
		browse string
		query  string
	}
	var sources []src
	for _, id := range trendingTopicChannels {
		sources = append(sources, src{browse: id})
	}
	for _, q := range trendingQueries[strings.ToLower(c.cfg.Lang)] {
		sources = append(sources, src{query: q})
	}
	results := make([][]listItem, len(sources))
	errs := make([]error, len(sources))
	_ = forEach(ctx, len(sources), videoConcurrency, func(i int) {
		var resp map[string]any
		var err error
		if s := sources[i]; s.browse != "" {
			resp, err = c.innertube(ctx, "browse", map[string]any{"browseId": s.browse})
		} else {
			resp, err = c.innertube(ctx, "search", map[string]any{"query": s.query, "params": searchParamVideosWeekView})
		}
		if err != nil {
			errs[i] = err
			return
		}
		results[i] = collectVideoItems(resp["contents"], now)
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	type agg struct {
		hit     ChannelHit
		views   int64
		greek   bool
		first   int
		sources map[int]bool
	}
	topics := map[string]bool{}
	for _, id := range trendingTopicChannels {
		topics[id] = true
	}
	wantGreek := strings.EqualFold(c.cfg.Lang, "el") || c.cfg.Region == "GR" || c.cfg.Region == "CY"
	byID := map[string]*agg{}
	order := 0
	for si, items := range results {
		for _, it := range items {
			if !IsChannelID(it.ChannelID) || topics[it.ChannelID] || strings.HasSuffix(it.ChannelName, " - Topic") {
				continue
			}
			a := byID[it.ChannelID]
			if a == nil {
				a = &agg{hit: ChannelHit{ChannelID: it.ChannelID, Title: it.ChannelName, AvatarURL: it.Avatar, Source: "trending"}, first: order, sources: map[int]bool{}}
				byID[it.ChannelID] = a
			}
			order++
			// Hits = number of distinct sources (one busy shelf must not dominate)
			if !a.sources[si] {
				a.sources[si] = true
				a.hit.Hits++
			}
			a.views += it.Views
			if hasGreek(it.Title) || hasGreek(it.ChannelName) {
				a.greek = true
			}
			if a.hit.Title == "" {
				a.hit.Title = it.ChannelName
			}
			if a.hit.AvatarURL == "" {
				a.hit.AvatarURL = it.Avatar
			}
		}
	}
	if len(byID) == 0 {
		for _, err := range errs {
			if err != nil {
				return nil, err
			}
		}
		return []ChannelHit{}, nil
	}
	list := make([]*agg, 0, len(byID))
	for _, a := range byID {
		if wantGreek && !a.greek {
			continue
		}
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].hit.Hits != list[j].hit.Hits {
			return list[i].hit.Hits > list[j].hit.Hits
		}
		if list[i].views != list[j].views {
			return list[i].views > list[j].views
		}
		return list[i].first < list[j].first
	})
	if len(list) > max {
		list = list[:max]
	}

	// enrich from the About panel (small request): subscribers, country, handle
	var mu sync.Mutex
	_ = forEach(ctx, len(list), videoConcurrency, func(i int) {
		a, err := c.klAbout(ctx, list[i].hit.ChannelID, "")
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		h := &list[i].hit
		h.Subscribers = a.Subscribers
		h.VideoCount = a.VideoCount
		h.Country = a.Country
		h.Handle = a.Handle
		if h.Description == "" {
			h.Description = truncate(a.Description, 300)
		}
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	hits := make([]ChannelHit, 0, len(list))
	for _, a := range list {
		hits = append(hits, a.hit)
	}
	// channels of the region first (stable: keeps the trending rank otherwise)
	if c.cfg.Region != "" {
		sort.SliceStable(hits, func(i, j int) bool {
			return hits[i].Country == c.cfg.Region && hits[j].Country != c.cfg.Region
		})
	}
	return hits, nil
}
