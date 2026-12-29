// Package model holds the shared data shapes of ViewForge.
//
// Every package (store, api, scoring, youtube, analysis, ai, creative) speaks
// these types, and the web UI mirrors them in web/src/lib/types.ts. Treat this
// file as a contract: add fields if needed, never rename or remove them.
package model

import (
	"encoding/json"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Elements & score bands
// ---------------------------------------------------------------------------

const (
	ElTitle       = "title"
	ElDescription = "description"
	ElTags        = "tags"
	ElThumbnail   = "thumbnail"
	ElLinks       = "links"
	ElChannel     = "channel"
)

// VideoElements is the fixed display order of the per-video elements.
var VideoElements = []string{ElTitle, ElThumbnail, ElDescription, ElTags, ElLinks}

// Score bands (status palette in the UI: good / warning / serious / critical).
const (
	BandGood     = "good"     // 8.0 - 10   "Optimized"
	BandWarning  = "warning"  // 6.0 - 7.9  "Decent"
	BandSerious  = "serious"  // 4.0 - 5.9  "Needs work"
	BandCritical = "critical" // 1.0 - 3.9  "Critical"
)

// Check statuses and impacts.
const (
	CheckPass = "pass"
	CheckWarn = "warn"
	CheckFail = "fail"
	CheckInfo = "info"

	ImpactHigh   = "high"
	ImpactMedium = "medium"
	ImpactLow    = "low"
)

// Check is one rule evaluated against one element.
type Check struct {
	ID     string  `json:"id"`               // stable rule id, e.g. "title.length"
	Label  string  `json:"label"`            // short human label
	Status string  `json:"status"`           // pass | warn | fail | info
	Impact string  `json:"impact"`           // high | medium | low
	Detail string  `json:"detail,omitempty"` // what we measured ("68 characters")
	Fix    string  `json:"fix,omitempty"`    // concrete action when not passing
	Points float64 `json:"points"`           // points earned
	Max    float64 `json:"max"`              // points possible
}

// ElementScore is the 1-10 rating of one element (title, thumbnail ...).
type ElementScore struct {
	Element   string  `json:"element"`
	Score     float64 `json:"score"`     // 1.0 - 10.0, one decimal
	Available bool    `json:"available"` // false when the data is missing (e.g. tags hidden)
	Grade     string  `json:"grade"`     // A+ A B C D F
	Band      string  `json:"band"`      // good | warning | serious | critical
	Summary   string  `json:"summary"`   // one-line verdict
	Checks    []Check `json:"checks"`
}

// VideoScores is the full audit of one video.
type VideoScores struct {
	Overall     float64      `json:"overall"` // weighted 1-10
	Band        string       `json:"band"`
	Title       ElementScore `json:"title"`
	Description ElementScore `json:"description"`
	Tags        ElementScore `json:"tags"`
	Thumbnail   ElementScore `json:"thumbnail"`
	Links       ElementScore `json:"links"`
	Version     int          `json:"version"` // scoring engine version that produced it
}

// IssueAgg is one rule that fails across many videos of a channel.
type IssueAgg struct {
	CheckID string `json:"checkId"`
	Element string `json:"element"`
	Label   string `json:"label"`
	Impact  string `json:"impact"`
	Count   int    `json:"count"` // videos failing / warning
	Total   int    `json:"total"` // videos evaluated
	Fix     string `json:"fix"`
}

// ChannelScores is the aggregated rating of a creator.
type ChannelScores struct {
	Overall        float64      `json:"overall"`
	Band           string       `json:"band"`
	Title          float64      `json:"title"`
	Description    float64      `json:"description"`
	Tags           float64      `json:"tags"`
	Thumbnail      float64      `json:"thumbnail"`
	Links          float64      `json:"links"`
	Channel        float64      `json:"channel"` // channel-level element (about, links, branding, cadence)
	ChannelElement ElementScore `json:"channelElement"`
	VideosAnalyzed int          `json:"videosAnalyzed"`
	Content        string       `json:"content,omitempty"` // what the last audit read: videos | shorts | both
	IssueCount     int          `json:"issueCount"`        // failing checks over all videos
	TopIssues      []IssueAgg   `json:"topIssues"`         // sorted by impact * count
	Distribution   []int        `json:"distribution"`
	// Distribution has 10 buckets: index i counts videos with overall in [i+1, i+2).
}

// Rule documents one scoring rule for the Methodology page.
type Rule struct {
	ID        string   `json:"id"`
	Element   string   `json:"element"`
	Label     string   `json:"label"`
	Impact    string   `json:"impact"`
	Weight    float64  `json:"weight"`        // max points inside its element
	Rationale string   `json:"rationale"`     // why it matters
	Pass      string   `json:"pass"`          // what "pass" means (thresholds)
	Fix       string   `json:"fix,omitempty"` // generic fix when the rule fails
	Sources   []Source `json:"sources"`
}

// Source is a research citation.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ---------------------------------------------------------------------------
// Socials & links
// ---------------------------------------------------------------------------

// Social platform ids.
const (
	PlatInstagram = "instagram"
	PlatTikTok    = "tiktok"
	PlatFacebook  = "facebook"
	PlatX         = "x"
	PlatThreads   = "threads"
	PlatYouTube   = "youtube"
	PlatDiscord   = "discord"
	PlatTwitch    = "twitch"
	PlatKick      = "kick"
	PlatPatreon   = "patreon"
	PlatSpotify   = "spotify"
	PlatLinkedIn  = "linkedin"
	PlatSnapchat  = "snapchat"
	PlatPinterest = "pinterest"
	PlatTelegram  = "telegram"
	PlatWhatsApp  = "whatsapp"
	PlatLinktree  = "linktree"
	PlatEmail     = "email"
	PlatWebsite   = "website"
	PlatShop      = "shop"
	PlatOther     = "other"
)

// SocialLink is one link found or configured for a creator.
type SocialLink struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
	Handle   string `json:"handle,omitempty"`
	Label    string `json:"label,omitempty"`
	Source   string `json:"source"` // about | description | manual | ai
}

// SocialProfile is the canonical set of socials we want in every description:
// platform id -> URL (or mailto:). Edited by the user on the creator profile.
type SocialProfile map[string]string

// LinkHealth is the result of an HTTP check of one URL.
type LinkHealth struct {
	URL        string    `json:"url"`
	Status     int       `json:"status"` // HTTP status, 0 = network error
	OK         bool      `json:"ok"`
	FinalURL   string    `json:"finalUrl,omitempty"`
	Redirects  int       `json:"redirects"`
	Error      string    `json:"error,omitempty"`
	ResponseMs int       `json:"responseMs"`
	CheckedAt  time.Time `json:"checkedAt"`
}

