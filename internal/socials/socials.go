// Package socials finds, classifies, normalizes and fixes social links in
// YouTube descriptions.
//
// It understands every model.Plat* platform, URLs written without a scheme,
// trailing punctuation, Greek text glued to a URL and tracking parameters.
// Fix corrects a description against the creator's canonical profile while
// keeping every byte it does not need to touch, and it is idempotent.
package socials

import (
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
	present := map[string]bool{}
	for _, m := range matches {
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
		trimmed := strings.TrimRightFunc(out, unicode.IsSpace)
		if trimmed == "" {
			out = block
		} else {
			out = trimmed + "\n\n" + block
		}
	}

	res.Description = out
	res.Changed = out != desc
	return res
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
