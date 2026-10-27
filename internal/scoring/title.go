package scoring

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"kleos/internal/model"
)

// Power / curiosity / emotional words (folded). Greek entries are stems
// matched as word prefixes so inflections are covered (απίστευτο/η/ος).
var greekPowerStems = strings.Fields(fold(`
απιστευτ εκπληκτικ τελει καλυτερ χειροτερ μυστικ αληθει σοκ τρελ επικ δωρεαν
ποτε κανεις γιατι πως οδηγ λαθ κολπ αποκαλυψ ξεκαθαρ προσοχ ακραι γρηγορ ευκολ
δοκιμασ δοκιμαζ αντιδρ κρυφ αξιζει φθην ακριβ αδυνατ ονειρ φοβ κλαμ γελι ιστορι
εμπειρι συγκριση εναντιον τοπ πρωτη τελευται μοναδικ σπανι παραξεν περιεργ απαγορευμεν
αποτυχ επιτυχ εκανα εφτιαξα προκληση πειραμα σημαντικ επειγον τελικα επιτελους
θαυμα μαγει χαμος καταστροφ ανατροπ αποκλειστικ ολοκληρ βημα δοκιμ πραγματικ
`))

var englishPower = setOf(`
secret secrets best worst ultimate insane crazy amazing shocking never finally truth why
how mistakes mistake stop nobody everyone hidden real tried review guide tips tricks hack
hacks free easy fast cheap expensive epic perfect impossible challenge revealed exposed honest
actually complete explained beginner beginners pro proven surprising unbelievable weird
must avoid warning vs versus top first last only rare biggest smallest new
`)

var englishPowerPhrases = []string{
	"you won't believe", "you wont believe", "what happens", "real reason", "nobody tells",
	"i tried", "step by step", "how to", "before you", "the truth", "don't buy", "dont buy",
	"what nobody", "this is why", "i finally",
}

var greekPowerPhrases = []string{
	fold("δεν θα πιστεψεις"), fold("πρωτη φορα"), fold("τι συνεβη"), fold("πως να"),
	fold("τι να"), fold("μην αγορασεις"), fold("η αληθεια"), fold("ολα οσα"), fold("βημα βημα"),
}

// acronyms that are legitimately written in capitals (folded).
var acronyms = setOf(`
asmr diy vlog vlogs gta fifa nba nfl ufc mma npc rpg fps mmo moba ceo usa uk eu tv hd uhd
nasa bmw lol omg wtf dj mc iq pc ai api seo cpu gpu ssd rgb led lcd oled faq pdf
ερτ αεκ παοκ παο οσφπ ηπα εε ααδε εφκα δεη οτε κτελ μμε ικα φπα αφμ εσυ απθ εκπα αει κκε
συριζα πασοκ νδ οαεδ οπαπ εοκ εοπ ουεφα φιφα νβα
`)

// exempt from the missing-accent rule: synizesis words written unaccented.
var accentExempt = setOf(`
ποιος ποια ποιο ποιοι ποιες ποιους ποιον ποιων ποιανου ποιανης ποιανων
μια μιας δυο πια για γεια γιος γιοι γιου γιων τους μας σας
`)