// ---------------------------------------------------------------------------
// Thumbnails
// ---------------------------------------------------------------------------

// Box is a normalized rectangle (0-1 of width / height).
type Box struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// ThumbMetrics are computed image statistics of a thumbnail.
type ThumbMetrics struct {
	URL            string    `json:"url"`
	Variant        string    `json:"variant"` // maxres | sd | hq | mq | default | generated
	Width          int       `json:"width"`
	Height         int       `json:"height"`
	AspectRatio    float64   `json:"aspectRatio"`
	CustomLikely   bool      `json:"customLikely"`  // not one of YouTube's auto-generated frames (hq1-hq3)
	CustomKnown    bool      `json:"customKnown"`   // the auto frames could be compared (false = unknown)
	FrameDistance  int       `json:"frameDistance"` // dHash distance to the closest auto frame (-1 = unknown)
	Brightness     float64   `json:"brightness"`    // 0-1 mean luma
	Contrast       float64   `json:"contrast"`      // 0-1 RMS contrast of luma
	Colorfulness   float64   `json:"colorfulness"`  // Hasler-Suesstrunk M (0 - ~150)
	Saturation     float64   `json:"saturation"`    // 0-1 mean HSV saturation
	Sharpness      float64   `json:"sharpness"`     // 0-1 normalized Laplacian variance
	EdgeDensity    float64   `json:"edgeDensity"`   // 0-1 share of edge pixels
	Entropy        float64   `json:"entropy"`       // 0-8 bits (luma histogram)
	Clutter        float64   `json:"clutter"`       // 0-1 visual complexity estimate
	TextCoverage   float64   `json:"textCoverage"`  // 0-1 estimated share of text-like regions
	TextBoxes      []Box     `json:"textBoxes,omitempty"`
	TextHeight     float64   `json:"textHeight"`  // tallest text line / image height (0-1), 0 when no text
	TextLines      int       `json:"textLines"`   // text rows detected
	TextCenterX    float64   `json:"textCenterX"` // area-weighted centroid of the text boxes (0-1), 0 when no text
	TextCenterY    float64   `json:"textCenterY"`
	FaceCount      int       `json:"faceCount"`
	FaceArea       float64   `json:"faceArea"` // largest face area ratio 0-1
	Faces          []Box     `json:"faces,omitempty"`
	FaceCenterX    float64   `json:"faceCenterX"` // center of the largest face (0-1), 0 when no face
	FaceCenterY    float64   `json:"faceCenterY"`
	SubjectFocus   float64   `json:"subjectFocus"`   // 0-1 how concentrated the salient region is
	MobileContrast float64   `json:"mobileContrast"` // contrast after downscale to 168x94
	DominantColors []string  `json:"dominantColors"` // hex, most dominant first
	DHash          string    `json:"dhash"`          // 64-bit perceptual hash, hex
	AnalyzedAt     time.Time `json:"analyzedAt"`
}

// ---------------------------------------------------------------------------
// Creators & videos
// ---------------------------------------------------------------------------

// Pipeline statuses for creators (CRM).
const (
	StatusLead        = "lead"
	StatusContacted   = "contacted"
	StatusNegotiating = "negotiating"
	StatusClient      = "client"
	StatusPaused      = "paused"
	StatusLost        = "lost"
)

// FixGoals says what we must fix for a creator.
type FixGoals struct {
	Titles       bool   `json:"titles"`
	Descriptions bool   `json:"descriptions"`
	Tags         bool   `json:"tags"`
	Thumbnails   bool   `json:"thumbnails"`
	Links        bool   `json:"links"`
	Channel      bool   `json:"channel"`
	Priority     string `json:"priority"` // low | normal | high | urgent
	Deadline     string `json:"deadline,omitempty"`
	Notes        string `json:"notes,omitempty"`
}

