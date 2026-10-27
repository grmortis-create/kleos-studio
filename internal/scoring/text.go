package scoring

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// Accents
// ---------------------------------------------------------------------------

var accentMap = func() map[rune]rune {
	m := map[rune]rune{
		'ά': 'α', 'έ': 'ε', 'ή': 'η', 'ί': 'ι', 'ό': 'ο', 'ύ': 'υ', 'ώ': 'ω',
		'ΐ': 'ι', 'ΰ': 'υ', 'ϊ': 'ι', 'ϋ': 'υ',
		'Ά': 'Α', 'Έ': 'Ε', 'Ή': 'Η', 'Ί': 'Ι', 'Ό': 'Ο', 'Ύ': 'Υ', 'Ώ': 'Ω',
		'Ϊ': 'Ι', 'Ϋ': 'Υ',
	}
	from := []rune("ÀÁÂÃÄÅàáâãäåÇçÈÉÊËèéêëÌÍÎÏìíîïÑñÒÓÔÕÖØòóôõöøÙÚÛÜùúûüÝýÿŠšŽžČčĆćĐđŁłŃńŚśŹźŻżĄąĘęĞğİıŞşŐőŰűĀāĒēĪīŌōŪūŘřŤťĎďŇňĽľĹĺŔŕ")
	to := []rune("AAAAAAaaaaaaCcEEEEeeeeIIIIiiiiNnOOOOOOooooooUUUUuuuuYyySsZzCcCcDdLlNnSsZzZzAaEeGgIiSsOoUuAaEeIiOoUuRrTtDdNnLlLlRr")
	for i, r := range from {
		if i < len(to) {
			m[r] = to[i]
		}
	}
	return m
}()

// greekExtendedBase maps polytonic Greek (U+1F00-U+1FFF) to its base letter.
func greekExtendedBase(r rune) (rune, bool) {
	type rg struct {
		lo, hi rune
		base   rune
	}
	ranges := [...]rg{
		{0x1F00, 0x1F07, 'α'}, {0x1F08, 0x1F0F, 'Α'}, {0x1F10, 0x1F15, 'ε'}, {0x1F18, 0x1F1D, 'Ε'},
		{0x1F20, 0x1F27, 'η'}, {0x1F28, 0x1F2F, 'Η'}, {0x1F30, 0x1F37, 'ι'}, {0x1F38, 0x1F3F, 'Ι'},
		{0x1F40, 0x1F45, 'ο'}, {0x1F48, 0x1F4D, 'Ο'}, {0x1F50, 0x1F57, 'υ'}, {0x1F59, 0x1F5F, 'Υ'},
		{0x1F60, 0x1F67, 'ω'}, {0x1F68, 0x1F6F, 'Ω'}, {0x1F70, 0x1F71, 'α'}, {0x1F72, 0x1F73, 'ε'},
		{0x1F74, 0x1F75, 'η'}, {0x1F76, 0x1F77, 'ι'}, {0x1F78, 0x1F79, 'ο'}, {0x1F7A, 0x1F7B, 'υ'},
		{0x1F7C, 0x1F7D, 'ω'}, {0x1F80, 0x1F87, 'α'}, {0x1F88, 0x1F8F, 'Α'}, {0x1F90, 0x1F97, 'η'},
		{0x1F98, 0x1F9F, 'Η'}, {0x1FA0, 0x1FA7, 'ω'}, {0x1FA8, 0x1FAF, 'Ω'}, {0x1FB0, 0x1FB7, 'α'},
		{0x1FB8, 0x1FBC, 'Α'}, {0x1FC2, 0x1FC7, 'η'}, {0x1FC8, 0x1FC9, 'Ε'}, {0x1FCA, 0x1FCC, 'Η'},
		{0x1FD0, 0x1FD7, 'ι'}, {0x1FD8, 0x1FDB, 'Ι'}, {0x1FE0, 0x1FE3, 'υ'}, {0x1FE4, 0x1FE5, 'ρ'},
		{0x1FE6, 0x1FE7, 'υ'}, {0x1FE8, 0x1FEB, 'Υ'}, {0x1FEC, 0x1FEC, 'Ρ'}, {0x1FF2, 0x1FF7, 'ω'},
		{0x1FF8, 0x1FF9, 'Ο'}, {0x1FFA, 0x1FFC, 'Ω'},
	}
	for _, x := range ranges {
		if r >= x.lo && r <= x.hi {
			return x.base, true
		}
	}
	return r, false
}