func scoreTitle(v *model.Video, ctx *Context, p *prepared, a *analysis) model.ElementScore {
	e := newElem(model.ElTitle)
	t := strings.TrimSpace(v.Title)
	if t == "" {
		e.add("title.length", 0, model.CheckFail, "The title is empty", "Write a 30-60 character title that starts with the main search phrase.")
		return e.result("")
	}
	n := a.titleRunes
	short := v.IsShort

	// --- length
	category := ""
	if ctx.Creator != nil {
		category = strings.ToLower(ctx.Creator.Category)
	}
	shortOK := false
	for _, c := range []string{"gaming", "game", "entertainment", "comedy", "food", "cooking", "music"} {
		if strings.Contains(category, c) {
			shortOK = true
		}
	}
	detail := fmt.Sprintf("%d characters", n)
	visible := firstRunes(t, 60)
	switch {
	case n > 100:
		e.add("title.length", 0, model.CheckFail, detail+" - over YouTube's 100-character limit", fmt.Sprintf("Cut it to 60 characters or less; YouTube rejects titles over 100. On a phone viewers see about: '%s...'", visible))
	case short && n > 70:
		e.add("title.length", 0.5, model.CheckWarn, detail+" - long for the Shorts feed", "Keep Shorts titles under ~60 characters.")
	case short && n >= 25:
		e.add("title.length", 1, model.CheckPass, detail, "")
	case short && n >= 15:
		e.add("title.length", 0.7, model.CheckWarn, detail+" - a bit thin for a Short", "Add 2-3 words that say what happens in the Short.")
	case short:
		e.add("title.length", 0.4, model.CheckWarn, detail+" - very short", "Add 2-3 words that say what happens in the Short.")
	case n > 90:
		e.add("title.length", 0.25, model.CheckFail, detail+" - heavily truncated in feeds", fmt.Sprintf("Shorten to 30-60 characters; viewers only see about: '%s...'", visible))
	case n > 70:
		e.add("title.length", 0.55, model.CheckWarn, detail+" - likely cut off on mobile (~60-70 visible)", fmt.Sprintf("Shorten to 60 characters or move the key words to the start. Visible part: '%s...'", visible))
	case n > 60:
		e.add("title.length", 0.9, model.CheckPass, detail+" - near the mobile truncation point", "")
	case n >= 30:
		e.add("title.length", 1, model.CheckPass, detail+" - in the 30-60 sweet spot", "")
	case n >= 20 && shortOK:
		e.add("title.length", 1, model.CheckPass, detail+" - short titles work in this niche", "")
	case n >= 20:
		e.add("title.length", 0.7, model.CheckWarn, detail+" - a bit thin", "Add a specific keyword or benefit to reach 30-60 characters.")
	case n >= 10:
		e.add("title.length", 0.4, model.CheckWarn, detail+" - too short to explain the video", "Expand to 30-60 characters with the main search phrase.")
	default:
		e.add("title.length", 0.15, model.CheckFail, detail+" - too short", "Expand to 30-60 characters with the main search phrase.")
	}

	// --- main keyword position
	if a.kw == nil {
		if len(a.tags) == 0 && a.descRunes < 30 {
			e.add("title.keyword_front", 0.4, model.CheckWarn, "No main keyword can be confirmed: description and tags are empty",
				"Repeat the title's main search phrase in the first line of the description and as the first tag.")
		} else {
			e.add("title.keyword_front", 0.3, model.CheckWarn, "None of the title's words are repeated in the tags or description",
				"Pick the search phrase people type for this video, start the title with it and repeat it in the description and first tag.")
		}
	} else {
		pos := a.kw.pos
		d := fmt.Sprintf("Main keyword '%s' starts at character %d of %d", a.kw.display, a.kw.runePos+1, n)
		switch {
		case a.kw.runePos <= 3 || pos <= 0.4:
			e.add("title.keyword_front", 1, model.CheckPass, d, "")
		case pos <= 0.6:
			e.add("title.keyword_front", 0.6, model.CheckWarn, d+" (middle of the title)", fmt.Sprintf("Move '%s' to the start of the title.", a.kw.display))
		default:
			e.add("title.keyword_front", 0.3, model.CheckWarn, d+" (end of the title, may be truncated)", fmt.Sprintf("Start the title with '%s'.", a.kw.display))
		}
	}

	// --- relevance to description / tags
	if len(a.titleContent) == 0 {
		e.info("title.relevance", "No content words in the title")
	} else if len(a.descKeys) == 0 && len(a.tagKeys) == 0 {
		e.add("title.relevance", 0.4, model.CheckWarn, "Description and tags are empty, nothing confirms the title", "Describe the title's topic in the description and tags.")
	} else {
		found := 0
		var missing []string
		seen := map[string]bool{}
		for _, w := range a.titleContent {
			if seen[w.key] {
				continue
			}
			seen[w.key] = true
			if a.descKeys[w.key] || a.tagKeys[w.key] {
				found++
			} else {
				missing = append(missing, w.orig)
			}
		}
		share := float64(found) / float64(len(seen))
		d := fmt.Sprintf("%.0f%% of title words also in description/tags", share*100)
		fix := ""
		if len(missing) > 0 {
			fix = "Mention " + quoteList(missing, 4) + " in the description (first lines) and tags."
		}
		switch {
		case share >= 0.5:
			e.add("title.relevance", 1, model.CheckPass, d, "")
		case share >= 0.25:
			e.add("title.relevance", lerp(share, 0.25, 0.5, 0.5, 0.8), model.CheckWarn, d, fix)
		default:
			e.add("title.relevance", 0.15, model.CheckFail, d, fix)
		}
	}

	// --- ALL CAPS
	eligible, caps := 0, 0
	greekCaps := false
	var capsWords []string
	for _, w := range words(stripHashtags(t)) {
		letters, upper := 0, 0
		digit := false
		for _, r := range w.orig {
			switch {
			case unicode.IsLetter(r):
				letters++
				if unicode.IsUpper(r) {
					upper++
				}
			case unicode.IsDigit(r):
				digit = true
			}
		}
		if letters < 4 || digit || acronyms[w.fold] {
			continue
		}
		eligible++
		if upper == letters {
			caps++
			capsWords = append(capsWords, w.orig)
			if hasGreek(w.orig) {
				greekCaps = true
			}
		}
	}
	capsNote := ""
	if greekCaps {
		capsNote = " (Greek capitals without accents are correct)"
	}
	switch {
	case eligible <= 1 || caps == 0:
		e.add("title.caps", 1, model.CheckPass, fmt.Sprintf("%d of %d words in capitals", caps, eligible), "")
	case float64(caps)/float64(eligible) <= 0.5 && caps <= 2:
		e.add("title.caps", 1, model.CheckPass, fmt.Sprintf("%d of %d words in capitals for emphasis%s", caps, eligible, capsNote), "")
	case float64(caps)/float64(eligible) <= 0.5:
		e.add("title.caps", 0.7, model.CheckWarn, fmt.Sprintf("%d words in capitals: %s%s", caps, quoteList(capsWords, 4), capsNote), "Keep capitals for one emphasised word.")
	case float64(caps)/float64(eligible) <= 0.75:
		e.add("title.caps", 0.45, model.CheckWarn, fmt.Sprintf("%d of %d words in capitals%s", caps, eligible, capsNote), "Write in sentence case and capitalise one key word only.")
	default:
		e.add("title.caps", 0, model.CheckFail, fmt.Sprintf("Title is in ALL CAPS (%d of %d words)%s", caps, eligible, capsNote), "Write the title in sentence case; ALL CAPS reads as shouting and lowers credibility.")
	}

	// --- punctuation
	run, maxRun, excl := 0, 0, 0
	var prev rune
	for _, r := range t {
		isP := r == '!' || r == '?' || r == '！' || r == '？'
		if r == '!' || r == '！' {
			excl++
		}
		if isP && (prev == '!' || prev == '?' || prev == '！' || prev == '？') {
			run++
		} else if isP {
			run = 1
		} else {
			run = 0
		}
		if run > maxRun {
			maxRun = run
		}
		prev = r
	}
	switch {
	case maxRun >= 3:
		e.add("title.punctuation", 0, model.CheckFail, fmt.Sprintf("Run of %d '!'/'?' in a row", maxRun), "Use a single ! or ? at most.")
	case maxRun == 2 || excl > 2:
		e.add("title.punctuation", 0.5, model.CheckWarn, fmt.Sprintf("%d exclamation marks, longest run %d", excl, maxRun), "Use a single ! or ? at most.")
	default:
		e.add("title.punctuation", 1, model.CheckPass, "No punctuation spam", "")
	}

	// --- emoji
	em := countEmoji(t)
	switch {
	case em <= 2:
		e.add("title.emoji", 1, model.CheckPass, fmt.Sprintf("%d emoji", em), "")
	case em == 3:
		e.add("title.emoji", 0.5, model.CheckWarn, fmt.Sprintf("%d emoji", em), "Keep at most 1-2 emoji in the title.")
	default:
		e.add("title.emoji", 0, model.CheckFail, fmt.Sprintf("%d emoji", em), "Remove most emoji; keep at most 1-2.")
	}

	// --- hook
	var hooks []string
	if pw := powerWords(a.title, t); len(pw) > 0 {
		hooks = append(hooks, "power word "+quoteList(pw, 2))
	}
	// A number is a hook ("7 tips", "3 λεπτά"), unless the title is mostly a
	// date or a year (e.g. "16 Ιουλίου 2024"), which promises nothing.
	if !dateLikeTitle(t) {
		for _, w := range a.title {
			if w.num {
				hooks = append(hooks, "number")
				break
			}
		}
	}
	if strings.ContainsAny(t, "()[]{}|【】") {
		hooks = append(hooks, "brackets")
	}
	if strings.ContainsAny(t, "?？;;") {
		hooks = append(hooks, "question")
	}
	if len(hooks) > 0 {
		e.add("title.hook", 1, model.CheckPass, "Hook: "+strings.Join(hooks, ", "), "")
	} else {
		fix := "Add a hook: a specific number, a bracket such as [Οδηγός] / [2026], or a curiosity phrase (π.χ. 'Η αλήθεια για...', 'Δοκίμασα...')."
		if !a.greek {
			fix = "Add a hook: a specific number, a bracket such as [Guide] / [2026], or a curiosity phrase ('I tried...', 'The truth about...')."
		}
		e.add("title.hook", 0.4, model.CheckWarn, "No number, bracket, question or curiosity word", fix)
	}

	// --- word count
	wc := len(a.title)
	lo := 4
	if short {
		lo = 2
	}
	switch {
	case wc >= lo && wc <= 12:
		e.add("title.word_count", 1, model.CheckPass, fmt.Sprintf("%d words", wc), "")
	case wc == lo-1 || (wc >= 13 && wc <= 15):
		e.add("title.word_count", 0.6, model.CheckWarn, fmt.Sprintf("%d words", wc), "Aim for 4-12 words.")
	default:
		e.add("title.word_count", 0.25, model.CheckFail, fmt.Sprintf("%d words", wc), "Aim for 4-12 words.")
	}

	// --- duplicates within the channel
	if p != nil && len(a.titleKeys) > 0 {
		bestJ, bestTitle, compared := 0.0, "", 0
		sameButNumber := false
		_, myNums := titleKeySet(t)
		p.others(v.ID, func(o *vinfo) {
			if len(o.titleKeys) == 0 {
				return
			}
			compared++
			j := jaccard(a.titleKeys, o.titleKeys)
			if j > bestJ {
				bestJ, bestTitle = j, o.title
				sameButNumber = j == 1 && o.titleNums != myNums
			}
		})
		switch {
		case compared == 0:
			e.info("title.duplicate", "No other titles to compare")
		case bestJ >= 0.8 && sameButNumber:
			e.add("title.duplicate", 0.5, model.CheckWarn, fmt.Sprintf("Same words as '%s' except the number", bestTitle), "Give each episode its own hook; keep the episode number at the end.")
		case bestJ >= 0.8:
			e.add("title.duplicate", 0.1, model.CheckFail, fmt.Sprintf("Near-duplicate of '%s' (%.0f%% same words)", bestTitle, bestJ*100), "Rewrite the title with a distinct angle for this video.")
		case bestJ >= 0.6:
			e.add("title.duplicate", 0.55, model.CheckWarn, fmt.Sprintf("Very similar to '%s' (%.0f%% same words)", bestTitle, bestJ*100), "Differentiate it from your other titles.")
		default:
			e.add("title.duplicate", 1, model.CheckPass, fmt.Sprintf("Unique among %d titles (max %.0f%% overlap)", compared, bestJ*100), "")
		}
	} else {
		e.info("title.duplicate", "No channel context to compare")
	}

	// --- hashtags in the title
	ht := len(hashtags(t))
	okMax := 1
	if short {
		okMax = 2
	}
	switch {
	case ht <= okMax:
		e.add("title.hashtags", 1, model.CheckPass, fmt.Sprintf("%d hashtags in the title", ht), "")
	case ht <= okMax+2:
		e.add("title.hashtags", 0.5, model.CheckWarn, fmt.Sprintf("%d hashtags in the title", ht), "Move the hashtags to the end of the description.")
	default:
		e.add("title.hashtags", 0, model.CheckFail, fmt.Sprintf("%d hashtags in the title", ht), "Move the hashtags to the end of the description.")
	}

	// --- Greek accents
	if GreekRatio(t) >= 0.3 {
		missing, eligibleWords := missingAccents(a.title)
		switch {
		case eligibleWords == 0:
			e.info("title.accents", "No lower-case multi-syllable Greek words to check")
		case len(missing) == 0:
			e.add("title.accents", 1, model.CheckPass, fmt.Sprintf("All %d Greek words accented", eligibleWords), "")
		case len(missing) == 1 && eligibleWords >= 5:
			e.add("title.accents", 0.6, model.CheckWarn, "Missing accent: "+quoteList(missing, 3), "Add the tonos to "+quoteList(missing, 3)+".")
		default:
			e.add("title.accents", 0.2, model.CheckFail, fmt.Sprintf("%d words without accents: %s", len(missing), quoteList(missing, 4)), "Add the missing τόνους to "+quoteList(missing, 4)+".")
		}
	}

	// --- Greek script on Greek channels
	if p != nil && p.greekChannel {
		switch {
		case GreekRatio(t) >= 0.3:
			e.add("title.script", 1, model.CheckPass, "Written in Greek script", "")
		case isGreeklishText(t):
			e.add("title.script", 0.3, model.CheckWarn, "Title is in Greeklish on a Greek channel", "Write the title in Greek script; add the Greeklish spelling as a tag.")
		default:
			e.info("title.script", "Title is not in Greek on a Greek channel (fine if the video targets an international audience)")
		}
	}
	return e.result("")
}

