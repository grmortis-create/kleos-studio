package social

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"kleos/internal/scoring"
)

var (
	reHashtag = regexp.MustCompile(`#[\p{L}\p{N}_]+`)
	reMention = regexp.MustCompile(`@[\p{L}\p{N}_.]+`)
	reURL     = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+|\b[a-z0-9-]+\.(?:com|gr|net|org|io|me|ee|link|bio|tv|gg|co|eu|page|site)(?:/\S*)?`)
)

// Hashtags returns the hashtags of a text, lower case without "#", unique, in
// order of appearance.
func Hashtags(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range reHashtag.FindAllString(text, -1) {
		t := strings.ToLower(strings.TrimPrefix(m, "#"))
		if t == "" || seen[t] || isDigits(t) {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// plainText removes hashtags, mentions and links from a text.
func plainText(text string) string {
	text = reURL.ReplaceAllString(text, " ")
	text = reHashtag.ReplaceAllString(text, " ")
	text = reMention.ReplaceAllString(text, " ")
	return text
}

// fold is the comparison form: lower case, no accents, final sigma as sigma.
func fold(s string) string {
	s = strings.ToLower(scoring.StripAccents(s))
	return strings.ReplaceAll(s, "ς", "σ")
}

// tokens returns the folded words (letters / digits) of a text.
func tokens(s string) []string {
	return strings.FieldsFunc(fold(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// wordCount counts words with at least two letters.
func wordCount(s string) int {
	n := 0
	for _, w := range tokens(s) {
		if utf8.RuneCountInString(w) >= 2 && hasLetter(w) {
			n++
		}
	}
	return n
}

func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// forms returns the comparison forms of a text: folded words, and the folded
// Greeklish spellings (phonetic, ELOT, keyboard) when it has Greek letters.
func forms(s string) [][]string {
	out := [][]string{tokens(s)}
	for _, g := range scoring.GreeklishVariants(s) {
		out = append(out, tokens(g))
	}
	return out
}

// sameWord matches inflected forms: exact, or a shared prefix of all but the
// last two letters for words of 5+ letters (συνταγή / συνταγές, recipe / recipes).
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 5 || len(rb) < 5 {
		return false
	}
	n := max(4, min(len(ra), len(rb))-2)
	if len(ra) < n || len(rb) < n {
		return false
	}
	return string(ra[:n]) == string(rb[:n])
}

// containsPhrase reports whether the words of phrase appear consecutively in text.
func containsPhrase(text, phrase []string) bool {
	if len(phrase) == 0 || len(phrase) > len(text) {
		return false
	}
	for i := 0; i+len(phrase) <= len(text); i++ {
		ok := true
		for j := range phrase {
			if !sameWord(text[i+j], phrase[j]) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// MatchTopics returns the topics found in text (accent-, case-, inflection-
// and Greeklish-insensitive). Hashtag-like topics ("greekfood") also match the
// text with spaces removed.
func MatchTopics(text string, topics []string) []string {
	if strings.TrimSpace(text) == "" || len(topics) == 0 {
		return nil
	}
	tf := forms(text)
	glued := strings.Join(tf[0], "")
	var out []string
	for _, t := range topics {
		hit := false
		for _, pf := range forms(t) {
			for _, f := range tf {
				if containsPhrase(f, pf) {
					hit = true
				}
			}
			if !hit && len(pf) == 1 && utf8.RuneCountInString(pf[0]) >= 6 && strings.Contains(glued, pf[0]) {
				hit = true
			}
		}
		if hit {
			out = append(out, t)
		}
	}
	return out
}

// firstRunes returns the first n characters of a text.
func firstRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// firstLine is the first non-empty line of a text.
func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// genericTags are hashtags that describe no topic (Instagram: "#explore,
// #reels" style tags; TikTok: "#fyp" style tags).
var genericTags = toSet(
	"explore", "explorepage", "explorer", "exploremore", "reels", "reel", "reelsinstagram", "reelsvideo", "reelitfeelit", "instareels",
	"instagram", "insta", "instagood", "instadaily", "instalike", "viral", "viralreels", "viralvideo", "fyp", "foryou", "foryoupage",
	"fy", "fypシ", "fypage", "trending", "trend", "trendingreels", "follow", "followme", "followforfollowback", "like4like",
	"likeforlike", "likeforlikes", "follow4follow", "followforfollow", "f4f", "l4l", "photooftheday", "love", "tiktok", "tiktokviral",
	"xyzbca", "blowthisup", "capcut", "video", "videos", "new", "post", "share", "likes", "comment",
)

func toSet(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// IsGenericTag reports whether a hashtag (without "#") carries no topic.
func IsGenericTag(tag string) bool { return genericTags[fold(strings.TrimPrefix(tag, "#"))] }

// Calls to action, in folded form (lower case, no accents). Greek and English.
var (
	bioCTA = []string{
		"link", "watch", "subscribe", "new video", "new episode", "youtube", "click", "tap", "listen", "shop", "book", "join",
		"dm", "email", "e-mail", "contact", "download", "follow", "below", "collab", "booking", "inquiries", "business",
		"δεσ", "δειτε", "παρακολουθ", "εγγραφ", "συνδεσμ", "λινκ", "νεο βιντεο", "νεα βιντεο", "νεο επεισοδιο", "επικοινων",
		"στειλε", "στειλτε", "γραψου", "ακολουθ", "πατα", "πατηστε", "κατω", "αγορασ", "κρατησ", "συνεργασ", "μηνυμα",
	}
	bioCTASymbols = []string{"👇", "⬇", "↓", "👉", "➡", "🔗", "📩", "✉", "📧", "📲"}
	captionCTA    = []string{
		"send this", "send it", "send to", "share", "save", "comment", "reply", "tell me", "let me know", "tag a", "tag your",
		"which one", "what do you think", "drop a", "follow for", "link in bio", "write",
		"στειλ", "μοιρασ", "κοινοποιησ", "αποθηκευσ", "σωσε", "σωστε", "σχολι", "γραψτε", "γραψε", "πειτε", "πεσ μου", "κανε tag",
		"κανε ταγκ", "κανε τακ", "κάντε tag", "τι λετε", "ποιο απο", "ποια απο", "ακολουθ", "λινκ στο", "συνδεσμο στο",
	}
)

// hasCTA reports whether text contains one of the phrases (as words) or symbols.
func hasCTA(text string, phrases, symbols []string) (string, bool) {
	for _, s := range symbols {
		if strings.Contains(text, s) {
			return s, true
		}
	}
	tw := tokens(text)
	for _, p := range phrases {
		pw := tokens(p)
		if len(pw) == 0 {
			continue
		}
		// prefix match on the last word: "εγγραφ" matches "εγγραφείτε"
		for i := 0; i+len(pw) <= len(tw); i++ {
			ok := true
			for j := range pw {
				w := tw[i+j]
				if j == len(pw)-1 {
					if !strings.HasPrefix(w, pw[j]) {
						ok = false
					}
				} else if w != pw[j] {
					ok = false
				}
				if !ok {
					break
				}
			}
			if ok {
				return p, true
			}
		}
	}
	return "", false
}

// asksQuestion: a question to the audience ("?" or the Greek question mark ";").
func asksQuestion(text string) bool {
	if strings.ContainsAny(text, "?;;") {
		// a Latin ";" counts only after Greek text (Greek uses it as "?")
		if strings.Contains(text, "?") || strings.ContainsRune(text, ';') {
			return true
		}
		for _, part := range strings.Split(text, ";")[:strings.Count(text, ";")] {
			if scoring.GreekRatio(part) > 0.5 {
				return true
			}
		}
	}
	return false
}

// TopicsFromPosts returns the most used topical hashtags of the posts (used
// when the creator has no YouTube keywords yet).
func TopicsFromPosts(posts []Post, n int) []string {
	count := map[string]int{}
	for i := range posts {
		for _, t := range Hashtags(posts[i].Caption) {
			if !IsGenericTag(t) {
				count[t]++
			}
		}
	}
	var out []string
	for t, c := range count {
		if c >= 2 {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if count[out[i]] != count[out[j]] {
			return count[out[i]] > count[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// URLs returns the links written in a text (bio links written as text).
func URLs(text string) []string { return reURL.FindAllString(text, -1) }
