package youtube

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// list items (channel tabs, playlists, search, topic pages)
// ---------------------------------------------------------------------------

// listItem is a video as shown in a grid / list (before the full metadata is read).
type listItem struct {
	ID          string
	Title       string
	DurationSec int
	Views       int64
	Published   time.Time // approximate ("3 days ago")
	Short       bool
	Live        bool // live now, or a past stream ("Streamed 2 days ago")
	Upcoming    bool
	Thumb       string
	ChannelID   string
	ChannelName string
	Avatar      string
}

// parseItems reads the video items and the continuation token of a grid /
// list container (richGridRenderer.contents, continuationItems ...).
func parseItems(arr []any, now time.Time) (items []listItem, token string) {
	for _, el := range arr {
		m := asMap(el)
		if m == nil {
			continue
		}
		if ri := asMap(m["richItemRenderer"]); ri != nil {
			m = asMap(ri["content"])
			if m == nil {
				continue
			}
		}
		switch {
		case m["lockupViewModel"] != nil:
			if it, ok := parseLockup(asMap(m["lockupViewModel"]), now); ok {
				items = append(items, it)
			}
		case m["videoRenderer"] != nil:
			if it, ok := parseVideoRenderer(asMap(m["videoRenderer"]), now); ok {
				items = append(items, it)
			}
		case m["gridVideoRenderer"] != nil:
			if it, ok := parseVideoRenderer(asMap(m["gridVideoRenderer"]), now); ok {
				items = append(items, it)
			}
		case m["playlistVideoRenderer"] != nil:
			if it, ok := parseVideoRenderer(asMap(m["playlistVideoRenderer"]), now); ok {
				items = append(items, it)
			}
		case m["shortsLockupViewModel"] != nil:
			if it, ok := parseShortsLockup(asMap(m["shortsLockupViewModel"])); ok {
				items = append(items, it)
			}
		case m["reelItemRenderer"] != nil:
			if it, ok := parseReelItem(asMap(m["reelItemRenderer"])); ok {
				items = append(items, it)
			}
		case m["continuationItemRenderer"] != nil || m["continuationItemViewModel"] != nil:
			if tok := continuationToken(m); tok != "" {
				token = tok
			}
		case m["itemSectionRenderer"] != nil:
			sub, tok := parseItems(asSlice(dig(m, "itemSectionRenderer", "contents")), now)
			items = append(items, sub...)
			if tok != "" {
				token = tok
			}
		case m["gridRenderer"] != nil:
			sub, tok := parseItems(asSlice(dig(m, "gridRenderer", "items")), now)
			items = append(items, sub...)
			if tok != "" {
				token = tok
			}
		case m["playlistVideoListRenderer"] != nil:
			sub, tok := parseItems(asSlice(dig(m, "playlistVideoListRenderer", "contents")), now)
			items = append(items, sub...)
			if tok != "" {
				token = tok
			}
		}
	}
	return items, token
}

func parseLockup(lv map[string]any, now time.Time) (listItem, bool) {
	if ct, _ := lv["contentType"].(string); ct != "" && ct != "LOCKUP_CONTENT_TYPE_VIDEO" {
		return listItem{}, false
	}
	id, _ := lv["contentId"].(string)
	if !IsVideoID(id) {
		return listItem{}, false
	}
	it := listItem{ID: id}
	md := asMap(dig(lv, "metadata", "lockupMetadataViewModel"))
	it.Title = str(md, "title")
	for _, row := range asSlice(dig(md, "metadata", "contentMetadataViewModel", "metadataRows")) {
		for _, part := range asSlice(dig(row, "metadataParts")) {
			t := str(part, "text")
			applyMetaText(&it, t, now)
			if it.ChannelID == "" {
				if bid := browseIDIn(part); bid != "" {
					it.ChannelID, it.ChannelName = bid, t
				}
			}
		}
	}
	if it.ChannelID == "" {
		if bid := browseIDIn(md["image"]); bid != "" {
			it.ChannelID = bid
		}
	}
	it.Avatar = bestImage(findFirst(md["image"], "avatarViewModel"))
	for _, b := range findAll(lv["contentImage"], "thumbnailBadgeViewModel") {
		bm := asMap(b)
		style, _ := bm["badgeStyle"].(string)
		applyBadge(&it, text(bm["text"]), style)
	}
	it.Thumb = bestImage(dig(lv, "contentImage", "thumbnailViewModel", "image"))
	return it, true
}

func parseVideoRenderer(vr map[string]any, now time.Time) (listItem, bool) {
	id, _ := vr["videoId"].(string)
	if !IsVideoID(id) {
		return listItem{}, false
	}
	it := listItem{ID: id, Title: text(vr["title"])}
	if it.Title == "" {
		it.Title = text(vr["headline"])
	}
	if d := parseClock(text(vr["lengthText"])); d >= 0 {
		it.DurationSec = d
	} else if s := num(vr["lengthSeconds"]); s > 0 {
		it.DurationSec = int(s)
	}
	for _, k := range []string{"viewCountText", "shortViewCountText", "publishedTimeText"} {
		applyMetaText(&it, text(vr[k]), now)
	}
	for _, part := range strings.Split(text(vr["videoInfo"]), "•") {
		applyMetaText(&it, strings.TrimSpace(part), now)
	}
	for _, ov := range asSlice(vr["thumbnailOverlays"]) {
		if ts := asMap(asMap(ov)["thumbnailOverlayTimeStatusRenderer"]); ts != nil {
			style, _ := ts["style"].(string)
			applyBadge(&it, text(ts["text"]), style)
		}
	}
	for _, b := range asSlice(vr["badges"]) {
		if style, _ := dig(b, "metadataBadgeRenderer", "style").(string); strings.Contains(style, "LIVE") {
			it.Live = true
		}
	}
	if vr["upcomingEventData"] != nil {
		it.Upcoming = true
	}
	for _, k := range []string{"ownerText", "shortBylineText", "longBylineText"} {
		run := dig(vr, k, "runs", 0)
		if bid, _ := dig(run, "navigationEndpoint", "browseEndpoint", "browseId").(string); strings.HasPrefix(bid, "UC") {
			it.ChannelID, it.ChannelName = bid, str(run, "text")
			break
		}
	}
	it.Avatar = bestImage(dig(vr, "channelThumbnailSupportedRenderers", "channelThumbnailWithLinkRenderer", "thumbnail"))
	it.Thumb = bestImage(vr["thumbnail"])
	return it, true
}