// stripHashtags removes #tags from a text.
func stripHashtags(s string) string {
	for _, h := range hashtags(s) {
		s = strings.Replace(s, h, " ", 1)
	}
	return s
}

// powerWords returns the curiosity / emotional words of a title.
func powerWords(ws []word, title string) []string {
	var out []string
	for _, w := range ws {
		if englishPower[w.fold] {
			out = append(out, w.orig)
			continue
		}
		if hasGreek(w.fold) {
			for _, st := range greekPowerStems {
				if strings.HasPrefix(w.fold, st) {
					out = append(out, w.orig)
					break
				}
			}
		}
	}
	ft := fold(title)
	for _, ph := range englishPowerPhrases {
		if strings.Contains(ft, ph) {
			out = append(out, ph)
		}
	}
	for _, ph := range greekPowerPhrases {
		if strings.Contains(ft, ph) {
			out = append(out, ph)
		}
	}
	return out
}

// countEmoji counts pictographic emoji (flags count once, modifiers and
// joiners are ignored).
func countEmoji(s string) int {
	n, ri := 0, 0
	var prev rune
	for _, r := range s {
		switch {
		case r >= 0x1F1E6 && r <= 0x1F1FF: // regional indicators: 2 per flag
			ri++
			if ri%2 == 1 {
				n++
			}
		case r >= 0x1F3FB && r <= 0x1F3FF, r == 0xFE0F, r == 0x200D:
		case prev == 0x200D:
		case r >= 0x1F300 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x1F000 && r <= 0x1F2FF,
			r >= 0x2B00 && r <= 0x2BFF, r >= 0x231A && r <= 0x23FF:
			n++
		}
		prev = r
	}
	return n
}

