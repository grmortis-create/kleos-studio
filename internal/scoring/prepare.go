package scoring

import (
	"math"
	"math/bits"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"kleos/internal/model"
	"kleos/internal/socials"
)

// vinfo is the pre-computed view of one context video.
type vinfo struct {
	id        string
	title     string
	titleKeys map[string]bool // matchKeys of content words (numbers excluded)
	titleNums string          // digits of the title (series detection)
	lines     map[string]bool // normalized description lines
	hasDesc   bool
	hash      []byte // dHash bytes
	colors    []rgb
	thumb     *model.ThumbMetrics // thumbnail metrics (nil when not analysed)
	platforms map[string]bool     // social platforms linked in the description
	lang      string
	tagKeys   map[string]bool
}

// prepared is the channel pre-computation shared by all video rules.
type prepared struct {
	sigLen     int
	sigFirst   *model.Video
	sigCreator *model.Creator
	sigHealth  int

	infos      []vinfo
	byID       map[string]int
	lineFreq   map[string]int // normalized line -> #videos containing it
	descVideos int
	termVideos map[string]int // matchKey -> #videos with it in title or tags
	platFreq   map[string]int // platform -> #videos linking it
	linkVideos int            // videos with >= 1 social link

	greekChannel bool
	channelLang  string

	canon      map[string]string // platform -> canonical URL (profile, else About links)
	canonSrc   string            // "profile" | "about" | ""
	brandKeys  []string          // matchKeys of channel name / handle
	keywords   []map[string]bool // creator keywords as key sets
	normHealth map[string]model.LinkHealth
}

func (ctx *Context) prepared() *prepared {
	if ctx.prep != nil && ctx.prep.valid(ctx) {
		return ctx.prep
	}
	return prepare(ctx)
}

func (p *prepared) valid(ctx *Context) bool {
	var first *model.Video
	if len(ctx.Videos) > 0 {
		first = &ctx.Videos[0]
	}
	return p.sigLen == len(ctx.Videos) && p.sigFirst == first && p.sigCreator == ctx.Creator && p.sigHealth == len(ctx.LinkHealth)
}

func normLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	f := fold(s)
	var b strings.Builder
	b.Grow(len(f))
	space := false
	for _, r := range f {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	out := b.String()
	if utf8.RuneCountInString(out) < 6 {
		return ""
	}
	return out
}

func descLines(desc string) map[string]bool {
	m := map[string]bool{}
	for _, ln := range strings.Split(desc, "\n") {
		if n := normLine(ln); n != "" {
			m[n] = true
		}
	}
	return m
}

func titleKeySet(title string) (map[string]bool, string) {
	m := map[string]bool{}
	var nums strings.Builder
	for _, w := range words(title) {
		if w.num {
			nums.WriteString(w.fold)
			nums.WriteByte(' ')
			continue
		}
		if !w.stop && w.runes >= 2 {
			m[w.key] = true
		}
	}
	return m, nums.String()
}

