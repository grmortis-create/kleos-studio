package youtube

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// Video ids
// ---------------------------------------------------------------------------

var videoIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// IsVideoID reports whether s looks like an 11-character YouTube video id.
func IsVideoID(s string) bool { return videoIDRe.MatchString(s) }

var channelIDRe = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

// IsChannelID reports whether s looks like a channel id (UC + 22 chars).
func IsChannelID(s string) bool { return channelIDRe.MatchString(s) }

// ParseVideoID extracts a video id from a URL or returns the input if it is an id.
// It understands watch?v=, youtu.be/, /shorts/, /embed/, /live/, /v/, /e/ URLs,
// YouTube Studio links (studio.youtube.com/video/<id>/edit: where unlisted
// videos are found), with or without scheme, any youtube host, a link inside
// other text ("my new video: https://youtu.be/<id>") and bare 11-character ids.
// It returns "" when no id is found.
func ParseVideoID(input string) string {
	s := strings.Trim(strings.TrimSpace(input), `"'<>()[]`)
	if s == "" {
		return ""
	}
	if IsVideoID(s) {
		return s
	}
	if strings.ContainsAny(s, " \t\r\n") {
		// a link inside other text: the first word that is a YouTube video link
		for _, f := range strings.Fields(s) {
			if strings.Contains(strings.ToLower(f), "youtu") {
				if id := ParseVideoID(f); id != "" {
					return id
				}
			}
		}
		return ""
	}
	u := parseLooseURL(s)
	if u == nil {
		return ""
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	segs := pathSegments(u.Path)
	if host == "youtu.be" {
		if len(segs) > 0 && IsVideoID(segs[0]) {
			return segs[0]
		}
		return ""
	}
	if !isYouTubeHost(host) {
		return ""
	}
	if v := u.Query().Get("v"); IsVideoID(v) {
		return v
	}
	if len(segs) >= 2 {
		switch strings.ToLower(segs[0]) {
		case "shorts", "embed", "live", "v", "e", "watch":
			if IsVideoID(segs[1]) {
				return segs[1]
			}
		case "video": // YouTube Studio: studio.youtube.com/video/<id>/edit (also /analytics, /comments ...)
			if strings.HasPrefix(host, "studio.") && IsVideoID(segs[1]) {
				return segs[1]
			}
		}
	}
	// attribution_link?u=/watch%3Fv%3D...
	if inner := u.Query().Get("u"); inner != "" {
		if id := ParseVideoID("https://www.youtube.com" + inner); id != "" {
			return id
		}
	}
	return ""
}

func isYouTubeHost(host string) bool {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	switch host {
	case "youtube.com", "m.youtube.com", "music.youtube.com", "gaming.youtube.com",
		"youtube-nocookie.com", "youtu.be":
		return true
	}
	return strings.HasSuffix(host, ".youtube.com")
}

// parseLooseURL parses s as a URL, adding a scheme / host when missing.
func parseLooseURL(s string) *url.URL {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	low := strings.ToLower(s)
	switch {
	case strings.HasPrefix(low, "http://"), strings.HasPrefix(low, "https://"):
	case strings.HasPrefix(s, "//"):
		s = "https:" + s
	case strings.HasPrefix(s, "/"):
		s = "https://www.youtube.com" + s
	default:
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil
	}
	return u
}

func pathSegments(p string) []string {
	var out []string
	for _, seg := range strings.Split(p, "/") {
		if seg == "" {
			continue
		}
		if dec, err := url.PathUnescape(seg); err == nil {
			seg = dec
		}
		out = append(out, seg)
	}
	return out
}

// ---------------------------------------------------------------------------
// Channel references
// ---------------------------------------------------------------------------

type refKind int

const (
	refInvalid   refKind = iota
	refID                // UC... channel id
	refHandle            // @handle
	refCustom            // /c/Name or legacy youtube.com/Name
	refUser              // /user/Name
	refVideo             // a video id (resolve to the uploader)
	refAmbiguous         // 11 chars that may be a handle or a video id
)

type channelRef struct {
	kind  refKind
	value string // id, handle (without @), name or video id
}

// reserved first path segments that are not channel vanity URLs.
var reservedPaths = map[string]bool{
	"watch": true, "results": true, "feed": true, "playlist": true, "shorts": true,
	"embed": true, "live": true, "v": true, "e": true, "channel": true, "c": true,
	"user": true, "redirect": true, "account": true, "premium": true, "gaming": true,
	"hashtag": true, "post": true, "signin": true, "logout": true, "about": true,
	"t": true, "howyoutubeworks": true, "kids": true, "music": true, "trending": true,
	"attribution_link": true, "oembed": true, "s": true, "sw.js": true,
}

// isHandleRune reports whether r may appear in a YouTube handle (letters of
// any script, digits, underscore, hyphen, period, middle dot).
func isHandleRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '·' || unicode.Is(unicode.Mn, r)
}