// accentTable is accentMap as a flat table for the Latin and Greek blocks
// (hot path: every token of every description).
var accentTable = func() (t [0x400]rune) {
	for i := range t {
		t[i] = rune(i)
	}
	for k, v := range accentMap {
		if k < 0x400 {
			t[k] = v
		}
	}
	return t
}()

func stripRune(r rune) (rune, bool) {
	if r < 0xC0 {
		return r, true
	}
	if r < 0x300 || (r >= 0x370 && r < 0x400) {
		return accentTable[r], true
	}
	if m, ok := accentMap[r]; ok {
		return m, true
	}
	if r >= 0x1F00 && r <= 0x1FFF {
		if b, ok := greekExtendedBase(r); ok {
			return b, true
		}
		return 0, false // spacing accents of the block
	}
	if r >= 0x0300 && r <= 0x036F { // combining diacritics
		return 0, false
	}
	return r, true
}

// StripAccents removes Greek tonos/dialytika and Latin diacritics.
func StripAccents(text string) string {
	clean := true
	for _, r := range text {
		if r >= 0xC0 {
			if s, ok := stripRune(r); !ok || s != r {
				clean = false
				break
			}
		}
	}
	if clean {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if s, ok := stripRune(r); ok {
			b.WriteRune(s)
		}
	}
	return b.String()
}

// fold is the comparison form of a word: no accents, lower case, final sigma
// as sigma.
func fold(s string) string {
	s = strings.ToLower(StripAccents(s))
	if strings.ContainsRune(s, 'ς') {
		s = strings.ReplaceAll(s, "ς", "σ")
	}
	return s
}

func isGreek(r rune) bool {
	return (r >= 0x0370 && r <= 0x03FF) || (r >= 0x1F00 && r <= 0x1FFF)
}

func isTonos(r rune) bool {
	switch r {
	case 'ά', 'έ', 'ή', 'ί', 'ό', 'ύ', 'ώ', 'ΐ', 'ΰ', 'Ά', 'Έ', 'Ή', 'Ί', 'Ό', 'Ύ', 'Ώ':
		return true
	}
	return r >= 0x1F00 && r <= 0x1FFF
}

// ---------------------------------------------------------------------------
// Script & language
// ---------------------------------------------------------------------------

// GreekRatio is the share (0-1) of letters in text that are Greek script.
func GreekRatio(text string) float64 {
	g, l := 0, 0
	for _, r := range text {
		if !unicode.IsLetter(r) {
			continue
		}
		l++
		if isGreek(r) {
			g++
		}
	}
	if l == 0 {
		return 0
	}
	return float64(g) / float64(l)
}

// DetectLanguage returns el | en | mixed | other for a set of texts.
// Greek script and Greeklish (Greek written in Latin letters) count as "el".
func DetectLanguage(texts ...string) string {
	greek, latin, letters := 0, 0, 0
	enHits, glHits, tokens := 0, 0, 0
	for _, t := range texts {
		for _, r := range t {
			if !unicode.IsLetter(r) {
				continue
			}
			letters++
			switch {
			case isGreek(r):
				greek++
			case r < 0x250:
				latin++
			}
		}
		forEachToken(t, func(tok string) {
			tokens++
			if englishStop[tok] {
				enHits++
			}
			if greeklishStop[tok] {
				glHits++
			}
		})
	}
	if letters == 0 {
		return "other"
	}
	g := float64(greek) / float64(letters)
	lt := float64(latin) / float64(letters)
	switch {
	case g >= 0.6:
		return "el"
	case g >= 0.15 && g+lt >= 0.8:
		return "mixed"
	case lt >= 0.6:
		if glHits >= 2 && glHits > enHits {
			if g > 0 {
				return "mixed"
			}
			return "el"
		}
		if enHits == 0 && tokens >= 12 {
			return "other"
		}
		return "en"
	}
	return "other"
}

