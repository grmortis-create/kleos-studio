package socials

import (
	"regexp"
	"strings"

	"kleos/internal/model"
)

// Match is one link or e-mail address found in a text, with its byte span.
type Match struct {
	Start    int    `json:"start"`    // byte offset of the first byte in the text
	End      int    `json:"end"`      // byte offset after the last byte
	Raw      string `json:"raw"`      // the text as written (trailing punctuation trimmed)
	URL      string `json:"url"`      // usable URL: scheme added, "mailto:" for e-mails
	Platform string `json:"platform"` // model.Plat*
	Handle   string `json:"handle"`   // account handle when the link points to a profile
	IsEmail  bool   `json:"isEmail"`
}

var (
	// emailRe finds e-mail addresses, optionally prefixed with "mailto:".
	emailRe = regexp.MustCompile(`(?i)(?:mailto:)?[a-z0-9._%+\-]+@(?:[a-z0-9](?:[a-z0-9\-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}`)

	// urlRe finds URLs with or without scheme. Only ASCII is accepted in the
	// path so Greek text glued to a URL ends the match.
	urlRe = regexp.MustCompile(`(?i)(?:https?://)?(?:[a-z0-9](?:[a-z0-9\-]{0,61}[a-z0-9])?\.)+[a-z]{2,24}(?::[0-9]{2,5})?(?:[/?#][A-Za-z0-9\-._~:/?#@!$&*+,;=%()\[\]]*)?`)
)

// knownTLDs are accepted for scheme-less matches ("instagram.com/xyz"), so
// that ordinary text like "e.g." or "Node.js" is not taken for a link.
var knownTLDs = toSet(strings.Fields(`
com net org gr eu me tv gg io ee ai bio link co app shop store uk de ly to at cc
page site online xyz info fm it es fr be am fi us ca au nl pl ro cy bg ch se no dk
ie pt ru in br mx jp kr cn tw hk nz za tr il gov edu biz pro club live studio games
art design blog news media world tech dev cloud one top vip watch social digital
agency email life space website team fun ws gl gd im la sh st lt lv sk si hu hr cz
ua kz mobi tel travel music video photo photography academy center school courses
ar cl pe ve uy py bo ec cr pa gt do pr cu`))

// strictTLDs are accepted for scheme-less hosts without a path ("kleos.gr").
var strictTLDs = toSet(strings.Fields(`com net org gr eu io tv gg ee ai bio co app shop store uk de ly fm cy info xyz online site`))

