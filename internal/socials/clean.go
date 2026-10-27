package socials

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// Redirect wrappers
// ---------------------------------------------------------------------------

// Unwrap returns the real destination of redirect wrappers that platforms put
// around outgoing links, e.g.
//
//	https://l.instagram.com/?u=https%3A%2F%2Fwww.tiktok.com%2F%40name&e=...
//	https://l.facebook.com/l.php?u=...   https://www.youtube.com/redirect?q=...
//	https://www.google.com/url?q=...
//
// Other URLs are returned unchanged. Nested wrappers are unwrapped too.
func Unwrap(raw string) string {
	cur := strings.TrimSpace(raw)
	for i := 0; i < 3; i++ {
		next := unwrapOnce(cur)
		if next == "" || next == cur {
			return cur
		}
		cur = next
	}
	return cur
}

func unwrapOnce(raw string) string {
	s := raw
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		if !strings.Contains(low, ".") || strings.Contains(low, "@") {
			return ""
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	q := u.Query()
	var target string
	switch {
	case host == "l.instagram.com", host == "l.facebook.com", host == "lm.facebook.com", host == "l.messenger.com",
		host == "l.threads.net", host == "l.threads.com", host == "m.facebook.com" && strings.HasPrefix(u.Path, "/l.php"),
		host == "facebook.com" && strings.HasPrefix(u.Path, "/l.php"):
		target = q.Get("u")
	case (host == "youtube.com" || host == "m.youtube.com") && u.Path == "/redirect":
		target = q.Get("q")
	case (host == "google.com" || strings.HasPrefix(host, "google.")) && u.Path == "/url":
		target = q.Get("q")
		if target == "" {
			target = q.Get("url")
		}
	case host == "href.li":
		target = strings.TrimPrefix(u.RawQuery, "")
	}
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	tl := strings.ToLower(target)
	if !strings.HasPrefix(tl, "http://") && !strings.HasPrefix(tl, "https://") {
		return ""
	}
	return target
}

// IsWrapped reports whether a URL is a redirect wrapper around another link.
func IsWrapped(raw string) bool { return unwrapOnce(strings.TrimSpace(raw)) != "" }

// ProfileURL returns the platform and the clean link of a social URL:
// redirect wrappers removed, tracking parameters removed and, for profile
// links with a known handle, the standard profile form
// (https://www.instagram.com/name/profilecard/?igsh=... ->
// https://www.instagram.com/name). Unknown links are returned with only the
// tracking removed.
func ProfileURL(raw string) (platform, clean string) {
	if isEmailLike(raw) {
		return model.PlatEmail, emailAddr(raw)
	}
	u := Unwrap(raw)
	platform, handle := Classify(u)
	if handle != "" && !strings.HasPrefix(handle, "id:") {
		if t, ok := profileTemplates[platform]; ok {
			return platform, strings.ReplaceAll(t, "{h}", handle)
		}
	}
	low := strings.ToLower(u)
	if !strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		u = "https://" + u
	}
	return platform, stripTracking(u)
}

// ---------------------------------------------------------------------------
// Handles written as plain text ("Instagram: name", "IG @name")
// ---------------------------------------------------------------------------

// PlainHandle is a social account written as text instead of a link. YouTube
// only shows the clickable platform button for full links, so these lose the
// click.
type PlainHandle struct {
	Platform string `json:"platform"`
	Handle   string `json:"handle"`
	Label    string `json:"label"` // the label as written ("Instagram", "IG")
	Start    int    `json:"start"` // byte span of the handle in the text (with "@")
	End      int    `json:"end"`
}

