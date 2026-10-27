package socials

import (
	"net/url"
	"sort"
	"strings"

	"kleos/internal/model"
)

// order is the stable display order of platforms in a socials block.
var order = []string{
	model.PlatYouTube, model.PlatInstagram, model.PlatTikTok, model.PlatFacebook,
	model.PlatX, model.PlatThreads, model.PlatTwitch, model.PlatKick, model.PlatDiscord,
	model.PlatPatreon, model.PlatSpotify, model.PlatLinkedIn, model.PlatSnapchat,
	model.PlatPinterest, model.PlatTelegram, model.PlatWhatsApp, model.PlatLinktree,
	model.PlatWebsite, model.PlatShop, model.PlatEmail, model.PlatOther,
}

var labels = map[string]string{
	model.PlatInstagram: "Instagram",
	model.PlatTikTok:    "TikTok",
	model.PlatFacebook:  "Facebook",
	model.PlatX:         "X (Twitter)",
	model.PlatThreads:   "Threads",
	model.PlatYouTube:   "YouTube",
	model.PlatDiscord:   "Discord",
	model.PlatTwitch:    "Twitch",
	model.PlatKick:      "Kick",
	model.PlatPatreon:   "Patreon",
	model.PlatSpotify:   "Spotify",
	model.PlatLinkedIn:  "LinkedIn",
	model.PlatSnapchat:  "Snapchat",
	model.PlatPinterest: "Pinterest",
	model.PlatTelegram:  "Telegram",
	model.PlatWhatsApp:  "WhatsApp",
	model.PlatLinktree:  "Linktree",
	model.PlatEmail:     "Email",
	model.PlatWebsite:   "Website",
	model.PlatShop:      "Shop",
	model.PlatOther:     "Other",
}

var labelsEl = map[string]string{
	model.PlatWebsite: "Ιστοσελίδα",
	model.PlatShop:    "Κατάστημα",
	model.PlatEmail:   "Email",
	model.PlatOther:   "Σύνδεσμος",
}

var emojis = map[string]string{
	model.PlatYouTube:   "▶️",
	model.PlatInstagram: "📸",
	model.PlatTikTok:    "🎵",
	model.PlatFacebook:  "👍",
	model.PlatX:         "🐦",
	model.PlatThreads:   "🧵",
	model.PlatTwitch:    "🎮",
	model.PlatKick:      "🟢",
	model.PlatDiscord:   "💬",
	model.PlatPatreon:   "❤️",
	model.PlatSpotify:   "🎧",
	model.PlatLinkedIn:  "💼",
	model.PlatSnapchat:  "👻",
	model.PlatPinterest: "📌",
	model.PlatTelegram:  "✈️",
	model.PlatWhatsApp:  "📱",
	model.PlatLinktree:  "🌳",
	model.PlatWebsite:   "🌐",
	model.PlatShop:      "🛒",
	model.PlatEmail:     "✉️",
	model.PlatOther:     "🔗",
}

// Platforms returns all platform ids in the stable block order.
func Platforms() []string { return append([]string(nil), order...) }

// PlatformLabel is the display name of a platform id ("Instagram").
func PlatformLabel(platform string) string {
	if l, ok := labels[platform]; ok {
		return l
	}
	if platform == "" {
		return ""
	}
	return strings.ToUpper(platform[:1]) + platform[1:]
}

// PlatformEmoji is the emoji used for a platform in a socials block.
func PlatformEmoji(platform string) string {
	if e, ok := emojis[platform]; ok {
		return e
	}
	return "🔗"
}

// IsSocial reports whether a platform id is an account-based social network
// (a link that should point to the creator's own account). Websites, shops,
// e-mail and unknown links are not socials.
func IsSocial(platform string) bool {
	switch platform {
	case model.PlatWebsite, model.PlatShop, model.PlatOther, model.PlatEmail, "":
		return false
	}
	_, ok := labels[platform]
	return ok
}

