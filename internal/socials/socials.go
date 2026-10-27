// Package socials finds, classifies, normalizes and fixes social links in
// YouTube descriptions.
//
// It understands every model.Plat* platform, URLs written without a scheme,
// trailing punctuation, Greek text glued to a URL and tracking parameters.
// Fix corrects a description against the creator's canonical profile while
// keeping every byte it does not need to touch, and it is idempotent.
package socials

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"kleos/internal/model"
)

// Replacement is one link swapped by Fix.
type Replacement struct {
	Platform string `json:"platform"`
	Old      string `json:"old"`
	New      string `json:"new"`
}

// FixResult is a corrected description.
type FixResult struct {
	Description string        `json:"description"`
	Changed     bool          `json:"changed"`
	Replaced    []Replacement `json:"replaced"` // outdated/wrong links swapped for canonical ones
	Added       []string      `json:"added"`    // platforms appended because they were missing
	Broken      []string      `json:"broken"`   // URLs known broken that were removed
	Linked      []Replacement `json:"linked"`   // handles written as plain text that became links
	Cleaned     []Replacement `json:"cleaned"`  // redirect-wrapped or tracking links made clean
}

// replaceable reports whether Fix may swap a link of this platform for the
// canonical one. YouTube links are excluded (videos, playlists and collab
// channels are legitimately different targets), as are websites, shops and
// unknown links, which are never touched.
func replaceable(platform string) bool {
	if platform == model.PlatEmail {
		return true
	}
	return IsSocial(platform) && platform != model.PlatYouTube
}

type canon struct {
	platform string
	url      string // clean, clickable (plain address for e-mail)
}

// canonicals returns the usable entries of a profile in block order.
func canonicals(profile model.SocialProfile) []canon {
	if len(profile) == 0 {
		return nil
	}
	var out []canon
	seen := map[string]bool{}
	for _, p := range order {
		if v, ok := profile[p]; ok {
			if u := CanonicalURL(p, v); u != "" {
				out = append(out, canon{p, u})
			}
			seen[p] = true
		}
	}
	var extra []string
	for p := range profile {
		if !seen[p] {
			extra = append(extra, p)
		}
	}
	sort.Strings(extra)
	for _, p := range extra {
		if u := CanonicalURL(p, profile[p]); u != "" {
			out = append(out, canon{p, u})
		}
	}
	return out
}

// matchesCanon reports whether a found link points to the canonical target.
func matchesCanon(m Match, c canon) bool {
	if m.IsEmail || c.platform == model.PlatEmail {
		return m.IsEmail && strings.EqualFold(m.Handle, emailAddr(c.url))
	}
	return SameTarget(m.URL, c.url)
}

type edit struct {
	start, end int
	repl       string
}

