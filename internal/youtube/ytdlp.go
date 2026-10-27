package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ytdlpInfo is the subset of `yt-dlp -J` output we use.
type ytdlpInfo struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Tags         []string `json:"tags"`
	Categories   []string `json:"categories"`
	Duration     float64  `json:"duration"`
	ViewCount    int64    `json:"view_count"`
	LikeCount    *int64   `json:"like_count"`
	CommentCount *int64   `json:"comment_count"`
	UploadDate   string   `json:"upload_date"` // YYYYMMDD
	Timestamp    int64    `json:"timestamp"`
	ChannelID    string   `json:"channel_id"`
	Channel      string   `json:"channel"`
	Thumbnail    string   `json:"thumbnail"`
	LiveStatus   string   `json:"live_status"` // not_live | is_live | was_live | is_upcoming | post_live
	WasLive      bool     `json:"was_live"`
	Language     string   `json:"language"`
	MediaType    string   `json:"media_type"` // "short" in recent versions
	WebpageURL   string   `json:"webpage_url"`
}

// ytdlpVideo is the last-resort fallback for one video's metadata:
// `yt-dlp -J --skip-download <url>`.
func (c *Client) ytdlpVideo(ctx context.Context, id string) (*playerInfo, error) {
	path := strings.TrimSpace(c.cfg.YtDlpPath)
	if path == "" {
		return nil, fmt.Errorf("youtube: yt-dlp not configured")
	}
	if lp, err := exec.LookPath(path); err == nil {
		path = lp
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, path, "-J", "--skip-download", "--no-warnings", "--no-playlist",
		"https://www.youtube.com/watch?v="+id)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if strings.Contains(msg, "Video unavailable") || strings.Contains(msg, "Private video") {
			return nil, fmt.Errorf("%w: video %s: %s", ErrNotFound, id, truncate(msg, 200))
		}
		return nil, fmt.Errorf("youtube: yt-dlp %s: %w: %s", id, err, truncate(msg, 300))
	}
	return parseYtdlp(stdout.Bytes())
}

func parseYtdlp(data []byte) (*playerInfo, error) {
	var in ytdlpInfo
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, fmt.Errorf("youtube: decode yt-dlp output: %w", err)
	}
	if !IsVideoID(in.ID) {
		return nil, fmt.Errorf("youtube: yt-dlp output has no video id")
	}
	p := &playerInfo{
		ID:          in.ID,
		ChannelID:   in.ChannelID,
		Author:      in.Channel,
		Title:       in.Title,
		Description: in.Description,
		Keywords:    append([]string{}, in.Tags...),
		TagsKnown:   in.Tags != nil,
		Length:      int(in.Duration + 0.5),
		Views:       in.ViewCount,
		Thumb:       cleanThumb(in.Thumbnail),
		AudioLang:   in.Language,
		Source:      "ytdlp",
	}
	if in.LikeCount != nil {
		p.Likes, p.LikesKnown = *in.LikeCount, true
	}
	if in.CommentCount != nil {
		p.Comments, p.CommentsKnown = *in.CommentCount, true
	}
	if len(in.Categories) > 0 {
		p.Category = in.Categories[0]
	}
	switch in.LiveStatus {
	case "is_live":
		p.IsLive, p.IsLiveContent = true, true
	case "was_live", "post_live":
		p.IsLiveContent = true
	case "is_upcoming":
		p.IsUpcoming = true
	}
	if in.Timestamp > 0 {
		p.Published = time.Unix(in.Timestamp, 0).UTC()
	} else if t, ok := parseYTTime(in.UploadDate); ok {
		p.Published = t
	}
	if in.MediaType == "short" || strings.Contains(in.WebpageURL, "/shorts/") {
		p.Canonical = "https://www.youtube.com/shorts/" + in.ID
	}
	return p, nil
}