// hashtags returns the #tags of a text (letters/digits/_ after '#').
func hashtags(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '#' && rs[i] != '＃' {
			continue
		}
		if i > 0 && (unicode.IsLetter(rs[i-1]) || unicode.IsDigit(rs[i-1]) || rs[i-1] == '&' || rs[i-1] == '/') {
			continue
		}
		j := i + 1
		for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j]) || rs[j] == '_' || unicode.Is(unicode.Mn, rs[j])) {
			j++
		}
		if j > i+1 && !isNumeric(string(rs[i+1:j])) {
			out = append(out, string(rs[i:j]))
		}
		i = j - 1
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// missingAccents returns lower-case (or capitalised) Greek words with 2+
// syllables and no tonos. Words in ALL CAPS are skipped: Greek capitals are
// correctly written without accents.
func missingAccents(ws []word) (missing []string, eligible int) {
	for _, w := range ws {
		rs := []rune(w.orig)
		if len(rs) < 2 {
			continue
		}
		allGreek, upper, accented := true, 0, false
		for _, r := range rs {
			if !isGreek(r) || !unicode.IsLetter(r) {
				allGreek = false
				break
			}
			if unicode.IsUpper(r) {
				upper++
			}
			if isTonos(r) {
				accented = true
			}
		}
		if !allGreek || upper > 1 || (upper == 1 && !unicode.IsUpper(rs[0])) {
			continue // not Greek, ALL CAPS or mixed case
		}
		if accentExempt[w.fold] || greekSyllables(rs) < 2 {
			continue
		}
		eligible++
		if !accented {
			missing = append(missing, w.orig)
		}
	}
	return missing, eligible
}