// isGreeklishText reports Latin-script text that reads as Greek.
func isGreeklishText(s string) bool {
	if GreekRatio(s) > 0.1 {
		return false
	}
	en, gl := 0, 0
	forEachToken(s, func(tok string) {
		if englishStop[tok] {
			en++
		}
		if greeklishStop[tok] || greeklishMarkers[tok] {
			gl++
		}
	})
	return gl >= 1 && gl > en
}

// ---------------------------------------------------------------------------
// Greeklish
// ---------------------------------------------------------------------------

// translit schemes
const (
	schemePhonetic = iota // most common search form: η/ι/υ -> i, χ -> x
	schemeELOT            // ELOT 743-like: υ -> y, χ -> ch, ξ -> x
	schemeKeyboard        // orthographic: η -> h, ω -> w, υ -> y
)

var translitSingle = [3]map[rune]string{
	{
		'α': "a", 'β': "v", 'γ': "g", 'δ': "d", 'ε': "e", 'ζ': "z", 'η': "i", 'θ': "th", 'ι': "i", 'κ': "k",
		'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "ks", 'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s", 'ς': "s", 'τ': "t",
		'υ': "i", 'φ': "f", 'χ': "x", 'ψ': "ps", 'ω': "o",
	},
	{
		'α': "a", 'β': "v", 'γ': "g", 'δ': "d", 'ε': "e", 'ζ': "z", 'η': "i", 'θ': "th", 'ι': "i", 'κ': "k",
		'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "x", 'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s", 'ς': "s", 'τ': "t",
		'υ': "y", 'φ': "f", 'χ': "ch", 'ψ': "ps", 'ω': "o",
	},
	{
		'α': "a", 'β': "b", 'γ': "g", 'δ': "d", 'ε': "e", 'ζ': "z", 'η': "h", 'θ': "th", 'ι': "i", 'κ': "k",
		'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "ks", 'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s", 'ς': "s", 'τ': "t",
		'υ': "y", 'φ': "f", 'χ': "x", 'ψ': "ps", 'ω': "w",
	},
}

func isGreekVowel(r rune) bool {
	switch r {
	case 'α', 'ε', 'η', 'ι', 'ο', 'υ', 'ω':
		return true
	}
	return false
}

func voicedAfterAu(r rune) bool {
	switch r {
	case 'β', 'γ', 'δ', 'ζ', 'λ', 'μ', 'ν', 'ρ':
		return true
	}
	return isGreekVowel(r)
}

func transliterate(text string, scheme int) string {
	src := []rune(text)
	n := len(src)
	low := make([]rune, n)   // lower case, accents stripped
	diaer := make([]bool, n) // had dialytika (breaks digraphs)
	for i, r := range src {
		lr := unicode.ToLower(r)
		switch lr {
		case 'ϊ', 'ϋ', 'ΐ', 'ΰ':
			diaer[i] = true
		}
		if s, ok := stripRune(lr); ok {
			low[i] = s
		} else {
			low[i] = 0
		}
	}
	isLetterAt := func(i int) bool { return i >= 0 && i < n && unicode.IsLetter(src[i]) }
	upperAt := func(i int) bool { return i >= 0 && i < n && unicode.IsUpper(src[i]) }
	next := func(i int) rune {
		if i+1 < n {
			return low[i+1]
		}
		return 0
	}
	var b strings.Builder
	b.Grow(len(text) + 8)
	single := translitSingle[scheme]
	for i := 0; i < n; i++ {
		r := low[i]
		if r == 0 {
			continue
		}
		if !isGreek(src[i]) {
			b.WriteRune(src[i])
			continue
		}
		wordStart := !isLetterAt(i - 1)
		out := ""
		used := 1
		nx := next(i)
		secondDiaer := i+1 < n && diaer[i+1]
		switch {
		case r == 'ο' && nx == 'υ' && !secondDiaer:
			out, used = "ou", 2
		case (r == 'α' || r == 'ε' || r == 'ο') && nx == 'ι' && !secondDiaer:
			out, used = single[r]+"i", 2
		case (r == 'α' || r == 'ε' || r == 'η') && nx == 'υ' && !secondDiaer:
			base := single[r]
			if r == 'η' {
				base = "i"
			}
			if scheme == schemeKeyboard {
				if r == 'η' {
					base = "h"
				}
				out = base + "u"
			} else {
				after := rune(0)
				if i+2 < n {
					after = low[i+2]
				}
				if after != 0 && voicedAfterAu(after) {
					out = base + "v"
				} else {
					out = base + "f"
				}
			}
			used = 2
		case r == 'μ' && nx == 'π':
			if wordStart && scheme != schemeKeyboard {
				out = "b"
			} else {
				out = "mp"
			}
			used = 2
		case r == 'ν' && nx == 'τ':
			if wordStart && scheme != schemeKeyboard {
				out = "d"
			} else {
				out = "nt"
			}
			used = 2
		case r == 'γ' && nx == 'κ':
			if wordStart && scheme != schemeKeyboard {
				out = "g"
			} else {
				out = "gk"
			}
			used = 2
		case r == 'γ' && nx == 'γ':
			if scheme == schemeKeyboard {
				out = "gg"
			} else {
				out = "ng"
			}
			used = 2
		case r == 'γ' && (nx == 'χ' || nx == 'ξ') && scheme != schemeKeyboard:
			out = "n"
		default:
			s, ok := single[r]
			if !ok {
				b.WriteRune(src[i])
				continue
			}
			out = s
		}
		// case: all-caps word -> upper, capitalized letter -> title
		if upperAt(i) {
			if upperAt(i+used) || upperAt(i+1) || upperAt(i-1) {
				out = strings.ToUpper(out)
			} else {
				out = strings.ToUpper(out[:1]) + out[1:]
			}
		}
		b.WriteString(out)
		i += used - 1
	}
	return b.String()
}