var plainLabelRe = regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_./@])(instagram|insta|ig|tik\s?tok|tt|facebook|fb|twitter|x|threads|twitch|kick|snapchat|snap|telegram|patreon)\b[ \t]*([:：=>»→|\-–—]+[ \t]*|[ \t]+)(@?)([A-Za-z0-9][A-Za-z0-9._]{1,29})`)

var plainPlatform = map[string]string{
	"instagram": model.PlatInstagram, "insta": model.PlatInstagram, "ig": model.PlatInstagram,
	"tiktok": model.PlatTikTok, "tik tok": model.PlatTikTok, "tt": model.PlatTikTok,
	"facebook": model.PlatFacebook, "fb": model.PlatFacebook,
	"twitter": model.PlatX, "x": model.PlatX, "threads": model.PlatThreads,
	"twitch": model.PlatTwitch, "kick": model.PlatKick,
	"snapchat": model.PlatSnapchat, "snap": model.PlatSnapchat,
	"telegram": model.PlatTelegram, "patreon": model.PlatPatreon,
}

// short labels need an explicit separator (":", "@") to avoid false positives.
var shortLabels = map[string]bool{"ig": true, "tt": true, "fb": true, "x": true, "snap": true, "kick": true, "insta": true}

var plainStop = toSet(strings.Fields(`http https www com gr the and for me us my our here link links below above page account
official profile follow και για στο στη στα μου μας εδώ follow`))

// FindPlainHandles finds social accounts written as plain text. A match must
// look like a label followed by a single handle with nothing but spaces,
// emoji or punctuation after it on the line (so sentences do not match).
func FindPlainHandles(text string) []PlainHandle {
	var out []PlainHandle
	for _, m := range plainLabelRe.FindAllStringSubmatchIndex(text, -1) {
		label := text[m[4]:m[5]]
		sep := text[m[6]:m[7]]
		at := m[8] < m[9]
		hs, he := m[10], m[11]
		handle := text[hs:he]
		key := strings.ToLower(strings.Join(strings.Fields(label), " "))
		platform, ok := plainPlatform[key]
		if !ok {
			continue
		}
		explicit := at || strings.ContainsAny(sep, ":：=>»→|-–—")
		if shortLabels[key] && !explicit {
			continue
		}
		if !explicit && !atLineStart(text, m[4]) {
			continue
		}
		h := strings.TrimRight(handle, ".")
		if len(h) < 2 || plainStop[strings.ToLower(h)] {
			continue
		}
		he = hs + len(h)
		if !restIsDecoration(text, he) {
			continue
		}
		start := hs
		if at {
			start = m[8]
		}
		out = append(out, PlainHandle{Platform: platform, Handle: strings.ToLower(h), Label: label, Start: start, End: he})
	}
	return out
}

// atLineStart: only emoji, bullets or spaces before the label on its line.
func atLineStart(text string, i int) bool {
	ls := strings.LastIndexByte(text[:i], '\n') + 1
	for _, r := range text[ls:i] {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// restIsDecoration: after the handle the line has no more words and the
// handle is not the start of a link or an e-mail.
func restIsDecoration(text string, i int) bool {
	if i < len(text) {
		switch text[i] {
		case '/', ':', '@':
			return false
		case '.':
			if i+1 < len(text) && isWordByte(text[i+1]) {
				return false // a domain such as name.gr
			}
		}
	}
	le := strings.IndexByte(text[i:], '\n')
	rest := text[i:]
	if le >= 0 {
		rest = text[i : i+le]
	}
	// allow a separator followed by another label ("IG: a | TikTok: b")
	if j := strings.IndexAny(rest, "|•·,;"); j >= 0 {
		rest = rest[:j]
	}
	for _, r := range rest {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Canonical profile repair
// ---------------------------------------------------------------------------

// CleanProfile repairs the canonical socials of a creator:
//   - redirect wrappers are unwrapped and the link moves to its real platform
//     (an "instagram" entry that is l.instagram.com/?u=tiktok.com/@x becomes tiktok),
//   - tracking parameters and profile-card paths are removed,
//   - platforms still missing are filled from the official About links and,
//     when the creator writes the same handle as plain text in at least two
//     descriptions, from that handle.
//
// It returns the repaired profile and whether anything changed.
func CleanProfile(p model.SocialProfile, about []model.SocialLink, descriptions []string) (model.SocialProfile, bool) {
	out := model.SocialProfile{}
	changed := false
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := strings.TrimSpace(p[k])
		if v == "" {
			changed = true
			continue
		}
		if k == model.PlatEmail || isEmailLike(v) {
			out[k] = v
			continue
		}
		pl, clean := ProfileURL(v)
		target := k
		if IsSocial(pl) && pl != k {
			target = pl
		}
		if clean != v || target != k {
			changed = true
		}
		if _, taken := out[target]; taken && target != k {
			continue
		}
		out[target] = clean
	}
	// fill from official About links
	for _, l := range about {
		pl, clean := ProfileURL(l.URL)
		if !IsSocial(pl) || pl == model.PlatYouTube || pl == model.PlatOther {
			continue
		}
		if _, ok := out[pl]; !ok {
			if _, h := Classify(clean); h != "" {
				out[pl] = clean
				changed = true
			}
		}
	}
	// fill from handles written as plain text in several descriptions
	votes := map[string]map[string]int{}
	for _, d := range descriptions {
		seen := map[string]bool{}
		for _, ph := range FindPlainHandles(d) {
			k := ph.Platform + "|" + ph.Handle
			if seen[k] {
				continue
			}
			seen[k] = true
			if votes[ph.Platform] == nil {
				votes[ph.Platform] = map[string]int{}
			}
			votes[ph.Platform][ph.Handle]++
		}
	}
	for pl, hs := range votes {
		if _, ok := out[pl]; ok {
			continue
		}
		best, n := "", 0
		for h, c := range hs {
			if c > n || (c == n && h < best) {
				best, n = h, c
			}
		}
		if n >= 2 {
			if t, ok := profileTemplates[pl]; ok {
				out[pl] = strings.ReplaceAll(t, "{h}", best)
				changed = true
			}
		}
	}
	return out, changed
}