// Creator is a YouTube channel we track or discovered.
type Creator struct {
	ID             int64         `json:"id"`
	ChannelID      string        `json:"channelId"`
	Handle         string        `json:"handle"`
	Title          string        `json:"title"`
	Description    string        `json:"description"`
	Country        string        `json:"country"`
	Language       string        `json:"language"`   // el | en | mixed | other
	GreekRatio     float64       `json:"greekRatio"` // 0-1 share of Greek script in titles + descriptions
	AvatarURL      string        `json:"avatarUrl"`
	BannerURL      string        `json:"bannerUrl"`
	Subscribers    int64         `json:"subscribers"`
	TotalViews     int64         `json:"totalViews"`
	VideoCount     int64         `json:"videoCount"`
	JoinedAt       *time.Time    `json:"joinedAt,omitempty"`
	Keywords       []string      `json:"keywords"` // channel keywords (branding settings)
	Links          []SocialLink  `json:"links"`    // official links from the About section
	Emails         []string      `json:"emails"`   // public contact emails found
	Category       string        `json:"category"` // niche, e.g. gaming, food, tech
	Tracked        bool          `json:"tracked"`  // in our workspace
	Source         string        `json:"source"`   // manual | discovery | import | mcp
	Status         string        `json:"status"`   // pipeline status
	Labels         []string      `json:"labels"`
	Notes          string        `json:"notes"`
	Goals          FixGoals      `json:"goals"`
	Socials        SocialProfile `json:"socials"` // canonical socials for descriptions
	Scores         ChannelScores `json:"scores"`
	Opportunity    float64       `json:"opportunity"` // 0-100 lead value (big audience + weak optimization)
	UploadsPerWeek float64       `json:"uploadsPerWeek"`
	LastUploadAt   *time.Time    `json:"lastUploadAt,omitempty"`
	MedianViews    int64         `json:"medianViews"`
	OwnerID        int64         `json:"ownerId"`                // team member responsible
	AuditContent   string        `json:"auditContent,omitempty"` // videos | shorts | both ("" = studio default)
	AuditVideos    int           `json:"auditVideos,omitempty"`  // uploads per audit (0 = studio default)
	// Agreement: what the agency may change on this channel (nil = everything).
	Agreement *Agreement `json:"agreement,omitempty"`
	// SponsorOK: the creator agreed that the agency sends their numbers to sponsors.
	SponsorOK   bool       `json:"sponsorOk,omitempty"`
	LastAuditAt *time.Time `json:"lastAuditAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// Video is one upload with its audit.
type Video struct {
	ID              string        `json:"id"` // YouTube video id
	CreatorID       int64         `json:"creatorId"`
	ChannelID       string        `json:"channelId"`
	Title           string        `json:"title"`
	Description     string        `json:"description"`
	Tags            []string      `json:"tags"`
	TagsKnown       bool          `json:"tagsKnown"` // false if the source could not read tags
	PublishedAt     time.Time     `json:"publishedAt"`
	DurationSec     int           `json:"durationSec"`
	IsShort         bool          `json:"isShort"`
	IsLive          bool          `json:"isLive"`
	Views           int64         `json:"views"`
	Likes           int64         `json:"likes"`
	Comments        int64         `json:"comments"`
	ThumbnailURL    string        `json:"thumbnailUrl"`
	CategoryID      string        `json:"categoryId"`
	DefaultLanguage string        `json:"defaultLanguage"`
	AudioLanguage   string        `json:"audioLanguage"`
	HasCaptions     bool          `json:"hasCaptions"`
	MadeForKids     bool          `json:"madeForKids"`
	Scores          *VideoScores  `json:"scores,omitempty"`
	Thumb           *ThumbMetrics `json:"thumb,omitempty"`
	ThumbReview     *ThumbReview  `json:"thumbReview,omitempty"` // AI vision review of the thumbnail
	Performance     float64       `json:"performance"`           // views / channel median views (1.0 = typical)
	EngagementRate  float64       `json:"engagementRate"`        // (likes+comments) / views
	FetchedAt       time.Time     `json:"fetchedAt"`
	AnalyzedAt      *time.Time    `json:"analyzedAt,omitempty"`
	// Visibility on YouTube (public | unlisted | private; "" = unknown, public
	// for audited uploads) and the scheduled publish time of a private video.
	Privacy   string     `json:"privacy,omitempty"`
	PublishAt *time.Time `json:"publishAt,omitempty"`
}

// Snapshot is a point in a creator's history (for trend charts).
type Snapshot struct {
	CreatorID   int64     `json:"creatorId"`
	At          time.Time `json:"at"`
	Subscribers int64     `json:"subscribers"`
	TotalViews  int64     `json:"totalViews"`
	VideoCount  int64     `json:"videoCount"`
	Overall     float64   `json:"overall"`
	Title       float64   `json:"title"`
	Description float64   `json:"description"`
	Tags        float64   `json:"tags"`
	Thumbnail   float64   `json:"thumbnail"`
	Links       float64   `json:"links"`
	Channel     float64   `json:"channel"`
}

// KeywordStat is a keyword with its usage over a channel.
type KeywordStat struct {
	Term    string  `json:"term"`
	Count   int     `json:"count"`  // occurrences
	Videos  int     `json:"videos"` // videos that contain it
	InTitle int     `json:"inTitle"`
	InTags  int     `json:"inTags"`
	InDesc  int     `json:"inDesc"`
	AvgPerf float64 `json:"avgPerf"` // mean performance of videos containing it
}

// ---------------------------------------------------------------------------
// AI suggestions
// ---------------------------------------------------------------------------

// AI task ids.
const (
	TaskTitles          = "titles"
	TaskDescription     = "description"
	TaskTags            = "tags"
	TaskThumbnail       = "thumbnail"        // critique + concepts (vision when supported)
	TaskThumbnailImage  = "thumbnail_image"  // image generation
	TaskLinks           = "links"            // fix social links block
	TaskFull            = "full"             // titles + description + tags + thumbnail concept
	TaskQuick           = "quick"            // 1-click check: 3 titles + 3 descriptions + tags
	TaskChannelStrategy = "channel_strategy" // channel-level plan
	TaskOutreach        = "outreach"         // pitch email for a lead
	TaskShortsMetadata  = "shorts_metadata"  // title/desc/tags for a generated short
	TaskClips           = "clips"            // the built-in clip engine plans clips and checks cuts
	TaskShortsReview    = "shorts_review"    // AI review of a Short's viral potential (vision)
	TaskRetention       = "retention"        // AI review of where the viewers of a video leave
	TaskSponsor         = "sponsor"          // AI pitch of one channel to one brand
	TaskBrands          = "brands"           // AI reads video descriptions and finds the sponsors
	TaskChannelBrief    = "channel_brief"    // AI writes the examples of a channel analysis page
	TaskJudge           = "judge"            // pick the best among candidates
)

// TitleIdea is one proposed title.
type TitleIdea struct {
	Text  string  `json:"text"`
	Angle string  `json:"angle,omitempty"` // curiosity, how-to, list, story ...
	Why   string  `json:"why,omitempty"`
	Score float64 `json:"score"` // re-scored by our engine
}

// DescriptionIdea is one description option (1-click check).
type DescriptionIdea struct {
	Text  string  `json:"text"`
	Angle string  `json:"angle,omitempty"` // story, benefit, keyword-first ...
	Why   string  `json:"why,omitempty"`
	Score float64 `json:"score"` // re-scored by our engine (description element)
}

// ThumbnailIdea is a thumbnail critique or concept.
type ThumbnailIdea struct {
	Critique    string      `json:"critique,omitempty"`
	Strengths   []string    `json:"strengths,omitempty"`
	Problems    []string    `json:"problems,omitempty"`
	Concept     string      `json:"concept,omitempty"`
	VideoType   string      `json:"videoType,omitempty"`   // highlights | tutorial | review | ...
	TextOverlay string      `json:"textOverlay,omitempty"` // <= 4 words, the best text
	TextOptions []ThumbText `json:"textOptions,omitempty"` // text alternatives, best first
	TextStyle   string      `json:"textStyle,omitempty"`   // how the text looks in the image
	Composition string      `json:"composition,omitempty"`
	Colors      string      `json:"colors,omitempty"`
	Emotion     string      `json:"emotion,omitempty"`
	Prompt      string      `json:"prompt,omitempty"` // image-generation prompt
	AIScore     float64     `json:"aiScore,omitempty"`
}

// ThumbText is one text option for the thumbnail image.
type ThumbText struct {
	Text string `json:"text"`
	Why  string `json:"why,omitempty"`
}

// GeneratedImage is an image produced by an image model or ComfyUI.
type GeneratedImage struct {
	File     string        `json:"file"` // path relative to the media dir
	URL      string        `json:"url"`  // served URL (/media/...)
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	Provider string        `json:"provider"`
	Model    string        `json:"model"`
	Prompt   string        `json:"prompt"`              // the prompt as written (without the studio's additions)
	Text     string        `json:"text,omitempty"`      // the text the image was asked to show
	Style    string        `json:"textStyle,omitempty"` // its style
	Metrics  *ThumbMetrics `json:"metrics,omitempty"`
	Score    float64       `json:"score"` // thumbnail element score of the image
}

// SuggestionContent is the payload of a suggestion. Only the fields that the
// task produces are set.
type SuggestionContent struct {
	Titles      []TitleIdea `json:"titles,omitempty"`
	Description string      `json:"description,omitempty"`
	// Descriptions are the options of the 1-click check (best first).
	Descriptions []DescriptionIdea `json:"descriptions,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	Hashtags     []string          `json:"hashtags,omitempty"`
	Thumbnail    *ThumbnailIdea    `json:"thumbnail,omitempty"`
	Links        []SocialLink      `json:"links,omitempty"`
	Images       []GeneratedImage  `json:"images,omitempty"`
	Subject      string            `json:"subject,omitempty"` // outreach email subject
	Text         string            `json:"text,omitempty"`    // markdown body (strategy, outreach, notes)
	Rationale    string            `json:"rationale,omitempty"`
	Raw          string            `json:"raw,omitempty"` // raw model output when parsing failed
}

