package scoring

import (
	"strings"
	"unicode/utf8"

	"kleos/internal/model"
	"kleos/internal/socials"
)

// tagInfo is one tag split into words.
type tagInfo struct {
	raw    string
	words  []word
	keys   []string // content keys
	keySet map[string]bool
	phrase string // concatenated keys of all words
}

// keyword is the main keyword of a video.
type keyword struct {
	display string   // as written in the title
	keys    []string // matchKeys
	runePos int      // rune offset in the title
	pos     float64  // 0-1 relative position in the title
	score   float64
}

// analysis is the per-video text pre-processing shared by element rules.
type analysis struct {
	greek        bool // Greek-language video (or Greek channel)
	titleText    string
	title        []word
	titleContent []word
	titleRunes   int
	titleKeys    map[string]bool

	descRunes  int
	descWords  []word
	descKeys   map[string]bool
	descSeq    []string // content keys in order
	hook       string   // first ~150 characters of the description
	hookKeys   map[string]bool
	links      []socials.Match
	tags       []tagInfo
	tagKeys    map[string]bool
	kw         *keyword
	shortVideo bool
}

const hookRunes = 150

func analyze(v *model.Video, ctx *Context, p *prepared) *analysis {
	a := &analysis{shortVideo: v.IsShort, titleText: v.Title}
	a.title = words(v.Title)
	a.titleRunes = utf8.RuneCountInString(strings.TrimSpace(v.Title))
	a.titleKeys = map[string]bool{}
	for _, w := range a.title {
		if w.content() {
			a.titleContent = append(a.titleContent, w)
			a.titleKeys[w.key] = true
		}
	}

	a.links = socials.Find(v.Description)
	plain := maskLinks(v.Description, a.links)
	a.descRunes = utf8.RuneCountInString(v.Description)
	a.descWords = words(plain)
	a.descKeys = map[string]bool{}
	for _, w := range a.descWords {
		if w.content() {
			a.descKeys[w.key] = true
			a.descSeq = append(a.descSeq, w.key)
		}
	}
	a.hook = firstRunes(strings.TrimSpace(v.Description), hookRunes)
	a.hookKeys = map[string]bool{}
	for _, w := range words(maskLinks(a.hook, socials.Find(a.hook))) {
		if w.content() {
			a.hookKeys[w.key] = true
		}
	}

	a.tagKeys = map[string]bool{}
	for _, t := range v.Tags {
		ti := tagInfo{raw: t, words: words(t), keySet: map[string]bool{}}
		var ph strings.Builder
		for _, w := range ti.words {
			ph.WriteString(w.key)
			if w.content() {
				ti.keys = append(ti.keys, w.key)
				ti.keySet[w.key] = true
				a.tagKeys[w.key] = true
			}
		}
		ti.phrase = ph.String()
		a.tags = append(a.tags, ti)
	}

	gr := GreekRatio(v.Title + "\n" + v.Description)
	a.greek = gr >= 0.3 || (p != nil && p.greekChannel) || strings.HasPrefix(v.DefaultLanguage, "el") || strings.HasPrefix(v.AudioLanguage, "el")
	a.kw = mainKeyword(a, p)
	return a
}

// maskLinks replaces links and e-mails with spaces so they do not produce
// words ("https", "instagram", "com").
func maskLinks(s string, ms []socials.Match) string {
	if len(ms) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	pos := 0
	for _, m := range ms {
		if m.Start < pos || m.End > len(s) {
			continue
		}
		b.WriteString(s[pos:m.Start])
		b.WriteByte(' ')
		pos = m.End
	}
	b.WriteString(s[pos:])
	return b.String()
}

func firstRunes(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

func containsAll(set map[string]bool, keys []string) bool {
	if len(keys) == 0 {
		return false
	}
	for _, k := range keys {
		if !set[k] {
			return false
		}
	}
	return true
}

// mainKeyword picks the title phrase (1-3 content words) best corroborated by
// the tags, the description, the creator keywords and the channel's other
// titles. Comparison is accent-, case- and script-insensitive (Greek and
// Greeklish match). Returns nil when nothing is corroborated.
func mainKeyword(a *analysis, p *prepared) *keyword {
	tc := a.titleContent
	if len(tc) == 0 {
		return nil
	}
	if len(tc) > 14 {
		tc = tc[:14]
	}
	var best *keyword
	for n := 1; n <= 3; n++ {
		for i := 0; i+n <= len(tc); i++ {
			keys := make([]string, n)
			for j := 0; j < n; j++ {
				keys[j] = tc[i+j].key
			}
			s := 0.0
			for ti, t := range a.tags {
				if containsAll(t.keySet, keys) {
					s += 3
					if ti == 0 {
						s += 2
					}
					break
				}
			}
			if containsAll(a.hookKeys, keys) {
				s += 2
			} else if containsAll(a.descKeys, keys) {
				s++
			}
			if p != nil {
				for _, kw := range p.keywords {
					if containsAll(kw, keys) {
						s += 1.5
						break
					}
				}
				minV := -1
				for _, k := range keys {
					c := p.termVideos[k]
					if minV < 0 || c < minV {
						minV = c
					}
				}
				if minV > 1 {
					s += lerp(float64(minV), 1, 6, 0, 1.5)
				}
			}
			if s < 2 {
				continue
			}
			s += 0.4 * float64(n-1)
			if best == nil || s > best.score {
				first, last := tc[i], tc[i+n-1]
				disp := sliceRunes(a.titleText, first.pos, last.pos+last.runes)
				best = &keyword{display: disp, keys: keys, runePos: first.pos, score: s}
			}
		}
	}
	if best != nil && a.titleRunes > 0 {
		best.pos = float64(best.runePos) / float64(a.titleRunes)
	}
	return best
}

func toSetKeys(keys []string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// sliceRunes returns s[from:to] in rune offsets.
func sliceRunes(s string, from, to int) string {
	if from < 0 {
		from = 0
	}
	start, end, i := -1, len(s), 0
	for j := range s {
		if i == from {
			start = j
		}
		if i == to {
			end = j
			break
		}
		i++
	}
	if start < 0 {
		return ""
	}
	return s[start:end]
}
