package insights

import (
	"net/url"
	"strings"

	"kleos/internal/model"
)

// The links on top of a channel page. YouTube chooses the icon of each button
// from the address, so a link that was copied inside an app can show the wrong
// icon, expire, or open a page that does not work in a browser.

// LinkProblem is a channel link that does not work as it should.
type LinkProblem struct {
	Label     string `json:"label"`     // the text on the button, for example TIKTOK
	URL       string `json:"url"`       // the address that the channel has now
	Kind      string `json:"kind"`      // wrapper | profilecard | tracking
	ShowsIcon string `json:"showsIcon"` // the platform whose icon YouTube shows now
	Target    string `json:"target"`    // the platform that the link must open
	Correct   string `json:"correct"`   // the address to put instead
}

// Link problem kinds.
const (
	LinkWrapper     = "wrapper"     // a redirect of an app: l.instagram.com/?u=...
	LinkProfileCard = "profilecard" // an Instagram profile card: it opens only in the app
	LinkTracking    = "tracking"    // works, but carries share and tracking codes
)

// hostPlatforms give the platform of an address, by the end of its host.
var hostPlatforms = []struct{ host, platform string }{
	{"instagram.com", model.PlatInstagram}, {"tiktok.com", model.PlatTikTok}, {"facebook.com", model.PlatFacebook}, {"fb.com", model.PlatFacebook},
	{"x.com", model.PlatX}, {"twitter.com", model.PlatX}, {"threads.net", model.PlatThreads}, {"threads.com", model.PlatThreads}, {"youtube.com", model.PlatYouTube},
	{"twitch.tv", model.PlatTwitch}, {"discord.gg", model.PlatDiscord}, {"discord.com", model.PlatDiscord}, {"spotify.com", model.PlatSpotify},
	{"linkedin.com", model.PlatLinkedIn}, {"snapchat.com", model.PlatSnapchat}, {"pinterest.com", model.PlatPinterest}, {"linktr.ee", model.PlatLinktree},
	{"patreon.com", model.PlatPatreon}, {"kick.com", model.PlatKick}, {"t.me", model.PlatTelegram},
}

// HostPlatform returns the platform of an address, or "" for a website.
func HostPlatform(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for _, p := range hostPlatforms {
		if host == p.host || strings.HasSuffix(host, "."+p.host) {
			return p.platform
		}
	}
	return ""
}

// labelPlatform reads the platform from the text of a button: "TIKTOK", "My Insta".
func labelPlatform(label string) string {
	l := strings.ToLower(label)
	for _, p := range []struct{ word, platform string }{
		{"tiktok", model.PlatTikTok}, {"tik tok", model.PlatTikTok}, {"insta", model.PlatInstagram}, {"facebook", model.PlatFacebook},
		{"twitch", model.PlatTwitch}, {"discord", model.PlatDiscord}, {"spotify", model.PlatSpotify}, {"twitter", model.PlatX}, {"threads", model.PlatThreads},
	} {
		if strings.Contains(l, p.word) {
			return p.platform
		}
	}
	return ""
}

// trackingParams are share and tracking codes. A profile link works without them.
var trackingParams = map[string]bool{"igsh": true, "igshid": true, "fbclid": true, "si": true, "_t": true, "_r": true, "is_from_webapp": true, "sender_device": true, "ref": true, "feature": true, "mibextid": true}

// CleanLink removes the share and tracking codes from an address.
func CleanLink(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return raw
	}
	q := u.Query()
	for k := range q {
		if trackingParams[strings.ToLower(k)] || strings.HasPrefix(strings.ToLower(k), "utm_") {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Fragment = ""
	return u.String()
}

// unwrap returns the real address inside an app redirect, or "".
func unwrap(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	switch host {
	case "l.instagram.com", "l.facebook.com", "lm.facebook.com", "l.messenger.com", "l.threads.net", "l.threads.com":
		return u.Query().Get("u")
	}
	if strings.HasSuffix(host, "youtube.com") && u.Path == "/redirect" {
		return u.Query().Get("q")
	}
	return ""
}

// ChannelLinkProblems finds the channel links that show a wrong icon, open a dead
// page, or carry tracking codes. Each problem has the address to put instead.
func ChannelLinkProblems(links []model.SocialLink) []LinkProblem {
	var out []LinkProblem
	for _, l := range links {
		if l.Source != "" && l.Source != "about" {
			continue // only the links on top of the channel page
		}
		u, err := url.Parse(strings.TrimSpace(l.URL))
		if err != nil || u.Host == "" {
			continue
		}
		shows := HostPlatform(l.URL)
		if inner := unwrap(u); inner != "" {
			target := HostPlatform(inner)
			if target == "" {
				target = labelPlatform(l.Label)
			}
			out = append(out, LinkProblem{Label: l.Label, URL: l.URL, Kind: LinkWrapper, ShowsIcon: shows, Target: target, Correct: profileRoot(CleanLink(inner))})
			continue
		}
		if shows == model.PlatInstagram && strings.Contains(strings.ToLower(u.Path), "/profilecard") {
			name := strings.Trim(strings.SplitN(strings.Trim(u.Path, "/"), "/", 2)[0], " ")
			out = append(out, LinkProblem{Label: l.Label, URL: l.URL, Kind: LinkProfileCard, ShowsIcon: shows, Target: shows, Correct: "https://www.instagram.com/" + name})
			continue
		}
		if clean := CleanLink(l.URL); clean != l.URL && hasTracking(u) {
			out = append(out, LinkProblem{Label: l.Label, URL: l.URL, Kind: LinkTracking, ShowsIcon: shows, Target: shows, Correct: profileRoot(clean)})
		}
	}
	return out
}

func hasTracking(u *url.URL) bool {
	for k := range u.Query() {
		if trackingParams[strings.ToLower(k)] || strings.HasPrefix(strings.ToLower(k), "utm_") {
			return true
		}
	}
	return false
}

// profileRoot writes a profile address in its usual form: https://www.tiktok.com/@name.
func profileRoot(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	if u.RawQuery == "" {
		u.Path = strings.TrimRight(u.Path, "/")
	}
	return u.String()
}