func prepare(ctx *Context) *prepared {
	p := &prepared{
		sigLen: len(ctx.Videos), sigCreator: ctx.Creator, sigHealth: len(ctx.LinkHealth),
		byID: make(map[string]int, len(ctx.Videos)), lineFreq: map[string]int{},
		termVideos: map[string]int{}, platFreq: map[string]int{},
	}
	if len(ctx.Videos) > 0 {
		p.sigFirst = &ctx.Videos[0]
	}
	var titles strings.Builder
	langCount := map[string]int{}
	for i := range ctx.Videos {
		v := &ctx.Videos[i]
		info := vinfo{id: v.ID, title: v.Title}
		info.titleKeys, info.titleNums = titleKeySet(v.Title)
		info.lines = descLines(v.Description)
		info.hasDesc = len(info.lines) > 0
		if v.Thumb != nil {
			info.hash = parseHex(v.Thumb.DHash)
			info.colors = parseColors(v.Thumb.DominantColors)
			info.thumb = v.Thumb
		}
		info.platforms = map[string]bool{}
		for _, m := range socials.Find(v.Description) {
			if socials.IsSocial(m.Platform) && m.Platform != model.PlatYouTube {
				info.platforms[m.Platform] = true
			}
		}
		info.tagKeys = map[string]bool{}
		for _, t := range v.Tags {
			for _, w := range words(t) {
				if w.content() {
					info.tagKeys[w.key] = true
				}
			}
		}
		info.lang = DetectLanguage(v.Title)
		if strings.TrimSpace(v.Title) != "" {
			langCount[info.lang]++
		}
		if v.ID != "" {
			p.byID[v.ID] = i
		}
		if info.hasDesc {
			p.descVideos++
			for l := range info.lines {
				p.lineFreq[l]++
			}
		}
		terms := map[string]bool{}
		for k := range info.titleKeys {
			terms[k] = true
		}
		for k := range info.tagKeys {
			terms[k] = true
		}
		for k := range terms {
			p.termVideos[k]++
		}
		if len(info.platforms) > 0 {
			p.linkVideos++
			for pl := range info.platforms {
				p.platFreq[pl]++
			}
		}
		titles.WriteString(v.Title)
		titles.WriteByte('\n')
		p.infos = append(p.infos, info)
	}

	c := ctx.Creator
	gr := GreekRatio(titles.String())
	if c != nil {
		switch {
		case c.Language == "el":
			p.greekChannel = true
		case c.GreekRatio >= 0.35:
			p.greekChannel = true
		}
	}
	if len(ctx.Videos) >= 3 && gr >= 0.35 {
		p.greekChannel = true
	}
	best, bestN := "", 0
	for l, n := range langCount {
		if l == "other" {
			continue
		}
		if n > bestN || (n == bestN && l < best) {
			best, bestN = l, n
		}
	}
	p.channelLang = best
	if c != nil && c.Language != "" && c.Language != "other" {
		p.channelLang = c.Language
	}

	// canonical socials: the creator profile, else the About links
	p.canon = map[string]string{}
	if c != nil {
		for pl, u := range c.Socials {
			if cu := socials.CanonicalURL(pl, u); cu != "" {
				p.canon[pl] = cu
			}
		}
		if len(p.canon) > 0 {
			p.canonSrc = "profile"
		} else {
			for _, l := range c.Links {
				pl, _ := socials.Classify(l.URL)
				if socials.IsSocial(pl) || pl == model.PlatEmail {
					if _, ok := p.canon[pl]; !ok {
						p.canon[pl] = socials.CanonicalURL(pl, l.URL)
					}
				}
			}
			if len(p.canon) > 0 {
				p.canonSrc = "about"
			}
		}
		for _, s := range []string{c.Title, strings.TrimPrefix(c.Handle, "@")} {
			if k := phraseKey(s); k != "" {
				p.brandKeys = append(p.brandKeys, k)
			}
		}
		for _, kw := range c.Keywords {
			if ks := contentKeys(kw); len(ks) > 0 {
				p.keywords = append(p.keywords, toSetKeys(ks))
			}
		}
	}
	if len(ctx.LinkHealth) > 0 {
		p.normHealth = make(map[string]model.LinkHealth, len(ctx.LinkHealth))
		for k, h := range ctx.LinkHealth {
			p.normHealth[k] = h
			p.normHealth[socials.Normalize(k)] = h
		}
	}
	return p
}

// phraseKey is the concatenated matchKey of all words of s ("Nikos Cooks" ->
// "nikoscooks"), used for brand matching regardless of spaces.
func phraseKey(s string) string {
	var b strings.Builder
	for _, w := range words(s) {
		b.WriteString(w.key)
	}
	return b.String()
}

func contentKeys(s string) []string {
	var out []string
	for _, w := range words(s) {
		if w.content() {
			out = append(out, w.key)
		}
	}
	return out
}