// Greeklish transliterates Greek text to common Greeklish (Latin letters) the
// way Greeks type search queries: θ->th, χ->x, ψ->ps, ξ->ks, η/ι/υ->i, ω->o,
// ου->ou, αι->ai, ει->ei, οι->oi, μπ->b (word start) / mp, ντ->d / nt,
// γκ->g / gk, γγ->ng. Accents are dropped; non-Greek text is kept.
func Greeklish(text string) string {
	if !hasGreek(text) {
		return text
	}
	return transliterate(text, schemePhonetic)
}

// GreeklishVariants returns the 2-3 most popular Latin spellings of a Greek
// text: phonetic ("xronia"), ELOT-like ("chronia", υ->y) and keyboard /
// orthographic ("xronia" with η->h, ω->w). Duplicates are removed; text
// without Greek letters returns nil.
func GreeklishVariants(text string) []string {
	if !hasGreek(text) {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, sc := range []int{schemePhonetic, schemeELOT, schemeKeyboard} {
		v := strings.ToLower(transliterate(text, sc))
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func hasGreek(s string) bool {
	for _, r := range s {
		if isGreek(r) {
			return true
		}
	}
	return false
}

// matchKey is a script-independent comparison key: Greek is transliterated
// and Latin spellings are collapsed so "ψάρι", "psari" and "psarh" match.
func matchKey(tok string) string {
	if tok == "" {
		return ""
	}
	if hasGreek(tok) {
		tok = transliterate(tok, schemePhonetic)
	}
	return stem(latinKey(strings.ToLower(tok)))
}

// stem is a light suffix stripper on latin keys so inflections match
// (μουσακάς / μουσακά, συνταγή / συνταγές, recipe / recipes): a final "s"
// and up to two final vowels are removed while 4+ characters remain.
func stem(s string) string {
	if len(s) >= 5 && s[len(s)-1] == 's' {
		s = s[:len(s)-1]
	}
	for i := 0; i < 2 && len(s) > 4; i++ {
		switch s[len(s)-1] {
		case 'a', 'e', 'i', 'o', 'u':
			s = s[:len(s)-1]
			continue
		}
		break
	}
	return s
}

var latinKeyReplacer = strings.NewReplacer(
	"th", "8", "ch", "x", "ks", "x", "ou", "u", "ei", "i", "oi", "i", "ai", "e",
	"mp", "b", "nt", "d", "gk", "g", "gg", "g", "af", "av", "ef", "ev", "au", "av", "eu", "ev",
	"ll", "l", "ss", "s", "kk", "k", "pp", "p", "tt", "t", "mm", "m", "nn", "n", "rr", "r",
)

func latinKey(s string) string {
	s = latinKeyReplacer.Replace(s)
	if strings.ContainsAny(s, "yhw") {
		b := []byte(s)
		for i, c := range b {
			switch c {
			case 'y', 'h':
				b[i] = 'i'
			case 'w':
				b[i] = 'o'
			}
		}
		s = string(b)
	}
	return s
}

// ---------------------------------------------------------------------------
// Tokens
// ---------------------------------------------------------------------------

// forEachToken calls fn with every folded word of s (letters and digits).
func forEachToken(s string, fn func(tok string)) {
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			fn(fold(s[start:i]))
			start = -1
		}
	}
	if start >= 0 {
		fn(fold(s[start:]))
	}
}

// word is one token of a text.
type word struct {
	orig  string // as written
	fold  string // folded
	key   string // matchKey
	pos   int    // rune offset in the text
	stop  bool
	num   bool
	runes int
}

func (w word) content() bool { return !w.stop && !w.num && w.runes >= 2 }

func words(s string) []word {
	var out []word
	start, startRune, ri := -1, 0, 0
	flush := func(end int) {
		o := s[start:end]
		f := fold(o)
		w := word{orig: o, fold: f, pos: startRune, runes: utf8.RuneCountInString(o)}
		w.stop = isStop(f)
		w.num = isNumeric(f)
		w.key = matchKey(f)
		out = append(out, w)
	}
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) {
			if start < 0 {
				start, startRune = i, ri
			}
		} else if start >= 0 {
			flush(i)
			start = -1
		}
		ri++
	}
	if start >= 0 {
		flush(len(s))
	}
	return out
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func isStop(f string) bool {
	return greekStop[f] || englishStop[f] || greeklishStop[f] || noiseWords[f]
}