func parseShortsLockup(sl map[string]any) (listItem, bool) {
	id, _ := dig(sl, "onTap", "innertubeCommand", "reelWatchEndpoint", "videoId").(string)
	if id == "" {
		e, _ := sl["entityId"].(string)
		id = strings.TrimPrefix(e, "shorts-shelf-item-")
	}
	if !IsVideoID(id) {
		return listItem{}, false
	}
	it := listItem{ID: id, Short: true}
	it.Title = str(sl, "overlayMetadata", "primaryText")
	it.Views = ParseCount(str(sl, "overlayMetadata", "secondaryText"))
	it.Thumb = bestImage(dig(sl, "onTap", "innertubeCommand", "reelWatchEndpoint", "thumbnail"))
	if it.Thumb == "" {
		it.Thumb = bestImage(findFirst(sl["thumbnail"], "image"))
	}
	return it, true
}

func parseReelItem(r map[string]any) (listItem, bool) {
	id, _ := r["videoId"].(string)
	if !IsVideoID(id) {
		return listItem{}, false
	}
	return listItem{ID: id, Short: true, Title: text(r["headline"]), Views: ParseCount(text(r["viewCountText"])), Thumb: bestImage(r["thumbnail"])}, true
}

func applyMetaText(it *listItem, t string, now time.Time) {
	if t == "" {
		return
	}
	low := strings.ToLower(t)
	// English (hl=en, what we request) plus Greek, in case YouTube ignores hl.
	switch {
	case strings.Contains(low, "watching") || strings.Contains(low, "παρακολουθ"):
		it.Live = true
		it.Views = ParseCount(t)
	case strings.Contains(low, "view") || strings.Contains(low, "προβολ"):
		it.Views = ParseCount(t)
	}
	if strings.Contains(low, "ago") || strings.Contains(low, "πριν") {
		if ts, ok := parseRelative(low, now); ok {
			it.Published = ts
		}
		if strings.HasPrefix(low, "streamed") || strings.Contains(low, "μεταδόθηκε") {
			it.Live = true
		}
	}
	if strings.Contains(low, "scheduled for") || strings.HasPrefix(low, "premieres") || strings.Contains(low, "waiting") ||
		strings.Contains(low, "προγραμματίστηκε") || strings.Contains(low, "πρεμιέρα") {
		it.Upcoming = true
	}
}

func applyBadge(it *listItem, t, style string) {
	if d := parseClock(t); d >= 0 {
		it.DurationSec = d
		return
	}
	up := strings.ToUpper(strings.TrimSpace(t))
	style = strings.ToUpper(style)
	switch {
	case up == "LIVE" || strings.HasSuffix(style, "_LIVE"):
		it.Live = true
	case up == "UPCOMING" || up == "PREMIERE" || strings.Contains(style, "UPCOMING"):
		it.Upcoming = true
	case up == "SHORTS" || strings.Contains(style, "SHORTS"):
		it.Short = true
	}
}

// browseIDIn finds a channel id (browseEndpoint.browseId = UC...) inside v.
func browseIDIn(v any) string {
	for _, be := range findAll(v, "browseEndpoint") {
		if id, _ := asMap(be)["browseId"].(string); IsChannelID(id) {
			return id
		}
	}
	return ""
}