func (p *prepared) health(raw string) (model.LinkHealth, bool) {
	if p == nil || len(p.normHealth) == 0 {
		return model.LinkHealth{}, false
	}
	if h, ok := p.normHealth[raw]; ok {
		return h, true
	}
	h, ok := p.normHealth[socials.Normalize(raw)]
	return h, ok
}

// others iterates the context videos except the one with id.
func (p *prepared) others(id string, fn func(*vinfo)) {
	if p == nil {
		return
	}
	for i := range p.infos {
		if id != "" && p.infos[i].id == id {
			continue
		}
		fn(&p.infos[i])
	}
}

// self returns the cached entry of the scored video (by id) or nil.
func (p *prepared) self(id string) *vinfo {
	if p == nil || id == "" {
		return nil
	}
	if i, ok := p.byID[id]; ok {
		return &p.infos[i]
	}
	return nil
}

// ---------------------------------------------------------------------------
// colors & hashes
// ---------------------------------------------------------------------------

type rgb struct{ r, g, b float64 }

func parseColors(hexes []string) []rgb {
	var out []rgb
	for i, h := range hexes {
		if i >= 5 {
			break
		}
		if c, ok := parseRGB(h); ok {
			out = append(out, c)
		}
	}
	return out
}

func parseRGB(s string) (rgb, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return rgb{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return rgb{}, false
	}
	return rgb{float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff)}, true
}

func (c rgb) dist(o rgb) float64 {
	dr, dg, db := c.r-o.r, c.g-o.g, c.b-o.b
	// "redmean" weighted distance, closer to perception than plain RGB
	rm := (c.r + o.r) / 2
	return math.Sqrt((2+rm/256)*dr*dr + 4*dg*dg + (2+(255-rm)/256)*db*db)
}

func (c rgb) neutral() bool {
	mx := max3(c.r, c.g, c.b)
	mn := min3(c.r, c.g, c.b)
	return mx-mn < 40
}

func max3(a, b, c float64) float64 {
	if b > a {
		a = b
	}
	if c > a {
		a = c
	}
	return a
}

func min3(a, b, c float64) float64 {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

// parseHex decodes a hex string (any even length) to bytes; nil on error.
func parseHex(s string) []byte {
	s = strings.TrimPrefix(strings.TrimSpace(strings.ToLower(s)), "0x")
	if s == "" || len(s)%2 == 1 {
		return nil
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		v, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return nil
		}
		out[i] = byte(v)
	}
	return out
}

// HammingHex is the bit distance between two equal-length hex hashes (e.g.
// 64-bit dHash). It returns -1 when the hashes are missing or of different
// length.
func HammingHex(a, b string) int {
	return hamming(parseHex(a), parseHex(b))
}

func hamming(a, b []byte) int {
	if len(a) == 0 || len(a) != len(b) {
		return -1
	}
	d := 0
	for i := range a {
		d += bits.OnesCount8(a[i] ^ b[i])
	}
	return d
}

// brandColors returns accent colours that recur in at least minShare of the
// palettes (neutral greys/black/white ignored) and the best support share.
func brandColors(palettes [][]rgb, minShare float64) ([]rgb, float64) {
	n := len(palettes)
	if n == 0 {
		return nil, 0
	}
	const near = 70.0
	type cand struct {
		c       rgb
		support int
	}
	var cands []cand
	for i, pal := range palettes {
		for _, c := range pal {
			if c.neutral() {
				continue
			}
			support := 1
			for j, other := range palettes {
				if j == i {
					continue
				}
				for _, o := range other {
					if !o.neutral() && c.dist(o) < near {
						support++
						break
					}
				}
			}
			cands = append(cands, cand{c, support})
		}
	}
	best := 0
	var out []rgb
	for _, cd := range cands {
		if cd.support > best {
			best = cd.support
		}
		if float64(cd.support)/float64(n) >= minShare {
			dup := false
			for _, o := range out {
				if o.dist(cd.c) < near {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, cd.c)
			}
		}
	}
	return out, float64(best) / float64(n)
}