// Suggestion statuses.
const (
	SugDraft    = "draft"
	SugApproved = "approved"
	SugApplied  = "applied"
	SugRejected = "rejected"
)

// Suggestion is one AI (or human) proposal for a video or a creator.
type Suggestion struct {
	ID          int64             `json:"id"`
	CreatorID   int64             `json:"creatorId"`
	VideoID     string            `json:"videoId,omitempty"`
	Task        string            `json:"task"`
	Provider    string            `json:"provider"`
	Model       string            `json:"model"`
	Mode        string            `json:"mode"` // api | cli | mcp | manual
	Content     SuggestionContent `json:"content"`
	ScoreBefore float64           `json:"scoreBefore"` // element / overall score before
	ScoreAfter  float64           `json:"scoreAfter"`  // our engine's score of the proposal
	Status      string            `json:"status"`
	Rating      int               `json:"rating"` // user thumbs: -1, 0, 1
	CostUSD     float64           `json:"costUsd"`
	LatencyMs   int               `json:"latencyMs"`
	BatchID     string            `json:"batchId,omitempty"` // groups an arena run
	CreatedBy   string            `json:"createdBy"`
	CreatedAt   time.Time         `json:"createdAt"`
}

// ---------------------------------------------------------------------------
// AI providers
// ---------------------------------------------------------------------------

// Provider kinds.
const (
	KindAPI   = "api"   // HTTP API with a key
	KindCLI   = "cli"   // local CLI (claude, codex, gemini)
	KindImage = "image" // image generation API
	KindLocal = "local" // local server (ollama, comfyui)
)

// AIProviderConfig is the stored configuration of a provider (with secret).
type AIProviderConfig struct {
	ID           string            `json:"id"`
	Enabled      bool              `json:"enabled"`
	APIKey       string            `json:"apiKey,omitempty"`
	BaseURL      string            `json:"baseUrl,omitempty"`
	DefaultModel string            `json:"defaultModel,omitempty"`
	Command      string            `json:"command,omitempty"` // CLI path override
	Extra        map[string]string `json:"extra,omitempty"`
}

// AIProvider is the public view of a provider (secrets masked) for the UI.
type AIProvider struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Vendor       string     `json:"vendor"` // Anthropic, OpenAI, DeepSeek, Google, ...
	Kind         string     `json:"kind"`
	Description  string     `json:"description"`
	Enabled      bool       `json:"enabled"`
	HasKey       bool       `json:"hasKey"`
	KeyHint      string     `json:"keyHint,omitempty"` // "...a1B2"
	NeedsKey     bool       `json:"needsKey"`
	BaseURL      string     `json:"baseUrl,omitempty"`
	DefaultModel string     `json:"defaultModel"`
	Models       []string   `json:"models"`       // suggested models
	Capabilities []string   `json:"capabilities"` // text, vision, json, image, video
	Installed    bool       `json:"installed"`    // CLI / local server found
	Version      string     `json:"version,omitempty"`
	Path         string     `json:"path,omitempty"`
	Status       string     `json:"status"` // ready | missing_key | not_installed | offline | error | disabled
	StatusText   string     `json:"statusText,omitempty"`
	LastTestAt   *time.Time `json:"lastTestAt,omitempty"`
	LastTestOK   bool       `json:"lastTestOk"`
	LastTestMs   int        `json:"lastTestMs"`
	DocsURL      string     `json:"docsUrl,omitempty"`
	KeyURL       string     `json:"keyUrl,omitempty"` // where to get a key
	Free         string     `json:"free,omitempty"`   // free tier and its limits ("" = paid only)
}

// AITarget picks a provider and a model for one run.
type AITarget struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"` // empty = provider default
}

// AIUsageEvent is recorded for every AI call.
type AIUsageEvent struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	Provider  string    `json:"provider"`
	Model     string    `json:"model"`
	Task      string    `json:"task"`
	Mode      string    `json:"mode"` // api | cli | image | local
	InTokens  int       `json:"inTokens"`
	OutTokens int       `json:"outTokens"`
	CostUSD   float64   `json:"costUsd"`
	LatencyMs int       `json:"latencyMs"`
	OK        bool      `json:"ok"`
	Error     string    `json:"error,omitempty"`
	User      string    `json:"user,omitempty"`
}

// ---------------------------------------------------------------------------
// Jobs, activity, users
// ---------------------------------------------------------------------------

// Job statuses.
const (
	JobQueued   = "queued"
	JobRunning  = "running"
	JobDone     = "done"
	JobError    = "error"
	JobCanceled = "canceled"
)

// Job is a background task with progress.
type Job struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"` // audit | discovery | ai | links | thumbgen | comfy | clips | publish | refresh
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	Progress   float64         `json:"progress"` // 0-1
	Message    string          `json:"message"`
	CreatorID  int64           `json:"creatorId,omitempty"`
	VideoID    string          `json:"videoId,omitempty"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
	CreatedBy  string          `json:"createdBy,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
	StartedAt  *time.Time      `json:"startedAt,omitempty"`
	FinishedAt *time.Time      `json:"finishedAt,omitempty"`
}

// Activity is one line in the activity feed.
type Activity struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	User      string    `json:"user"`
	Kind      string    `json:"kind"` // creator.added | audit.done | ai.generated | suggestion.applied | lead.status | discovery.done | publish | ...
	Message   string    `json:"message"`
	CreatorID int64     `json:"creatorId,omitempty"`
	VideoID   string    `json:"videoId,omitempty"`
}

