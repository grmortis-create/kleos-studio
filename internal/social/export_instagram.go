package social

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Instagram "Download your information" (JSON). File layouts seen 2021-2026:
//
//	personal_information/personal_information/personal_information.json  (2025+)
//	personal_information/personal_information.json                       (2023-24)
//	your_instagram_activity/media/posts_1.json, reels.json               (2025+; "content/" before)
//	connections/followers_and_following/followers_1.json, following.json (counted only)
//	logged_information/past_instagram_insights/posts.json, reels.json, audience_insights.json
//
// Files are recognized by name and by their root key, so the folder prefix
// and the export generation do not matter.

var rePostsFile = regexp.MustCompile(`^posts(_\d+)?\.json$`)
var reFollowersFile = regexp.MustCompile(`^followers(_\d+)?\.json$`)

// igWanted reports whether a ZIP entry may hold profile, posts or counts.
// Message folders and other private parts are never opened.
func igWanted(name string) bool {
	for _, private := range []string{"messages/", "inbox/", "message_requests/", "contacts/", "security_and_login", "ads_information/",
		"apps_and_websites", "autofill", "device_information", "information_about_you", "recent_searches", "link_history",
		"/likes/", "/saved/", "/comments/", "story_interactions"} {
		if strings.Contains(name, private) {
			return false
		}
	}
	base := path.Base(name)
	switch {
	case base == "personal_information.json", base == "reels.json", base == "following.json", base == "audience_insights.json":
		return true
	case rePostsFile.MatchString(base), reFollowersFile.MatchString(base):
		return true
	}
	return false
}

type igMediaItem struct {
	URI               string `json:"uri"`
	CreationTimestamp int64  `json:"creation_timestamp"`
	Title             string `json:"title"`
	MediaMetadata     *struct {
		Video *json.RawMessage `json:"video_metadata"`
	} `json:"media_metadata"`
}

type igPostItem struct {
	Title             string        `json:"title"`
	CreationTimestamp int64         `json:"creation_timestamp"`
	Media             []igMediaItem `json:"media"`
	// newer label_values form
	Timestamp   int64 `json:"timestamp"`
	LabelValues []struct {
		Label string `json:"label"`
		Value string `json:"value"`
	} `json:"label_values"`
}

type igStringValue struct {
	Href      string `json:"href"`
	Value     any    `json:"value"`
	Timestamp int64  `json:"timestamp"`
}

type igMapItem struct {
	Title          string                   `json:"title"`
	StringMapData  map[string]igStringValue `json:"string_map_data"`
	MediaMapData   map[string]igMediaItem   `json:"media_map_data"`
	StringListData []igStringValue          `json:"string_list_data"`
}

type igExport struct {
	acc       Account
	posts     map[string]*Post
	followers int64
	following int64
	insights  []igMapItem // organic_insights_posts / _reels rows
	reelRows  []igMapItem
	warnings  []string
}

func newIGExport() *igExport {
	return &igExport{acc: Account{Platform: Instagram}, posts: map[string]*Post{}}
}

func (x *igExport) warn(s string) {
	if len(x.warnings) < 8 {
		x.warnings = append(x.warnings, s)
	}
}

// label returns the value of the first matching label (case-insensitive,
// mojibake-repaired, several languages).
func label(m map[string]igStringValue, names ...string) (igStringValue, bool) {
	for k, v := range m {
		lk := strings.ToLower(strings.TrimSpace(fixMeta(k)))
		for _, n := range names {
			if lk == n {
				return v, true
			}
		}
	}
	return igStringValue{}, false
}

func strValue(v igStringValue) string {
	switch s := v.Value.(type) {
	case string:
		return strings.TrimSpace(fixMeta(s))
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64)
	}
	return ""
}

// Profile labels in the export language (English, Greek, French, German,
// Spanish, Italian, Dutch, Portuguese).
var (
	lblUsername = []string{"username", "όνομα χρήστη", "nom d'utilisateur", "nom d’utilisateur", "benutzername", "nombre de usuario", "nome utente", "gebruikersnaam", "nome de usuário", "nome de utilizador"}
	lblName     = []string{"name", "όνομα", "nom", "name (vollständig)", "nombre", "nome", "naam"}
	lblBio      = []string{"bio", "biography", "βιογραφικό", "βιογραφία", "biographie", "biografía", "biografia", "biografie"}
	lblWebsite  = []string{"website", "ιστότοπος", "ιστοσελίδα", "site web", "webseite", "sitio web", "sito web", "site"}
	lblPrivate  = []string{"private account", "ιδιωτικός λογαριασμός", "compte privé", "privates konto", "cuenta privada", "account privato", "privéaccount", "conta privada"}
)

