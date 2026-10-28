package social

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

// TikTok "Download your data" (JSON: user_data_tiktok.json, older
// user_data.json). The section names changed several times (2024: "Profile",
// "Video", "Activity"; 2025: "Post", "Your Activity"; 2026: "Profile And
// Settings"), so the parser looks for the leaf keys anywhere in the tree:
//
//	ProfileMap                      the profile (userName, bioDescription, ...)
//	VideoList under Posts / Videos  the creator's own posts
//	FansList / Following            counted only
//
// Private sections are skipped without being decoded.

// ttPrivate are sections that are never descended into.
var ttPrivate = toSet(
	"direct message", "direct messages", "comment", "comments", "ads and data", "tiktok shop", "tiktok shopping",
	"income plus wallet transactions", "income+ wallet", "tiktok live", "app settings", "location review", "poi review",
	"likes and favorites", "like list", "favorite videos", "favorite sounds", "favorite hashtags", "favorite effects",
	"watch history", "video browsing history", "searches", "search history", "share history", "login history", "status",
	"most recent location data", "purchases", "autofill", "block list", "off tiktok activity", "settings", "ai-moji",
	"recently deleted posts", "chat history", "group chat", "hashtag", "profileviews", "profile views",
)

type ttExport struct {
	acc       Account
	posts     []Post
	fans      int64
	following int64
	found     bool
}

var reTTVideoID = regexp.MustCompile(`/video/(\d{8,})`)

func parseTikTok(b []byte) (*Fetched, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] != '{' {
		return nil, errors.New("tiktok: the data file is not a JSON object")
	}
	x := &ttExport{acc: Account{Platform: TikTok}}
	if err := x.walk(json.RawMessage(b), "", 0); err != nil {
		return nil, err
	}
	if !x.found {
		return nil, ErrNoExportData
	}
	if x.acc.Followers == 0 && x.fans > 0 {
		x.acc.Followers = x.fans
	}
	if x.acc.Following == 0 && x.following > 0 {
		x.acc.Following = x.following
	}
	if x.acc.Handle != "" {
		x.acc.Posts = int64(len(x.posts))
	}
	return &Fetched{Account: x.acc, Posts: x.posts}, nil
}

// walk descends into objects only, skipping private sections.
func (x *ttExport) walk(raw json.RawMessage, parent string, depth int) error {
	raw = bytes.TrimSpace(raw)
	if depth > 6 || len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		if depth == 0 {
			return err
		}
		return nil
	}
	for key, v := range obj {
		lk := strings.ToLower(strings.TrimSpace(key))
		if ttPrivate[lk] {
			continue
		}
		switch key {
		case "ProfileMap":
			x.profile(v)
			continue
		case "VideoList", "PostList", "Videos List":
			if p := strings.ToLower(parent); p == "posts" || p == "videos" || p == "post" || p == "video" {
				x.videos(v)
			}
			continue
		case "FansList":
			x.fans = max(x.fans, countArray(v))
			continue
		case "Following":
			if bytes.HasPrefix(bytes.TrimSpace(v), []byte("[")) {
				x.following = max(x.following, countArray(v))
				continue
			}
		}
		if err := x.walk(v, key, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func countArray(raw json.RawMessage) int64 {
	var rows []json.RawMessage
	if json.Unmarshal(raw, &rows) != nil {
		return 0
	}
	return int64(len(rows))
}

func (x *ttExport) profile(raw json.RawMessage) {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&m) != nil {
		return
	}
	x.found = true
	str := func(keys ...string) string {
		for _, k := range keys {
			if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		return ""
	}
	num := func(keys ...string) int64 {
		for _, k := range keys {
			if n, ok := countValue(m[k]); ok {
				return n
			}
		}
		return 0
	}
	// Only public profile fields; e-mail, phone, birth date and region are ignored.
	x.acc.Handle = NormalizeHandle(str("userName", "username", "UserName"))
	x.acc.DisplayName = str("displayName", "nickName", "nickname", "DisplayName")
	x.acc.Bio = str("bioDescription", "BioDescription", "bio")
	x.acc.Followers = num("followerCount", "FollowerCount", "followersCount")
	x.acc.Following = num("followingCount", "FollowingCount")
	x.acc.Likes = num("likesReceived", "LikesReceived", "likesCount")
	if str("profilePhoto", "ProfilePhoto", "profileVideo") != "" {
		x.acc.HasPhoto = true
	}
	x.acc.Website = str("website", "Website", "websiteLink", "youtubeLink")
	x.acc.ProfileURL = ProfileURL(TikTok, x.acc.Handle)
}

func (x *ttExport) videos(raw json.RawMessage) {
	var rows []map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&rows) != nil {
		return // null or not a list
	}
	x.found = true
	now := time.Now().UTC()
	for _, r := range rows {
		str := func(keys ...string) string {
			for _, k := range keys {
				if s, ok := r[k].(string); ok {
					return strings.TrimSpace(s)
				}
			}
			return ""
		}
		at := ttDate(str("Date", "date"))
		if at.IsZero() {
			continue
		}
		link := str("Link", "VideoLink", "link")
		p := Post{Platform: TikTok, Kind: KindVideo, Caption: str("Title", "title", "Description", "VideoDescription", "Caption"),
			PostedAt: at, FetchedAt: now}
		if m := reTTVideoID.FindStringSubmatch(link); m != nil {
			p.ID = m[1]
			if !strings.Contains(link, "x-tos-") && !strings.Contains(link, "/storage/") {
				p.Permalink = link
			}
		} else {
			p.ID = timeID(at)
		}
		if n, ok := countValue(r["Likes"]); ok {
			p.Likes = n // views are not in the export: HasCounts stays false
		}
		x.posts = append(x.posts, p)
	}
}

// ttDate parses "2025-10-27 17:46:03" (UTC), optionally with " UTC".
func ttDate(s string) time.Time {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "UTC"))
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