func isHandle(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 100 {
		return false
	}
	for _, r := range s {
		if !isHandleRune(r) {
			return false
		}
	}
	return true
}

// parseChannelRef classifies any user input that points to a channel.
func parseChannelRef(input string) channelRef {
	s := strings.TrimSpace(input)
	s = strings.Trim(s, "<>\"'")
	if s == "" {
		return channelRef{}
	}
	if IsChannelID(s) {
		return channelRef{refID, s}
	}
	if strings.HasPrefix(s, "@") {
		h := s[1:]
		if i := strings.IndexAny(h, "/?#"); i >= 0 {
			h = h[:i]
		}
		if dec, err := url.PathUnescape(h); err == nil {
			h = dec
		}
		if isHandle(h) {
			return channelRef{refHandle, h}
		}
		return channelRef{}
	}
	low := strings.ToLower(s)
	looksURL := strings.Contains(low, "youtube.com") || strings.Contains(low, "youtu.be") ||
		strings.HasPrefix(s, "/") || strings.HasPrefix(low, "http")
	if looksURL {
		if u := parseLooseURL(s); u != nil {
			host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
			if host == "youtu.be" || isYouTubeHost(host) {
				return channelRefFromURL(u, host)
			}
		}
		return channelRef{}
	}
	if dec, err := url.PathUnescape(s); err == nil {
		s = dec
	}
	if IsVideoID(s) {
		return channelRef{refAmbiguous, s}
	}
	if isHandle(s) {
		return channelRef{refHandle, s}
	}
	return channelRef{}
}

func channelRefFromURL(u *url.URL, host string) channelRef {
	segs := pathSegments(u.Path)
	if host == "youtu.be" {
		if len(segs) > 0 && IsVideoID(segs[0]) {
			return channelRef{refVideo, segs[0]}
		}
		return channelRef{}
	}
	if id := ParseVideoID(u.String()); id != "" {
		return channelRef{refVideo, id}
	}
	if len(segs) == 0 {
		return channelRef{}
	}
	first := segs[0]
	switch {
	case strings.HasPrefix(first, "@"):
		if isHandle(first[1:]) {
			return channelRef{refHandle, first[1:]}
		}
	case strings.EqualFold(first, "channel") && len(segs) > 1:
		if IsChannelID(segs[1]) {
			return channelRef{refID, segs[1]}
		}
	case strings.EqualFold(first, "c") && len(segs) > 1:
		return channelRef{refCustom, segs[1]}
	case strings.EqualFold(first, "user") && len(segs) > 1:
		return channelRef{refUser, segs[1]}
	case !reservedPaths[strings.ToLower(first)] && isHandle(first):
		return channelRef{refCustom, first}
	}
	return channelRef{}
}

// ---------------------------------------------------------------------------
// Numbers, durations, dates
// ---------------------------------------------------------------------------

// ParseCount parses YouTube count texts: "1.2K", "12.5M subscribers",
// "1,234 views", "529,741,743", "1.13 million", "No views" (0). Greek
// abbreviations (χιλ., εκ., δισ.) are understood too.
func ParseCount(s string) int64 {
	s = strings.TrimSpace(s)
	start := strings.IndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' })
	if start < 0 {
		return 0
	}
	end := start
	for end < len(s) {
		ch := s[end]
		if (ch >= '0' && ch <= '9') || ch == ',' || ch == '.' {
			end++
			continue
		}
		// narrow no-break / thin spaces used as group separators
		if r, size := utf8.DecodeRuneInString(s[end:]); r == ' ' || r == ' ' || r == ' ' {
			if end+size < len(s) && s[end+size] >= '0' && s[end+size] <= '9' {
				end += size
				continue
			}
		}
		break
	}
	num := strings.Trim(s[start:end], ".,")
	num = strings.NewReplacer(" ", "", " ", "", " ", "").Replace(num)
	rest := strings.ToLower(strings.TrimSpace(s[end:]))
	mult := 1.0
	switch {
	case strings.HasPrefix(rest, "k"), strings.HasPrefix(rest, "thousand"), strings.HasPrefix(rest, "χιλ"), strings.HasPrefix(rest, "χιλιάδ"):
		mult = 1e3
	case strings.HasPrefix(rest, "m"), strings.HasPrefix(rest, "million"), strings.HasPrefix(rest, "εκ"):
		// "m" alone is million; avoid "minutes" style false positives
		if strings.HasPrefix(rest, "min") {
			mult = 1
		} else {
			mult = 1e6
		}
	case strings.HasPrefix(rest, "b"), strings.HasPrefix(rest, "billion"), strings.HasPrefix(rest, "δισ"):
		mult = 1e9
	}
	if mult == 1 {
		digits := strings.NewReplacer(",", "", ".", "").Replace(num)
		n, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			return 0
		}
		return n
	}
	// with a multiplier the separator is a decimal mark ("1.2K", Greek "1,2 χιλ.")
	if strings.Contains(num, ",") && !strings.Contains(num, ".") {
		num = strings.Replace(num, ",", ".", 1)
	}
	num = strings.ReplaceAll(num, ",", "")
	f, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	return int64(f*mult + 0.5)
}