func setOf(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[fold(w)] = true
	}
	return m
}

// greekStop are common Greek function words (stored folded).
var greekStop = setOf(`
ο η το οι τα του της των τον την τους τις ενας ενα μια μιας ενος ενας
και κι να θα δεν δε μη μην με σε για απο που πως οτι αν ως σαν ειτε ουτε ουδε
στο στη στην στον στα στις στους στου στης στων
αυτο αυτος αυτη αυτα αυτοι αυτες αυτον αυτην αυτους αυτων
μου σου του μας σας τους τη
εγω εσυ εμεις εσεις εκεινος εκεινη εκεινο
ειναι ειμαι εισαι ειμαστε ειστε ηταν ηταν εχει εχω εχουμε εχετε εχουν ειχε
τι ποιος ποια ποιο ποιοι ποιες πού πότε που ποτε οπου οταν
αλλα ομως λοιπον επισης ακομα ακομη ηδη πια
πολυ πιο λιγο ολο ολα ολοι ολες ολους καθε καποιος καποια καποιο
εδω εκει τωρα μετα πριν παντα ετσι
χωρις κατα προς παρα μεσα εξω πανω κατω μεχρι διπλα
ναι οχι μα ή η
`)

// englishStop are common English function words.
var englishStop = setOf(`
a an the and or but if of to in on at by for with from as is are was were be been being am
it its this that these those there here i me my we our you your he she they them his her their
not no so do does did done can could will would shall should may might must
what which who whom whose when where why how all any both each few more most other some such
only own same than too very just into over under again further then once out up down off about
vs via per
`)

// greeklishStop are Greek function words typed in Latin letters.
var greeklishStop = setOf(`
kai ke na tha den min me se gia apo pou pos pws oti stin sto sta stis stous tou tis ton tin twn
ta oi einai eimai einai ine exei exo exw mou sou mas sas autos auto afto auti ena enas mia
alla omws omos poli poly pio ola oloi edw edo ekei twra tora meta prin xwris xoris
`)

// greeklishMarkers are frequent Greeklish content words that tell Greek apart
// from English in Latin script.
var greeklishMarkers = setOf(`
kalimera kalispera geia gia sou ti kaneis xronia polla agapi oikogeneia spiti fagito syntagi
syntages paidia filoi mageirema taxidi ellada athina thessaloniki kalokairi xeimonas
`)

// noiseWords are frequent words in YouTube metadata that are not topics.
var noiseWords = setOf(`
http https www com gr html php youtube youtu video videos βιντεο channel καναλι
subscribe sub like comment share follow instagram tiktok facebook twitter discord twitch
ep episode part επεισοδιο μερος new νεο νεα official
`)