// add reads one JSON file of the export.
func (x *igExport) add(base string, b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil
	}
	if b[0] == '[' {
		switch {
		case reFollowersFile.MatchString(base):
			var rows []json.RawMessage
			if json.Unmarshal(b, &rows) == nil {
				x.followers += int64(len(rows))
			}
			return nil
		default:
			var items []igPostItem
			if err := json.Unmarshal(b, &items); err != nil {
				return err
			}
			x.addPosts(items, "")
			return nil
		}
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(b, &root); err != nil {
		return err
	}
	for key, raw := range root {
		switch key {
		case "profile_user":
			var items []igMapItem
			if json.Unmarshal(raw, &items) == nil && len(items) > 0 {
				x.profile(items[0])
			}
		case "ig_reels_media":
			var items []igPostItem
			if json.Unmarshal(raw, &items) == nil {
				x.addPosts(items, KindReel)
			}
		case "relationships_followers":
			var rows []json.RawMessage
			if json.Unmarshal(raw, &rows) == nil {
				x.followers += int64(len(rows))
			}
		case "relationships_following":
			var rows []json.RawMessage
			if json.Unmarshal(raw, &rows) == nil {
				x.following += int64(len(rows))
			}
		case "organic_insights_posts":
			var rows []igMapItem
			if json.Unmarshal(raw, &rows) == nil {
				x.insights = append(x.insights, rows...)
			}
		case "organic_insights_reels":
			var rows []igMapItem
			if json.Unmarshal(raw, &rows) == nil {
				x.reelRows = append(x.reelRows, rows...)
			}
		case "organic_insights_audience":
			var rows []igMapItem
			if json.Unmarshal(raw, &rows) == nil {
				for _, r := range rows {
					if v, ok := label(r.StringMapData, "followers", "overall followers", "ακόλουθοι"); ok {
						if n, ok := countValue(v.Value); ok && n > x.acc.Followers {
							x.acc.Followers = n
						}
					}
				}
			}
		}
	}
	return nil
}

func (x *igExport) profile(it igMapItem) {
	m := it.StringMapData
	if v, ok := label(m, lblUsername...); ok {
		x.acc.Handle = NormalizeHandle(strValue(v))
	}
	if v, ok := label(m, lblName...); ok {
		x.acc.DisplayName = strValue(v)
	}
	if v, ok := label(m, lblBio...); ok {
		x.acc.Bio = strValue(v)
	}
	if v, ok := label(m, lblWebsite...); ok {
		x.acc.Website = strValue(v)
	}
	if v, ok := label(m, lblPrivate...); ok && strings.EqualFold(strValue(v), "true") {
		x.warn("the account is private: Instagram Search and Business Discovery cannot see it")
	}
	for k, v := range it.MediaMapData {
		if strings.Contains(strings.ToLower(fixMeta(k)), "photo") || strings.Contains(strings.ToLower(fixMeta(k)), "φωτογραφ") {
			if v.URI != "" {
				x.acc.HasPhoto = true
			}
		}
	}
	x.acc.ProfileURL = ProfileURL(Instagram, x.acc.Handle)
}

func isVideoURI(uri string) bool {
	switch strings.ToLower(path.Ext(uri)) {
	case ".mp4", ".mov", ".m4v", ".webm":
		return true
	}
	return false
}

func (x *igExport) addPosts(items []igPostItem, kind string) {
	for _, it := range items {
		if len(it.Media) == 0 && it.Title == "" {
			continue
		}
		ts := it.CreationTimestamp
		if ts == 0 {
			ts = it.Timestamp
		}
		caption := it.Title
		if len(it.Media) > 0 {
			if ts == 0 {
				ts = it.Media[0].CreationTimestamp
			}
			if caption == "" {
				caption = it.Media[0].Title
			}
		}
		draft := false
		for _, lv := range it.LabelValues {
			if strings.EqualFold(lv.Label, "draft") && strings.EqualFold(lv.Value, "true") {
				draft = true
			}
		}
		if ts == 0 || draft {
			continue
		}
		at := time.Unix(ts, 0).UTC()
		k := kind
		if k == "" {
			switch {
			case len(it.Media) > 1:
				k = KindCarousel
			case len(it.Media) == 1 && (isVideoURI(it.Media[0].URI) || (it.Media[0].MediaMetadata != nil && it.Media[0].MediaMetadata.Video != nil)):
				k = KindVideo
				if at.After(reelsOnly) {
					k = KindReel
				}
			default:
				k = KindImage
			}
		}
		id := timeID(at)
		if old, ok := x.posts[id]; ok {
			if old.Caption == "" {
				old.Caption = fixMeta(caption)
			}
			continue
		}
		x.posts[id] = &Post{ID: id, Platform: Instagram, Kind: k, Caption: fixMeta(caption), PostedAt: at, FetchedAt: time.Now().UTC()}
	}
}