// User roles.
const (
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// User is a team member.
type User struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	Color      string     `json:"color"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastSeenAt *time.Time `json:"lastSeenAt,omitempty"`
}

// APIToken lets external tools (MCP server, scripts, AI agents) call the REST API.
type APIToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"` // first chars, for display
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

// ---------------------------------------------------------------------------
// Discovery (Greek Radar)
// ---------------------------------------------------------------------------

// Audit content: which uploads an audit or a scan reads.
const (
	ContentVideos = "videos" // long-form videos only
	ContentShorts = "shorts" // Shorts only
	ContentBoth   = "both"   // long-form videos and Shorts
)

// NormalizeContent returns ContentVideos, ContentShorts, ContentBoth or "".
func NormalizeContent(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "videos", "video", "long", "longform", "long-form", "normal":
		return ContentVideos
	case "shorts", "short":
		return ContentShorts
	case "both", "all", "mixed":
		return ContentBoth
	}
	return ""
}

// DiscoveryParams configures one discovery run.
type DiscoveryParams struct {
	Keywords         []string `json:"keywords"`        // free search terms (Greek or Greeklish)
	Niches           []string `json:"niches"`          // preset niche ids -> expanded to keywords
	IncludeTrending  bool     `json:"includeTrending"` // also scan the GR trending chart
	MinSubs          int64    `json:"minSubs"`
	MaxSubs          int64    `json:"maxSubs"`          // 0 = no limit
	MaxChannels      int      `json:"maxChannels"`      // stop after N new channels
	VideosPerChannel int      `json:"videosPerChannel"` // quick audit depth (default 8)
	Content          string   `json:"content"`          // videos | shorts | both (default both)
	MinGreekRatio    float64  `json:"minGreekRatio"`    // 0-1 (default 0.35)
	ActiveWithinDays int      `json:"activeWithinDays"` // last upload within N days (0 = any)
}

// DiscoveryRun is one execution of the radar.
type DiscoveryRun struct {
	ID         int64           `json:"id"`
	Params     DiscoveryParams `json:"params"`
	Status     string          `json:"status"`
	JobID      string          `json:"jobId"`
	Scanned    int             `json:"scanned"` // channels looked at
	Found      int             `json:"found"`   // channels that passed filters
	Audited    int             `json:"audited"`
	CreatorIDs []int64         `json:"creatorIds"`
	CreatedBy  string          `json:"createdBy"`
	CreatedAt  time.Time       `json:"createdAt"`
	FinishedAt *time.Time      `json:"finishedAt,omitempty"`
}

// Niche is a discovery preset.
type Niche struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`   // English label
	LabelEl  string   `json:"labelEl"` // Greek label
	Emoji    string   `json:"emoji"`
	Keywords []string `json:"keywords"`
}

// ---------------------------------------------------------------------------
// Publishing (YouTube OAuth) & change history
// ---------------------------------------------------------------------------

// YouTubeAccount is a connected Google account that can edit videos.
type YouTubeAccount struct {
	ID          int64     `json:"id"`
	ChannelID   string    `json:"channelId"`
	ChannelName string    `json:"channelName"`
	Email       string    `json:"email,omitempty"`
	Scopes      string    `json:"scopes"`
	ConnectedAt time.Time `json:"connectedAt"`
	// Real performance data (YouTube Analytics + Reporting API).
	Analytics       bool       `json:"analytics"` // the analytics scope was granted
	ReachJobID      string     `json:"reachJobId,omitempty"`
	ReachReportedAt string     `json:"reachReportedAt,omitempty"` // createTime of the newest processed reach report
	SyncedAt        *time.Time `json:"syncedAt,omitempty"`
	SyncedThrough   string     `json:"syncedThrough,omitempty"` // newest day with analytics data (YYYY-MM-DD)
	SyncError       string     `json:"syncError,omitempty"`
	TagRanksAt      *time.Time `json:"tagRanksAt,omitempty"` // last daily tag rank check
}

// YouTubeInvite is a link that lets a channel owner connect their channel
// from their own phone or PC; the owner sends the code back to the agency.
type YouTubeInvite struct {
	ID          string     `json:"id"` // the OAuth state
	CreatorID   int64      `json:"creatorId,omitempty"`
	CreatorName string     `json:"creatorName,omitempty"`
	Lang        string     `json:"lang"` // el | en
	CreatedBy   string     `json:"createdBy,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	UsedAt      *time.Time `json:"usedAt,omitempty"`
	ChannelID   string     `json:"channelId,omitempty"`   // connected channel
	ChannelName string     `json:"channelName,omitempty"` // its name
	RedirectURL string     `json:"redirectUrl,omitempty"` // the public page used as OAuth redirect
}

// Agreement is what the agency may change on a creator's channel.
type Agreement struct {
	Fields      []string `json:"fields"`         // title | description | tags | thumbnail
	ThumbAlerts bool     `json:"thumbAlerts"`    // tell the creator about a low thumbnail CTR
	Note        string   `json:"note,omitempty"` // what was agreed, in words
}

// Allows reports whether the agency may change field. No agreement = everything.
func (a *Agreement) Allows(field string) bool {
	if a == nil {
		return true
	}
	for _, f := range a.Fields {
		if f == field {
			return true
		}
	}
	return false
}

// Alert kinds.
const (
	AlertLowCTR  = "low_ctr"  // CTR far below the channel's usual CTR
	AlertCTRDrop = "ctr_drop" // CTR fell compared with the video's own earlier weeks
	AlertABTest  = "ab_test"  // many impressions, CTR below usual: a good A/B test
	AlertRevival = "revival"  // an old video with many impressions and few clicks
)

// Alert actions (from the creator's agreement).
const (
	ActionFixThumbnail = "fix_thumbnail" // the agency may change the thumbnail
	ActionTellCreator  = "tell_creator"  // send the CTR information to the creator
	ActionReport       = "report"        // only show it
)

// Alert is one thing that needs attention (computed from the owner's
// YouTube Analytics, one channel at a time).
type Alert struct {
	ID          string  `json:"id"` // kind:videoId
	Kind        string  `json:"kind"`
	Severity    string  `json:"severity"` // high | medium | low
	CreatorID   int64   `json:"creatorId"`
	CreatorName string  `json:"creatorName"`
	VideoID     string  `json:"videoId"`
	Title       string  `json:"title"`
	Thumbnail   string  `json:"thumbnail,omitempty"`
	CTR         float64 `json:"ctr"`         // in the period From-To, 0-1
	Impressions int64   `json:"impressions"` // in the period From-To
	Reference   float64 `json:"reference"`   // the CTR it is compared with
	RefLabel    string  `json:"refLabel"`    // what Reference is
	From        string  `json:"from"`
	To          string  `json:"to"`
	Action      string  `json:"action"`
	Message     string  `json:"message,omitempty"` // ready text for the creator
	Status      string  `json:"status"`            // open | done | dismissed
	// Old video revival only.
	AgeDays     int   `json:"ageDays,omitempty"`
	ExtraClicks int64 `json:"extraClicks,omitempty"` // about this many more clicks in 28 days at the Reference CTR
}

