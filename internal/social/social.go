// Package social collects and scores the Instagram and TikTok presence of a
// creator: the profile, the latest posts and, when the creator connected the
// account, private insights.
//
// Data comes from five sources, each one a small client in this package:
//
//   - Instagram API with Instagram Login (OAuth, the creator's own
//     Business/Creator account): profile, media and insights.
//   - Instagram Business Discovery (public data of any professional account,
//     read through the agency's own Facebook-Login account).
//   - TikTok Login Kit for Desktop (OAuth with PKCE): profile and videos.
//   - The "Download your information / data" exports of both apps (ZIP or
//     JSON), which need no developer app at all.
//   - Manual entry.
//
// Score rates everything on the same 1-10 scale as the YouTube rubric
// (internal/scoring): 1 + 9·r^1.5 with gates for failed high-impact rules.
package social

import (
	"strings"
	"time"
	"unicode/utf8"

	"kleos/internal/model"
)

// Platforms.
const (
	Instagram = model.PlatInstagram
	TikTok    = model.PlatTikTok
)

// ValidPlatform reports whether p is a platform this package handles.
func ValidPlatform(p string) bool { return p == Instagram || p == TikTok }

// Data sources of an account or post.
const (
	SourceOAuth     = "oauth"
	SourceDiscovery = "discovery"
	SourceImport    = "import"
	SourceManual    = "manual"
)

// Post kinds.
const (
	KindReel     = "reel"
	KindVideo    = "video"
	KindCarousel = "carousel"
	KindImage    = "image"
	KindStory    = "story"
)

// Account types (normalized).
const (
	TypeBusiness = "business"
	TypeCreator  = "creator"
	TypePersonal = "personal"
)

// Platform limits used by the rubric, the manual editor and the AI prompts.
const (
	IGBioMax       = 150  // help.instagram.com/728994388226960
	IGCaptionMax   = 2200 // Instagram Graph API media reference
	IGHashtagMax   = 5    // hard cap since 2025-12-18
	IGLinksMax     = 5    // links in bio (2023-04-18)
	TTBioMax       = 80   // TikTok support FAQ 7096681482017692162
	TTCaptionAPI   = 2200 // Content Posting API (UTF-16 units)
	TTCaptionApp   = 4000 // in-app caption limit
	TTHashtagMax   = 5    // enforced cap (2025-08)
	TTNicknameMax  = 30
	TTUsernameMax  = 24
	TTLinkFollower = 1000 // followers needed for a website link (personal accounts)
)

