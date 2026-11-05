package brands

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"kleos/internal/discovery"
	"kleos/internal/model"
	"kleos/internal/store"
	"kleos/internal/youtube"
)

const (
	videosPerChannel   = 25
	maxVideoAgeDays    = 365 // an old partnership says little about money today
	minSubscribers     = 5000
	minBrandSearchSubs = 1000 // a small channel with a real deal is good evidence
	rescanAfterDays    = 5
	minGreekShare      = 0.3
	notGreekSkipDays   = 90 // a foreign channel is not read again for this time
	channelWorkers     = 6
	descriptionWorkers = 4
	brandWorkers       = 4
	brandSearchResults = 12
	brandSearchReads   = 6
	maxBrandSearches   = 300
	aiBatchSize        = 25
	aiMaxSnippets      = 400
	aiRetryPasses      = 2
	aiRetryWait        = 65 * time.Second // a free AI plan counts its limit per minute
)

// DefaultChannels is how many Greek channels one scan reads.
const DefaultChannels = 150

// AskFunc asks the AI of the studio for a JSON answer.
type AskFunc func(ctx context.Context, system, prompt string) (string, error)

// Scanner reads public videos of Greek channels.
type Scanner struct {
	Store     *store.Store
	YT        *youtube.Client
	Ask       AskFunc       // nil = the rule alone
	RetryWait time.Duration // 0 = aiRetryWait
}

// Result says what a scan did.
type Result struct {
	Channels      int    `json:"channels"`
	GreekChannels int    `json:"greekChannels"`
	Videos        int    `json:"videos"`
	Unread        int    `json:"unread,omitempty"` // descriptions that YouTube did not give
	BrandSearches int    `json:"brandSearches"`
	Snippets      int    `json:"snippets"`
	Evidence      int    `json:"evidence"`
	Brands        int    `json:"brands"`
	UsedAI        bool   `json:"usedAi"`
	AIFailed      int    `json:"aiFailed,omitempty"`
	AIError       string `json:"aiError,omitempty"`
	Skipped       int    `json:"skippedRecent"`
	NewBrands     int    `json:"newBrands"`
}

type channelRef struct {
	ID    string
	Title string
	Subs  int64
	Greek bool // its name or text has Greek letters, or the studio knows it as Greek
}

// hasGreek reports Greek letters in a text.
func hasGreek(s string) bool {
	for _, r := range s {
		if r >= 0x0370 && r <= 0x03FF {
			return true
		}
	}
	return false
}

// channels finds Greek channels: the studio's own, and new ones per topic.
func (s *Scanner) channels(ctx context.Context, niche string, progress func(float64, string)) ([]channelRef, int, error) {
	byID := map[string]channelRef{}
	creators, err := s.Store.ListCreators(ctx, store.CreatorFilter{})
	if err != nil {
		return nil, 0, err
	}
	for _, c := range creators {
		if c.ChannelID == "" || c.Subscribers < minSubscribers {
			continue
		}
		if c.Language == "el" || c.Language == "mixed" || c.Country == "GR" || c.GreekRatio > minGreekShare {
			byID[c.ChannelID] = channelRef{c.ChannelID, c.Title, c.Subscribers, true}
		}
	}
	for _, n := range discovery.Niches {
		if niche != "" && n.ID != niche {
			continue
		}
		for _, kw := range n.Keywords {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			progress(0.02, fmt.Sprintf("Looking for Greek channels: %s", n.Label))
			hits, err := s.YT.SearchChannels(ctx, kw, 25)
			if err != nil {
				continue
			}
			for _, h := range hits {
				if h.Subscribers >= minSubscribers {
					if _, known := byID[h.ChannelID]; !known {
						byID[h.ChannelID] = channelRef{h.ChannelID, h.Title, h.Subscribers, hasGreek(h.Title+h.Description) || h.Country == "GR"}
					}
				}
			}
		}
	}
	// Channels that already declare partnerships in their videos. A search of
	// videos does not give the size of a channel, so it is read later.
	if niche == "" {
		for _, q := range searchPhrases {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			progress(0.05, "Looking for videos with a declared partnership")
			hits, err := s.YT.SearchVideos(ctx, q, 40)
			if err != nil {
				continue
			}
			for _, h := range hits {
				if _, known := byID[h.ChannelID]; !known && h.ChannelID != "" {
					byID[h.ChannelID] = channelRef{h.ChannelID, h.ChannelName, 0, hasGreek(h.ChannelName + h.Title)}
				}
			}
		}
	}
	list := make([]channelRef, 0, len(byID))
	for _, c := range byID {
		list = append(list, c)
	}
	// Channels with Greek text first: reading a foreign channel costs time.
	sort.Slice(list, func(i, j int) bool {
		if list[i].Greek != list[j].Greek {
			return list[i].Greek
		}
		return list[i].Subs > list[j].Subs
	})
	scanned, _ := s.Store.BrandScanTimes(ctx)
	var due []channelRef
	skipped := 0
	for _, c := range list {
		if at, ok := scanned[c.ID]; ok && time.Since(at) < rescanAfterDays*24*time.Hour {
			skipped++
			continue
		}
		due = append(due, c)
	}
	return due, skipped, nil
}