func hostIs(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// stripHostPrefixes removes "www.", "m.", "mobile." ... from a lower-case host.
func stripHostPrefixes(host string) string {
	for {
		changed := false
		for _, p := range []string{"www.", "m.", "mobile.", "web.", "touch.", "mbasic."} {
			if strings.HasPrefix(host, p) && strings.Count(host, ".") > 1 {
				host = host[len(p):]
				changed = true
			}
		}
		if !changed {
			return host
		}
	}
}

// parsed is a tolerant URL parse used by Classify and Normalize.
type parsed struct {
	host  string // lower-case, prefixes stripped
	rawH  string // lower-case host as written (with www. ...)
	segs  []string
	query url.Values
	path  string // escaped path as written
	frag  string
}

func parse(raw string) (parsed, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return parsed{}, false
	}
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		if i := strings.Index(low, "://"); i >= 0 && i < 10 {
			return parsed{}, false
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return parsed{}, false
	}
	h := strings.ToLower(u.Hostname())
	p := parsed{rawH: h, host: stripHostPrefixes(h), query: u.Query(), path: u.EscapedPath(), frag: u.Fragment}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg != "" {
			p.segs = append(p.segs, seg)
		}
	}
	return p, true
}

func seg(p parsed, i int) string {
	if i < len(p.segs) {
		return p.segs[i]
	}
	return ""
}

func isEmailLike(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(low, "mailto:") {
		return true
	}
	at := strings.IndexByte(low, '@')
	return at > 0 && !strings.Contains(low, "/") && strings.Contains(low[at:], ".")
}