// CreatorLink is the private link of a creator: the creator app online. Key is
// encrypted at rest and never goes to the online service.
type CreatorLink struct {
	CreatorID   int64      `json:"creatorId"`
	ID          string     `json:"id"`
	Key         string     `json:"-"`
	CreatedAt   time.Time  `json:"createdAt"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	Error       string     `json:"error,omitempty"`
}

// Contact status of a brand.
const (
	BrandNew       = "new"
	BrandContacted = "contacted"
	BrandTalking   = "talking"
	BrandDeal      = "deal"
	BrandNo        = "no"
)

// PitchPage is a channel analysis page for a creator, made from public data.
type PitchPage struct {
	ID        int64     `json:"id"`
	CreatorID int64     `json:"creatorId"`
	Lang      string    `json:"lang"`
	CreatedAt time.Time `json:"createdAt"`
	WithAI    bool      `json:"withAi"`              // the AI wrote the examples
	AINote    string    `json:"aiNote,omitempty"`    // why the page has no AI examples
	LinkID    string    `json:"linkId,omitempty"`    // the online copy, if there is one
	LinkKey   string    `json:"-"`                   // its key: sealed in the database
	URL       string    `json:"url,omitempty"`       // the private link, with the key
	ExpiresAt time.Time `json:"expiresAt,omitempty"` // the online copy deletes itself
	LinkError string    `json:"linkError,omitempty"` // why the page has no private link
}

// How strong the page from the web research is.
const (
	ProofCampaign = "campaign" // the page describes a campaign with creators
	ProofClient   = "client"   // a logo or a name on the page of an influencer agency
	ProofWeak     = "weak"     // detected by a tool, barter, or presence at an event
)

// BrandEvidence is one public video that declares a partnership with a brand.
type BrandEvidence struct {
	BrandID     int64     `json:"brandId"`
	VideoID     string    `json:"videoId"`
	Title       string    `json:"title"`
	Channel     string    `json:"channel"`
	ChannelID   string    `json:"channelId,omitempty"`
	Subscribers int64     `json:"subscribers"`
	Views       int64     `json:"views"`
	PublishedAt time.Time `json:"publishedAt"`
	Quote       string    `json:"quote,omitempty"`
	Kind        string    `json:"kind"`     // paid | affiliate | gifted
	Platform    string    `json:"platform"` // youtube
	ScannedAt   time.Time `json:"scannedAt"`
}

// BrandMatch is how well a brand fits ONE channel, with the reasons.
type BrandMatch struct {
	CreatorID int64    `json:"creatorId"`
	Title     string   `json:"title"`
	Score     int      `json:"score"` // 0-100
	Reasons   []string `json:"reasons"`
	Warnings  []string `json:"warnings,omitempty"`
}

// Brand is a possible sponsor.
type Brand struct {
	ID       int64    `json:"id"`
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Website  string   `json:"website,omitempty"`
	Category string   `json:"category,omitempty"`
	Greek    bool     `json:"greek"`
	Manual   bool     `json:"manual,omitempty"`
	Status   string   `json:"status"`
	Notes    string   `json:"notes,omitempty"`
	Emails   []string `json:"emails,omitempty"`
	// Research: a page that says this brand works with creators.
	SourceURL string `json:"sourceUrl,omitempty"`
	Proof     string `json:"proof,omitempty"`
	// ProofLevel says how strong that page is: ProofCampaign, ProofClient or ProofWeak.
	ProofLevel string   `json:"proofLevel,omitempty"`
	Year       int      `json:"year,omitempty"`
	Platforms  []string `json:"platforms,omitempty"`
	// Gender is who this brand wants to reach, if it differs from its category:
	// male, female or any.
	Gender    string    `json:"gender,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Calculated from the evidence.
	Channels       int             `json:"channels"`
	Videos         int             `json:"videos"`
	Paid           int             `json:"paid"`
	Views          int64           `json:"views"`
	LastSeen       time.Time       `json:"lastSeen"`
	TopChannel     string          `json:"topChannel,omitempty"`
	TopSubscribers int64           `json:"topSubscribers,omitempty"`
	Evidence       []BrandEvidence `json:"evidence,omitempty"`
	Matches        []BrandMatch    `json:"matches,omitempty"`
}

// NamedShare is a share of the viewers or views, 0-1.
type NamedShare struct {
	Name  string  `json:"name"`
	Share float64 `json:"share"`
}

// SponsorVideo is one of the latest videos of a channel.
type SponsorVideo struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Views   int64  `json:"views"`
	AgeDays int    `json:"ageDays"`
	Thumb   string `json:"thumb,omitempty"`
}

// SponsorSlot is a moment of a video, with the audience of the latest videos.
type SponsorSlot struct {
	ID       string  `json:"id"`
	Share    float64 `json:"share"`    // the moment, 0-1 of the video
	AtSec    int     `json:"atSec"`    // about this second in a video of average length
	Audience float64 `json:"audience"` // the share of viewers still watching
	Viewers  int64   `json:"viewers"`  // about this many viewers at that moment
}

// SponsorFacts are the real numbers of ONE channel for a sponsor.
type SponsorFacts struct {
	Channel         string         `json:"channel"`
	Handle          string         `json:"handle"`
	Category        string         `json:"category"`
	Country         string         `json:"country"`
	Language        string         `json:"language"`
	Subscribers     int64          `json:"subscribers"`
	TotalViews      int64          `json:"totalViews"`
	VideoCount      int64          `json:"videoCount"`
	LastDay         string         `json:"lastDay"`
	UploadsPerMonth float64        `json:"uploadsPerMonth"`
	LatestVideos    []SponsorVideo `json:"latestVideos"`
	LatestShorts    []SponsorVideo `json:"latestShorts"`
	AvgViews        int64          `json:"avgViews"`
	MedianViews     int64          `json:"medianViews"`
	MinViews        int64          `json:"minViews"`
	MaxViews        int64          `json:"maxViews"`
	ViewsTrend      float64        `json:"viewsTrend"` // the newer latest videos against the older
	AvgShortViews   int64          `json:"avgShortViews"`
	Views28         int64          `json:"views28"`
	Views90         int64          `json:"views90"`
	WatchHours90    float64        `json:"watchHours90"`
	AvgViewSec      float64        `json:"avgViewSec"`
	AvgViewPct      float64        `json:"avgViewPct"`
	CTR             float64        `json:"ctr"`
	Impressions90   int64          `json:"impressions90"`
	Engagement      float64        `json:"engagement"`
	SubsGained90    int64          `json:"subsGained90"`
	AdShare         float64        `json:"adShare"` // the share of views from paid ads, 90 days
	Ages            []NamedShare   `json:"ages"`
	Genders         []NamedShare   `json:"genders"`
	Countries       []NamedShare   `json:"countries"`
	Traffic         []NamedShare   `json:"traffic"`
	Devices         []NamedShare   `json:"devices"`
	Content         []NamedShare   `json:"content"`
	Slots           []SponsorSlot  `json:"slots"`
	PublicOnly      bool           `json:"publicOnly,omitempty"` // not connected: only the public numbers are known
}