// searchPhrases find videos with a declared partnership.
var searchPhrases = []string{
	"σε συνεργασία με", "χορηγός του βίντεο", "ευχαριστούμε τον χορηγό", "με την υποστήριξη", "χορηγούμενο βίντεο", "κωδικό έκπτωσης", "δώρο κωδικός έκπτωσης review", "διαφημιστική συνεργασία", "sponsored by ελληνικά",
}

// tooOld reports a video that says little about money today.
func tooOld(published time.Time) bool {
	return time.Since(published) > maxVideoAgeDays*24*time.Hour
}

// fillDescriptions reads the descriptions that a list did not give, for the videos
// that are recent enough. It returns how many reads failed.
func (s *Scanner) fillDescriptions(ctx context.Context, vids []model.Video) int {
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, descriptionWorkers)
	failed := 0
	for i := range vids {
		if vids[i].Description != "" || tooOld(vids[i].PublishedAt) {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(v *model.Video) {
			defer wg.Done()
			defer func() { <-sem }()
			d, err := s.YT.VideoDescription(ctx, v.ID)
			if err != nil {
				mu.Lock()
				failed++
				mu.Unlock()
				return
			}
			v.Description = d
		}(&vids[i])
	}
	wg.Wait()
	return failed
}

// searchBrands looks for each known brand on YouTube. The newest videos of a channel
// can miss a deal, and the channel can be one that no other search finds.
func (s *Scanner) searchBrands(ctx context.Context, res *Result, seen map[string]bool, marks *[]string, add func(Snippet), progress func(float64, string)) {
	known, err := s.Store.ListBrands(ctx)
	if err != nil {
		return
	}
	scanned, _ := s.Store.BrandScanTimes(ctx)
	var due []model.Brand
	for _, b := range known {
		if at, ok := scanned["brand:"+b.Key]; (ok && time.Since(at) < rescanAfterDays*24*time.Hour) || b.Status == model.BrandNo {
			continue
		}
		due = append(due, b)
		if len(due) >= maxBrandSearches {
			break
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, brandWorkers)
	subs := map[string]int64{}
	done := 0
	for _, b := range due {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(b model.Brand) {
			defer wg.Done()
			defer func() { <-sem }()
			hits, err := s.YT.SearchVideos(ctx, CleanName(b.Name)+" σε συνεργασία με", brandSearchResults)
			if err == nil {
				s.readBrandHits(ctx, b, hits, &mu, seen, subs, res, add)
			}
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				*marks = append(*marks, "brand:"+b.Key)
			}
			done++
			res.BrandSearches++
			progress(0.45+0.15*float64(done)/float64(len(due)), fmt.Sprintf("Searching YouTube for each brand (%d of %d)", done, len(due)))
		}(b)
	}
	wg.Wait()
}

// readBrandHits reads the Greek videos of one brand search.
func (s *Scanner) readBrandHits(ctx context.Context, b model.Brand, hits []youtube.VideoHit, mu *sync.Mutex, seen map[string]bool, subs map[string]int64, res *Result, add func(Snippet)) {
	read := 0
	for _, h := range hits {
		if read >= brandSearchReads || ctx.Err() != nil {
			return
		}
		if !hasGreek(h.Title+h.ChannelName) || tooOld(h.Published) || h.ChannelID == "" {
			continue
		}
		if own := NameKey(h.ChannelName); own == b.Key || strings.HasPrefix(own, b.Key) {
			continue // the channel of the brand itself
		}
		mu.Lock()
		dup := seen[h.ID]
		seen[h.ID] = true
		mu.Unlock()
		if dup {
			continue
		}
		read++
		desc, err := s.YT.VideoDescription(ctx, h.ID)
		if err != nil {
			mu.Lock()
			res.Unread++
			mu.Unlock()
			continue
		}
		v := model.Video{ID: h.ID, ChannelID: h.ChannelID, Title: h.Title, Description: desc, Views: h.Views, PublishedAt: h.Published}
		sn, ok := Find(v, h.ChannelName, 0)
		if !ok || !mentions(b.Name, b.Key, sn) {
			continue
		}
		mu.Lock()
		size, knownSize := subs[h.ChannelID]
		mu.Unlock()
		if !knownSize {
			if c, err := s.YT.GetChannel(ctx, h.ChannelID); err == nil {
				size = c.Subscribers
			}
			mu.Lock()
			subs[h.ChannelID] = size
			mu.Unlock()
		}
		if size > 0 && size < minBrandSearchSubs {
			continue
		}
		sn.Subs = size
		mu.Lock()
		res.Videos++
		add(sn)
		mu.Unlock()
	}
}