// joinInsights adds the counts of the creator-insights files to the posts
// (joined by publication time).
func (x *igExport) joinInsights() {
	find := func(ts int64) *Post {
		if ts == 0 {
			return nil
		}
		if p, ok := x.posts[timeID(time.Unix(ts, 0))]; ok {
			return p
		}
		for _, p := range x.posts {
			if d := p.PostedAt.Unix() - ts; d < 120 && d > -120 {
				return p
			}
		}
		return nil
	}
	n := func(m map[string]igStringValue, names ...string) (int64, bool) {
		if v, ok := label(m, names...); ok {
			return countValue(v.Value)
		}
		return 0, false
	}
	for _, r := range x.insights {
		var ts int64
		if v, ok := label(r.StringMapData, "creation timestamp", "creation time"); ok {
			ts = v.Timestamp
		}
		for _, m := range r.MediaMapData {
			if ts == 0 {
				ts = m.CreationTimestamp
			}
		}
		p := find(ts)
		if p == nil {
			continue
		}
		likes, okL := n(r.StringMapData, "likes", "j'aime", "j’aime", "μου αρέσει")
		comments, okC := n(r.StringMapData, "comments", "commentaires", "σχόλια")
		if okL || okC {
			p.Likes, p.Comments, p.HasCounts = likes, comments, true
		}
		if v, ok := n(r.StringMapData, "accounts reached", "λογαριασμοί που προσεγγίστηκαν"); ok {
			p.Reach, p.HasInsights = v, true
		}
		if v, ok := n(r.StringMapData, "saves", "αποθηκεύσεις"); ok {
			p.Saves = v
		}
		if v, ok := n(r.StringMapData, "shares", "κοινοποιήσεις"); ok {
			p.Shares = v
		}
	}
	for _, r := range x.reelRows {
		var ts int64
		if v, ok := label(r.StringMapData, "upload timestamp", "creation timestamp"); ok {
			ts = v.Timestamp
		}
		p := find(ts)
		if p == nil {
			continue
		}
		p.Kind = KindReel
		likes, okL := n(r.StringMapData, "instagram likes", "likes")
		comments, okC := n(r.StringMapData, "instagram comments", "comments")
		if okL || okC {
			p.Likes, p.Comments, p.HasCounts = likes, comments, true
		}
		if v, ok := n(r.StringMapData, "instagram plays", "plays", "views"); ok {
			p.Views = v
		}
		if v, ok := n(r.StringMapData, "accounts reached"); ok {
			p.Reach, p.HasInsights = v, true
		}
		if v, ok := n(r.StringMapData, "instagram saves", "saves"); ok {
			p.Saves = v
		}
		if v, ok := n(r.StringMapData, "instagram shares", "shares"); ok {
			p.Shares = v
		}
		if v, ok := label(r.StringMapData, "duration"); ok {
			p.DurationSec = durationValue(strValue(v))
		}
		if p.Caption == "" {
			if v, ok := label(r.StringMapData, "caption"); ok {
				p.Caption = strValue(v)
			}
		}
	}
}

func (x *igExport) result() *Fetched {
	x.joinInsights()
	if x.followers > 0 && x.acc.Followers == 0 {
		x.acc.Followers = x.followers
	}
	x.acc.Following = x.following
	f := &Fetched{Account: x.acc, Warnings: x.warnings}
	for _, p := range x.posts {
		f.Posts = append(f.Posts, *p)
	}
	sort.Slice(f.Posts, func(i, j int) bool { return f.Posts[i].PostedAt.After(f.Posts[j].PostedAt) })
	if f.Account.Handle != "" {
		f.Account.Posts = int64(len(f.Posts)) // a complete export (a split part has no profile)
	}
	return f
}