// Fix corrects the social links in a description against the canonical
// profile: replaces wrong/outdated links of a platform with the canonical URL,
// appends a tidy socials block for missing platforms, and removes broken links
// (health map optional). lang is "el" or "en" for the block heading.
//
// Rules: a link is replaced only when its platform is in the profile, it
// points to another account, and the canonical account is not already linked
// in the description (then the other link is most likely a guest credit).
// Websites, shops, YouTube video/channel links and unknown links are never
// replaced. Text outside the edited links stays byte-identical, and
// Fix(Fix(x).Description) leaves the description unchanged.
func Fix(desc string, profile model.SocialProfile, health map[string]model.LinkHealth, lang string) FixResult {
	res := FixResult{Description: desc}
	cs := canonicals(profile)
	matches := Find(desc)

	byPlatform := map[string]canon{}
	for _, c := range cs {
		byPlatform[c.platform] = c
	}
	// Lines whose label names another platform than the link
	// ("Instagram: https://www.tiktok.com/@x"): the label shows what the
	// creator meant, so that link becomes the label platform's official link.
	relabel := map[int]string{}
	for i, m := range matches {
		if m.IsEmail || !IsSocial(m.Platform) {
			continue
		}
		if lp := lineLabelPlatform(desc, m.Start, matches); lp != "" && lp != m.Platform {
			if _, ok := byPlatform[lp]; ok {
				relabel[i] = lp
			}
		}
	}
	present := map[string]bool{}
	for i, m := range matches {
		if lp, ok := relabel[i]; ok {
			present[lp] = true
			continue
		}
		for _, c := range cs {
			if c.platform == m.Platform || (m.IsEmail && c.platform == model.PlatEmail) {
				if matchesCanon(m, c) {
					present[c.platform] = true
				}
			}
		}
	}

	// 1. broken links (never the canonical ones)
	broken := make([]bool, len(matches))
	for i, m := range matches {
		if m.IsEmail {
			continue
		}
		h, ok := LookupHealth(health, m.Raw)
		if !ok {
			continue
		}
		if HealthState(h, m.URL) != HealthBroken {
			continue
		}
		isCanon := false
		for _, c := range cs {
			if matchesCanon(m, c) {
				isCanon = true
				break
			}
		}
		if !isCanon {
			broken[i] = true
		}
	}

	var edits []edit

	// 0a. social links hidden behind redirect wrappers (l.instagram.com/?u=...)
	// or carrying tracking codes: use the clean profile link instead.
	for i, m := range matches {
		if lp, ok := relabel[i]; ok && !broken[i] {
			c := byPlatform[lp]
			edits = append(edits, edit{m.Start, m.End, c.url})
			res.Replaced = append(res.Replaced, Replacement{Platform: lp, Old: m.Raw, New: c.url})
			continue
		}
		if broken[i] || m.IsEmail || !IsSocial(m.Platform) || m.Platform == model.PlatYouTube {
			continue
		}
		withScheme := m.URL
		messy := IsWrapped(m.Raw) || stripTracking(withScheme) != withScheme || strings.Contains(strings.ToLower(m.Raw), "/profilecard")
		if !messy {
			continue
		}
		_, clean := ProfileURL(m.Raw)
		if clean == "" || clean == m.Raw || clean == m.URL {
			continue
		}
		edits = append(edits, edit{m.Start, m.End, clean})
		res.Cleaned = append(res.Cleaned, Replacement{Platform: m.Platform, Old: m.Raw, New: clean})
	}

	// 0b. accounts written as plain text ("Instagram: name") are not
	// clickable and YouTube shows no platform button: make them full links.
	// A handle of the creator's own account becomes the canonical link; other
	// handles (credits such as "Shot by: IG @friend") link to that account.
	for _, ph := range FindPlainHandles(desc) {
		if inEdits(edits, ph.Start, ph.End) || overlapsMatch(matches, ph.Start, ph.End) {
			continue
		}
		link := ""
		own := false
		if c, ok := byPlatform[ph.Platform]; ok {
			if _, h := Classify(c.url); h != "" && strings.EqualFold(h, ph.Handle) {
				link, own = c.url, true
			}
		}
		if link == "" {
			link = CanonicalURL(ph.Platform, ph.Handle)
		}
		if link == "" || link == ph.Handle {
			continue
		}
		repl := link
		if ph.End < len(desc) && !unicode.IsSpace(rune(desc[ph.End])) {
			repl += " "
		}
		edits = append(edits, edit{ph.Start, ph.End, repl})
		res.Linked = append(res.Linked, Replacement{Platform: ph.Platform, Old: desc[ph.Start:ph.End], New: link})
		if own {
			present[ph.Platform] = true
		}
	}

	// group broken spans per line to decide between removing the URL or the line
	lineDone := map[int]bool{}
	for i, m := range matches {
		if !broken[i] {
			continue
		}
		ls, le := lineBounds(desc, m.Start)
		if lineDone[ls] {
			continue
		}
		lineDone[ls] = true
		var spans []Match
		for j, o := range matches {
			if broken[j] && o.Start >= ls && o.End <= le {
				spans = append(spans, o)
			}
		}
		rest := removeSpans(desc[ls:le], spans, ls)
		if labelOnly(rest, desc[ls:le], matches, ls, le, broken) {
			end := le
			if end < len(desc) && desc[end] == '\n' {
				end++
			} else if ls > 0 && desc[ls-1] == '\n' {
				// last line: eat the preceding newline instead
				ls--
			}
			edits = append(edits, edit{ls, end, ""})
		} else {
			for _, s := range spans {
				st, en := s.Start, s.End
				if en < len(desc) && desc[en] == ' ' {
					en++
				} else if st > 0 && desc[st-1] == ' ' {
					st--
				}
				edits = append(edits, edit{st, en, ""})
			}
		}
		for _, s := range spans {
			res.Broken = append(res.Broken, s.Raw)
		}
	}

	// 2. wrong / outdated accounts
	replacedPlatforms := map[string]bool{}
	for i, m := range matches {
		if broken[i] {
			continue
		}
		pl := m.Platform
		if m.IsEmail {
			pl = model.PlatEmail
		}
		c, ok := byPlatform[pl]
		if !ok || !replaceable(pl) || present[pl] {
			continue
		}
		if matchesCanon(m, c) {
			continue
		}
		if !m.IsEmail && m.Handle == "" {
			// posts, short links and invites without a handle are not accounts
			continue
		}
		repl := c.url
		if m.IsEmail && strings.HasPrefix(strings.ToLower(m.Raw), "mailto:") {
			repl = "mailto:" + c.url
		}
		if inEdits(edits, m.Start, m.End) {
			continue
		}
		edits = append(edits, edit{m.Start, m.End, repl})
		res.Replaced = append(res.Replaced, Replacement{Platform: pl, Old: m.Raw, New: repl})
		replacedPlatforms[pl] = true
	}

	out := applyEdits(desc, edits)

	// 3. missing canonical platforms -> appended block
	missing := model.SocialProfile{}
	for _, c := range cs {
		if present[c.platform] || replacedPlatforms[c.platform] {
			continue
		}
		missing[c.platform] = profile[c.platform]
		res.Added = append(res.Added, c.platform)
	}
	if len(missing) > 0 {
		block := Block(missing, lang)
		if pos := lastSocialLineEnd(out); pos >= 0 {
			// The description already has a socials group ("Βρες με εδώ:" +
			// links): add the missing accounts right under it.
			lines := block
			if i := strings.IndexByte(block, '\n'); i >= 0 {
				lines = block[i+1:]
			}
			out = out[:pos] + "\n" + lines + out[pos:]
		} else {
			trimmed := strings.TrimRightFunc(out, unicode.IsSpace)
			if trimmed == "" {
				out = block
			} else {
				out = trimmed + "\n\n" + block
			}
		}
	}

	out = dedupeSocialLines(out)
	res.Description = out
	res.Changed = out != desc
	return res
}