// Run does one scan.
func (s *Scanner) Run(ctx context.Context, maxChannels int, niche string, progress func(float64, string)) (Result, error) {
	var res Result
	if maxChannels <= 0 {
		maxChannels = DefaultChannels
	}
	channels, skipped, err := s.channels(ctx, niche, progress)
	if err != nil {
		return res, err
	}
	res.Skipped = skipped
	progress(0.1, fmt.Sprintf("Found %d channels to read", len(channels)))

	var mu sync.Mutex
	var wg sync.WaitGroup
	var snippets []Snippet
	var marks []string // what was read: saved only after the evidence, see below
	seen := map[string]bool{}
	sem := make(chan struct{}, channelWorkers)
	greekRead := 0
	done := 0
	for _, ch := range channels {
		mu.Lock()
		enough := greekRead >= maxChannels
		mu.Unlock()
		if enough || ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(ch channelRef) {
			defer wg.Done()
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			// The titles decide if the channel is Greek. Only then the descriptions
			// are read, one request per video.
			vids, err := s.YT.ListVideos(ctx, ch.ID, youtube.ListOptions{Max: videosPerChannel, SkipComments: true, ListOnly: true})
			greek := err == nil && GreekShare(vids) >= minGreekShare
			if greek && ch.Subs == 0 {
				// A channel from a search of videos: now its size matters.
				if c, cerr := s.YT.GetChannel(ctx, ch.ID); cerr == nil {
					ch.Subs, ch.Title = c.Subscribers, c.Title
				}
			}
			big := ch.Subs == 0 || ch.Subs >= minSubscribers
			unread := 0
			if greek && big {
				unread = s.fillDescriptions(ctx, vids)
			}
			mu.Lock()
			defer mu.Unlock()
			done++
			res.Unread += unread
			progress(0.1+0.35*float64(min(greekRead, maxChannels))/float64(max(maxChannels, 1)), fmt.Sprintf("Read %d channels, %d of them Greek", done, greekRead))
			if err != nil {
				return
			}
			res.Channels++
			if !greek {
				// Not a Greek channel: do not read it again for a long time.
				_ = s.Store.MarkBrandScan(ctx, ch.ID, time.Now().AddDate(0, 0, notGreekSkipDays-rescanAfterDays))
				return
			}
			marks = append(marks, ch.ID)
			if !big {
				return
			}
			greekRead++
			res.GreekChannels++
			for _, v := range vids {
				res.Videos++
				seen[v.ID] = true
				if tooOld(v.PublishedAt) {
					continue
				}
				if sn, ok := Find(v, ch.Title, ch.Subs); ok {
					snippets = append(snippets, sn)
				}
			}
		}(ch)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return res, err
	}
	if niche == "" {
		s.searchBrands(ctx, &res, seen, &marks, func(sn Snippet) { snippets = append(snippets, sn) }, progress)
		if err := ctx.Err(); err != nil {
			return res, err
		}
	}
	res.Snippets = len(snippets)
	sort.SliceStable(snippets, func(i, j int) bool { return snippets[i].Strong && !snippets[j].Strong })
	if len(snippets) > aiMaxSnippets {
		snippets = snippets[:aiMaxSnippets]
	}

	findings := map[int][]Finding{}
	unread := map[int]bool{} // the AI did not read these: the rule decides
	if s.Ask != nil {
		res.UsedAI = true
		findings, unread, err = s.readWithAI(ctx, snippets, &res, progress)
		if err != nil {
			return res, err
		}
	}
	for i, sn := range snippets {
		if (s.Ask == nil || unread[i]) && sn.Strong {
			if name := RuleBrand(sn); name != "" {
				findings[i] = append(findings[i], Finding{Brand: name, Kind: "paid", Quote: firstLine(sn), Category: "other"})
			}
		}
	}

	touched := map[int64]bool{}
	before, _ := s.Store.ListBrands(ctx)
	index := NewIndex(before)
	now := time.Now().UTC()
	for i, sn := range snippets {
		for _, f := range findings[i] {
			key, exists := index.Resolve(f.Brand, f.Website)
			if key == "" {
				continue
			}
			site := RootDomain(f.Website)
			b := &model.Brand{Key: key, Name: f.Brand, Website: site, Category: f.Category, Greek: f.Greek || IsGreekSite(site)}
			if err := s.Store.UpsertBrand(ctx, b); err != nil {
				return res, err
			}
			if !exists {
				index.Add(key, f.Brand, site)
				res.NewBrands++
			}
			e := model.BrandEvidence{BrandID: b.ID, VideoID: sn.Video.ID, Title: sn.Video.Title, Channel: sn.Channel, ChannelID: sn.Video.ChannelID,
				Subscribers: sn.Subs, Views: sn.Video.Views, PublishedAt: sn.Video.PublishedAt, Quote: quoteOf(f, sn), Kind: f.Kind, Platform: "youtube", ScannedAt: now}
			if err := s.Store.SaveBrandEvidence(ctx, &e); err != nil {
				return res, err
			}
			res.Evidence++
			touched[b.ID] = true
		}
	}
	res.Brands = len(touched)
	// Only now a channel counts as read. A scan that stops before this point
	// saved no evidence, and the next scan must read the channel again.
	at := time.Now()
	for _, id := range marks {
		_ = s.Store.MarkBrandScan(ctx, id, at)
	}
	return res, nil
}

