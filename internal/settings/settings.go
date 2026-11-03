// Package settings holds the studio-wide configuration (stored in SQLite).
package settings

import (
	"encoding/json"
	"strings"
	"sync"

	"kleos/internal/model"
	"kleos/internal/scoring"
	"kleos/internal/store"
)

const key = "app"

// MaxVideosPerAudit is the most uploads that one audit reads.
const MaxVideosPerAudit = 500

// Settings is the studio configuration. Secret fields are encrypted at rest
// and masked in Public().
type Settings struct {
	// YouTube data
	YouTubeAPIKey  string `json:"youtubeApiKey"`
	YouTubeMode    string `json:"youtubeMode"` // auto | api | keyless
	Region         string `json:"region"`      // GR
	Language       string `json:"language"`    // el
	VideosPerAudit int    `json:"videosPerAudit"`
	IncludeShorts  bool   `json:"includeShorts"` // kept in sync with AuditContent
	AuditContent   string `json:"auditContent"`  // videos | shorts | both: default for audits
	CheckLinks     bool   `json:"checkLinks"`
	AutoReauditHrs int    `json:"autoReauditHours"` // 0 = off

	// Scoring
	Weights scoring.Weights `json:"weights"`

	// AI
	AILanguage   string                    `json:"aiLanguage"` // auto | el | en
	AITone       string                    `json:"aiTone"`
	Routing      map[string]model.AITarget `json:"routing"`      // task -> default target
	ArenaTargets []model.AITarget          `json:"arenaTargets"` // default multi-model selection
	JudgeTarget  model.AITarget            `json:"judgeTarget"`  // model that picks the best
	ImageTarget  model.AITarget            `json:"imageTarget"`  // default image provider
	AutoScoreAI  bool                      `json:"autoScoreAi"`  // re-score AI output with our engine (always on in UI)

	// AI vision review of thumbnails
	ThumbReviewAuto   bool           `json:"thumbReviewAuto"`   // review new thumbnails during audits of workspace creators
	ThumbReviewTarget model.AITarget `json:"thumbReviewTarget"` // vision model (empty = first ready vision model)
	ThumbReviewShare  float64        `json:"thumbReviewShare"`  // share of the AI review in the thumbnail score (0-1)

	// Publishing (Google OAuth app)
	GoogleClientID     string `json:"googleClientId"`
	GoogleClientSecret string `json:"googleClientSecret"`

	// Social: Instagram + TikTok developer apps (internal/social)
	InstagramAppID     string `json:"instagramAppId"` // Instagram API with Instagram Login
	InstagramAppSecret string `json:"instagramAppSecret"`
	FacebookAppID      string `json:"facebookAppId"` // Facebook Login (Business Discovery)
	FacebookAppSecret  string `json:"facebookAppSecret"`
	TikTokClientKey    string `json:"tiktokClientKey"` // TikTok Login Kit (desktop)
	TikTokClientSecret string `json:"tiktokClientSecret"`
	SocialRedirectURL  string `json:"socialRedirectUrl"` // HTTPS OAuth relay page ("" = the studio's own callback)
	YouTubeInviteURL   string `json:"youtubeInviteUrl"`  // public page that shows the code of a creator invite

	// Private links: the online service (cloud/ in the repository)
	CloudURL   string `json:"cloudUrl"`
	CloudToken string `json:"cloudToken"` // the upload token of the service

	// Local services
	ComfyURL       string `json:"comfyUrl"`
	ClipsURL       string `json:"clipsUrl"`
	ClipsMode      string `json:"clipsMode"` // auto | builtin | external
	AssetStudioURL string `json:"assetStudioUrl"`

	// Agency (reports & outreach signature)
	AgencyName    string `json:"agencyName"`
	AgencyEmail   string `json:"agencyEmail"`
	AgencyWebsite string `json:"agencyWebsite"`
	AgencySender  string `json:"agencySender"` // person who signs outreach

	// Updates from GitHub Releases
	UpdateRepo  string `json:"updateRepo"`  // owner/name of the GitHub repository
	GitHubToken string `json:"githubToken"` // read-only token for a private repository
	AutoUpdate  bool   `json:"autoUpdate"`  // install new releases automatically when the studio is idle
}

// DefaultYouTubeInviteURL is the public page (GitHub Pages) that shows the
// code of a creator invite (site/connect.html of this repository).
const DefaultYouTubeInviteURL = "https://grmortis-create.github.io/kleos-studio-site/connect.html"

