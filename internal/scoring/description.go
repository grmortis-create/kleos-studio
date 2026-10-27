package scoring

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"kleos/internal/model"
	"kleos/internal/socials"
)

// CTA vocabulary (folded). Greek stems match word prefixes.
var ctaGreekStems = strings.Fields(fold(`εγγραφ συνδρομητ σχολιασ ακολουθησ κοινοποιησ μοιρασ καμπανακ στηριξε στηριξτε γινε γινετε`))
var ctaEnglish = setOf(`subscribe subscribed subscribing comment comments follow share bell notification notifications membership join`)
var ctaPhrases = []string{
	"κανε like", "καντε like", "πατα like", "πατηστε like", "αφησε ενα like", "αφηστε ενα like", "κανε λαικ",
	"γραψε στα σχολια", "γραψτε στα σχολια", "πες μου στα σχολια", "πειτε μου στα σχολια",
	"hit like", "leave a like", "drop a like", "like and subscribe", "smash that like", "let me know in the comments",
}

var disclosureMarkers = []string{
	"affiliate", "#ad", "#διαφημιση", "διαφημιση", "χορηγ", "sponsored", "sponsor", "paid partnership",
	"πληρωμενη συνεργασια", "επι πληρωμη", "προμηθεια", "commission", "i earn", "κερδιζω", "partner link",
	"χωρις επιπλεον κοστος", "at no extra cost", "no extra cost", "#συνεργασια", "#sponsored", "προβολη προϊοντος",
	"προβολη προιοντος", "includes paid promotion",
}

var promoMarkers = []string{"κωδικο εκπτωσης", "κωδικος εκπτωσης", "κουπονι", "discount code", "promo code", "coupon code", "use code", "με τον κωδικο"}

var stuffingHeads = []string{"tags:", "tags :", "keywords:", "keyword:", "ετικετες:", "λεξεις κλειδια", "λεξεις-κλειδια", "search terms:", "tag:"}