func emailAddr(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "mailto:") {
		s = s[len("mailto:"):]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

var shopHosts = []string{
	"teespring.com", "creator-spring.com", "spri.ng", "spreadshirt.com", "spreadshirt.gr", "spreadshirt.de",
	"spreadshirt.net", "spreadshop.com", "myspreadshop.com", "myspreadshop.gr", "fourthwall.com",
	"myshopify.com", "teemill.com", "redbubble.com", "bonfire.com", "represent.com", "merchbar.com",
	"crowdmade.com", "shop.app", "printful.me", "threadless.com", "streamlabs.com",
}

var linkInBioHosts = []string{
	"linktr.ee", "beacons.ai", "beacons.page", "campsite.bio", "lnk.bio", "bio.link", "solo.to", "hoo.be",
	"msha.ke", "linkin.bio", "tap.bio", "allmylinks.com", "stan.store", "koji.to", "withkoji.com", "linkpop.com",
}

var shortenerHosts = []string{
	"bit.ly", "bitly.com", "tinyurl.com", "goo.gl", "t.co", "ow.ly", "is.gd", "buff.ly", "rebrand.ly",
	"cutt.ly", "shorturl.at", "rb.gy", "tiny.cc", "s.id", "v.gd", "t.ly", "short.io", "bl.ink", "shorte.st",
	"adf.ly", "lnkd.in", "dlvr.it", "ift.tt", "trib.al", "soo.gd", "clck.ru", "qr.ae", "tr.ee", "urlz.fr",
}

// IsShortener reports whether a URL uses a generic link shortener that hides
// the destination (bit.ly, tinyurl ...). Platform-owned short links such as
// youtu.be, fb.me or vm.tiktok.com are not counted.
func IsShortener(rawURL string) bool {
	h := stripHostPrefixes(hostOf(rawURL))
	for _, d := range shortenerHosts {
		if hostIs(h, d) {
			return true
		}
	}
	return false
}

var affiliateHosts = []string{
	"amzn.to", "amzn.eu", "geni.us", "go.skimresources.com", "shareasale.com", "awin1.com", "click.linksynergy.com",
	"rstyle.me", "shopstyle.it", "howl.me", "sjv.io", "pxf.io", "anrdoezrs.net", "jdoqocy.com", "tkqlhce.com",
	"dpbolvw.net", "kqzyfj.com", "prf.hn", "linkpay.gr", "tradedoubler.com", "lt45.net", "hotmart.com",
	"impact.com", "partnerize.com", "admitad.com", "aliexpress.com/e/", "s.click.aliexpress.com", "bit.ly/aff",
	"temu.to", "ltk.app", "liketk.it",
}

// IsAffiliate reports whether a URL looks like an affiliate / tracking link
// (Amazon tag=, amzn.to, known affiliate networks, ?ref= / ?aff= codes).
func IsAffiliate(rawURL string) bool {
	low := strings.ToLower(rawURL)
	h := stripHostPrefixes(hostOf(low))
	for _, d := range affiliateHosts {
		if strings.Contains(d, "/") {
			if strings.Contains(low, d) {
				return true
			}
			continue
		}
		if hostIs(h, d) {
			return true
		}
	}
	p, ok := parse(low)
	if !ok {
		return false
	}
	if strings.Contains(h, "amazon.") && p.query.Get("tag") != "" {
		return true
	}
	for _, k := range []string{"aff", "affid", "aff_id", "affiliate", "affiliate_id", "ref_id", "referral", "irclickid", "clickref", "awc"} {
		if p.query.Has(k) {
			return true
		}
	}
	if p.query.Has("ref") && !IsSocial(platformOf(p)) && p.host != "youtube.com" {
		return true
	}
	return strings.Contains(p.path, "/aff/") || strings.Contains(p.path, "/ref/") || strings.Contains(p.path, "/affiliate/")
}

// Classify returns the platform id (model.Plat*) and the account handle of a URL.
// Handles are lower-case and without "@", except where the platform's ids are
// case-sensitive (YouTube channel ids, Discord invites, Spotify ids). Video,
// post and short links keep their platform with an empty handle.
func Classify(rawURL string) (platform, handle string) {
	if isEmailLike(rawURL) {
		return model.PlatEmail, emailAddr(rawURL)
	}
	p, ok := parse(Unwrap(rawURL))
	if !ok {
		return model.PlatOther, ""
	}
	return classifyParsed(p)
}

func platformOf(p parsed) string {
	pl, _ := classifyParsed(p)
	return pl
}

func lowerNoAt(s string) string { return strings.ToLower(strings.TrimPrefix(s, "@")) }

func classifyParsed(p parsed) (string, string) {
	h := p.host
	s0, s1, s2 := seg(p, 0), seg(p, 1), seg(p, 2)
	l0 := strings.ToLower(s0)
	switch {
	case hostIs(h, "instagram.com") || hostIs(h, "instagr.am"):
		switch l0 {
		case "", "p", "reel", "reels", "tv", "explore", "accounts", "direct", "about", "developer", "legal", "s", "web", "challenge":
			return model.PlatInstagram, ""
		case "stories":
			if s1 != "" && s1 != "highlights" {
				return model.PlatInstagram, lowerNoAt(s1)
			}
			return model.PlatInstagram, ""
		}
		return model.PlatInstagram, lowerNoAt(s0)

	case hostIs(h, "tiktok.com"):
		if strings.HasPrefix(p.rawH, "vm.") || strings.HasPrefix(p.rawH, "vt.") || l0 == "t" {
			return model.PlatTikTok, ""
		}
		if strings.HasPrefix(s0, "@") && len(s0) > 1 {
			return model.PlatTikTok, lowerNoAt(s0)
		}
		return model.PlatTikTok, ""

	case hostIs(h, "facebook.com") || hostIs(h, "fb.com") || hostIs(h, "fb.me") || hostIs(h, "fb.watch") || hostIs(h, "fb.gg"):
		if hostIs(h, "fb.watch") {
			return model.PlatFacebook, ""
		}
		switch l0 {
		case "profile.php":
			if id := p.query.Get("id"); id != "" {
				return model.PlatFacebook, "id:" + id
			}
			return model.PlatFacebook, ""
		case "people":
			if s2 != "" {
				return model.PlatFacebook, "id:" + s2
			}
			return model.PlatFacebook, ""
		case "pages":
			if s1 != "" {
				if s2 != "" && isDigits(s2) {
					return model.PlatFacebook, "id:" + s2
				}
				return model.PlatFacebook, strings.ToLower(s1)
			}
			return model.PlatFacebook, ""
		case "groups":
			if s1 != "" {
				return model.PlatFacebook, "groups/" + strings.ToLower(s1)
			}
			return model.PlatFacebook, ""
		case "", "watch", "share", "sharer", "sharer.php", "story.php", "photo", "photo.php", "photos", "permalink.php",
			"hashtag", "reel", "reels", "events", "login", "login.php", "plugins", "dialog", "l.php", "home.php",
			"marketplace", "gaming", "help", "policies", "privacy", "video.php", "videos", "media", "stories", "business", "ads":
			return model.PlatFacebook, ""
		}
		return model.PlatFacebook, strings.ToLower(s0)

	case hostIs(h, "x.com") || hostIs(h, "twitter.com"):
		switch l0 {
		case "", "home", "i", "intent", "share", "search", "hashtag", "explore", "settings", "messages", "notifications",
			"compose", "login", "signup", "tos", "privacy", "logout":
			return model.PlatX, ""
		}
		return model.PlatX, lowerNoAt(s0)

	case hostIs(h, "threads.net") || hostIs(h, "threads.com"):
		if strings.HasPrefix(s0, "@") && len(s0) > 1 {
			return model.PlatThreads, lowerNoAt(s0)
		}
		return model.PlatThreads, ""

	case hostIs(h, "youtube.com") || hostIs(h, "youtu.be") || hostIs(h, "youtube-nocookie.com"):
		if hostIs(h, "youtu.be") {
			return model.PlatYouTube, ""
		}
		switch {
		case strings.HasPrefix(s0, "@") && len(s0) > 1:
			return model.PlatYouTube, lowerNoAt(s0)
		case l0 == "c" && s1 != "":
			return model.PlatYouTube, "c/" + strings.ToLower(s1)
		case l0 == "user" && s1 != "":
			return model.PlatYouTube, "user/" + strings.ToLower(s1)
		case l0 == "channel" && s1 != "":
			return model.PlatYouTube, "channel/" + s1
		}
		switch l0 {
		case "", "watch", "shorts", "live", "embed", "playlist", "results", "feed", "hashtag", "redirect", "post",
			"attribution_link", "clip", "v", "e", "premium", "gaming", "music", "kids", "account", "t", "about",
			"howyoutubeworks", "creators", "signin", "logout", "upload", "subscription_center", "source", "podcasts":
			return model.PlatYouTube, ""
		}
		return model.PlatYouTube, "c/" + strings.ToLower(s0)

	case hostIs(h, "discord.gg"):
		return model.PlatDiscord, s0
	case hostIs(h, "discord.com") || hostIs(h, "discordapp.com"):
		switch l0 {
		case "invite":
			return model.PlatDiscord, s1
		case "users":
			if s1 != "" {
				return model.PlatDiscord, "user/" + s1
			}
		}
		return model.PlatDiscord, ""

	case hostIs(h, "twitch.tv"):
		if strings.HasPrefix(p.rawH, "clips.") {
			return model.PlatTwitch, ""
		}
		switch l0 {
		case "", "videos", "directory", "p", "settings", "downloads", "jobs", "turbo", "search", "subscriptions", "inventory", "wallet":
			return model.PlatTwitch, ""
		}
		return model.PlatTwitch, strings.ToLower(s0)

	case hostIs(h, "kick.com"):
		switch l0 {
		case "", "categories", "browse", "search", "video", "following", "terms-of-service", "privacy-policy":
			return model.PlatKick, ""
		}
		return model.PlatKick, lowerNoAt(s0)

	case hostIs(h, "patreon.com"):
		switch l0 {
		case "c":
			if s1 != "" {
				return model.PlatPatreon, strings.ToLower(s1)
			}
		case "user":
			if u := p.query.Get("u"); u != "" {
				return model.PlatPatreon, "id:" + u
			}
		case "", "posts", "join", "home", "login", "search", "about", "checkout", "messages", "notifications", "explore":
			return model.PlatPatreon, ""
		default:
			return model.PlatPatreon, strings.ToLower(s0)
		}
		return model.PlatPatreon, ""

	case hostIs(h, "spotify.com") || hostIs(h, "spotify.link") || hostIs(h, "spoti.fi"):
		segs := p.segs
		if len(segs) > 0 && strings.HasPrefix(strings.ToLower(segs[0]), "intl-") {
			segs = segs[1:]
		}
		if len(segs) >= 2 {
			switch strings.ToLower(segs[0]) {
			case "show", "artist", "user", "playlist", "album", "episode", "track":
				return model.PlatSpotify, strings.ToLower(segs[0]) + "/" + segs[1]
			}
		}
		return model.PlatSpotify, ""

	case hostIs(h, "linkedin.com"):
		switch l0 {
		case "in", "company", "school", "showcase":
			if s1 != "" {
				return model.PlatLinkedIn, l0 + "/" + strings.ToLower(s1)
			}
		}
		return model.PlatLinkedIn, ""
	case hostIs(h, "lnkd.in"):
		return model.PlatLinkedIn, ""

	case hostIs(h, "snapchat.com"):
		if l0 == "add" && s1 != "" {
			return model.PlatSnapchat, lowerNoAt(s1)
		}
		if strings.HasPrefix(s0, "@") && len(s0) > 1 {
			return model.PlatSnapchat, lowerNoAt(s0)
		}
		return model.PlatSnapchat, ""

	case hostIs(h, "pin.it"):
		return model.PlatPinterest, ""
	case strings.HasPrefix(h, "pinterest.") || strings.Contains(h, ".pinterest."):
		switch l0 {
		case "", "pin", "search", "ideas", "today", "business", "categories":
			return model.PlatPinterest, ""
		}
		return model.PlatPinterest, strings.ToLower(s0)

	case hostIs(h, "t.me") || hostIs(h, "telegram.me") || hostIs(h, "telegram.dog"):
		if l0 == "s" {
			s0, l0 = s1, strings.ToLower(s1)
		}
		if l0 == "" || l0 == "joinchat" || l0 == "addstickers" || strings.HasPrefix(s0, "+") {
			return model.PlatTelegram, ""
		}
		return model.PlatTelegram, lowerNoAt(s0)

	case hostIs(h, "wa.me"):
		return model.PlatWhatsApp, digitsOnly(s0)
	case hostIs(h, "whatsapp.com"):
		if strings.HasPrefix(p.rawH, "chat.") && s0 != "" {
			return model.PlatWhatsApp, "group/" + s0
		}
		if l0 == "channel" && s1 != "" {
			return model.PlatWhatsApp, "channel/" + s1
		}
		if ph := p.query.Get("phone"); ph != "" {
			return model.PlatWhatsApp, digitsOnly(ph)
		}
		return model.PlatWhatsApp, ""
	}

	for _, d := range linkInBioHosts {
		if hostIs(h, d) {
			if s0 == "" {
				return model.PlatLinktree, ""
			}
			return model.PlatLinktree, lowerNoAt(s0)
		}
	}
	if isShopHost(h, p) {
		return model.PlatShop, ""
	}
	return model.PlatWebsite, ""
}

func isShopHost(h string, p parsed) bool {
	for _, d := range shopHosts {
		if hostIs(h, d) {
			return true
		}
	}
	if hostIs(h, "etsy.com") && strings.EqualFold(seg(p, 0), "shop") {
		return true
	}
	if strings.HasSuffix(h, ".shop") || strings.HasSuffix(h, ".store") {
		return true
	}
	first := h
	if i := strings.IndexByte(h, '.'); i >= 0 {
		first = h[:i]
	}
	switch first {
	case "shop", "store", "merch", "eshop", "e-shop":
		return strings.Count(h, ".") >= 2
	}
	return false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func digitsOnly(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// trackingParams are removed by Normalize (any platform).
var trackingParams = toSet(strings.Fields(`igsh igshid si fbclid gclid dclid msclkid mc_cid mc_eid feature ref_src ref_url
mibextid sub_confirmation _r _t is_from_webapp sender_device share_app_id share_link_id hl app ab_channel
utm_source utm_medium utm_campaign utm_term utm_content utm_id utm_name utm_brand utm_social utm_social-type
rdid __cft__ __tn__ paipv eav sfnsn wtsid _branch_match_id epik ttclid twclid li_fat_id trk lipi`))

// caseInsensitive platforms have lower-cased paths after Normalize.
func caseInsensitivePath(platform string) bool {
	switch platform {
	case model.PlatInstagram, model.PlatTikTok, model.PlatFacebook, model.PlatX, model.PlatThreads,
		model.PlatTwitch, model.PlatKick, model.PlatPatreon, model.PlatLinktree, model.PlatTelegram,
		model.PlatSnapchat, model.PlatPinterest, model.PlatLinkedIn:
		return true
	}
	return false
}

// Normalize returns a canonical form of a URL for comparison
// (https, lower-case host, no "www.", no trailing slash, no tracking params).
// E-mail addresses become "mailto:<lower-case address>".
func Normalize(rawURL string) string {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return ""
	}
	if isEmailLike(raw) {
		return "mailto:" + emailAddr(raw)
	}
	raw = Unwrap(raw)
	p, ok := parse(raw)
	if !ok {
		return raw
	}
	platform, _ := classifyParsed(p)
	host := p.host
	switch {
	case hostIs(host, "twitter.com"):
		host = "x.com"
	case host == "instagr.am":
		host = "instagram.com"
	case host == "fb.com":
		host = "facebook.com"
	case host == "threads.net":
		host = "threads.com"
	case host == "discordapp.com":
		host = "discord.com"
	case host == "telegram.me" || host == "telegram.dog":
		host = "t.me"
	case host == "youtube-nocookie.com":
		host = "youtube.com"
	}
	path := p.path
	q := p.query
	if host == "youtu.be" && len(p.segs) > 0 {
		host = "youtube.com"
		path = "/watch"
		nq := url.Values{}
		nq.Set("v", p.segs[0])
		q = nq
	}
	if host == "youtube.com" && len(p.segs) >= 2 && (strings.EqualFold(p.segs[0], "shorts") || strings.EqualFold(p.segs[0], "live") || strings.EqualFold(p.segs[0], "embed")) {
		path = "/watch"
		nq := url.Values{}
		nq.Set("v", p.segs[1])
		q = nq
	}
	path = strings.TrimRight(path, "/")
	switch {
	case caseInsensitivePath(platform):
		path = strings.ToLower(path)
	case platform == model.PlatYouTube && len(p.segs) > 0:
		l0 := strings.ToLower(p.segs[0])
		if strings.HasPrefix(p.segs[0], "@") || l0 == "c" || l0 == "user" {
			path = strings.ToLower(path)
		}
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		lk := strings.ToLower(k)
		if trackingParams[lk] || strings.HasPrefix(lk, "utm_") {
			continue
		}
		if host == "x.com" && (lk == "s" || lk == "t") {
			continue
		}
		if platform == model.PlatYouTube && lk == "t" {
			continue
		}
		if (lk == "ref" || lk == "ref_") && IsSocial(platform) {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("https://")
	b.WriteString(host)
	b.WriteString(path)
	for i, k := range keys {
		vs := q[k]
		sort.Strings(vs)
		for j, v := range vs {
			if i == 0 && j == 0 {
				b.WriteByte('?')
			} else {
				b.WriteByte('&')
			}
			b.WriteString(url.QueryEscape(k))
			b.WriteByte('=')
			b.WriteString(url.QueryEscape(v))
		}
	}
	return b.String()
}

// SameTarget reports whether two URLs point to the same account/page.
// Two links of the same platform with the same non-empty handle are the same
// target even when their URL forms differ (twitter.com vs x.com, @ vs /add/).
func SameTarget(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	pa, ha := Classify(a)
	pb, hb := Classify(b)
	if pa == pb && ha != "" && hb != "" {
		if pa == model.PlatYouTube || pa == model.PlatDiscord || pa == model.PlatSpotify {
			return ha == hb
		}
		return strings.EqualFold(ha, hb)
	}
	return Normalize(a) == Normalize(b)
}

// CanonicalURL turns a profile value into a clean, clickable URL: a bare
// handle ("@nikos" or "nikos") becomes the platform's profile URL, a
// scheme-less URL gets "https://", tracking parameters are removed, and an
// e-mail stays a plain address. Unknown values are returned trimmed.
func CanonicalURL(platform, value string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if platform == model.PlatEmail || isEmailLike(v) {
		return emailAddr(v)
	}
	if !strings.ContainsAny(v, "./") {
		h := strings.TrimPrefix(v, "@")
		if t, ok := profileTemplates[platform]; ok && h != "" {
			return strings.ReplaceAll(t, "{h}", h)
		}
		return v
	}
	low := strings.ToLower(v)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		v = "https://" + v
	}
	return stripTracking(v)
}

var profileTemplates = map[string]string{
	model.PlatInstagram: "https://www.instagram.com/{h}",
	model.PlatTikTok:    "https://www.tiktok.com/@{h}",
	model.PlatFacebook:  "https://www.facebook.com/{h}",
	model.PlatX:         "https://x.com/{h}",
	model.PlatThreads:   "https://www.threads.com/@{h}",
	model.PlatYouTube:   "https://www.youtube.com/@{h}",
	model.PlatTwitch:    "https://www.twitch.tv/{h}",
	model.PlatKick:      "https://kick.com/{h}",
	model.PlatPatreon:   "https://www.patreon.com/{h}",
	model.PlatDiscord:   "https://discord.gg/{h}",
	model.PlatLinkedIn:  "https://www.linkedin.com/in/{h}",
	model.PlatSnapchat:  "https://www.snapchat.com/add/{h}",
	model.PlatPinterest: "https://www.pinterest.com/{h}",
	model.PlatTelegram:  "https://t.me/{h}",
	model.PlatWhatsApp:  "https://wa.me/{h}",
	model.PlatLinktree:  "https://linktr.ee/{h}",
}

// stripTracking removes tracking query parameters but keeps the URL's
// formatting otherwise.
func stripTracking(u string) string {
	qi := strings.IndexByte(u, '?')
	if qi < 0 {
		return u
	}
	base, rest := u[:qi], u[qi+1:]
	frag := ""
	if fi := strings.IndexByte(rest, '#'); fi >= 0 {
		rest, frag = rest[:fi], rest[fi:]
	}
	var keep []string
	for _, kv := range strings.Split(rest, "&") {
		if kv == "" {
			continue
		}
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		lk := strings.ToLower(k)
		if trackingParams[lk] || strings.HasPrefix(lk, "utm_") {
			continue
		}
		keep = append(keep, kv)
	}
	if len(keep) == 0 {
		return base + frag
	}
	return base + "?" + strings.Join(keep, "&") + frag
}

// Health states returned by HealthState.
const (
	HealthOK           = "ok"
	HealthBroken       = "broken"
	HealthUnverifiable = "unverifiable" // bot-protected site refused the checker (403/429/999)
	HealthUnknown      = "unknown"      // not checked
)

// HealthState interprets a link check. 4xx/5xx and network errors are
// broken, except rate limiting (429) anywhere and 401/403/999 on social sites
// that block robots, which are "unverifiable".
func HealthState(h model.LinkHealth, rawURL string) string {
	if h.CheckedAt.IsZero() && h.Status == 0 && h.Error == "" && !h.OK {
		return HealthUnknown
	}
	if h.OK || (h.Status >= 200 && h.Status < 400) {
		return HealthOK
	}
	u := rawURL
	if u == "" {
		u = h.URL
	}
	pl, _ := Classify(u)
	social := IsSocial(pl) || pl == model.PlatLinktree
	switch {
	case h.Status == 429:
		return HealthUnverifiable
	case social && (h.Status == 401 || h.Status == 403 || h.Status == 999 || h.Status == 0):
		return HealthUnverifiable
	case h.Status >= 400:
		return HealthBroken
	case h.Status == 0 && h.Error != "":
		return HealthBroken
	}
	return HealthUnknown
}

// LookupHealth finds the health entry of a URL in a map keyed by URL as
// written, falling back to scheme-added and normalized forms.
func LookupHealth(health map[string]model.LinkHealth, rawURL string) (model.LinkHealth, bool) {
	if len(health) == 0 {
		return model.LinkHealth{}, false
	}
	if h, ok := health[rawURL]; ok {
		return h, true
	}
	low := strings.ToLower(rawURL)
	if !strings.HasPrefix(low, "http") {
		if h, ok := health["https://"+rawURL]; ok {
			return h, true
		}
		if h, ok := health["http://"+rawURL]; ok {
			return h, true
		}
	}
	n := Normalize(rawURL)
	for k, h := range health {
		if Normalize(k) == n {
			return h, true
		}
	}
	return model.LinkHealth{}, false
}