var labelWordRe = regexp.MustCompile(`(?i)(instagram|insta|\big\b|tik\s?tok|\btt\b|facebook|\bfb\b|twitter|\bx\b|threads|twitch|kick|snapchat|telegram|patreon)`)

// lineLabelPlatform returns the platform named by the label right before a
// link on its line ("📸 Instagram: <link>"), or "".
func lineLabelPlatform(desc string, start int, matches []Match) string {
	ls := strings.LastIndexByte(desc[:start], '\n') + 1
	// only the text between the previous link (or the line start) and this one
	for _, o := range matches {
		if o.End <= start && o.End > ls {
			ls = o.End
		}
	}
	prefix := desc[ls:start]
	if len(prefix) > 40 {
		prefix = prefix[len(prefix)-40:]
	}
	ms := labelWordRe.FindAllString(prefix, -1)
	if len(ms) == 0 {
		return ""
	}
	key := strings.ToLower(strings.Join(strings.Fields(ms[len(ms)-1]), " "))
	return plainPlatform[key]
}

// dedupeSocialLines removes a later line that only repeats a social link
// already in the text, and a socials heading left without links under it.
func dedupeSocialLines(s string) string {
	lines := strings.Split(s, "\n")
	seen := map[string]bool{}
	keep := make([]bool, len(lines))
	for i, ln := range lines {
		keep[i] = true
		ms := Find(ln)
		if len(ms) == 1 && !ms[0].IsEmail && IsSocial(ms[0].Platform) && ms[0].Platform != model.PlatYouTube && captionOnly(ln, ms[0]) {
			key := Normalize(ms[0].URL)
			if seen[key] {
				keep[i] = false
				continue
			}
			seen[key] = true
			continue
		}
		for _, m := range ms {
			if !m.IsEmail && IsSocial(m.Platform) {
				seen[Normalize(m.URL)] = true
			}
		}
	}
	// drop a "📲 Follow me:" heading that has no link line under it anymore
	for i, ln := range lines {
		if !keep[i] || !isBlockHeading(ln) {
			continue
		}
		hasLink := false
		for j := i + 1; j < len(lines); j++ {
			if !keep[j] {
				continue
			}
			if strings.TrimSpace(lines[j]) == "" {
				break
			}
			if len(Find(lines[j])) > 0 {
				hasLink = true
			}
			break
		}
		if !hasLink {
			keep[i] = false
		}
	}
	out := make([]string, 0, len(lines))
	removed := false
	for i, ln := range lines {
		if !keep[i] {
			removed = true
			continue
		}
		// a removed line must not leave two empty lines in a row
		if removed && strings.TrimSpace(ln) == "" && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			continue
		}
		removed = false
		out = append(out, ln)
	}
	res := strings.Join(out, "\n")
	return strings.TrimRight(res, "\n ") + trailingNewlines(s)
}