// greekSyllables counts vowel groups; the digraphs αι ει οι ου υι αυ ευ ηυ
// count once unless the second vowel carries a dialytika.
func greekSyllables(rs []rune) int {
	n := 0
	prevVowel := rune(0)
	joined := false
	for _, r := range rs {
		lr := unicode.ToLower(r)
		base, _ := stripRune(lr)
		if !isGreekVowel(base) {
			prevVowel, joined = 0, false
			continue
		}
		diaer := lr == 'ϊ' || lr == 'ϋ' || lr == 'ΐ' || lr == 'ΰ'
		if prevVowel != 0 && !joined && !diaer && isDigraph(prevVowel, base) {
			joined = true
			prevVowel = base
			continue
		}
		n++
		prevVowel, joined = base, false
	}
	return n
}

func isDigraph(a, b rune) bool {
	switch {
	case b == 'ι' && (a == 'α' || a == 'ε' || a == 'ο' || a == 'υ'):
		return true
	case b == 'υ' && (a == 'ο' || a == 'α' || a == 'ε' || a == 'η'):
		return true
	}
	return false
}

var dateTitleRe = regexp.MustCompile(`(?i)^\s*(\d{1,2}[\s./-]+)?(\p{L}+[\s./-]+)?(19|20)\d{2}\s*$|^\s*\d{1,2}[./-]\d{1,2}([./-]\d{2,4})?\s*$`)

// dateLikeTitle reports titles that are only a date ("16 Ιουλίου 2024", "12/05/2023", "2024").
func dateLikeTitle(t string) bool { return dateTitleRe.MatchString(t) }