func scoreDescription(v *model.Video, ctx *Context, p *prepared, a *analysis) model.ElementScore {
	e := newElem(model.ElDescription)
	desc := v.Description
	trimmed := strings.TrimSpace(desc)
	short := v.IsShort
	wc := len(a.descWords)

	// --- length
	bytes := len(desc)
	switch {
	case trimmed == "" && short:
		e.add("description.length", 0.3, model.CheckWarn, "Empty description", "Add 1-2 sentences with the main keyword and 1-3 hashtags.")
	case trimmed == "":
		e.add("description.length", 0, model.CheckFail, "Empty description", "Write a 150-250+ word description: what the video covers, key moments, links.")
	case a.descRunes > 5000:
		e.add("description.length", 0, model.CheckFail, fmt.Sprintf("%d characters - over YouTube's 5,000 limit", a.descRunes), "Cut the description below 5,000 characters.")
	case short:
		switch {
		case wc >= 20:
			e.add("description.length", 1, model.CheckPass, fmt.Sprintf("%d words", wc), "")
		case wc >= 5:
			e.add("description.length", 0.6, model.CheckWarn, fmt.Sprintf("%d words", wc), "Add a sentence with the main keyword.")
		default:
			e.add("description.length", 0.35, model.CheckWarn, fmt.Sprintf("%d words", wc), "Add a sentence with the main keyword.")
		}
	default:
		d := fmt.Sprintf("%d words", wc)
		if bytes > 5000 {
			d += fmt.Sprintf(" (%d bytes: over 5,000 bytes the YouTube API rejects it when published from the studio)", bytes)
		}
		switch {
		case wc >= 250:
			e.add("description.length", 1, model.CheckPass, d, "")
		case wc >= 150:
			e.add("description.length", 0.9, model.CheckPass, d, "")
		case wc >= 80:
			e.add("description.length", 0.6, model.CheckWarn, d+" - a bit thin", "Expand to 150-250 words: summary, key points, who it is for.")
		case wc >= 30:
			e.add("description.length", 0.35, model.CheckFail, d+" - thin", "Expand to 150-250 words: summary, key points, who it is for.")
		default:
			e.add("description.length", 0.15, model.CheckFail, d+" - almost empty", "Write 150-250 words that describe the video.")
		}
	}

	// --- first lines (hook)
	if trimmed == "" {
		e.add("description.hook", 0, model.CheckFail, "No text above the fold", "Start with one or two sentences about this video including the main keyword.")
	} else {
		firstLine := ""
		for _, ln := range strings.Split(trimmed, "\n") {
			if strings.TrimSpace(ln) != "" {
				firstLine = ln
				break
			}
		}
		startsWithLink := false
		if len(a.links) > 0 {
			lead := strings.IndexFunc(desc, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
			startsWithLink = lead >= 0 && a.links[0].Start <= lead
		}
		boiler := false
		if p != nil {
			if nl := normLine(firstLine); nl != "" {
				f := p.lineFreq[nl]
				if self := p.self(v.ID); self != nil && self.lines[nl] {
					f--
				}
				others := p.descVideos
				if self := p.self(v.ID); self != nil && self.hasDesc {
					others--
				}
				if others >= 2 && f >= maxInt(2, int(math.Ceil(0.3*float64(others)))) {
					boiler = true
				}
			}
		}
		clean := !startsWithLink && !boiler
		hasKW := a.kw != nil && containsAll(a.hookKeys, a.kw.keys)
		titleWord := false
		for k := range a.titleKeys {
			if a.hookKeys[k] {
				titleWord = true
				break
			}
		}
		what := "a sentence about the video"
		switch {
		case startsWithLink:
			what = "a link"
		case boiler:
			what = "the channel template"
		}
		fixKW := "Start with one or two sentences about this video that include the main keyword."
		if a.kw != nil {
			fixKW = fmt.Sprintf("Start with one or two sentences about this video that include '%s'.", a.kw.display)
		}
		switch {
		case clean && hasKW:
			e.add("description.hook", 1, model.CheckPass, "Opens with a sentence containing the main keyword", "")
		case clean && titleWord:
			e.add("description.hook", 0.75, model.CheckWarn, "Opens with text about the video but without the main keyword", fixKW)
		case clean:
			e.add("description.hook", 0.5, model.CheckWarn, "First 150 characters share no words with the title", fixKW)
		case hasKW:
			e.add("description.hook", 0.35, model.CheckFail, "Opens with "+what+" (keyword appears only after it)", "Move the video summary above "+what+".")
		default:
			e.add("description.hook", 0.15, model.CheckFail, "Opens with "+what+", not with a description of this video", fixKW)
		}
	}

	// --- keyword usage
	switch {
	case a.kw == nil:
		e.info("description.keywords", "No main keyword identified (see title rule)")
	case trimmed == "":
		e.add("description.keywords", 0, model.CheckFail, "Description is empty", fmt.Sprintf("Use '%s' 2-4 times in the description.", a.kw.display))
	default:
		cnt := countSeq(a.descSeq, a.kw.keys)
		if cnt == 0 && containsAll(a.descKeys, a.kw.keys) {
			cnt = 1
		}
		density := 0.0
		if len(a.descWords) > 0 {
			density = float64(cnt*len(a.kw.keys)) / float64(len(a.descWords))
		}
		d := fmt.Sprintf("'%s' used %d times", a.kw.display, cnt)
		switch {
		case cnt == 0:
			e.add("description.keywords", 0.15, model.CheckFail, d, fmt.Sprintf("Mention '%s' in the first sentence and 1-3 more times naturally.", a.kw.display))
		case short && cnt >= 1:
			e.add("description.keywords", 1, model.CheckPass, d, "")
		case cnt == 1:
			e.add("description.keywords", 0.6, model.CheckWarn, d, fmt.Sprintf("Use '%s' 1-3 more times naturally.", a.kw.display))
		case cnt >= 8 || (cnt >= 6 && density > 0.04):
			e.add("description.keywords", 0.2, model.CheckFail, fmt.Sprintf("%s (%.1f%% of words) - looks like stuffing", d, density*100), "Reduce the keyword to 2-5 natural mentions; use synonyms.")
		case cnt <= 5:
			e.add("description.keywords", 1, model.CheckPass, d, "")
		default:
			e.add("description.keywords", 0.85, model.CheckPass, d, "")
		}
	}

	// --- chapters
	scoreChapters(e, v, desc)

	// --- unique vs template
	if trimmed == "" {
		e.info("description.unique", "Description is empty")
	} else if p == nil {
		e.info("description.unique", "No channel context to compare")
	} else {
		self := p.self(v.ID)
		others := p.descVideos
		if self != nil && self.hasDesc {
			others--
		}
		if others < 2 {
			e.info("description.unique", "Need 2+ other descriptions of the channel to compare")
		} else {
			thresh := maxInt(2, int(math.Ceil(0.3*float64(others))))
			total, uniq := 0, 0
			lines := descLines(desc)
			for l := range lines {
				f := p.lineFreq[l]
				if self != nil && self.lines[l] {
					f--
				}
				n := utf8.RuneCountInString(l)
				total += n
				if f < thresh {
					uniq += n
				}
			}
			ratio := 0.0
			if total > 0 {
				ratio = float64(uniq) / float64(total)
			}
			d := fmt.Sprintf("%.0f%% unique text, %.0f%% shared template", ratio*100, (1-ratio)*100)
			fix := "Write 2-3 sentences specific to this video above the shared template."
			switch {
			case ratio >= 0.5:
				e.add("description.unique", 1, model.CheckPass, d, "")
			case ratio >= 0.25:
				e.add("description.unique", lerp(ratio, 0.25, 0.5, 0.45, 0.8), model.CheckWarn, d, fix)
			case ratio > 0:
				e.add("description.unique", 0.15, model.CheckFail, d, fix)
			default:
				e.add("description.unique", 0, model.CheckFail, "The whole description is the channel template", fix)
			}
		}
	}

	// --- CTA
	if trimmed == "" {
		e.add("description.cta", 0, model.CheckFail, "No call to action", "Add one clear CTA, e.g. 'Κάνε εγγραφή για περισσότερα'.")
	} else if found := findCTA(a.descWords, desc); found != "" {
		e.add("description.cta", 1, model.CheckPass, "CTA found: '"+found+"'", "")
	} else {
		fix := "Add one clear CTA, e.g. 'Κάνε εγγραφή και γράψε μου στα σχόλια...'."
		if !a.greek {
			fix = "Add one clear CTA, e.g. 'Subscribe for a new video every week'."
		}
		e.add("description.cta", 0.3, model.CheckWarn, "No subscribe / like / comment call to action", fix)
	}

	// --- stuffing
	if trimmed == "" {
		e.info("description.stuffing", "Description is empty")
	} else if s := detectStuffing(desc, a); s != "" {
		e.add("description.stuffing", 0, model.CheckFail, s, "Delete keyword lists from the description; use the Tags field and natural sentences.")
	} else {
		e.add("description.stuffing", 1, model.CheckPass, "No keyword lists or repetition", "")
	}

	// --- affiliate disclosure
	fd := fold(desc)
	var aff []string
	for _, m := range a.links {
		if !m.IsEmail && socials.IsAffiliate(m.URL) {
			aff = append(aff, m.Raw)
		}
	}
	promo := false
	for _, pm := range promoMarkers {
		if strings.Contains(fd, pm) {
			promo = true
			break
		}
	}
	if len(aff) == 0 && !promo {
		e.info("description.disclosure", "No affiliate links or promo codes")
	} else {
		disclosed := ""
		for _, dm := range disclosureMarkers {
			if strings.Contains(fd, dm) {
				disclosed = dm
				break
			}
		}
		what := fmt.Sprintf("%d affiliate link(s)", len(aff))
		if len(aff) == 0 {
			what = "Promo code"
		}
		if disclosed != "" {
			e.add("description.disclosure", 1, model.CheckPass, what+" with disclosure ('"+disclosed+"')", "")
		} else {
			e.add("description.disclosure", 0.2, model.CheckFail, what+" without a disclosure", "Add a disclosure line, e.g. 'Οι σύνδεσμοι είναι affiliate: με στηρίζεις χωρίς επιπλέον κόστος' / 'Affiliate links'.")
		}
	}

	// --- hashtags
	plain := maskLinks(desc, a.links)
	hd := len(hashtags(plain))
	total := hd + len(hashtags(v.Title))
	okMax := 3
	if short {
		okMax = 5
	}
	switch {
	case total > 60:
		e.add("description.hashtags", 0, model.CheckFail, fmt.Sprintf("%d hashtags - over 60, YouTube ignores all of them", total), "Keep 1-3 relevant hashtags.")
	case hd > 15:
		e.add("description.hashtags", 0.15, model.CheckFail, fmt.Sprintf("%d hashtags - over-tagging", hd), "Keep 1-3 relevant hashtags; over-tagging can remove the video from search.")
	case hd > okMax:
		e.add("description.hashtags", 0.5, model.CheckWarn, fmt.Sprintf("%d hashtags (only 3 are shown above the title)", hd), "Keep the 1-3 most relevant hashtags.")
	case hd >= 1:
		e.add("description.hashtags", 1, model.CheckPass, fmt.Sprintf("%d hashtags", hd), "")
	default:
		e.add("description.hashtags", 0.6, model.CheckWarn, "No hashtags", "Add 1-3 relevant hashtags at the end (they can appear above the title).")
	}

	// --- structure
	switch {
	case trimmed == "":
		e.info("description.structure", "Description is empty")
	case a.descRunes <= 300:
		e.add("description.structure", 1, model.CheckPass, "Short description", "")
	default:
		lines, longest := 0, 0
		for _, ln := range strings.Split(trimmed, "\n") {
			if strings.TrimSpace(ln) == "" {
				continue
			}
			lines++
			if n := utf8.RuneCountInString(ln); n > longest {
				longest = n
			}
		}
		switch {
		case lines < 3:
			e.add("description.structure", 0.3, model.CheckWarn, fmt.Sprintf("Wall of text: %d line(s)", lines), "Split the description into short paragraphs or bullet points.")
		case longest > 700:
			e.add("description.structure", 0.6, model.CheckWarn, fmt.Sprintf("A paragraph of %d characters", longest), "Break long paragraphs into 2-3 sentence blocks.")
		default:
			e.add("description.structure", 1, model.CheckPass, fmt.Sprintf("%d lines", lines), "")
		}
	}
	return e.result("")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// countSeq counts occurrences of the key sequence in seq.
func countSeq(seq, keys []string) int {
	if len(keys) == 0 {
		return 0
	}
	n := 0
outer:
	for i := 0; i+len(keys) <= len(seq); i++ {
		for j, k := range keys {
			if seq[i+j] != k {
				continue outer
			}
		}
		n++
	}
	return n
}

func findCTA(ws []word, desc string) string {
	fd := fold(desc)
	for _, ph := range ctaPhrases {
		if strings.Contains(fd, ph) {
			return ph
		}
	}
	for _, w := range ws {
		if ctaEnglish[w.fold] {
			return w.orig
		}
		if hasGreek(w.fold) {
			for _, st := range ctaGreekStems {
				if strings.HasPrefix(w.fold, st) {
					return w.orig
				}
			}
		}
	}
	return ""
}

// detectStuffing finds tag dumps and keyword repetition in a description.
func detectStuffing(desc string, a *analysis) string {
	for _, ln := range strings.Split(desc, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		ft := fold(t)
		for _, h := range stuffingHeads {
			if strings.HasPrefix(ft, h) {
				return fmt.Sprintf("Keyword block: '%s'", firstRunes(t, 60))
			}
		}
		if strings.Contains(ft, "http") {
			continue
		}
		parts := strings.Split(t, ",")
		if len(parts) >= 7 {
			short := 0
			for _, p := range parts {
				if n := len(strings.Fields(p)); n >= 1 && n <= 4 {
					short++
				}
			}
			sentence := strings.Count(t, ". ") + strings.Count(t, "! ") + strings.Count(t, "? ")
			if float64(short)/float64(len(parts)) >= 0.8 && sentence == 0 {
				return fmt.Sprintf("Comma-separated keyword list (%d items): '%s...'", len(parts), firstRunes(t, 50))
			}
		}
	}
	if len(a.descSeq) >= 60 {
		counts := map[string]int{}
		disp := map[string]string{}
		for _, w := range a.descWords {
			if w.content() && w.runes >= 3 {
				counts[w.key]++
				disp[w.key] = w.orig
			}
		}
		for k, c := range counts {
			if c >= 8 && float64(c)/float64(len(a.descSeq)) > 0.06 {
				return fmt.Sprintf("'%s' repeated %d times (%.0f%% of words)", disp[k], c, 100*float64(c)/float64(len(a.descSeq)))
			}
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// chapters
// ---------------------------------------------------------------------------

// Chapter is one timestamp line of a description.
type Chapter struct {
	Seconds int    `json:"seconds"`
	Title   string `json:"title"`
	Line    int    `json:"line"` // 0-based line index
}

var (
	tsStartRe = regexp.MustCompile(`^\s*(?:[-•*▶►⏱]\s*)?[\(\[]?((?:\d{1,2}:)?\d{1,2}:\d{2})[\)\]]?\s*(?:[-–—:|.)]\s*)?(.*)$`)
	tsEndRe   = regexp.MustCompile(`^(.*?\S)\s*[-–—:|]?\s*[\(\[]?((?:\d{1,2}:)?\d{1,2}:\d{2})[\)\]]?\s*$`)
)

// ParseChapters extracts timestamp lines ("00:00 Intro", "Intro - 1:05")
// from a description, in order of appearance.
func ParseChapters(desc string) []Chapter {
	var out []Chapter
	for i, ln := range strings.Split(desc, "\n") {
		if !strings.Contains(ln, ":") {
			continue
		}
		if m := tsStartRe.FindStringSubmatch(ln); m != nil {
			if s, ok := parseTS(m[1]); ok {
				out = append(out, Chapter{Seconds: s, Title: strings.TrimSpace(m[2]), Line: i})
				continue
			}
		}
		if m := tsEndRe.FindStringSubmatch(ln); m != nil {
			if strings.Contains(m[1], "http") {
				continue
			}
			if s, ok := parseTS(m[2]); ok {
				out = append(out, Chapter{Seconds: s, Title: strings.TrimSpace(m[1]), Line: i})
			}
		}
	}
	return out
}

func parseTS(s string) (int, bool) {
	parts := strings.Split(s, ":")
	total := 0
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, false
		}
		if i > 0 && n >= 60 {
			return 0, false
		}
		total = total*60 + n
	}
	return total, true
}

// ValidateChapters checks YouTube's chapter rules and returns the problems
// (empty when valid): first at 00:00, at least 3, ascending, >= 10 s each,
// within the video duration (when known).
func ValidateChapters(ch []Chapter, durationSec int) []string {
	var probs []string
	if len(ch) == 0 {
		return []string{"no timestamps"}
	}
	if ch[0].Seconds != 0 {
		probs = append(probs, fmt.Sprintf("the first timestamp is %s, it must be 00:00", fmtTS(ch[0].Seconds)))
	}
	if len(ch) < 3 {
		probs = append(probs, fmt.Sprintf("only %d timestamp(s), at least 3 are needed", len(ch)))
	}
	for i := 1; i < len(ch); i++ {
		gap := ch[i].Seconds - ch[i-1].Seconds
		switch {
		case gap <= 0:
			probs = append(probs, fmt.Sprintf("%s is not after %s (must be ascending)", fmtTS(ch[i].Seconds), fmtTS(ch[i-1].Seconds)))
		case gap < 10:
			probs = append(probs, fmt.Sprintf("the chapter at %s is only %d s long (minimum 10 s)", fmtTS(ch[i-1].Seconds), gap))
		}
	}
	if durationSec > 0 {
		last := ch[len(ch)-1].Seconds
		if last >= durationSec {
			probs = append(probs, fmt.Sprintf("%s is after the end of the video", fmtTS(last)))
		} else if durationSec-last < 10 {
			probs = append(probs, fmt.Sprintf("the last chapter at %s is shorter than 10 s", fmtTS(last)))
		}
	}
	return probs
}

func fmtTS(s int) string {
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func scoreChapters(e *elem, v *model.Video, desc string) {
	ch := ParseChapters(desc)
	dur := v.DurationSec
	if v.IsShort {
		e.info("description.chapters", "Not needed for Shorts")
		return
	}
	if dur > 0 && dur < 240 {
		if len(ch) > 0 {
			e.info("description.chapters", fmt.Sprintf("%d timestamps on a %s video (chapters optional under 4 minutes)", len(ch), fmtTS(dur)))
		} else {
			e.info("description.chapters", "Not needed under 4 minutes")
		}
		return
	}
	if len(ch) > 0 {
		probs := ValidateChapters(ch, dur)
		if len(probs) == 0 {
			e.add("description.chapters", 1, model.CheckPass, fmt.Sprintf("%d valid chapters", len(ch)), "")
			return
		}
		e.add("description.chapters", 0.3, model.CheckFail, fmt.Sprintf("%d timestamps but chapters are invalid: %s", len(ch), strings.Join(probs, "; ")),
			"Fix the timestamps: start with 00:00, list at least 3 in ascending order, each chapter 10+ seconds.")
		return
	}
	switch {
	case dur >= 600:
		e.add("description.chapters", 0.15, model.CheckFail, fmt.Sprintf("No chapters on a %s video", fmtTS(dur)), "Add chapters: '00:00 Intro' and at least two more timestamps for the main sections.")
	case dur >= 240:
		e.add("description.chapters", 0.45, model.CheckWarn, fmt.Sprintf("No chapters on a %s video", fmtTS(dur)), "Add chapters: '00:00 Intro' and at least two more timestamps.")
	default:
		e.add("description.chapters", 0.5, model.CheckWarn, "No chapters (video length unknown)", "If the video is over 4 minutes, add chapters starting at 00:00.")
	}
}