// Defaults returns the default settings.
func Defaults() Settings {
	return Settings{
		YouTubeMode:      "auto",
		Region:           "GR",
		Language:         "el",
		VideosPerAudit:   30,
		IncludeShorts:    true,
		AuditContent:     "both",
		CheckLinks:       true,
		AutoReauditHrs:   24,
		Weights:          scoring.DefaultWeights(),
		AILanguage:       "auto",
		Routing:          map[string]model.AITarget{},
		ArenaTargets:     []model.AITarget{},
		AutoScoreAI:      true,
		ThumbReviewShare: 0.5,
		ComfyURL:         "http://127.0.0.1:8188",
		ClipsURL:         "http://127.0.0.1:8099",
		AssetStudioURL:   "http://127.0.0.1:8777",
		YouTubeInviteURL: DefaultYouTubeInviteURL,
		AgencyName:       "ViewForge",
	}
}

// Manager loads and saves settings. Safe for concurrent use.
type Manager struct {
	st        *store.Store
	mu        sync.RWMutex
	cur       Settings
	listeners []func(Settings)
}

// Load reads settings from the store (defaults for missing values).
func Load(st *store.Store) (*Manager, error) {
	m := &Manager{st: st, cur: Defaults()}
	var raw json.RawMessage
	ok, err := st.GetSetting(key, &raw)
	if err != nil {
		return nil, err
	}
	if ok {
		cur := Defaults()
		if err := json.Unmarshal(raw, &cur); err != nil {
			return nil, err
		}
		cur.YouTubeAPIKey = st.Unseal(cur.YouTubeAPIKey)
		cur.GoogleClientSecret = st.Unseal(cur.GoogleClientSecret)
		cur.GitHubToken = st.Unseal(cur.GitHubToken)
		cur.InstagramAppSecret = st.Unseal(cur.InstagramAppSecret)
		cur.FacebookAppSecret = st.Unseal(cur.FacebookAppSecret)
		cur.TikTokClientSecret = st.Unseal(cur.TikTokClientSecret)
		cur.CloudToken = st.Unseal(cur.CloudToken)
		fill(&cur)
		m.cur = cur
	}
	return m, nil
}

func fill(s *Settings) {
	d := Defaults()
	if s.Routing == nil {
		s.Routing = map[string]model.AITarget{}
	}
	if s.ArenaTargets == nil {
		s.ArenaTargets = []model.AITarget{}
	}
	switch s.AuditContent {
	case "videos", "shorts", "both":
	default:
		if s.IncludeShorts {
			s.AuditContent = "both"
		} else {
			s.AuditContent = "videos"
		}
	}
	s.IncludeShorts = s.AuditContent != "videos"
	if s.VideosPerAudit <= 0 {
		s.VideosPerAudit = d.VideosPerAudit
	}
	if s.VideosPerAudit > MaxVideosPerAudit {
		s.VideosPerAudit = MaxVideosPerAudit
	}
	if s.Region == "" {
		s.Region = d.Region
	}
	if s.Language == "" {
		s.Language = d.Language
	}
	if s.YouTubeMode == "" {
		s.YouTubeMode = d.YouTubeMode
	}
	w := s.Weights
	if w.Title+w.Thumbnail+w.Description+w.Tags+w.Links <= 0 {
		s.Weights = d.Weights
	}
	if s.ComfyURL == "" {
		s.ComfyURL = d.ComfyURL
	}
	if s.ClipsURL == "" {
		s.ClipsURL = d.ClipsURL
	}
	if s.AssetStudioURL == "" {
		s.AssetStudioURL = d.AssetStudioURL
	}
	if s.YouTubeInviteURL = strings.TrimSpace(s.YouTubeInviteURL); !strings.HasPrefix(s.YouTubeInviteURL, "https://") {
		s.YouTubeInviteURL = d.YouTubeInviteURL // Google accepts only HTTPS pages here
	}
	if s.AgencyName == "Kleos Studio" {
		s.AgencyName = d.AgencyName // the old default name of the product
	}
	s.CloudURL = strings.TrimRight(strings.TrimSpace(s.CloudURL), "/")
	if s.ThumbReviewShare < 0 || s.ThumbReviewShare > 1 {
		s.ThumbReviewShare = 0.5
	}
	if s.AILanguage == "" {
		s.AILanguage = "auto"
	}
	s.ComfyURL = strings.TrimRight(s.ComfyURL, "/")
	s.ClipsURL = strings.TrimRight(s.ClipsURL, "/")
	switch s.ClipsMode {
	case "auto", "builtin", "external":
	default:
		s.ClipsMode = "auto"
	}
	s.AssetStudioURL = strings.TrimRight(s.AssetStudioURL, "/")
	s.InstagramAppID, s.FacebookAppID, s.TikTokClientKey = strings.TrimSpace(s.InstagramAppID), strings.TrimSpace(s.FacebookAppID), strings.TrimSpace(s.TikTokClientKey)
	s.SocialRedirectURL = strings.TrimSpace(s.SocialRedirectURL) // kept exactly (redirect URIs must match)
}