// SponsorPlacement is where a sponsorship goes in a video.
type SponsorPlacement struct {
	SponsorSlot
	Name   string `json:"name"`
	Why    string `json:"why"`
	Script string `json:"script"`
}

// SponsorPitch is the AI's pitch of one channel to one brand.
type SponsorPitch struct {
	ID            int64              `json:"id"`
	CreatorID     int64              `json:"creatorId"`
	At            time.Time          `json:"at"`
	Brand         string             `json:"brand"`
	Product       string             `json:"product"`
	Website       string             `json:"website,omitempty"`
	Goal          string             `json:"goal,omitempty"`
	Lang          string             `json:"lang"`
	CPM           float64            `json:"cpm,omitempty"`
	Quote         float64            `json:"quote,omitempty"` // average views × CPM / 1000
	Provider      string             `json:"provider"`
	Model         string             `json:"model"`
	Subject       string             `json:"subject"`
	Email         string             `json:"email"`
	WhyFit        []string           `json:"whyFit"`
	Placements    []SponsorPlacement `json:"placements"`
	TalkingPoints []string           `json:"talkingPoints"`
	Caveats       []string           `json:"caveats"`
	Facts         SponsorFacts       `json:"facts"`
}

// RetentionMoment is a part of a video where the audience changes quickly.
type RetentionMoment struct {
	ID      string  `json:"id"`      // D1, D2 ... (viewers leave) or P1, P2 ... (viewers rewatch)
	Kind    string  `json:"kind"`    // drop | peak
	FromSec int     `json:"fromSec"` // start of the part
	ToSec   int     `json:"toSec"`   // end of the part
	Before  float64 `json:"before"`  // audience at the start, 1 = all viewers
	After   float64 `json:"after"`   // audience at the end
}

// RetentionFacts are the measured facts of one retention curve.
type RetentionFacts struct {
	DurationSec int               `json:"durationSec"`
	Average     float64           `json:"average"`     // mean of the curve
	HookSec     int               `json:"hookSec"`     // where the opening ends
	AtHook      float64           `json:"atHook"`      // audience at HookSec
	HookVsPeers float64           `json:"hookVsPeers"` // at HookSec against similar videos, 0-1 (0.5 = usual)
	Moments     []RetentionMoment `json:"moments"`
}

// RetentionFinding is the AI's reading of one moment.
type RetentionFinding struct {
	RetentionMoment
	What string `json:"what"` // what happens in the video at this moment
	Why  string `json:"why"`  // the probable reason
	Fix  string `json:"fix"`  // what to do in the next video
}

// RetentionReview is the AI review of a retention curve: where the viewers
// leave, and what to change in the next video. Only the times and the numbers
// of Facts come from YouTube; the words are the AI's reading of them.
type RetentionReview struct {
	VideoID     string             `json:"videoId"`
	At          time.Time          `json:"at"`
	Provider    string             `json:"provider"`
	Model       string             `json:"model"`
	HasCaptions bool               `json:"hasCaptions"`
	Summary     string             `json:"summary"`
	HookVerdict string             `json:"hookVerdict"` // good | ok | weak
	HookWhy     string             `json:"hookWhy"`
	HookFix     string             `json:"hookFix"`
	Findings    []RetentionFinding `json:"findings"`
	NextVideo   []string           `json:"nextVideo"`
	Facts       RetentionFacts     `json:"facts"`
}

// TagRank is the position of a video in the YouTube search for one of its
// tags on one day (0 = not in the first results).
type TagRank struct {
	VideoID string `json:"videoId"`
	Tag     string `json:"tag"`
	Day     string `json:"day"`
	Rank    int    `json:"rank"`
}

// VideoDay is the real performance of one video on one day, read from the
// owner's YouTube Analytics (nil = not reported). ViewForge never mixes the data
// of different channels.
type VideoDay struct {
	VideoID           string   `json:"videoId"`
	Day               string   `json:"day"` // YYYY-MM-DD (Pacific time, as YouTube reports it)
	Views             *int64   `json:"views,omitempty"`
	EngagedViews      *int64   `json:"engagedViews,omitempty"`
	MinutesWatched    *float64 `json:"minutesWatched,omitempty"`
	AvgViewDuration   *float64 `json:"avgViewDuration,omitempty"`   // seconds
	AvgViewPercentage *float64 `json:"avgViewPercentage,omitempty"` // 0-100
	Likes             *int64   `json:"likes,omitempty"`
	Comments          *int64   `json:"comments,omitempty"`
	Shares            *int64   `json:"shares,omitempty"`
	SubscribersGained *int64   `json:"subscribersGained,omitempty"`
	SubscribersLost   *int64   `json:"subscribersLost,omitempty"`
	Impressions       *int64   `json:"impressions,omitempty"` // thumbnail impressions
	CTR               *float64 `json:"ctr,omitempty"`         // impressions click-through rate, 0-1
}

// Change is one applied edit (for history and rollback).
type Change struct {
	ID           int64     `json:"id"`
	VideoID      string    `json:"videoId"`
	CreatorID    int64     `json:"creatorId"`
	Field        string    `json:"field"` // title | description | tags | thumbnail
	OldValue     string    `json:"oldValue"`
	NewValue     string    `json:"newValue"`
	SuggestionID int64     `json:"suggestionId,omitempty"`
	Published    bool      `json:"published"` // pushed to YouTube (vs. only recorded)
	User         string    `json:"user"`
	At           time.Time `json:"at"`
}

// ---------------------------------------------------------------------------
// Creative (ComfyUI, clips)
// ---------------------------------------------------------------------------