// continuationItems returns the items of a browse / search continuation response.
func continuationItems(resp map[string]any) []any {
	var out []any
	for _, key := range []string{"onResponseReceivedActions", "onResponseReceivedEndpoints", "onResponseReceivedCommands"} {
		for _, a := range asSlice(resp[key]) {
			for _, k := range []string{"appendContinuationItemsAction", "reloadContinuationItemsCommand"} {
				out = append(out, asSlice(dig(a, k, "continuationItems"))...)
			}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// channel page (browse)
// ---------------------------------------------------------------------------

// channelPage is the parsed result of browsing one channel tab.
type channelPage struct {
	ChannelID   string
	Title       string
	Description string
	Handle      string
	AvatarURL   string
	BannerURL   string
	Keywords    []string
	Subscribers int64
	VideoCount  int64
	Tabs        map[string]string // tab name (videos, shorts, streams ...) -> params
	Selected    string
	AboutToken  string
	Items       []listItem
	Next        string
}

func parseChannelPage(resp map[string]any, now time.Time) (*channelPage, error) {
	md := asMap(dig(resp, "metadata", "channelMetadataRenderer"))
	if md == nil {
		msg := ""
		for _, a := range asSlice(resp["alerts"]) {
			if t := text(findFirst(a, "text")); t != "" {
				msg = t
			}
		}
		if msg == "" {
			msg = "no channel metadata in response"
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, msg)
	}
	p := &channelPage{Tabs: map[string]string{}}
	p.ChannelID, _ = md["externalId"].(string)
	p.Title = text(md["title"])
	p.Description = text(md["description"])
	p.AvatarURL = bestImage(md["avatar"])
	if v, _ := md["vanityChannelUrl"].(string); v != "" {
		p.Handle = handleFromURL(v)
	}
	if p.Handle == "" {
		for _, o := range asSlice(md["ownerUrls"]) {
			if h := handleFromURL(text(o)); h != "" {
				p.Handle = h
				break
			}
		}
	}
	for _, t := range asSlice(dig(resp, "microformat", "microformatDataRenderer", "tags")) {
		if s, _ := t.(string); strings.TrimSpace(s) != "" {
			p.Keywords = append(p.Keywords, strings.TrimSpace(s))
		}
	}
	if len(p.Keywords) == 0 {
		p.Keywords = SplitKeywords(text(md["keywords"]))
	}

	if ph := asMap(dig(resp, "header", "pageHeaderRenderer", "content", "pageHeaderViewModel")); ph != nil {
		for _, row := range asSlice(dig(ph, "metadata", "contentMetadataViewModel", "metadataRows")) {
			for _, part := range asSlice(dig(row, "metadataParts")) {
				p.applyHeaderText(str(part, "text"))
			}
		}
		p.BannerURL = bestImage(dig(ph, "banner", "imageBannerViewModel", "image"))
		if p.AvatarURL == "" {
			p.AvatarURL = bestImage(findFirst(ph["image"], "avatarViewModel"))
		}
		p.AboutToken = continuationToken(ph["description"])
		if p.AboutToken == "" {
			p.AboutToken = continuationToken(ph["attribution"])
		}
	} else if c4 := asMap(dig(resp, "header", "c4TabbedHeaderRenderer")); c4 != nil {
		p.applyHeaderText(text(c4["subscriberCountText"]))
		p.applyHeaderText(text(c4["videosCountText"]))
		p.applyHeaderText(text(c4["channelHandleText"]))
		p.BannerURL = bestImage(c4["banner"])
		if p.AvatarURL == "" {
			p.AvatarURL = bestImage(c4["avatar"])
		}
	}

	for _, t := range asSlice(dig(resp, "contents", "twoColumnBrowseResultsRenderer", "tabs")) {
		tr := asMap(asMap(t)["tabRenderer"])
		if tr == nil {
			continue
		}
		name := tabName(str(tr, "endpoint", "commandMetadata", "webCommandMetadata", "url"))
		if params, _ := dig(tr, "endpoint", "browseEndpoint", "params").(string); params != "" && name != "" {
			if dec, err := url.QueryUnescape(params); err == nil {
				params = dec
			}
			p.Tabs[name] = params
		}
		if boolean(tr["selected"]) {
			p.Selected = name
			content := tr["content"]
			arr := asSlice(dig(content, "richGridRenderer", "contents"))
			if arr == nil {
				arr = asSlice(dig(content, "sectionListRenderer", "contents"))
			}
			p.Items, p.Next = parseItems(arr, now)
		}
	}
	return p, nil
}

func (p *channelPage) applyHeaderText(t string) {
	t = strings.TrimSpace(t)
	low := strings.ToLower(t)
	switch {
	case t == "":
	case strings.HasPrefix(t, "@"):
		if p.Handle == "" {
			p.Handle = t
		}
	case strings.Contains(low, "subscriber"):
		p.Subscribers = ParseCount(t)
	case strings.Contains(low, "video"):
		p.VideoCount = ParseCount(t)
	}
}

// tabName turns "/@Unboxholics/videos" into "videos" ("featured" for the home tab).
func tabName(u string) string {
	if u == "" {
		return ""
	}
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	segs := strings.Split(strings.Trim(u, "/"), "/")
	last := segs[len(segs)-1]
	if len(segs) == 1 || strings.HasPrefix(last, "@") || strings.HasPrefix(last, "UC") && len(segs) == 2 {
		return "featured"
	}
	return strings.ToLower(last)
}

// browseChannelTab browses one channel tab (cached). When the channel has no
// such tab YouTube returns the home tab; Items is then empty.
func (c *Client) browseChannelTab(ctx context.Context, channelID, tab string) (*channelPage, error) {
	return cached(c.cache, "page:"+channelID+":"+tab, cacheTTL, func() (*channelPage, error) {
		params := defaultTabParams[tab]
		resp, err := c.innertube(ctx, "browse", map[string]any{"browseId": channelID, "params": params})
		if err != nil {
			return nil, err
		}
		p, err := parseChannelPage(resp, time.Now())
		if err != nil {
			return nil, err
		}
		if p.Selected != tab {
			// the params may have changed: retry once with the params of the real tab
			if alt := p.Tabs[tab]; alt != "" && alt != params {
				if resp2, err2 := c.innertube(ctx, "browse", map[string]any{"browseId": channelID, "params": alt}); err2 == nil {
					if p2, err3 := parseChannelPage(resp2, time.Now()); err3 == nil && p2.Selected == tab {
						return p2, nil
					}
				}
			}
			p.Items, p.Next = nil, ""
		}
		return p, nil
	})
}

// listTab returns up to max items of a channel tab, following continuations.
func (c *Client) listTab(ctx context.Context, channelID, tab string, max int) ([]listItem, error) {
	p, err := c.browseChannelTab(ctx, channelID, tab)
	if err != nil {
		return nil, err
	}
	items := append([]listItem(nil), p.Items...)
	tok := p.Next
	for pages := 0; len(items) < max && tok != "" && pages < 60; pages++ {
		resp, err := c.innertube(ctx, "browse", map[string]any{"continuation": tok})
		if err != nil {
			if len(items) > 0 && ctx.Err() == nil {
				break // keep what we have
			}
			return nil, err
		}
		more, next := parseItems(continuationItems(resp), time.Now())
		if len(more) == 0 {
			break
		}
		items = append(items, more...)
		tok = next
	}
	items = dedupeItems(items)
	if len(items) > max {
		items = items[:max]
	}
	return items, nil
}

func dedupeItems(items []listItem) []listItem {
	seen := make(map[string]bool, len(items))
	out := items[:0:0]
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		out = append(out, it)
	}
	return out
}

// ---------------------------------------------------------------------------
// About panel
// ---------------------------------------------------------------------------

type aboutInfo struct {
	ChannelID   string
	Title       string
	Description string
	Country     string
	Handle      string
	Subscribers int64
	Views       int64
	VideoCount  int64
	Joined      *time.Time
	Links       []model.SocialLink
}

func parseAbout(resp map[string]any) *aboutInfo {
	vm := asMap(findFirst(resp, "aboutChannelViewModel"))
	if vm == nil {
		return nil
	}
	a := &aboutInfo{Links: []model.SocialLink{}}
	a.ChannelID, _ = vm["channelId"].(string)
	a.Description = text(vm["description"])
	if country := strings.TrimSpace(text(vm["country"])); country != "" {
		if code := CountryCode(country); code != "" {
			a.Country = code
		} else {
			a.Country = country
		}
	}
	a.Subscribers = ParseCount(text(vm["subscriberCountText"]))
	a.Views = ParseCount(text(vm["viewCountText"]))
	a.VideoCount = ParseCount(text(vm["videoCountText"]))
	if t, ok := parseJoined(text(vm["joinedDateText"])); ok {
		a.Joined = &t
	}
	a.Handle = handleFromURL(text(vm["canonicalChannelUrl"]))
	for _, l := range asSlice(vm["links"]) {
		el := asMap(dig(l, "channelExternalLinkViewModel"))
		if el == nil {
			continue
		}
		label := text(el["title"])
		shown := text(el["link"])
		href := ""
		for _, run := range asSlice(dig(el, "link", "commandRuns")) {
			if u, _ := dig(run, "onTap", "innertubeCommand", "urlEndpoint", "url").(string); u != "" {
				href = unwrapRedirect(u)
				break
			}
		}
		if href == "" {
			href = shown
			if href != "" && !strings.Contains(href, "://") && !strings.HasPrefix(strings.ToLower(href), "mailto:") {
				href = "https://" + href
			}
		}
		if href == "" {
			continue
		}
		plat, handle := ClassifyLink(href)
		a.Links = append(a.Links, model.SocialLink{Platform: plat, URL: href, Handle: handle, Label: label, Source: "about"})
	}
	return a
}

// klAbout loads the About panel of a channel (description, country, exact
// view count, joined date, official links). token may be empty.
func (c *Client) klAbout(ctx context.Context, channelID, token string) (*aboutInfo, error) {
	return cached(c.cache, "about:"+channelID, cacheTTL, func() (*aboutInfo, error) {
		tok := token
		if tok == "" {
			tok = aboutToken(channelID)
		}
		resp, err := c.innertube(ctx, "browse", map[string]any{"continuation": tok})
		if err != nil {
			return nil, err
		}
		a := parseAbout(resp)
		if a == nil {
			return nil, fmt.Errorf("youtube: about panel of %s not found", channelID)
		}
		return a, nil
	})
}

// ---------------------------------------------------------------------------
// channel
// ---------------------------------------------------------------------------

func (c *Client) klChannel(ctx context.Context, id string) (*model.Creator, error) {
	var (
		page             *channelPage
		about            *aboutInfo
		pageErr, aboutEr error
		wg               sync.WaitGroup
	)
	wg.Add(2)
	go func() { defer wg.Done(); page, pageErr = c.browseChannelTab(ctx, id, tabVideos) }()
	go func() { defer wg.Done(); about, aboutEr = c.klAbout(ctx, id, "") }()
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if pageErr != nil && (about == nil || errors.Is(pageErr, ErrNotFound) && about.ChannelID != id) {
		return nil, pageErr
	}
	if about == nil && page != nil && page.AboutToken != "" {
		about, aboutEr = c.klAbout(ctx, id, page.AboutToken)
	}
	if aboutEr != nil {
		c.noteError(aboutEr)
	}
	return creatorFrom(id, page, about), nil
}

// klLinks returns the official About links + about info (used by api mode too).
func (c *Client) klLinks(ctx context.Context, id string) (*aboutInfo, error) {
	a, err := c.klAbout(ctx, id, "")
	if err == nil {
		return a, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// fall back to the token in the channel header
	p, perr := c.browseChannelTab(ctx, id, tabVideos)
	if perr != nil || p.AboutToken == "" {
		return nil, err
	}
	return c.klAbout(ctx, id, p.AboutToken)
}

func creatorFrom(id string, page *channelPage, about *aboutInfo) *model.Creator {
	cr := &model.Creator{ChannelID: id, Keywords: []string{}, Links: []model.SocialLink{}, Emails: []string{}}
	if page != nil {
		cr.Title = page.Title
		cr.Handle = page.Handle
		cr.Description = page.Description
		cr.AvatarURL = page.AvatarURL
		cr.BannerURL = page.BannerURL
		cr.Subscribers = page.Subscribers
		cr.VideoCount = page.VideoCount
		if page.Keywords != nil {
			cr.Keywords = append([]string{}, page.Keywords...)
		}
	}
	if about != nil {
		if about.Handle != "" {
			cr.Handle = about.Handle
		}
		if about.Description != "" {
			cr.Description = about.Description
		}
		cr.Country = about.Country
		if about.Subscribers > 0 {
			cr.Subscribers = about.Subscribers
		}
		cr.TotalViews = about.Views
		if about.VideoCount > 0 {
			cr.VideoCount = about.VideoCount
		}
		cr.JoinedAt = about.Joined
		cr.Links = append(cr.Links, about.Links...)
	}
	cr.Emails = channelEmails(cr.Description, cr.Links)
	return cr
}

func channelEmails(desc string, links []model.SocialLink) []string {
	emails := ExtractEmails(desc)
	for _, l := range links {
		if l.Platform == model.PlatEmail {
			for _, e := range ExtractEmails(strings.TrimPrefix(l.URL, "mailto:")) {
				if !containsStr(emails, e) {
					emails = append(emails, e)
				}
			}
		}
	}
	return emails
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// resolve
// ---------------------------------------------------------------------------

var externalIDRe = regexp.MustCompile(`"externalId":"(UC[A-Za-z0-9_-]{22})"`)

func (c *Client) klResolve(ctx context.Context, ref channelRef) (string, error) {
	switch ref.kind {
	case refID:
		return ref.value, nil
	case refHandle:
		return c.resolvePath(ctx, "/@"+ref.value)
	case refCustom:
		id, err := c.resolvePath(ctx, "/c/"+ref.value)
		if errors.Is(err, ErrNotFound) {
			if id2, err2 := c.resolvePath(ctx, "/@"+ref.value); err2 == nil {
				return id2, nil
			}
			if id3, err3 := c.resolvePath(ctx, "/"+ref.value); err3 == nil {
				return id3, nil
			}
		}
		return id, err
	case refUser:
		id, err := c.resolvePath(ctx, "/user/"+ref.value)
		if errors.Is(err, ErrNotFound) {
			if id2, err2 := c.resolvePath(ctx, "/@"+ref.value); err2 == nil {
				return id2, nil
			}
		}
		return id, err
	case refVideo:
		p, err := c.klPlayer(ctx, ref.value)
		if err != nil {
			return "", err
		}
		if !IsChannelID(p.ChannelID) {
			return "", fmt.Errorf("%w: uploader of video %s", ErrNotFound, ref.value)
		}
		return p.ChannelID, nil
	case refAmbiguous:
		if id, err := c.resolvePath(ctx, "/@"+ref.value); err == nil {
			return id, nil
		} else if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return c.klResolve(ctx, channelRef{refVideo, ref.value})
	}
	return "", fmt.Errorf("%w: unsupported channel reference", ErrInvalidInput)
}

// resolvePath resolves a youtube.com path (/@handle, /c/x, /user/x) to a
// channel id with navigation/resolve_url, falling back to the HTML page.
func (c *Client) resolvePath(ctx context.Context, path string) (string, error) {
	resp, err := c.innertube(ctx, "navigation/resolve_url", map[string]any{"url": "https://www.youtube.com" + path})
	if err == nil {
		if id, _ := dig(resp, "endpoint", "browseEndpoint", "browseId").(string); IsChannelID(id) {
			return id, nil
		}
		return "", fmt.Errorf("%w: %s is not a channel", ErrNotFound, path)
	}
	if errors.Is(err, ErrNotFound) || ctx.Err() != nil {
		return "", fmt.Errorf("%w: channel %s", ErrNotFound, path)
	}
	// resolve_url failed for another reason: read the channel page itself
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	res, perr := c.fetchPage(ctx, wwwBase+"/"+strings.Join(segs, "/")+"?hl=en")
	if perr != nil {
		if errors.Is(perr, ErrNotFound) {
			return "", fmt.Errorf("%w: channel %s", ErrNotFound, path)
		}
		return "", fmt.Errorf("youtube: resolve %s: %w (page fallback: %v)", path, err, perr)
	}
	if data := extractJSONVar(res.body, "ytInitialData"); data != nil {
		if id, _ := dig(data, "metadata", "channelMetadataRenderer", "externalId").(string); IsChannelID(id) {
			return id, nil
		}
	}
	if m := externalIDRe.FindSubmatch(res.body); m != nil {
		return string(m[1]), nil
	}
	return "", fmt.Errorf("%w: channel %s", ErrNotFound, path)
}

// ---------------------------------------------------------------------------
// videos
// ---------------------------------------------------------------------------

// playerInfo is the metadata of one video read from a player response.
type playerInfo struct {
	ID, ChannelID, Author, Title, Description string
	Keywords                                  []string
	TagsKnown                                 bool
	Length                                    int
	Views, Likes                              int64
	LikesKnown                                bool
	IsLiveContent, IsLive, IsUpcoming         bool
	Published                                 time.Time
	Category                                  string
	Thumb                                     string
	Canonical                                 string
	ShortsEligible                            bool
	Unlisted, Private                         bool
	HasCaptions                               bool
	AudioLang                                 string
	Comments                                  int64
	CommentsKnown                             bool
	MadeForKids                               *bool
	Source                                    string // player | watch | ytdlp
}

// parsePlayer reads a player response (InnerTube /player or the watch page's
// ytInitialPlayerResponse). It returns nil when videoDetails is missing.
func parsePlayer(resp map[string]any) *playerInfo {
	vd := asMap(resp["videoDetails"])
	if vd == nil {
		return nil
	}
	mf := asMap(dig(resp, "microformat", "playerMicroformatRenderer"))
	p := &playerInfo{TagsKnown: true, Keywords: []string{}}
	p.ID, _ = vd["videoId"].(string)
	p.ChannelID, _ = vd["channelId"].(string)
	if p.ChannelID == "" {
		p.ChannelID, _ = mf["externalChannelId"].(string)
	}
	p.Author = text(vd["author"])
	p.Title = text(vd["title"])
	if p.Title == "" {
		p.Title = text(mf["title"])
	}
	p.Description = text(vd["shortDescription"])
	if d := text(mf["description"]); len(d) > len(p.Description) {
		p.Description = d
	}
	for _, k := range asSlice(vd["keywords"]) {
		if s, _ := k.(string); s != "" {
			p.Keywords = append(p.Keywords, s)
		}
	}
	p.Length = int(num(vd["lengthSeconds"]))
	if p.Length == 0 {
		p.Length = int(num(mf["lengthSeconds"]))
	}
	p.Views = num(vd["viewCount"])
	if p.Views == 0 {
		p.Views = num(mf["viewCount"])
	}
	if lc, ok := mf["likeCount"]; ok {
		p.Likes, p.LikesKnown = num(lc), true
	}
	p.IsLiveContent = boolean(vd["isLiveContent"])
	p.IsLive = boolean(vd["isLive"]) || boolean(dig(mf, "liveBroadcastDetails", "isLiveNow"))
	p.IsUpcoming = boolean(vd["isUpcoming"])
	for _, k := range []string{"publishDate", "uploadDate"} {
		if t, ok := parseYTTime(text(mf[k])); ok {
			p.Published = t
			break
		}
	}
	p.Category = text(mf["category"])
	p.Thumb = cleanThumb(bestImage(mf["thumbnail"]))
	if p.Thumb == "" {
		p.Thumb = cleanThumb(bestImage(vd["thumbnail"]))
	}
	p.Canonical = text(mf["canonicalUrl"])
	p.ShortsEligible = boolean(mf["isShortsEligible"])
	p.Unlisted = boolean(mf["isUnlisted"])
	p.Private = boolean(vd["isPrivate"])
	tracks := asSlice(dig(resp, "captions", "playerCaptionsTracklistRenderer", "captionTracks"))
	for _, tr := range tracks {
		kind, _ := asMap(tr)["kind"].(string)
		lang, _ := asMap(tr)["languageCode"].(string)
		if kind == "asr" && lang != "" {
			p.AudioLang = lang // automatic captions follow the spoken language
		} else {
			p.HasCaptions = true
		}
	}
	if p.AudioLang == "" {
		for _, f := range asSlice(dig(resp, "streamingData", "adaptiveFormats")) {
			if at := asMap(asMap(f)["audioTrack"]); at != nil && boolean(at["audioIsDefault"]) {
				if id, _ := at["id"].(string); id != "" {
					p.AudioLang, _, _ = strings.Cut(id, ".")
					break
				}
			}
		}
	}
	return p
}

// isShortCanonical reports (isShort, known) from the canonical URL.
func (p *playerInfo) isShortCanonical() (bool, bool) {
	switch {
	case strings.Contains(p.Canonical, "/shorts/"):
		return true, true
	case strings.Contains(p.Canonical, "/watch"):
		return false, true
	}
	return false, false
}

func (p *playerInfo) toVideo() model.Video {
	v := model.Video{
		ID:            p.ID,
		ChannelID:     p.ChannelID,
		Title:         p.Title,
		Description:   p.Description,
		Tags:          append([]string{}, p.Keywords...),
		TagsKnown:     p.TagsKnown,
		PublishedAt:   p.Published,
		DurationSec:   p.Length,
		IsLive:        p.IsLiveContent || p.IsLive || p.IsUpcoming,
		Views:         p.Views,
		Likes:         p.Likes,
		Comments:      p.Comments,
		ThumbnailURL:  p.Thumb,
		CategoryID:    CategoryID(p.Category),
		AudioLanguage: p.AudioLang,
		HasCaptions:   p.HasCaptions,
		FetchedAt:     time.Now().UTC(),
	}
	switch {
	case p.Private:
		v.Privacy = "private"
	case p.Unlisted:
		v.Privacy = "unlisted"
	default:
		v.Privacy = "public"
	}
	if p.MadeForKids != nil {
		v.MadeForKids = *p.MadeForKids
	}
	if v.ThumbnailURL == "" {
		v.ThumbnailURL = "https://i.ytimg.com/vi/" + p.ID + "/hqdefault.jpg"
	}
	if short, ok := p.isShortCanonical(); ok {
		v.IsShort = short
	}
	return v
}

// klPlayer reads a video's metadata: InnerTube /player first, then the watch
// page, then yt-dlp (when configured). Cached.
func (c *Client) klPlayer(ctx context.Context, id string) (*playerInfo, error) {
	return cached(c.cache, "player:"+id, cacheTTL, func() (*playerInfo, error) {
		var status, reason string
		resp, err := c.innertube(ctx, "player", map[string]any{
			"videoId": id, "contentCheckOk": true, "racyCheckOk": true,
		})
		if err == nil {
			if p := parsePlayer(resp); p != nil && p.ID != "" {
				p.Source = "player"
				return p, nil
			}
			status, _ = dig(resp, "playabilityStatus", "status").(string)
			reason = str(resp, "playabilityStatus", "reason")
		} else if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		p, werr := c.watchPage(ctx, id)
		if werr == nil {
			return p, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if c.cfg.YtDlpPath != "" {
			if p, yerr := c.ytdlpVideo(ctx, id); yerr == nil {
				return p, nil
			}
		}
		low := strings.ToLower(reason)
		switch {
		case strings.Contains(low, "not a bot") || strings.Contains(low, "sign in to confirm"):
			return nil, fmt.Errorf("%w: %s", ErrBlocked, reason)
		case status == "ERROR" || strings.Contains(low, "private") || strings.Contains(low, "unavailable") ||
			strings.Contains(low, "removed") || strings.Contains(low, "terminated") || errors.Is(werr, ErrNotFound):
			if reason == "" {
				reason = "video unavailable"
			}
			return nil, fmt.Errorf("%w: video %s: %s", ErrNotFound, id, reason)
		}
		if err != nil {
			return nil, fmt.Errorf("youtube: video %s: %w", id, err)
		}
		return nil, fmt.Errorf("youtube: video %s: no metadata (%s %s; watch page: %v)", id, status, reason, werr)
	})
}

// watchPage parses ytInitialPlayerResponse (+ comment count from ytInitialData).
func (c *Client) watchPage(ctx context.Context, id string) (*playerInfo, error) {
	res, err := c.fetchPage(ctx, wwwBase+"/watch?v="+id+"&hl=en&gl="+c.cfg.Region+"&has_verified=1&bpctr=9999999999")
	if err != nil {
		return nil, err
	}
	pr := extractJSONVar(res.body, "ytInitialPlayerResponse")
	if pr == nil {
		return nil, fmt.Errorf("youtube: watch page of %s has no player response", id)
	}
	p := parsePlayer(pr)
	if p == nil || p.ID == "" {
		reason := str(pr, "playabilityStatus", "reason")
		if st, _ := dig(pr, "playabilityStatus", "status").(string); st == "ERROR" {
			return nil, fmt.Errorf("%w: video %s: %s", ErrNotFound, id, reason)
		}
		return nil, fmt.Errorf("youtube: watch page of %s has no video details (%s)", id, reason)
	}
	p.Source = "watch"
	if data := extractJSONVar(res.body, "ytInitialData"); data != nil {
		if n, ok := parseCommentCount(data); ok {
			p.Comments, p.CommentsKnown = n, true
		}
		if !p.LikesKnown {
			if n, ok := parseLikeCount(data); ok {
				p.Likes, p.LikesKnown = n, true
			}
		}
	}
	return p, nil
}

// parseCommentCount reads the comment count of a /next response (or ytInitialData).
func parseCommentCount(resp map[string]any) (int64, bool) {
	for _, p := range findAll(resp, "engagementPanelSectionListRenderer") {
		pm := asMap(p)
		pid, _ := pm["panelIdentifier"].(string)
		tid, _ := pm["targetId"].(string)
		if pid != "engagement-panel-comments-section" && tid != "engagement-panel-comments-section" {
			continue
		}
		if t := str(pm, "header", "engagementPanelTitleHeaderRenderer", "contextualInfo"); t != "" {
			return ParseCount(t), true
		}
	}
	if v := asMap(findFirst(resp, "commentsEntryPointHeaderRenderer")); v != nil {
		if t := text(v["commentCount"]); t != "" {
			return ParseCount(t), true
		}
	}
	return 0, false
}

// parseLikeCount reads the like count from the like button of a /next response.
func parseLikeCount(resp map[string]any) (int64, bool) {
	lb := findFirst(resp, "likeButtonViewModel")
	if lb == nil {
		return 0, false
	}
	var best int64
	found := false
	walk(lb, func(k string, v any) bool {
		if s, ok := v.(string); ok && k == "accessibilityText" && strings.Contains(s, "along with") {
			best, found = ParseCount(s[strings.Index(s, "along with"):]), true
		}
		return true
	})
	if found {
		return best, true
	}
	if t, _ := dig(findFirst(lb, "buttonViewModel"), "title").(string); t != "" && strings.IndexFunc(t, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 {
		return ParseCount(t), true
	}
	return 0, false
}

// klNext reads the comment count (and like count) of a video.
func (c *Client) klNext(ctx context.Context, id string) (comments int64, likes int64, commentsOK, likesOK bool, err error) {
	resp, err := c.innertube(ctx, "next", map[string]any{"videoId": id})
	if err != nil {
		return 0, 0, false, false, err
	}
	comments, commentsOK = parseCommentCount(resp)
	likes, likesOK = parseLikeCount(resp)
	return comments, likes, commentsOK, likesOK, nil
}

// nextInfo is what /next gives about a video without /player.
type nextInfo struct {
	Description         string
	Comments, Likes     int64
	CommentsOK, LikesOK bool
}

// klNextInfo reads the description and the counts of a video from /next. It is
// fast, and it works when /player answers with a bot check.
func (c *Client) klNextInfo(ctx context.Context, id string) (*nextInfo, error) {
	resp, err := c.innertube(ctx, "next", map[string]any{"videoId": id})
	if err != nil {
		return nil, err
	}
	info := &nextInfo{Description: parseNextDescription(resp)}
	info.Comments, info.CommentsOK = parseCommentCount(resp)
	info.Likes, info.LikesOK = parseLikeCount(resp)
	return info, nil
}

// parseNextDescription reads the description of a /next response. The text shows
// links in a short form, so the real address comes from the command runs.
func parseNextDescription(resp map[string]any) string {
	info := asMap(findFirst(resp, "videoSecondaryInfoRenderer"))
	if info == nil {
		return ""
	}
	attr := asMap(info["attributedDescription"])
	content, _ := attr["content"].(string)
	if content == "" {
		return text(info["description"])
	}
	type link struct {
		start, length int
		url           string
	}
	var links []link
	for _, r := range asSlice(attr["commandRuns"]) {
		run := asMap(r)
		length, ok := run["length"].(float64)
		if !ok {
			continue
		}
		start, _ := run["startIndex"].(float64)
		raw, _ := dig(run, "onTap", "innertubeCommand", "urlEndpoint", "url").(string)
		if target := externalLink(raw); target != "" {
			links = append(links, link{int(start), int(length), target})
		}
	}
	if len(links) == 0 {
		return content
	}
	// The positions count UTF-16 units. An emoji is two units.
	units := utf16.Encode([]rune(content))
	sort.Slice(links, func(i, j int) bool { return links[i].start > links[j].start })
	for _, l := range links {
		if l.start < 0 || l.length < 0 || l.start+l.length > len(units) {
			continue
		}
		units = append(append(append([]uint16{}, units[:l.start]...), utf16.Encode([]rune(l.url))...), units[l.start+l.length:]...)
	}
	return string(utf16.Decode(units))
}

// externalLink returns the address behind a YouTube link, or "" for a link
// inside YouTube.
func externalLink(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || raw == "" {
		return ""
	}
	if strings.HasSuffix(u.Path, "/redirect") {
		return u.Query().Get("q")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.Contains(host, "youtube.com") || strings.Contains(host, "youtu.be") {
		return ""
	}
	return raw
}

func (c *Client) klGetVideo(ctx context.Context, id string, withComments bool) (*model.Video, error) {
	p, err := c.klPlayer(ctx, id)
	if err != nil {
		return nil, err
	}
	v := p.toVideo()
	if _, known := p.isShortCanonical(); !known && v.DurationSec > 0 && v.DurationSec <= 180 {
		if short, err := c.isShortURL(ctx, id); err == nil {
			v.IsShort = short
		}
	}
	if withComments && !p.CommentsKnown {
		if cm, lk, cok, lok, err := c.klNext(ctx, id); err == nil {
			if cok {
				v.Comments = cm
			}
			if !p.LikesKnown && lok {
				v.Likes = lk
			}
		}
	}
	return &v, nil
}

// isShort tells whether a video is a Short without quota: the canonical URL
// of the (cached, ~10 KB) player response says /shorts/ or /watch; when it is
// missing, the /shorts/<id> redirect check decides.
func (c *Client) isShort(ctx context.Context, id string) (bool, error) {
	if p, err := c.klPlayer(ctx, id); err == nil {
		if short, known := p.isShortCanonical(); known {
			return short, nil
		}
	} else if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return c.isShortURL(ctx, id)
}

// isShortURL checks https://www.youtube.com/shorts/<id>: Shorts answer 200,
// regular videos redirect to /watch. Cached for a day.
// IsShort reports whether a video is a Short (YouTube serves it under /shorts/).
func (c *Client) IsShort(ctx context.Context, id string) (bool, error) {
	c.init()
	return c.isShortURL(ctx, id)
}

func (c *Client) isShortURL(ctx context.Context, id string) (bool, error) {
	return cached(c.cache, "short:"+id, shortsCacheTTL, func() (bool, error) {
		res, err := c.send(ctx, http.MethodHead, wwwBase+"/shorts/"+id, nil, webHeaders(), sendOpts{keyless: true, noRedirect: true, headOnly: true, retries: 2})
		if err != nil {
			return false, err
		}
		switch {
		case res.status == http.StatusOK:
			return true, nil
		case res.status >= 300 && res.status < 400, res.status == http.StatusNotFound:
			return false, nil
		}
		return false, fmt.Errorf("youtube: shorts check %s: HTTP %d", id, res.status)
	})
}

// klListVideos lists the newest uploads keyless (see ListVideos).
func (c *Client) klListVideos(ctx context.Context, channelID string, opts ListOptions) ([]model.Video, error) {
	max := opts.Max
	tabs := []string{tabVideos}
	if opts.ShortsOnly {
		opts.IncludeShorts = true
		tabs = []string{tabShorts}
	} else if opts.IncludeShorts {
		tabs = append(tabs, tabShorts)
	}
	if opts.IncludeLive {
		tabs = append(tabs, tabStreams)
	}
	type tabResult struct {
		items []listItem
		err   error
	}
	results := make([]tabResult, len(tabs))
	var wg sync.WaitGroup
	for i, tab := range tabs {
		limit := max
		if tab == tabVideos && !opts.IncludeLive {
			limit = max + 4 // a few spare items: past streams / upcoming get filtered out
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			items, err := c.listTab(ctx, channelID, tab, limit)
			results[i] = tabResult{items, err}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	type cand struct {
		item listItem
		tab  string
	}
	var cands []cand
	seen := map[string]bool{}
	var firstErr error
	failed := 0
	for i, r := range results {
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		for _, it := range r.items {
			if seen[it.ID] {
				continue
			}
			if !opts.IncludeLive && it.Upcoming {
				continue // scheduled premiere / stream
			}
			seen[it.ID] = true
			cands = append(cands, cand{it, tabs[i]})
		}
	}
	if failed == len(tabs) {
		if errors.Is(firstErr, ErrNotFound) {
			return nil, firstErr
		}
		// browse failed completely: the RSS feed still lists the 15 newest uploads
		rss, rerr := c.rssItems(ctx, channelID)
		if rerr != nil {
			return nil, fmt.Errorf("youtube: list videos of %s: %w (rss fallback: %v)", channelID, firstErr, rerr)
		}
		for _, it := range rss {
			if !opts.IncludeShorts && it.Short {
				continue
			}
			if opts.ShortsOnly && !it.Short {
				continue
			}
			cands = append(cands, cand{it, "rss"})
		}
	}

	withComments := !opts.SkipComments
	total := len(cands)
	if withComments {
		total += min(max, len(cands))
	}
	var doneMu sync.Mutex
	done := 0
	progress := func() {
		if opts.Progress == nil {
			return
		}
		doneMu.Lock()
		done++
		d := done
		doneMu.Unlock()
		opts.Progress(min(d, total), total)
	}

	// phase 1: full metadata (player responses are small: ~10 KB)
	type detail struct {
		v    model.Video
		ok   bool
		live bool
		p    *playerInfo
	}
	details := make([]detail, len(cands))
	err := forEach(ctx, len(cands), videoConcurrency, func(i int) {
		defer progress()
		cd := cands[i]
		if opts.ListOnly {
			details[i] = detail{v: videoFromItem(cd.item, channelID), ok: true, live: cd.item.Live}
			return
		}
		p, err := c.klPlayer(ctx, cd.item.ID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return
			}
			c.noteError(err)
			v := videoFromItem(cd.item, channelID)
			// A bot check on /player usually does not stop /next, and /next has the
			// description. Without this, the video looks as if it has no description.
			var known *playerInfo
			if info, nerr := c.klNextInfo(ctx, cd.item.ID); nerr == nil {
				v.Description = info.Description
				v.Comments, v.Likes = info.Comments, info.Likes
				known = &playerInfo{Comments: info.Comments, CommentsKnown: info.CommentsOK, Likes: info.Likes, LikesKnown: info.LikesOK}
			}
			details[i] = detail{v: v, ok: true, live: cd.item.Live, p: known}
			return
		}
		v := p.toVideo()
		if v.ChannelID == "" {
			v.ChannelID = channelID
		}
		switch cd.tab {
		case tabShorts:
			v.IsShort = true
		case tabVideos, tabStreams:
			if _, known := p.isShortCanonical(); !known {
				v.IsShort = false
			}
		case "rss":
			if cd.item.Short {
				v.IsShort = true
			}
		}
		if cd.tab == tabStreams {
			v.IsLive = true
		}
		details[i] = detail{v: v, ok: true, live: v.IsLive, p: p}
	})
	if err != nil {
		return nil, err
	}

	out := make([]model.Video, 0, len(details))
	ps := make(map[string]*playerInfo, len(details))
	for _, d := range details {
		if !d.ok {
			continue
		}
		if !opts.IncludeLive && d.live {
			continue
		}
		if !opts.IncludeShorts && d.v.IsShort {
			continue
		}
		if opts.ShortsOnly && !d.v.IsShort {
			continue
		}
		out = append(out, d.v)
		ps[d.v.ID] = d.p
	}
	if len(tabs) > 1 || failed == len(tabs) {
		sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt.After(out[j].PublishedAt) })
	}
	if len(out) > max {
		out = out[:max]
	}

	// phase 2: comment counts (best effort, one /next per video)
	if withComments {
		err = forEach(ctx, len(out), videoConcurrency, func(i int) {
			defer progress()
			p := ps[out[i].ID]
			if p != nil && p.CommentsKnown {
				out[i].Comments = p.Comments
				return
			}
			cm, lk, cok, lok, err := c.klNext(ctx, out[i].ID)
			if err != nil {
				return
			}
			if cok {
				out[i].Comments = cm
			}
			if lok && (p == nil || !p.LikesKnown) {
				out[i].Likes = lk
			}
		})
		if err != nil {
			return nil, err
		}
	}
	if opts.Progress != nil {
		opts.Progress(total, total)
	}
	return out, nil
}

// videoFromItem builds a partial video from a list item (metadata fetch failed).
func videoFromItem(it listItem, channelID string) model.Video {
	thumb := cleanThumb(it.Thumb)
	if thumb == "" {
		thumb = "https://i.ytimg.com/vi/" + it.ID + "/hqdefault.jpg"
	}
	return model.Video{
		ID: it.ID, ChannelID: channelID, Title: it.Title, Tags: []string{}, TagsKnown: false,
		PublishedAt: it.Published, DurationSec: it.DurationSec, IsShort: it.Short, IsLive: it.Live,
		Views: it.Views, ThumbnailURL: thumb, FetchedAt: time.Now().UTC(),
	}
}

// forEach runs fn(0..n-1) with at most conc goroutines; it stops scheduling
// when ctx is canceled and returns ctx.Err().
func forEach(ctx context.Context, n, conc int, fn func(i int)) error {
	if conc < 1 {
		conc = 1
	}
	sem := make(chan struct{}, conc)
	var wg sync.WaitGroup
loop:
	for i := 0; i < n; i++ {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break loop
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			fn(i)
		}(i)
	}
	wg.Wait()
	return ctx.Err()
}

// ---------------------------------------------------------------------------
// RSS feed fallback
// ---------------------------------------------------------------------------

type rssFeed struct {
	Entries []struct {
		VideoID   string `xml:"http://www.youtube.com/xml/schemas/2015 videoId"`
		Title     string `xml:"title"`
		Published string `xml:"published"`
		Link      struct {
			Href string `xml:"href,attr"`
		} `xml:"link"`
		Group struct {
			Description string `xml:"description"`
			Thumbnail   struct {
				URL string `xml:"url,attr"`
			} `xml:"thumbnail"`
			Community struct {
				Statistics struct {
					Views string `xml:"views,attr"`
				} `xml:"statistics"`
			} `xml:"community"`
		} `xml:"http://search.yahoo.com/mrss/ group"`
	} `xml:"entry"`
}

// rssItems reads the uploads feed (15 newest uploads, Shorts included).
func (c *Client) rssItems(ctx context.Context, channelID string) ([]listItem, error) {
	res, err := c.send(ctx, http.MethodGet, wwwBase+"/feeds/videos.xml?channel_id="+url.QueryEscape(channelID), nil, webHeaders(), sendOpts{keyless: true})
	if err != nil {
		return nil, err
	}
	if res.status == http.StatusNotFound {
		return nil, fmt.Errorf("%w: channel %s", ErrNotFound, channelID)
	}
	if res.status >= 400 {
		return nil, fmt.Errorf("youtube: rss %s: HTTP %d", channelID, res.status)
	}
	var feed rssFeed
	if err := xml.Unmarshal(res.body, &feed); err != nil {
		return nil, fmt.Errorf("youtube: parse rss %s: %w", channelID, err)
	}
	var out []listItem
	for _, e := range feed.Entries {
		if !IsVideoID(e.VideoID) {
			continue
		}
		it := listItem{ID: e.VideoID, Title: e.Title, Short: strings.Contains(e.Link.Href, "/shorts/"), Thumb: e.Group.Thumbnail.URL}
		it.Views = ParseCount(e.Group.Community.Statistics.Views)
		if t, ok := parseYTTime(e.Published); ok {
			it.Published = t
		}
		out = append(out, it)
	}
	return out, nil
}