// Get returns a copy of the current settings (with secrets).
func (m *Manager) Get() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c := m.cur
	c.Routing = map[string]model.AITarget{}
	for k, v := range m.cur.Routing {
		c.Routing[k] = v
	}
	c.ArenaTargets = append([]model.AITarget(nil), m.cur.ArenaTargets...)
	return c
}

// OnChange registers a listener called after every update.
func (m *Manager) OnChange(fn func(Settings)) {
	m.mu.Lock()
	m.listeners = append(m.listeners, fn)
	m.mu.Unlock()
}

// Update merges a JSON patch into the settings and saves them. Secret fields
// with an empty value keep the stored secret; the value "-" clears it.
func (m *Manager) Update(patch json.RawMessage) (Settings, error) {
	m.mu.Lock()
	next := m.cur
	oldYT, oldGoogle, oldGH := next.YouTubeAPIKey, next.GoogleClientSecret, next.GitHubToken
	oldIG, oldFB, oldTT := next.InstagramAppSecret, next.FacebookAppSecret, next.TikTokClientSecret
	oldCloud := next.CloudToken
	next.CloudToken = ""
	next.YouTubeAPIKey, next.GoogleClientSecret, next.GitHubToken = "", "", ""
	next.InstagramAppSecret, next.FacebookAppSecret, next.TikTokClientSecret = "", "", ""
	if err := json.Unmarshal(patch, &next); err != nil {
		m.mu.Unlock()
		return Settings{}, err
	}
	next.YouTubeAPIKey = mergeSecret(oldYT, next.YouTubeAPIKey)
	next.GoogleClientSecret = mergeSecret(oldGoogle, next.GoogleClientSecret)
	next.GitHubToken = mergeSecret(oldGH, next.GitHubToken)
	next.InstagramAppSecret = mergeSecret(oldIG, next.InstagramAppSecret)
	next.FacebookAppSecret = mergeSecret(oldFB, next.FacebookAppSecret)
	next.TikTokClientSecret = mergeSecret(oldTT, next.TikTokClientSecret)
	next.CloudToken = mergeSecret(oldCloud, next.CloudToken)
	fill(&next)
	stored := next
	stored.YouTubeAPIKey = m.st.Seal(next.YouTubeAPIKey)
	stored.GoogleClientSecret = m.st.Seal(next.GoogleClientSecret)
	stored.GitHubToken = m.st.Seal(next.GitHubToken)
	stored.InstagramAppSecret = m.st.Seal(next.InstagramAppSecret)
	stored.FacebookAppSecret = m.st.Seal(next.FacebookAppSecret)
	stored.TikTokClientSecret = m.st.Seal(next.TikTokClientSecret)
	stored.CloudToken = m.st.Seal(next.CloudToken)
	if err := m.st.PutSetting(key, stored); err != nil {
		m.mu.Unlock()
		return Settings{}, err
	}
	m.cur = next
	listeners := append([]func(Settings){}, m.listeners...)
	m.mu.Unlock()
	for _, fn := range listeners {
		fn(next)
	}
	return next, nil
}

func mergeSecret(old, in string) string {
	in = strings.TrimSpace(in)
	switch in {
	case "":
		return old
	case "-":
		return ""
	}
	if strings.HasPrefix(in, "•") || strings.HasPrefix(in, "...") {
		return old // masked value sent back unchanged
	}
	return in
}

// Mask returns a short hint of a secret.
func Mask(secret string) string {
	if secret == "" {
		return ""
	}
	if len(secret) <= 4 {
		return "••••"
	}
	return "••••" + secret[len(secret)-4:]
}

// Public returns settings safe for the UI (secrets masked).
func (m *Manager) Public() map[string]any {
	s := m.Get()
	b, _ := json.Marshal(s)
	out := map[string]any{}
	_ = json.Unmarshal(b, &out)
	out["youtubeApiKey"] = Mask(s.YouTubeAPIKey)
	out["googleClientSecret"] = Mask(s.GoogleClientSecret)
	out["githubToken"] = Mask(s.GitHubToken)
	out["hasGithubToken"] = s.GitHubToken != ""
	out["hasYoutubeApiKey"] = s.YouTubeAPIKey != ""
	out["hasGoogleOAuth"] = s.GoogleClientID != "" && s.GoogleClientSecret != ""
	out["instagramAppSecret"] = Mask(s.InstagramAppSecret)
	out["facebookAppSecret"] = Mask(s.FacebookAppSecret)
	out["tiktokClientSecret"] = Mask(s.TikTokClientSecret)
	out["cloudToken"] = Mask(s.CloudToken)
	out["hasCloudToken"] = s.CloudToken != ""
	out["hasInstagramApp"] = s.InstagramAppID != "" && s.InstagramAppSecret != ""
	out["hasFacebookApp"] = s.FacebookAppID != "" && s.FacebookAppSecret != ""
	out["hasTiktokApp"] = s.TikTokClientKey != "" && s.TikTokClientSecret != ""
	return out
}