// ParseISODuration parses an ISO-8601 duration such as "PT1H2M3S", "P1DT2H",
// "PT45S" or "P0D" into seconds. Invalid input returns 0.
func ParseISODuration(s string) int {
	s = strings.ToUpper(strings.TrimSpace(s))
	if !strings.HasPrefix(s, "P") {
		return 0
	}
	s = s[1:]
	total := 0.0
	inTime := false
	num := ""
	for _, r := range s {
		switch {
		case r == 'T':
			inTime = true
		case (r >= '0' && r <= '9') || r == '.' || r == ',':
			if r == ',' {
				r = '.'
			}
			num += string(r)
		default:
			f, err := strconv.ParseFloat(num, 64)
			if err != nil {
				return 0
			}
			num = ""
			switch {
			case r == 'Y' && !inTime:
				total += f * 365 * 86400
			case r == 'M' && !inTime:
				total += f * 30 * 86400
			case r == 'W' && !inTime:
				total += f * 7 * 86400
			case r == 'D' && !inTime:
				total += f * 86400
			case r == 'H' && inTime:
				total += f * 3600
			case r == 'M' && inTime:
				total += f * 60
			case r == 'S' && inTime:
				total += f
			default:
				return 0
			}
		}
	}
	return int(total + 0.5)
}

// parseClock parses "3:05:07" / "9:36" / "0:59" into seconds; -1 when s is not a clock.
func parseClock(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return -1
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return -1
	}
	total := 0
	for _, p := range parts {
		if p == "" {
			return -1
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return -1
		}
		total = total*60 + n
	}
	return total
}

var (
	relRe   = regexp.MustCompile(`(\d+)\s+(second|minute|hour|day|week|month|year)s?\s+ago`)
	relReEl = regexp.MustCompile(`πριν(?:\s+από)?\s+(\d+)\s+(δευτ|λεπτ|ώρ|ωρ|ημέρ|ημερ|μέρ|μερ|εβδομ|μήν|μην|έτ|ετ|χρόν|χρον)`)
	elUnits = map[string]string{
		"δευτ": "second", "λεπτ": "minute", "ώρ": "hour", "ωρ": "hour", "ημέρ": "day", "ημερ": "day",
		"μέρ": "day", "μερ": "day", "εβδομ": "week", "μήν": "month", "μην": "month",
		"έτ": "year", "ετ": "year", "χρόν": "year", "χρον": "year",
	}
)

// parseRelative turns "3 days ago" / "Streamed 2 weeks ago" (or the Greek
// "πριν από 3 ημέρες") into an approximate time.
func parseRelative(s string, now time.Time) (time.Time, bool) {
	low := strings.ToLower(s)
	var n int
	var unit string
	if m := relRe.FindStringSubmatch(low); m != nil {
		n, _ = strconv.Atoi(m[1])
		unit = m[2]
	} else if m := relReEl.FindStringSubmatch(low); m != nil {
		n, _ = strconv.Atoi(m[1])
		unit = elUnits[m[2]]
	} else {
		return time.Time{}, false
	}
	var d time.Duration
	switch unit {
	case "second":
		d = time.Second
	case "minute":
		d = time.Minute
	case "hour":
		d = time.Hour
	case "day":
		d = 24 * time.Hour
	case "week":
		d = 7 * 24 * time.Hour
	case "month":
		d = 30 * 24 * time.Hour
	case "year":
		d = 365 * 24 * time.Hour
	}
	return now.Add(-time.Duration(n) * d), true
}