// readWithAI gives the snippets to the AI in groups. A group that fails waits and
// goes again, because a free plan has a limit per minute. It returns the findings
// and the snippets that the AI never read: "no brand" from the AI is an answer,
// and only a snippet without an answer goes to the rule.
func (s *Scanner) readWithAI(ctx context.Context, snippets []Snippet, res *Result, progress func(float64, string)) (map[int][]Finding, map[int]bool, error) {
	type group struct{ start, end int }
	var pending []group
	for start := 0; start < len(snippets); start += aiBatchSize {
		pending = append(pending, group{start, min(start+aiBatchSize, len(snippets))})
	}
	total := len(pending)
	wait := s.RetryWait
	if wait <= 0 {
		wait = aiRetryWait
	}
	findings := map[int][]Finding{}
	finished := 0
	for pass := 0; pass <= aiRetryPasses && len(pending) > 0; pass++ {
		if pass > 0 {
			progress(0.6+0.35*float64(finished)/float64(max(total, 1)), fmt.Sprintf("The AI is at its limit: %d groups go again in a minute", len(pending)))
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}
		var again []group
		for _, g := range pending {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			progress(0.6+0.35*float64(finished)/float64(max(total, 1)), fmt.Sprintf("The AI reads the descriptions (%d of %d)", finished+1, total))
			sys, prompt := BatchPrompt(snippets[g.start:g.end])
			text, err := s.Ask(ctx, sys, prompt)
			var list []Finding
			if err == nil {
				list, err = ParseBatch(text, g.end-g.start)
			}
			if err != nil {
				res.AIError = err.Error()
				again = append(again, g)
				continue
			}
			for _, f := range list {
				findings[g.start+f.I-1] = append(findings[g.start+f.I-1], f)
			}
			finished++
		}
		pending = again
	}
	unread := map[int]bool{}
	for _, g := range pending {
		res.AIFailed++
		for i := g.start; i < g.end; i++ {
			unread[i] = true
		}
	}
	if res.AIFailed == 0 {
		res.AIError = ""
	}
	if r := []rune(res.AIError); len(r) > 200 {
		res.AIError = string(r[:200])
	}
	return findings, unread, nil
}

func firstLine(s Snippet) string {
	if len(s.Lines) > 0 {
		return s.Lines[0]
	}
	return ""
}

// quoteOf keeps a quote only if the text really has it: an AI may rewrite.
func quoteOf(f Finding, s Snippet) string {
	q := strings.TrimSpace(f.Quote)
	if q != "" && strings.Contains(Fold(strings.Join(s.Lines, "\n")+"\n"+s.Video.Title), Fold(q)) {
		return q
	}
	return firstLine(s)
}