// Account is a creator's profile on one platform.
type Account struct {
	CreatorID      int64            `json:"creatorId"`
	Platform       string           `json:"platform"`             // instagram | tiktok
	PlatformID     string           `json:"platformId,omitempty"` // IG user id / TikTok open_id
	Handle         string           `json:"handle"`               // without "@"
	DisplayName    string           `json:"displayName"`
	Bio            string           `json:"bio"`
	Website        string           `json:"website"` // link in bio (the first one)
	AvatarURL      string           `json:"avatarUrl"`
	HasPhoto       bool             `json:"hasPhoto,omitempty"` // a profile photo exists (export / manual, no URL)
	ProfileURL     string           `json:"profileUrl"`
	Followers      int64            `json:"followers"` // 0 = unknown
	Following      int64            `json:"following"`
	Posts          int64            `json:"posts"`
	Likes          int64            `json:"likes,omitempty"` // TikTok: total likes received
	Verified       bool             `json:"verified"`
	AccountType    string           `json:"accountType,omitempty"` // business | creator | personal ("" = unknown)
	Source         string           `json:"source"`                // oauth | discovery | import | manual
	Connected      bool             `json:"connected"`             // an OAuth token is stored
	TokenExpiresAt *time.Time       `json:"tokenExpiresAt,omitempty"`
	Insights       *AccountInsights `json:"insights,omitempty"`
	Manual         []string         `json:"manual,omitempty"` // fields last entered by hand
	LastError      string           `json:"lastError,omitempty"`
	FetchedAt      time.Time        `json:"fetchedAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

// AccountInsights are account-level totals of a window (Instagram Login).
type AccountInsights struct {
	Days              int       `json:"days"`
	Since             time.Time `json:"since"`
	Until             time.Time `json:"until"`
	Reach             int64     `json:"reach"`
	Views             int64     `json:"views"`
	AccountsEngaged   int64     `json:"accountsEngaged"`
	TotalInteractions int64     `json:"totalInteractions"`
}

// Post is one post, reel or video.
type Post struct {
	ID            string    `json:"id"`
	Platform      string    `json:"platform"`
	Kind          string    `json:"kind"` // reel | video | carousel | image | story
	Caption       string    `json:"caption"`
	NoCaption     bool      `json:"noCaption,omitempty"` // the source did not provide the caption (unknown, not empty)
	Permalink     string    `json:"permalink,omitempty"`
	CoverURL      string    `json:"coverUrl,omitempty"`
	DurationSec   float64   `json:"durationSec,omitempty"`
	Width         int       `json:"width,omitempty"`
	Height        int       `json:"height,omitempty"`
	SizeFromCover bool      `json:"sizeFromCover,omitempty"` // width/height measured on the cover image
	PostedAt      time.Time `json:"postedAt"`
	Views         int64     `json:"views"`
	Reach         int64     `json:"reach"`
	Likes         int64     `json:"likes"`
	Comments      int64     `json:"comments"`
	Shares        int64     `json:"shares"`
	Saves         int64     `json:"saves"`
	AvgWatchSec   float64   `json:"avgWatchSec,omitempty"`
	TotalWatchSec float64   `json:"totalWatchSec,omitempty"`
	HasCounts     bool      `json:"hasCounts"`   // public counts (likes, comments, views) are known
	HasInsights   bool      `json:"hasInsights"` // private insights (reach, shares, saves, watch time) are known
	Source        string    `json:"source"`
	FetchedAt     time.Time `json:"fetchedAt"`
}

// IsVideo reports whether the post is a reel or video.
func (p *Post) IsVideo() bool { return p.Kind == KindReel || p.Kind == KindVideo }

// Fetched is what a data source returns for one account.
type Fetched struct {
	Account Account
	Posts   []Post
	// Warnings are non-fatal problems (a metric Instagram refused, a file of
	// the export that could not be read ...).
	Warnings []string
	// NoCaptions: the source did not return captions (Instagram Login on
	// some API versions); stored captions are kept.
	NoCaptions bool
}

// Merge applies a fresh fetch onto the stored account: values the source
// provides win, empty values keep what was stored (a data export has no
// follower count, Business Discovery has no account type ...).
func Merge(old *Account, in Account) Account {
	if old == nil {
		return in
	}
	out := *old
	set := func(dst *string, v string) {
		if strings.TrimSpace(v) != "" {
			*dst = v
		}
	}
	setN := func(dst *int64, v int64) {
		if v > 0 {
			*dst = v
		}
	}
	set(&out.PlatformID, in.PlatformID)
	set(&out.Handle, in.Handle)
	set(&out.DisplayName, in.DisplayName)
	set(&out.Bio, in.Bio)
	set(&out.Website, in.Website)
	set(&out.AvatarURL, in.AvatarURL)
	set(&out.ProfileURL, in.ProfileURL)
	set(&out.AccountType, in.AccountType)
	setN(&out.Followers, in.Followers)
	setN(&out.Following, in.Following)
	setN(&out.Posts, in.Posts)
	setN(&out.Likes, in.Likes)
	if in.Verified {
		out.Verified = true
	}
	if in.HasPhoto {
		out.HasPhoto = true
	}
	if in.Insights != nil {
		out.Insights = in.Insights
	}
	if in.Source != "" {
		out.Source = in.Source
	}
	out.Platform = in.Platform
	out.CreatorID = in.CreatorID
	out.FetchedAt = in.FetchedAt
	out.LastError = in.LastError
	out.Manual = nil // fetched values replace hand-typed ones
	return out
}

// MergePosts keeps stored insights and counts when a fresh source has fewer
// details (an export has no likes, Business Discovery no reach ...).
func MergePosts(old map[string]Post, in []Post) []Post {
	out := make([]Post, 0, len(in))
	for _, p := range in {
		if o, ok := old[p.ID]; ok {
			if !p.HasCounts && o.HasCounts {
				p.Views, p.Likes, p.Comments, p.Shares, p.HasCounts = o.Views, o.Likes, o.Comments, o.Shares, true
			}
			if !p.HasInsights && o.HasInsights {
				p.Reach, p.Saves, p.AvgWatchSec, p.TotalWatchSec, p.HasInsights = o.Reach, o.Saves, o.AvgWatchSec, o.TotalWatchSec, true
				if o.Shares > p.Shares {
					p.Shares = o.Shares
				}
				if o.Views > p.Views {
					p.Views = o.Views
				}
			}
			if p.NoCaption && !o.NoCaption {
				p.Caption, p.NoCaption = o.Caption, false
			}
			if p.DurationSec == 0 {
				p.DurationSec = o.DurationSec
			}
			if p.Width == 0 && o.Width > 0 {
				p.Width, p.Height, p.SizeFromCover = o.Width, o.Height, o.SizeFromCover
			}
			if p.Permalink == "" {
				p.Permalink = o.Permalink
			}
		}
		out = append(out, p)
	}
	return out
}

// NormalizeHandle returns a handle without "@", spaces and URL parts, lower
// case ("@Nikos.Cooks " -> "nikos.cooks", "instagram.com/nikos/" -> "nikos").
func NormalizeHandle(h string) string {
	h = strings.TrimSpace(h)
	low := strings.ToLower(h)
	for _, p := range []string{"https://", "http://", "www.", "instagram.com/", "tiktok.com/"} {
		if strings.HasPrefix(low, p) {
			h, low = h[len(p):], low[len(p):]
		}
	}
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(h), "@"))
}

// ProfileURL is the public profile address of a handle.
func ProfileURL(platform, handle string) string {
	h := NormalizeHandle(handle)
	if h == "" {
		return ""
	}
	if platform == TikTok {
		return "https://www.tiktok.com/@" + h
	}
	return "https://www.instagram.com/" + h + "/"
}

// BioLimit is the bio length limit of a platform.
func BioLimit(platform string) int {
	if platform == TikTok {
		return TTBioMax
	}
	return IGBioMax
}

// CaptionLimit is the caption length limit of a platform (TikTok: the API
// limit, which is lower than the in-app one).
func CaptionLimit(platform string) int {
	if platform == TikTok {
		return TTCaptionAPI
	}
	return IGCaptionMax
}

// HashtagLimit is the hashtag cap of a platform.
func HashtagLimit(platform string) int {
	if platform == TikTok {
		return TTHashtagMax
	}
	return IGHashtagMax
}

// Runes counts characters the way the apps show them (code points).
func Runes(s string) int { return utf8.RuneCountInString(s) }

// UTF16Len counts UTF-16 code units (TikTok's API counts these: Greek letters
// are 1 unit, most emoji 2).
func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func trimRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