// parseYTTime parses the time formats YouTube uses in microformats and the API.
func parseYTTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05", "2006-01-02", "20060102", "Jan 2, 2006", "January 2, 2006", "2 Jan 2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// parseJoined parses "Joined Jul 22, 2012".
func parseJoined(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "Joined ")
	return parseYTTime(s)
}

// ---------------------------------------------------------------------------
// Keywords, e-mails, links
// ---------------------------------------------------------------------------

// SplitKeywords splits a channel keywords string such as
// `gaming "greek gaming" tech` into ["gaming", "greek gaming", "tech"].
// Quoted phrases stay together; duplicates (case-insensitive) are removed.
func SplitKeywords(s string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(w string) {
		w = strings.TrimSpace(strings.Trim(strings.TrimSpace(w), ","))
		if w == "" {
			return
		}
		k := strings.ToLower(w)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, w)
	}
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"' || r == '“' || r == '”':
			if inQuote {
				add(cur.String())
				cur.Reset()
				inQuote = false
			} else {
				add(cur.String())
				cur.Reset()
				inQuote = true
			}
		case !inQuote && (unicode.IsSpace(r) || r == ','):
			add(cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	add(cur.String())
	return out
}

var (
	emailRe      = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9\-]+(?:\.[a-z0-9\-]+)*\.[a-z]{2,24}`)
	emailObfusAt = regexp.MustCompile(`(?i)\s*[\[\(\{]\s*(?:at|παπάκι|παπακι)\s*[\]\)\}]\s*`)
	emailObfusDt = regexp.MustCompile(`(?i)\s*[\[\(\{]\s*(?:dot|τελεία|τελεια)\s*[\]\)\}]\s*`)
)

// ExtractEmails returns the unique public e-mail addresses found in text
// (lower-cased, in order of appearance). "name [at] domain [dot] com" style
// obfuscation is understood.
func ExtractEmails(text string) []string {
	text = emailObfusAt.ReplaceAllString(text, "@")
	text = emailObfusDt.ReplaceAllString(text, ".")
	out := []string{}
	seen := map[string]bool{}
	for _, m := range emailRe.FindAllString(text, -1) {
		e := strings.ToLower(strings.Trim(m, "."))
		low := e
		if strings.HasSuffix(low, ".png") || strings.HasSuffix(low, ".jpg") || strings.HasSuffix(low, ".jpeg") ||
			strings.HasSuffix(low, ".gif") || strings.HasSuffix(low, ".webp") {
			continue
		}
		if seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	return out
}

// unwrapRedirect turns https://www.youtube.com/redirect?...&q=<url> into <url>.
func unwrapRedirect(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if isYouTubeHost(u.Hostname()) && strings.HasPrefix(u.Path, "/redirect") {
		if q := u.Query().Get("q"); q != "" {
			return q
		}
	}
	return raw
}

// ClassifyLink guesses the social platform of a URL (model.Plat* ids) and the
// account handle when the platform has one. It is a small local helper; the
// socials package owns the full normalization logic.
func ClassifyLink(raw string) (platform, handle string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return model.PlatOther, ""
	}
	if strings.HasPrefix(strings.ToLower(raw), "mailto:") {
		return model.PlatEmail, strings.TrimPrefix(raw[7:], "//")
	}
	if !strings.Contains(raw, "://") {
		if strings.Contains(raw, "@") && !strings.Contains(raw, "/") {
			return model.PlatEmail, raw
		}
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return model.PlatOther, ""
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	host = strings.TrimPrefix(host, "m.")
	segs := pathSegments(u.Path)
	first := ""
	if len(segs) > 0 {
		first = segs[0]
	}
	h := strings.TrimPrefix(first, "@")
	is := func(domains ...string) bool {
		for _, d := range domains {
			if host == d || strings.HasSuffix(host, "."+d) {
				return true
			}
		}
		return false
	}
	switch {
	case is("instagram.com", "instagr.am"):
		return model.PlatInstagram, h
	case is("tiktok.com"):
		return model.PlatTikTok, h
	case is("facebook.com", "fb.com", "fb.me", "fb.watch"):
		if strings.EqualFold(first, "profile.php") {
			return model.PlatFacebook, u.Query().Get("id")
		}
		return model.PlatFacebook, h
	case is("twitter.com", "x.com"):
		return model.PlatX, h
	case is("threads.net", "threads.com"):
		return model.PlatThreads, h
	case is("youtube.com", "youtu.be", "youtube-nocookie.com"):
		if strings.HasPrefix(first, "@") {
			return model.PlatYouTube, first[1:]
		}
		return model.PlatYouTube, ""
	case is("discord.gg", "discord.com", "discordapp.com"):
		return model.PlatDiscord, ""
	case is("twitch.tv"):
		return model.PlatTwitch, h
	case is("kick.com"):
		return model.PlatKick, h
	case is("patreon.com"):
		return model.PlatPatreon, h
	case is("spotify.com", "spotify.link"):
		return model.PlatSpotify, ""
	case is("linkedin.com"):
		return model.PlatLinkedIn, ""
	case is("snapchat.com"):
		if len(segs) > 1 && strings.EqualFold(first, "add") {
			return model.PlatSnapchat, segs[1]
		}
		return model.PlatSnapchat, h
	case is("pinterest.com", "pinterest.co.uk", "pinterest.gr", "pin.it"):
		return model.PlatPinterest, h
	case is("t.me", "telegram.me", "telegram.org"):
		return model.PlatTelegram, h
	case is("wa.me", "whatsapp.com"):
		return model.PlatWhatsApp, ""
	case is("linktr.ee", "beacons.ai", "bio.link", "lnk.bio", "linkin.bio", "msha.ke", "campsite.bio", "solo.to", "carrd.co", "allmylinks.com"):
		return model.PlatLinktree, h
	case is("teespring.com", "spri.ng", "creator-spring.com", "etsy.com", "redbubble.com", "shopify.com", "myshopify.com", "fourthwall.com", "printful.com", "amazon.com", "amzn.to"):
		return model.PlatShop, ""
	case strings.HasPrefix(host, "shop.") || strings.HasPrefix(host, "store.") || strings.HasPrefix(host, "merch."):
		return model.PlatShop, ""
	}
	return model.PlatWebsite, ""
}

// hasGreek reports whether s contains Greek letters.
func hasGreek(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Greek, r) {
			return true
		}
	}
	return false
}

// handleFromURL extracts "@handle" from a channel URL like
// http://www.youtube.com/@Unboxholics (percent-encoded Greek handles are decoded).
func handleFromURL(raw string) string {
	i := strings.Index(raw, "/@")
	if i < 0 {
		return ""
	}
	h := raw[i+2:]
	if j := strings.IndexAny(h, "/?#"); j >= 0 {
		h = h[:j]
	}
	if dec, err := url.PathUnescape(h); err == nil {
		h = dec
	}
	if h == "" {
		return ""
	}
	return "@" + h
}

// normalizeHandle returns "@handle" for "handle" / "@handle" input.
func normalizeHandle(h string) string {
	h = strings.TrimSpace(h)
	if h == "" {
		return ""
	}
	if dec, err := url.PathUnescape(h); err == nil {
		h = dec
	}
	if !strings.HasPrefix(h, "@") {
		h = "@" + h
	}
	return h
}

// absURL fixes protocol-relative URLs ("//yt3.ggpht.com/...").
func absURL(u string) string {
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
}

// cleanThumb normalizes a video thumbnail URL: i.ytimg.com/vi/<id>/<variant>.jpg
// URLs lose their signed query so the variant name stays recognisable.
func cleanThumb(u string) string {
	u = absURL(u)
	if strings.Contains(u, "i.ytimg.com/vi/") || strings.Contains(u, "i3.ytimg.com/vi/") || strings.Contains(u, "i9.ytimg.com/vi/") {
		if i := strings.IndexByte(u, '?'); i >= 0 {
			base := u[:i]
			for _, v := range []string{"maxresdefault.jpg", "sddefault.jpg", "hqdefault.jpg", "mqdefault.jpg", "default.jpg", "hq720.jpg"} {
				if strings.HasSuffix(base, "/"+v) {
					return base
				}
			}
		}
	}
	return u
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

// categoryIDs maps YouTube's English category names to Data API category ids.
var categoryIDs = map[string]string{
	"film & animation":      "1",
	"autos & vehicles":      "2",
	"music":                 "10",
	"pets & animals":        "15",
	"sports":                "17",
	"short movies":          "18",
	"travel & events":       "19",
	"gaming":                "20",
	"videoblogging":         "21",
	"people & blogs":        "22",
	"comedy":                "23",
	"entertainment":         "24",
	"news & politics":       "25",
	"howto & style":         "26",
	"education":             "27",
	"science & technology":  "28",
	"nonprofits & activism": "29",
	"movies":                "30",
	"shows":                 "43",
	"trailers":              "44",
}

// CategoryID maps an English category name ("Gaming") to its id ("20").
func CategoryID(name string) string {
	return categoryIDs[strings.ToLower(strings.TrimSpace(name))]
}