func toSet(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// Find returns every URL and e-mail address in text with its byte span, in
// order of appearance. Matches never overlap.
func Find(text string) []Match {
	if text == "" {
		return nil
	}
	var out []Match
	type span struct{ s, e int }
	var emailSpans []span
	for _, loc := range emailRe.FindAllStringIndex(text, -1) {
		s, e := loc[0], loc[1]
		if s > 0 && isWordByte(text[s-1]) {
			continue
		}
		raw := trimTrailing(text[s:e])
		e = s + len(raw)
		addr := raw
		if strings.HasPrefix(strings.ToLower(addr), "mailto:") {
			addr = addr[len("mailto:"):]
		}
		emailSpans = append(emailSpans, span{s, e})
		out = append(out, Match{
			Start: s, End: e, Raw: raw, URL: "mailto:" + strings.ToLower(addr),
			Platform: model.PlatEmail, Handle: strings.ToLower(addr), IsEmail: true,
		})
	}
	inEmail := func(s, e int) bool {
		for _, sp := range emailSpans {
			if s < sp.e && e > sp.s {
				return true
			}
		}
		return false
	}
	for _, loc := range urlRe.FindAllStringIndex(text, -1) {
		s, e := loc[0], loc[1]
		if inEmail(s, e) {
			continue
		}
		if s > 0 {
			switch text[s-1] {
			case '@', '.', '-', '_', '/', '\\':
				continue
			}
			if isWordByte(text[s-1]) {
				continue
			}
		}
		raw := trimTrailing(text[s:e])
		if raw == "" {
			continue
		}
		lower := strings.ToLower(raw)
		hasScheme := strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
		host := hostOf(lower)
		if host == "" {
			continue
		}
		if !hasScheme && !strings.HasPrefix(host, "www.") {
			tld := host[strings.LastIndexByte(host, '.')+1:]
			if !knownTLDs[tld] {
				continue
			}
			hasPath := strings.ContainsAny(raw, "/?#")
			if !hasPath && !knownLinkHost(host) {
				// "Thanks.It was great" is a missing space, not a link: without
				// a path we require a lower-case, unambiguous TLD.
				rawHost := raw[:len(host)]
				rawTLD := rawHost[strings.LastIndexByte(rawHost, '.')+1:]
				if rawTLD != tld || !strictTLDs[tld] {
					continue
				}
			}
		}
		e = s + len(raw)
		u := raw
		if !hasScheme {
			u = "https://" + raw
		}
		p, h := Classify(u)
		out = append(out, Match{Start: s, End: e, Raw: raw, URL: u, Platform: p, Handle: h})
	}
	sortMatches(out)
	return out
}

func sortMatches(ms []Match) {
	// insertion sort: inputs are small and nearly sorted
	for i := 1; i < len(ms); i++ {
		for j := i; j > 0 && ms[j].Start < ms[j-1].Start; j-- {
			ms[j], ms[j-1] = ms[j-1], ms[j]
		}
	}
}

func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// trimTrailing removes punctuation that usually ends a sentence rather than a
// URL, and unbalanced closing brackets.
func trimTrailing(s string) string {
	for len(s) > 0 {
		c := s[len(s)-1]
		switch c {
		case '.', ',', ';', ':', '!', '?', '\'', '"', '*', '>', '<':
			s = s[:len(s)-1]
			continue
		case ')':
			if strings.Count(s, "(") < strings.Count(s, ")") {
				s = s[:len(s)-1]
				continue
			}
		case ']':
			if strings.Count(s, "[") < strings.Count(s, "]") {
				s = s[:len(s)-1]
				continue
			}
		}
		break
	}
	return s
}

// hostOf returns the lower-case host of a URL with or without scheme.
func hostOf(u string) string {
	s := strings.ToLower(u)
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndexByte(s, '@'); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.IndexByte(s, ':'); i >= 0 {
		s = s[:i]
	}
	return s
}

func knownLinkHost(host string) bool {
	switch host {
	case "t.me", "wa.me", "fb.me", "x.com", "pin.it", "lnkd.in", "bit.ly", "t.co", "is.gd", "ow.ly", "s.id", "rb.gy":
		return true
	}
	return false
}

// Extract returns every URL and e-mail in text, classified by platform
// (Source = "description"). Order of appearance, duplicates removed.
func Extract(text string) []model.SocialLink {
	ms := Find(text)
	if len(ms) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(ms))
	out := make([]model.SocialLink, 0, len(ms))
	for _, m := range ms {
		key := Normalize(m.URL)
		if seen[key] {
			continue
		}
		seen[key] = true
		u := m.Raw
		if m.IsEmail {
			u = m.URL
		}
		out = append(out, model.SocialLink{
			Platform: m.Platform,
			URL:      u,
			Handle:   m.Handle,
			Label:    PlatformLabel(m.Platform),
			Source:   "description",
		})
	}
	return out
}

// ExtractEmails returns e-mail addresses in text (order of appearance,
// case-insensitive duplicates removed).
func ExtractEmails(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range Find(text) {
		if !m.IsEmail {
			continue
		}
		addr := m.Raw
		if strings.HasPrefix(strings.ToLower(addr), "mailto:") {
			addr = addr[len("mailto:"):]
		}
		k := strings.ToLower(addr)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, addr)
	}
	return out
}