// ComfyWorkflow is a stored ComfyUI workflow template (API format JSON with
// {{placeholders}}).
type ComfyWorkflow struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"` // image | video
	Description string   `json:"description"`
	Inputs      []string `json:"inputs"` // placeholders found, e.g. prompt, negative, width, height, seed, image
	File        string   `json:"file"`
	Builtin     bool     `json:"builtin"`
}

// ClipJob is a long-video -> shorts job handled by the external clip system.
type ClipJob struct {
	ID         string          `json:"id"`
	ExternalID string          `json:"externalId,omitempty"`
	Engine     string          `json:"engine,omitempty"` // builtin | external ("" = external, older jobs)
	VideoID    string          `json:"videoId"`
	CreatorID  int64           `json:"creatorId"`
	SourceURL  string          `json:"sourceUrl"`
	Status     string          `json:"status"`
	Progress   float64         `json:"progress"`
	Message    string          `json:"message"`
	Clips      []Clip          `json:"clips"`
	Trailer    *ClipTrailer    `json:"trailer,omitempty"`
	Raw        json.RawMessage `json:"raw,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// ClipTrailer is a video made of the strongest openings of the Shorts of a job.
type ClipTrailer struct {
	Seconds   float64   `json:"seconds"`
	Clips     int       `json:"clips"`
	CreatedAt time.Time `json:"createdAt"`
}

// Clip is one generated short.
type Clip struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	StartSec    float64  `json:"startSec"`
	EndSec      float64  `json:"endSec"`
	Score       float64  `json:"score"` // virality / quality score from the clip system
	File        string   `json:"file,omitempty"`
	URL         string   `json:"url,omitempty"`
	ThumbURL    string   `json:"thumbUrl,omitempty"`
	// Rating is the ViewForge viral-potential rating (internal/shorts).
	Rating *ClipRating `json:"rating,omitempty"`
}

// ClipRating is the stored viral-potential rating of a clip version.
type ClipRating struct {
	Score     float64            `json:"score"` // YouTube Shorts, 1-10
	Band      string             `json:"band"`
	Platforms map[string]float64 `json:"platforms"` // youtube, reels, tiktok
	Measured  float64            `json:"measured"`  // 0-1
	AI        *float64           `json:"ai,omitempty"`
	Disputed  bool               `json:"disputed,omitempty"`
	Fixes     int                `json:"fixes"`
	Version   int                `json:"version,omitempty"` // engine clip version that was rated
	Review    json.RawMessage    `json:"review,omitempty"`  // shorts.AIReview
	At        time.Time          `json:"at"`
}

// ---------------------------------------------------------------------------
// Client briefs (before / after examples for pitches and onboarding)
// ---------------------------------------------------------------------------

// CheckChange is one rubric check that improved between before and after.
type CheckChange struct {
	CheckID string `json:"checkId"`
	Element string `json:"element"`
	Label   string `json:"label"`
	Before  string `json:"before"`        // pass | warn | fail
	After   string `json:"after"`         // pass | warn | fail
	Detail  string `json:"detail"`        // what the "before" version measured
	Fix     string `json:"fix,omitempty"` // the rule's fix (what we did)
	Impact  string `json:"impact"`        // high | medium | low
}

// BriefSide is the metadata of a video before or after the fix.
type BriefSide struct {
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Tags        []string           `json:"tags"`
	Scores      map[string]float64 `json:"scores"` // overall, title, thumbnail, description, tags, links
}

// BriefItem is one video of a brief with its example fix.
type BriefItem struct {
	VideoID      string         `json:"videoId"`
	ThumbnailURL string         `json:"thumbnailUrl"`
	Views        int64          `json:"views"`
	DurationSec  int            `json:"durationSec"`
	PublishedAt  time.Time      `json:"publishedAt"`
	Before       BriefSide      `json:"before"`
	After        BriefSide      `json:"after"`
	AltTitles    []TitleIdea    `json:"altTitles"`    // other strong title options
	Improvements []CheckChange  `json:"improvements"` // checks that got better
	Thumbnail    *ThumbnailIdea `json:"thumbnail,omitempty"`
	Rationale    string         `json:"rationale,omitempty"`
	SuggestionID int64          `json:"suggestionId"` // the stored AI suggestion (can be applied later)
	Provider     string         `json:"provider"`
	Model        string         `json:"model"`
	Error        string         `json:"error,omitempty"`
}

// Brief is a client-facing set of example fixes for a creator, with scores
// before and after and a projection for the whole channel.
type Brief struct {
	ID            int64              `json:"id"`
	CreatorID     int64              `json:"creatorId"`
	Title         string             `json:"title"`
	Language      string             `json:"language"` // el | en
	Status        string             `json:"status"`   // running | done | error
	JobID         string             `json:"jobId"`
	Items         []BriefItem        `json:"items"`
	ChannelBefore map[string]float64 `json:"channelBefore"` // current channel averages per element + overall
	ChannelAfter  map[string]float64 `json:"channelAfter"`  // projected if every video gets the same lift
	Summary       string             `json:"summary"`       // short plain-language summary
	Provider      string             `json:"provider"`
	Model         string             `json:"model"`
	CostUSD       float64            `json:"costUsd"`
	CreatedBy     string             `json:"createdBy"`
	CreatedAt     time.Time          `json:"createdAt"`
}

// ReviewItem is one point of the AI thumbnail checklist.
type ReviewItem struct {
	Key   string  `json:"key"` // subject | emotion | text_readable | story | contrast | simplicity | title_fit | brand
	Label string  `json:"label"`
	Score float64 `json:"score"` // 1-5
	Note  string  `json:"note"`
}

// ThumbReview is an AI vision review of a thumbnail with a fixed checklist.
// It is cached per image (DHash) so the score stays stable.
type ThumbReview struct {
	Score        float64      `json:"score"` // 1-10, from the checklist
	Verdict      string       `json:"verdict"`
	Strengths    []string     `json:"strengths"`
	Problems     []string     `json:"problems"`
	Checklist    []ReviewItem `json:"checklist"`
	TextWords    int          `json:"textWords"` // words written on the image (0 = none)
	TextRead     string       `json:"textRead"`  // the text the AI read
	TextReadable bool         `json:"textReadable"`
	Emotion      string       `json:"emotion,omitempty"`
	Provider     string       `json:"provider"`
	Model        string       `json:"model"`
	Hash         string       `json:"hash"` // DHash of the reviewed image
	At           time.Time    `json:"at"`
}

// StudioStat is a value that only YouTube Studio shows. ID is a video id, or
// the channel id for the total of the channel.
type StudioStat struct {
	ID     string    `json:"id"`
	Stayed float64   `json:"stayed"` // 0-100: viewers who did not swipe away
	At     time.Time `json:"at"`
}