func trailingNewlines(s string) string {
	t := strings.TrimRight(s, "\n ")
	return s[len(t):]
}

// captionOnly: the line is a link with a short caption ("📸 Instagram: <link>").
func captionOnly(line string, m Match) bool {
	rest := line[:m.Start] + line[m.End:]
	n := 0
	for _, r := range rest {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n <= 30
}

func isBlockHeading(line string) bool {
	t := strings.TrimSpace(line)
	return t == "📲 Ακολούθησέ με:" || t == "📲 Follow me:"
}

func overlapsMatch(ms []Match, s, e int) bool {
	for _, m := range ms {
		if s < m.End && e > m.Start {
			return true
		}
	}
	return false
}

func inEdits(edits []edit, s, e int) bool {
	for _, ed := range edits {
		if s < ed.end && e > ed.start {
			return true
		}
	}
	return false
}

func applyEdits(s string, edits []edit) string {
	if len(edits) == 0 {
		return s
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var b strings.Builder
	b.Grow(len(s))
	pos := 0
	for _, e := range edits {
		if e.start < pos { // overlapping edit: skip (first one wins)
			continue
		}
		b.WriteString(s[pos:e.start])
		b.WriteString(e.repl)
		pos = e.end
	}
	b.WriteString(s[pos:])
	return b.String()
}

// lineBounds returns the [start, end) of the line containing byte i (end
// excludes the newline).
func lineBounds(s string, i int) (int, int) {
	st := strings.LastIndexByte(s[:i], '\n') + 1
	en := strings.IndexByte(s[i:], '\n')
	if en < 0 {
		return st, len(s)
	}
	return st, i + en
}

func removeSpans(line string, spans []Match, offset int) string {
	var b strings.Builder
	pos := 0
	for _, s := range spans {
		st, en := s.Start-offset, s.End-offset
		if st < pos || en > len(line) {
			continue
		}
		b.WriteString(line[pos:st])
		pos = en
	}
	b.WriteString(line[pos:])
	return b.String()
}

// labelOnly decides whether the rest of a line (after removing its broken
// links) is only a caption for those links ("📸 Instagram:"), so the whole
// line can go. Lines with other healthy links or real sentences are kept.
func labelOnly(rest, line string, matches []Match, ls, le int, broken []bool) bool {
	for j, o := range matches {
		if !broken[j] && o.Start >= ls && o.End <= le {
			return false
		}
	}
	letters := 0
	for _, r := range rest {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}
	return letters <= 40
}

// Block renders a socials block for a description: a heading
// ("📲 Ακολούθησέ με:" for "el", "📲 Follow me:" otherwise) and one
// "emoji Label: URL" line per platform in a stable order.
func Block(profile model.SocialProfile, lang string) string {
	cs := canonicals(profile)
	if len(cs) == 0 {
		return ""
	}
	var b strings.Builder
	if strings.HasPrefix(strings.ToLower(lang), "el") {
		b.WriteString("📲 Ακολούθησέ με:")
	} else {
		b.WriteString("📲 Follow me:")
	}
	for _, c := range cs {
		label := PlatformLabel(c.platform)
		if strings.HasPrefix(strings.ToLower(lang), "el") {
			if l, ok := labelsEl[c.platform]; ok {
				label = l
			}
		}
		b.WriteString("\n")
		b.WriteString(PlatformEmoji(c.platform))
		b.WriteString(" ")
		b.WriteString(label)
		b.WriteString(": ")
		b.WriteString(c.url)
	}
	return b.String()
}

// lastSocialLineEnd returns the byte offset of the end of the last line that
// is a captioned social link ("Instagram: <link>"), or -1.
func lastSocialLineEnd(s string) int {
	best := -1
	pos := 0
	for _, ln := range strings.SplitAfter(s, "\n") {
		body := strings.TrimSuffix(ln, "\n")
		ms := Find(body)
		if len(ms) == 1 && !ms[0].IsEmail && IsSocial(ms[0].Platform) && ms[0].Platform != model.PlatYouTube && captionOnly(body, ms[0]) {
			best = pos + len(body)
		}
		pos += len(ln)
	}
	return best
}
