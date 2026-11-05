package youtube

import (
	"context"
	"strings"
	"time"
)

// searchParamVideos filters a search to videos (relevance order, like a
// viewer's search).
const searchParamVideos = "EgIQAQ=="

// SearchRank returns the position (1 = first) of videoID in the YouTube
// search for query, looking at up to max results, or 0 when it is not
// among them. Shelves inside the results count as positions too, so the
// number is close to what a viewer sees, not exact.
func (c *Client) SearchRank(ctx context.Context, query, videoID string, max int) (int, error) {
	c.init()
	query = strings.TrimSpace(query)
	if query == "" || videoID == "" {
		return 0, nil
	}
	if max <= 0 {
		max = 50
	}
	seen := map[string]bool{}
	pos := 0
	body := map[string]any{"query": query, "params": searchParamVideos}
	for page := 0; page < 5 && pos < max; page++ {
		resp, err := c.innertube(ctx, "search", body)
		if err != nil {
			if page == 0 {
				return 0, err
			}
			break
		}
		items := collectVideoItems(resp, time.Now())
		for _, it := range items {
			if it.ID == "" || seen[it.ID] {
				continue
			}
			seen[it.ID] = true
			pos++
			if it.ID == videoID {
				return pos, nil
			}
			if pos >= max {
				return 0, nil
			}
		}
		tok := continuationToken(resp)
		if tok == "" || len(items) == 0 {
			break
		}
		body = map[string]any{"continuation": tok}
	}
	return 0, nil
}

// VideoHit is a video from a search.
type VideoHit struct {
	ID          string
	Title       string
	ChannelID   string
	ChannelName string
	Views       int64
	Published   time.Time // approximate ("3 days ago")
}

// SearchVideos returns videos for a search, up to max.
func (c *Client) SearchVideos(ctx context.Context, query string, max int) ([]VideoHit, error) {
	c.init()
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var out []VideoHit
	body := map[string]any{"query": query, "params": searchParamVideos}
	for page := 0; page < 3 && len(out) < max; page++ {
		resp, err := c.innertube(ctx, "search", body)
		if err != nil {
			if page == 0 {
				return nil, err
			}
			break
		}
		items := collectVideoItems(resp, time.Now())
		for _, it := range items {
			if it.ID == "" || seen[it.ID] || len(out) >= max {
				continue
			}
			seen[it.ID] = true
			out = append(out, VideoHit{ID: it.ID, Title: it.Title, ChannelID: it.ChannelID, ChannelName: it.ChannelName, Views: it.Views, Published: it.Published})
		}
		tok := continuationToken(resp)
		if tok == "" || len(items) == 0 {
			break
		}
		body = map[string]any{"continuation": tok}
	}
	return out, nil
}
