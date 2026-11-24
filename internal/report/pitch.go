package report

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/shorts"
)

// The channel analysis page: what a creator sees before they work with the
// agency. It uses only public data: the audit of the videos, the views, and the
// links of the channel. It has charts, the findings with their numbers, examples of
// the improvements, and the brands that fit. It opens in a browser, on a phone and
// as a PDF, and it needs no script.

// PitchData is the input of a channel analysis page.
type PitchData struct {
	Creator   *model.Creator
	Videos    []model.Video
	Facts     model.SponsorFacts
	Links     []insights.LinkProblem
	Examples  *PitchExamples // from the AI; nil = the rules alone
	Brands    []PitchBrand
	OwnDeals  []string
	Rated     []PitchRated // videos with the rating before and after our changes
	Shorts    []PitchShort // Shorts that we made for the channel
	ShortsURL string       // where the creator downloads all the Shorts (a Drive link, for example)
	Offer     string
	Agency    string
	Email     string
	Website   string
	Lang      string // el | en
	Now       time.Time
}

// PitchTitle is one title before and after.
type PitchTitle struct {
	Old string `json:"old"`
	New string `json:"new"`
	Why string `json:"why"`
}

// PitchExamples are the improvements that the AI wrote for this channel.
type PitchExamples struct {
	Patterns    []string     `json:"patterns"`
	Titles      []PitchTitle `json:"titles"`
	Video       string       `json:"video"` // the video of the description example
	Description string       `json:"description"`
	Tags        []string     `json:"tags"`
	About       string       `json:"about"`
	// Set by ViewForge, not by the AI:
	FromTranscript bool          `json:"-"` // the description and its chapters come from the captions
	Moments        []PitchMoment `json:"-"` // where viewers can leave the example video
	Length         time.Duration `json:"-"` // the length of the example video
}

// PitchMoment is a part of a video where viewers can leave, from its transcript.
type PitchMoment struct {
	From, To       time.Duration
	What, Why, Fix string
}

type pitchMomentView struct {
	N                     int
	Range, What, Why, Fix string
}

// PitchRated is one video with its rating before and after our changes. Both
// ratings come from the same engine that rates the videos in the studio.
type PitchRated struct {
	Old, New, Thumb string
	Before, After   float64
	Elements        []PitchRatedElement
}

// PitchRatedElement is the rating of one element (title, description, tags) before and after.
type PitchRatedElement struct {
	Key           string // title | description | tags
	Before, After float64
}

// PitchShort is a Short that we made. The poster and the preview are small files inside the page.
type PitchShort struct {
	Title    string
	Score    float64 // 1-10 rating of the Short
	Band     string  // viral | strong | average
	Seconds  float64
	Poster   template.URL // data: address of a small picture
	Media    int          // 1, 2 ...: the encrypted video next to the online page (0 = none)
	LocalSrc string       // the address of the video in the studio, for the copy that opens in the studio
	Trailer  bool
}

// PitchBrand is a brand that fits the channel.
type PitchBrand struct {
	Name     string
	Category string
	Proof    string
}

type pitchFinding struct {
	Title, Text string
	High        bool
}

type pitchVideo struct {
	Title, Thumb, Views, Date string
	Width                     float64
}

type pitchStat struct{ Label, Value, Hint string }

type pitchRatedView struct {
	Old, New, Thumb string
	RingBefore      template.HTML
	RingAfter       template.HTML
	Delta, DeltaCol string
	Elements        []pitchRatedElView
}

type pitchRatedElView struct {
	Label, Before, After, BColor, AColor string
}

type pitchShortView struct {
	Title, Seconds, BandLabel, Color string
	Ring                             template.HTML
	Poster                           template.URL
	Media                            int
	LocalSrc                         string
	Trailer, Rated                   bool
}

type pitchView struct {
	Lang, Kicker, Date            string
	C                             *model.Creator
	Meta                          string
	Ring                          template.HTML
	BandText, BandColor           string
	Stats                         []pitchStat
	Chart, ChartPhone             template.HTML
	ChartNote                     string
	Elements                      []elementRow
	Findings                      []pitchFinding
	Patterns                      []string
	Top, Weak                     []pitchVideo
	Rated                         []pitchRatedView
	RatedBefore, RatedAfter       template.HTML
	RatedIntro                    string
	Shorts                        []pitchShortView
	ShortsURL                     string
	Timeline                      template.HTML
	Moments                       []pitchMomentView
	Ex                            *PitchExamples
	LinkFixes                     []string
	Rules                         []string
	OldVideos                     string
	Brands                        []PitchBrand
	OwnDeals                      string
	Offer, Agency, Email, Website string
	T                             map[string]string
}

var pitchText = map[string]map[string]string{
	"el": {
		"kicker": "Ανάλυση καναλιού", "numbers": "Τα νούμερά σου", "chart": "Προβολές των τελευταίων βίντεο", "score": "Η βαθμολογία του καναλιού",
		"scale": "Βαθμός 1-10: 8+ πολύ καλό · 6-7,9 καλό · 4-5,9 θέλει δουλειά · κάτω από 4 κρίσιμο.", "found": "Τι βρήκαμε", "works": "Τι δουλεύει καλύτερα",
		"top": "Τα βίντεο με τις περισσότερες προβολές", "weak": "Τα πιο αδύναμα του τελευταίου χρόνου", "improve": "Οι βελτιώσεις που προτείνουμε",
		"titles": "Τίτλοι: πριν και μετά", "before": "Τώρα", "after": "Πρόταση", "desc": "Παράδειγμα περιγραφής", "tags": "Tags",
		"links": "Τα σωστά links του καναλιού", "linksHow": "Τα αλλάζεις στο YouTube Studio → Προσαρμογή → Προφίλ → Σύνδεσμοι. Το YouTube δείχνει μετά το σωστό εικονίδιο σε κάθε κουμπί.",
		"about": "Πρόταση για την περιγραφή του καναλιού", "rules": "Και σε κάθε νέο βίντεο", "old": "Παλιά βίντεο",
		"brands": "Brands που ταιριάζουν στο κανάλι σου", "brandsNote": "Brands που δουλεύουν ήδη με Έλληνες δημιουργούς. Δεν είναι υπόσχεση χορηγίας.",
		"own": "Ήδη στα βίντεό σου", "more": "Μόλις συνδέσεις το κανάλι, βλέπουμε επίσης",
		"ctr": "Το CTR κάθε βίντεο", "ret": "Ακριβώς πού φεύγουν οι θεατές", "gender": "Φύλο του κοινού", "age": "Ηλικία του κοινού", "country": "Χώρα του κοινού",
		"leave": "Πού μπορεί να χάνει θεατές το βίντεο", "leaveNote": "Βασίζεται στο κείμενο του βίντεο, από τους υπότιτλούς του. Τα ακριβή σημεία που φεύγουν οι θεατές φαίνονται μόλις συνδέσεις το κανάλι.",
		"fixIt": "Τι να αλλάξεις", "fromCaptions": "Τα κεφάλαια έχουν τους πραγματικούς χρόνους του βίντεο, από τους υπότιτλούς του.",
		"monthly": "Τι αναλαμβάνουμε κάθε μήνα", "offer": "Η πρόταση", "footer": "Η ανάλυση βασίζεται σε δημόσια στοιχεία του YouTube στις",
		"by": "Από", "noPromise": "Δεν σου υποσχόμαστε νούμερα. Σου δείχνουμε κάθε μήνα τι αλλάξαμε και τι έφερε.",
		"s1": "Τίτλοι, περιγραφές και tags για κάθε νέο βίντεο", "s2": "Thumbnails με σταθερό στυλ, από αυτά που φέρνουν τα περισσότερα κλικ",
		"s3": "Έλεγχος του CTR: αν ένα βίντεο παίρνει λίγα κλικ, αλλάζουμε τίτλο ή thumbnail", "s4": "Διορθώσεις σε παλιά βίντεο, για να ξαναπάρουν προβολές",
		"s5": "Πού φεύγουν οι θεατές και τι να αλλάξεις στο επόμενο βίντεο", "s6": "Μηνιαία αναφορά με το πριν και το μετά, και ιδιωτικό link στο κινητό σου",
		"ba": "Πριν και μετά: η βαθμολογία των βίντεό σου", "baNote": "Η βαθμολογία 1-10 βγαίνει από το ίδιο σύστημα που ελέγχει τα βίντεο στο ViewForge: τίτλος, περιγραφή, tags και links. Το «μετά» είναι η πρότασή μας για το βίντεο.",
		"baNow": "Τώρα", "baNew": "Με τις αλλαγές μας",
		"shorts": "Τα Shorts που φτιάξαμε από τα βίντεό σου", "shortsIntro": "Έτοιμα να ανεβούν στο κανάλι σου ή σε Instagram και TikTok. Κάθε Short έχει υπότιτλους και βαθμολογία πιθανότητας να πάει καλά.",
		"shortsNote": "Η βαθμολογία 1-10 μετράει το Short: τα πρώτα δευτερόλεπτα, τον ρυθμό, τους υπότιτλους και το μήκος. Δεν είναι υπόσχεση προβολών.",
		"shortsDl":   "Κατέβασε όλα τα Shorts", "trailer": "Trailer", "viral": "Viral", "strong": "Δυνατό", "good": "Καλό", "average": "Μέτριο", "secs": "δλ",
	},
	"en": {
		"kicker": "Channel analysis", "numbers": "Your numbers", "chart": "Views of the latest videos", "score": "The score of the channel",
		"scale": "Score 1-10: 8+ very good · 6-7.9 good · 4-5.9 needs work · below 4 critical.", "found": "What we found", "works": "What works best",
		"top": "The videos with the most views", "weak": "The weakest of the last year", "improve": "The improvements that we propose",
		"titles": "Titles: before and after", "before": "Now", "after": "Proposal", "desc": "Example of a description", "tags": "Tags",
		"links": "The correct links of the channel", "linksHow": "Change them in YouTube Studio → Customization → Profile → Links. YouTube then shows the right icon on each button.",
		"about": "A proposal for the channel description", "rules": "And in every new video", "old": "Old videos",
		"brands": "Brands that fit your channel", "brandsNote": "Brands that already work with creators. This is not a promise of a sponsorship.",
		"own": "Already in your videos", "more": "When you connect the channel, we also see",
		"ctr": "The CTR of each video", "ret": "Exactly where viewers leave", "gender": "Gender of the audience", "age": "Age of the audience", "country": "Country of the audience",
		"leave": "Where the video can lose viewers", "leaveNote": "This comes from the words of the video, from its captions. The exact points where viewers leave show after you connect the channel.",
		"fixIt": "What to change", "fromCaptions": "The chapters have the real times of the video, from its captions.",
		"monthly": "What we do each month", "offer": "The offer", "footer": "This analysis uses public YouTube data of",
		"by": "By", "noPromise": "We do not promise numbers. Each month we show you what we changed and what it brought.",
		"s1": "Titles, descriptions and tags for each new video", "s2": "Thumbnails in one style, from the ones that get the most clicks",
		"s3": "CTR checks: if a video gets few clicks, we change the title or the thumbnail", "s4": "Fixes to old videos, so that they get views again",
		"s5": "Where viewers leave, and what to change in the next video", "s6": "A monthly report with before and after, and a private link on your phone",
		"ba": "Before and after: the rating of your videos", "baNote": "The 1-10 rating comes from the same engine that checks the videos in ViewForge: title, description, tags and links. The after is our proposal for the video.",
		"baNow": "Now", "baNew": "With our changes",
		"shorts": "The Shorts that we made from your videos", "shortsIntro": "Ready to post on your channel, Instagram and TikTok. Each Short has captions and a rating of how well it can do.",
		"shortsNote": "The 1-10 rating measures the Short: the first seconds, the pace, the captions and the length. It is not a promise of views.",
		"shortsDl":   "Download all the Shorts", "trailer": "Trailer", "viral": "Viral", "strong": "Strong", "good": "Good", "average": "Average", "secs": "s",
	},
}

var monthsEL = []string{"Ιαν", "Φεβ", "Μαρ", "Απρ", "Μαΐ", "Ιουν", "Ιουλ", "Αυγ", "Σεπ", "Οκτ", "Νοε", "Δεκ"}

// thousands writes 63800 as 63.800 in Greek and 63,800 in English.
func thousands(n int64, lang string) string {
	s := strconv.FormatInt(int64(math.Abs(float64(n))), 10)
	sep := ","
	if lang == "el" {
		sep = "."
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	if n < 0 {
		return "-" + b.String()
	}
	return b.String()
}

// short writes 10116395 as 10,1M in Greek and 10.1M in English.
func short(n int64, lang string) string {
	s := compact(n)
	if lang == "el" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func day(t time.Time, lang string) string {
	if lang == "el" {
		return fmt.Sprintf("%d %s", t.Day(), monthsEL[t.Month()-1])
	}
	return t.Format("2 Jan")
}

func longDate(t time.Time, lang string) string {
	if lang == "el" {
		return fmt.Sprintf("%d %s %d", t.Day(), monthsEL[t.Month()-1], t.Year())
	}
	return t.Format("2 Jan 2006")
}

// dec writes a score with one decimal: 5,9 in Greek and 5.9 in English.
func dec(x float64, lang string) string {
	s := fmt.Sprintf("%.1f", x)
	if lang == "el" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// pitchRing is the score ring of the page, with the decimal of its language.
func pitchRing(score float64, color, lang string) template.HTML {
	r := 54.0
	c := 2 * math.Pi * r
	frac := math.Max(0, math.Min(1, (score-1)/9))
	return template.HTML(fmt.Sprintf(`<svg width="140" height="140" viewBox="0 0 140 140" role="img" aria-label="%s / 10">
<circle cx="70" cy="70" r="%.0f" fill="none" stroke="#ececea" stroke-width="12"/>
<circle cx="70" cy="70" r="%.0f" fill="none" stroke="%s" stroke-width="12" stroke-linecap="round" stroke-dasharray="%.2f %.2f" transform="rotate(-90 70 70)"/>
<text x="70" y="78" text-anchor="middle" font-size="34" font-weight="700" fill="#0b0b0b">%s</text></svg>`, dec(score, lang), r, r, color, c*frac, c, dec(score, lang)))
}

// smallRing is a small score ring for the cards.
// pageShortBand is the label of a Short on the page, from its score (a saved
// rating can have an older label): below 6 it is "average".
func pageShortBand(score float64) string {
	switch b := shorts.Band(score); b {
	case "viral", "strong", "good":
		return b
	}
	return "average"
}

func smallRing(score float64, color, lang string, size int) template.HTML {
	r := 22.0
	c := 2 * math.Pi * r
	frac := math.Max(0, math.Min(1, (score-1)/9))
	return template.HTML(fmt.Sprintf(`<svg width="%d" height="%d" viewBox="0 0 56 56" role="img" aria-label="%s / 10">
<circle cx="28" cy="28" r="%.0f" fill="none" stroke="#ececea" stroke-width="6"/>
<circle cx="28" cy="28" r="%.0f" fill="none" stroke="%s" stroke-width="6" stroke-linecap="round" stroke-dasharray="%.2f %.2f" transform="rotate(-90 28 28)"/>
<text x="28" y="33" text-anchor="middle" font-size="16" font-weight="700" fill="#0b0b0b">%s</text></svg>`, size, size, dec(score, lang), r, r, color, c*frac, c, dec(score, lang)))
}

// clockText writes a time as 1:34, or 1:02:03 for a long video.
func clockText(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// timeline draws the video as a bar, with the moments where viewers can leave.
func timeline(moments []PitchMoment, length time.Duration) template.HTML {
	if length <= 0 || len(moments) == 0 {
		return ""
	}
	const w, left, right = 720.0, 14.0, 14.0
	span := w - left - right
	x := func(d time.Duration) float64 { return left + span*math.Min(1, float64(d)/float64(length)) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f 74" width="100%%" role="img" aria-label="timeline">`, w)
	fmt.Fprintf(&b, `<rect x="%.0f" y="30" width="%.0f" height="14" rx="7" fill="#eeebf5"/>`, left, span)
	for i, m := range moments {
		x1, x2 := x(m.From), x(m.To)
		width := math.Max(6, x2-x1)
		fmt.Fprintf(&b, `<rect x="%.1f" y="30" width="%.1f" height="14" rx="5" fill="#ff5c8a"/>`, x1, width)
		cx := x1 + width/2
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="15" r="10" fill="#ff5c8a"/><text x="%.1f" y="19.5" text-anchor="middle" font-size="12" font-weight="700" fill="#fff">%d</text>`, cx, cx, i+1)
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="64" font-size="12" fill="#8a8794">0:00</text><text x="%.0f" y="64" text-anchor="end" font-size="12" fill="#8a8794">%s</text></svg>`, left, w-right, clockText(length))
	return template.HTML(b.String())
}

// isLong is a public long video: not a Short and not a live stream.
func isLong(v model.Video) bool {
	return !v.IsShort && !v.IsLive && (v.Privacy == "" || v.Privacy == "public") && !v.PublishedAt.IsZero()
}

// mostlyCaps reports a title that is written in capitals.
func mostlyCaps(s string) bool {
	letters, upper := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				upper++
			}
		}
	}
	return letters >= 4 && float64(upper) > 0.6*float64(letters)
}

var (
	chapterRe = regexp.MustCompile(`(?m)(^|\s)0?0:00(\s|$)`)
	urlWordRe = regexp.MustCompile(`https?://\S+`)
	numberRe  = regexp.MustCompile(`\d+`)
)

func words(s string) int {
	return len(strings.Fields(urlWordRe.ReplaceAllString(s, " ")))
}

// average is the mean views of the videos.
func average(vids []model.Video) int64 {
	if len(vids) == 0 {
		return 0
	}
	var sum int64
	for _, v := range vids {
		sum += v.Views
	}
	return sum / int64(len(vids))
}

// barChart draws the views of the latest videos, the oldest first, with a line at
// the average. w is the width of the drawing: a phone gets a narrow one.
func barChart(vids []model.Video, lang string, w float64, avg int64) template.HTML {
	if len(vids) < 2 {
		return ""
	}
	const h, top, bottom, left = 260.0, 26.0, 34.0, 8.0
	var max int64
	for _, v := range vids {
		if v.Views > max {
			max = v.Views
		}
	}
	if avg > max {
		max = avg
	}
	if max == 0 {
		return ""
	}
	slot := (w - 2*left) / float64(len(vids))
	bar := math.Min(slot*0.62, 44)
	plot := h - top - bottom
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %.0f %.0f" width="100%%" role="img" aria-label="%s">`, w, h, template.HTMLEscapeString(pitchText[lang]["chart"]))
	for i, v := range vids {
		x := left + slot*float64(i) + (slot-bar)/2
		bh := math.Max(2, plot*float64(v.Views)/float64(max))
		y := top + plot - bh
		color := "#7c5cff"
		if v.Views < avg {
			color = "#c4b8ff"
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="5" fill="%s"><title>%s · %s</title></rect>`, x, y, bar, bh, color,
			template.HTMLEscapeString(v.Title), thousands(v.Views, lang))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="12" font-weight="600" fill="#2b2a33">%s</text>`, x+bar/2, y-6, short(v.Views, lang))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="11" fill="#8a8794">%s</text>`, x+bar/2, h-12, template.HTMLEscapeString(day(v.PublishedAt, lang)))
	}
	ay := top + plot - plot*float64(avg)/float64(max)
	fmt.Fprintf(&b, `<line x1="%.0f" x2="%.0f" y1="%.1f" y2="%.1f" stroke="#ff5c8a" stroke-width="2" stroke-dasharray="6 5"/>`, left, w-left, ay, ay)
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

func issue(sc model.ChannelScores, id string) (model.IssueAgg, bool) {
	for _, is := range sc.TopIssues {
		if is.CheckID == id {
			return is, true
		}
	}
	return model.IssueAgg{}, false
}

func channelCheck(sc model.ChannelScores, id string) (model.Check, bool) {
	for _, c := range sc.ChannelElement.Checks {
		if c.ID == id {
			return c, true
		}
	}
	return model.Check{}, false
}

var platformName = map[string]string{
	model.PlatInstagram: "Instagram", model.PlatTikTok: "TikTok", model.PlatFacebook: "Facebook", model.PlatX: "X", model.PlatThreads: "Threads",
	model.PlatYouTube: "YouTube", model.PlatTwitch: "Twitch", model.PlatDiscord: "Discord", model.PlatSpotify: "Spotify", model.PlatLinktree: "Linktree",
}

func nameOf(platform string) string {
	if n := platformName[platform]; n != "" {
		return n
	}
	return platform
}

// pitchFindings are the problems of the channel, each with its number.
func pitchFindings(d PitchData, long []model.Video) []pitchFinding {
	el := d.Lang == "el"
	tx := func(g, e string) string {
		if el {
			return g
		}
		return e
	}
	sc := d.Creator.Scores
	var out []pitchFinding
	if n := len(long); n > 0 {
		total := 0
		for _, v := range long {
			total += words(v.Description)
		}
		if avg := total / n; avg < 120 {
			out = append(out, pitchFinding{High: true,
				Title: tx("Πολύ μικρές περιγραφές", "Very short descriptions"),
				Text: tx(fmt.Sprintf("Οι περιγραφές σου έχουν κατά μέσο όρο περίπου %d λέξεις. Το YouTube δεν καταλαβαίνει έτσι τι δείχνει το βίντεο και δεν το προτείνει σε όσους ψάχνουν κάτι παρόμοιο. Προτείνουμε 150 έως 250 λέξεις.", avg),
					fmt.Sprintf("Your descriptions have about %d words on average. YouTube cannot see what a video shows, and does not suggest it to people who search for something like it. We propose 150 to 250 words.", avg))})
		}
		withChapters, longer := 0, 0
		for _, v := range long {
			if v.DurationSec >= 240 {
				longer++
				if chapterRe.MatchString(v.Description) {
					withChapters++
				}
			}
		}
		if longer >= 3 && withChapters*2 < longer {
			text := tx(fmt.Sprintf("Μόνο %d από τα %d βίντεο έχουν κεφάλαια (00:00). Τα κεφάλαια βοηθούν στην αναζήτηση και κρατούν τους θεατές περισσότερο.", withChapters, longer),
				fmt.Sprintf("Only %d of %d videos have chapters (00:00). Chapters help in search and keep viewers longer.", withChapters, longer))
			if withChapters == 0 {
				text = tx("Κανένα βίντεο δεν έχει κεφάλαια (00:00). Τα κεφάλαια βοηθούν στην αναζήτηση και κρατούν τους θεατές περισσότερο.",
					"No video has chapters (00:00). Chapters help in search and keep viewers longer.")
			}
			out = append(out, pitchFinding{Title: tx("Χωρίς κεφάλαια", "No chapters"), Text: text})
		}
	}
	if is, ok := issue(sc, "links.plain_handles"); ok && is.Total > 0 && is.Count*2 >= is.Total {
		out = append(out, pitchFinding{High: true, Title: tx("Τα social σου δεν είναι clickable", "Your socials cannot be clicked"),
			Text: tx(fmt.Sprintf("Σε %d από τα %d βίντεο τα social σου είναι γραμμένα χωρίς link, οπότε ο θεατής δεν μπορεί να τα πατήσει.", is.Count, is.Total),
				fmt.Sprintf("In %d of %d videos your socials have no link, so a viewer cannot tap them.", is.Count, is.Total))})
	} else if is, ok := issue(sc, "links.socials_present"); ok && is.Total > 0 && is.Count*2 >= is.Total {
		out = append(out, pitchFinding{High: true, Title: tx("Λείπουν τα social σου", "Your socials are missing"),
			Text: tx(fmt.Sprintf("Σε %d από τα %d βίντεο δεν υπάρχουν όλα τα social σου στην περιγραφή.", is.Count, is.Total),
				fmt.Sprintf("%d of %d videos do not have all your socials in the description.", is.Count, is.Total))})
	}
	for _, p := range d.Links {
		label := p.Label
		if label == "" {
			label = nameOf(p.Target)
		}
		switch p.Kind {
		case insights.LinkWrapper:
			out = append(out, pitchFinding{High: true, Title: tx(fmt.Sprintf("Το κουμπί «%s» του καναλιού δεν δουλεύει σωστά", label), fmt.Sprintf("The %q button of the channel does not work correctly", label)),
				Text: tx(fmt.Sprintf("Δείχνει το εικονίδιο του %s, γιατί το link είναι αντιγραμμένο μέσα από το %s. Ένα τέτοιο link μπορεί επίσης να λήξει και να μην ανοίγει.", nameOf(p.ShowsIcon), nameOf(p.ShowsIcon)),
					fmt.Sprintf("It shows the %s icon, because the link was copied inside %s. A link like this can also expire.", nameOf(p.ShowsIcon), nameOf(p.ShowsIcon)))})
		case insights.LinkProfileCard:
			out = append(out, pitchFinding{High: true, Title: tx(fmt.Sprintf("Το κουμπί «%s» ανοίγει σελίδα που δεν λειτουργεί", label), fmt.Sprintf("The %q button opens a page that does not work", label)),
				Text: tx("Δείχνει στην «κάρτα προφίλ» (/profilecard/) του Instagram, που ανοίγει μόνο μέσα από την εφαρμογή. Στον browser ο επισκέπτης βλέπει μια κενή σελίδα.",
					"It points to the Instagram profile card (/profilecard/), which opens only in the app. In a browser the visitor sees an empty page.")})
		case insights.LinkTracking:
			out = append(out, pitchFinding{Title: tx(fmt.Sprintf("Το κουμπί «%s» έχει κωδικούς παρακολούθησης", label), fmt.Sprintf("The %q button has tracking codes", label)),
				Text: tx("Δουλεύει, αλλά το καθαρό link είναι πιο σίγουρο και πιο όμορφο.", "It works, but a clean link is safer.")})
		}
	}
	if c, ok := channelCheck(sc, "channel.email"); ok && c.Status != "pass" {
		out = append(out, pitchFinding{High: true, Title: tx("Δεν υπάρχει e-mail για συνεργασίες", "No business e-mail"),
			Text: tx("Ένα brand που θέλει να σε βρει δεν έχει πού να σου γράψει. Το e-mail μπαίνει στην ενότητα «Σχετικά» του καναλιού.",
				"A brand that wants to find you has nowhere to write. The e-mail goes in the About section of the channel.")})
	}
	if n := len(long); n > 0 {
		caps := 0
		for _, v := range long {
			if mostlyCaps(v.Title) {
				caps++
			}
		}
		if caps*10 >= n*4 {
			text := tx(fmt.Sprintf("%d από τους %d τίτλους είναι μόνο με κεφαλαία. Ένας τέτοιος τίτλος διαβάζεται πιο δύσκολα στο κινητό.", caps, n),
				fmt.Sprintf("%d of %d titles are all in capitals. Such a title is harder to read on a phone.", caps, n))
			if is, ok := issue(sc, "title.keyword_front"); ok && is.Total > 0 && is.Count*2 >= is.Total {
				text += tx(" Επίσης η κύρια φράση της αναζήτησης δεν είναι στην αρχή του τίτλου.", " Also, the main search phrase is not at the start of the title.")
			}
			out = append(out, pitchFinding{Title: tx("Τίτλοι με κεφαλαία", "Titles in capitals"), Text: text})
		}
	}
	noTags := 0
	for _, v := range long {
		if v.TagsKnown && len(v.Tags) == 0 {
			noTags++
		}
	}
	if is, ok := issue(sc, "tags.first"); ok && is.Total > 0 && is.Count*2 >= is.Total {
		text := tx("Το πρώτο tag δεν είναι η κύρια φράση του βίντεο, που είναι το πιο σημαντικό tag.", "The first tag is not the main phrase of the video, which is the most important tag.")
		if noTags > 0 {
			text += tx(fmt.Sprintf(" Επίσης %d βίντεο δεν έχουν καθόλου tags.", noTags), fmt.Sprintf(" Also, %d videos have no tags.", noTags))
		}
		out = append(out, pitchFinding{Title: "Tags", Text: text})
	} else if noTags >= 3 {
		out = append(out, pitchFinding{Title: "Tags", Text: tx(fmt.Sprintf("%d βίντεο δεν έχουν καθόλου tags.", noTags), fmt.Sprintf("%d videos have no tags.", noTags))})
	}
	if c, ok := channelCheck(sc, "channel.about_length"); ok && c.Status != "pass" {
		n := numberRe.FindString(c.Detail)
		text := tx("Η περιγραφή του καναλιού είναι πολύ μικρή.", "The channel description is very short.")
		if n != "" {
			text = tx(fmt.Sprintf("Η περιγραφή του καναλιού έχει μόνο %s λέξεις.", n), fmt.Sprintf("The channel description has only %s words.", n))
		}
		text += tx(" Δεν λέει τι είναι το κανάλι, τι ανεβάζεις, πότε, και πώς σε βρίσκει κάποιος για συνεργασία.", " It does not say what the channel is, what you upload, when, and how to contact you.")
		out = append(out, pitchFinding{Title: tx("Περιγραφή καναλιού", "Channel description"), Text: text})
	}
	if c, ok := channelCheck(sc, "channel.thumb_text_style"); ok && c.Status != "pass" {
		text := tx("Το μέγεθος και η θέση του κειμένου αλλάζουν από βίντεο σε βίντεο. Με σταθερό στυλ, ο θεατής σε αναγνωρίζει αμέσως.",
			"The size and the place of the text change from video to video. With one style, viewers know you at once.")
		if sc.Thumbnail >= 8 {
			text = tx("Τα thumbnails σου είναι πολύ καλά. ", "Your thumbnails are very good. ") + text
		}
		out = append(out, pitchFinding{Title: "Thumbnails", Text: text})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].High && !out[j].High })
	return out
}

// RenderPitch builds the channel analysis page.
func RenderPitch(d PitchData) ([]byte, error) {
	lang := d.Lang
	if lang != "en" {
		lang = "el"
	}
	d.Lang = lang
	T := pitchText[lang]
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	c := d.Creator
	sc := c.Scores
	v := pitchView{Lang: lang, T: T, C: c, Kicker: T["kicker"], Date: longDate(now, lang), Ex: d.Examples, Brands: d.Brands,
		Offer: strings.TrimSpace(d.Offer), Agency: d.Agency, Email: d.Email, Website: d.Website}
	if lang == "el" {
		v.Meta = fmt.Sprintf("%s συνδρομητές · %s προβολές · %d βίντεο", thousands(c.Subscribers, lang), short(c.TotalViews, lang), c.VideoCount)
	} else {
		v.Meta = fmt.Sprintf("%s subscribers · %s views · %d videos", thousands(c.Subscribers, lang), short(c.TotalViews, lang), c.VideoCount)
	}
	if sc.Overall > 0 {
		b := band(sc.Overall)
		v.BandColor = bandColor[b]
		v.BandText = labels[lang][b]
		v.Ring = pitchRing(sc.Overall, v.BandColor, lang)
		for _, e := range []struct {
			k string
			s float64
		}{{model.ElThumbnail, sc.Thumbnail}, {model.ElTitle, sc.Title}, {model.ElTags, sc.Tags}, {model.ElChannel, sc.Channel}, {model.ElDescription, sc.Description}, {model.ElLinks, sc.Links}} {
			if e.s <= 0 {
				continue
			}
			eb := band(e.s)
			v.Elements = append(v.Elements, elementRow{Key: e.k, Label: labels[lang][e.k+"_el"], Score: e.s, Band: eb, BandLabel: labels[lang][eb], Color: bandColor[eb], Width: e.s * 10})
		}
		sort.SliceStable(v.Elements, func(i, j int) bool { return v.Elements[i].Score > v.Elements[j].Score })
	}

	var long []model.Video
	for _, vd := range d.Videos {
		if isLong(vd) {
			long = append(long, vd)
		}
	}
	sort.SliceStable(long, func(i, j int) bool { return long[i].PublishedAt.After(long[j].PublishedAt) })

	f := d.Facts
	if lang == "el" {
		v.Stats = []pitchStat{{"Συνδρομητές", thousands(c.Subscribers, lang), ""},
			{"Προβολές ανά βίντεο", thousands(f.AvgViews, lang), "μέσος όρος, τελευταία 10 βίντεο"},
			{"Βίντεο τον μήνα", strings.Replace(fmt.Sprintf("%.1f", f.UploadsPerMonth), ".", ",", 1), "τους τελευταίους 3 μήνες"}}
		if f.AvgShortViews > 0 {
			v.Stats = append(v.Stats, pitchStat{"Προβολές ανά Short", thousands(f.AvgShortViews, lang), "τελευταία 5 Shorts"})
		}
	} else {
		v.Stats = []pitchStat{{"Subscribers", thousands(c.Subscribers, lang), ""},
			{"Views per video", thousands(f.AvgViews, lang), "average, latest 10 videos"},
			{"Videos per month", fmt.Sprintf("%.1f", f.UploadsPerMonth), "last 3 months"}}
		if f.AvgShortViews > 0 {
			v.Stats = append(v.Stats, pitchStat{"Views per Short", thousands(f.AvgShortViews, lang), "latest 5 Shorts"})
		}
	}

	// The chart: the latest 12 long videos that are older than 3 days.
	var recent []model.Video
	for _, vd := range long {
		if now.Sub(vd.PublishedAt) >= 72*time.Hour {
			recent = append(recent, vd)
		}
		if len(recent) >= 12 {
			break
		}
	}
	for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
		recent[i], recent[j] = recent[j], recent[i]
	}
	avg := average(recent)
	v.Chart = barChart(recent, lang, 720, avg)
	if len(recent) > 6 {
		v.ChartPhone = barChart(recent[len(recent)-6:], lang, 360, avg)
	}
	if v.Chart != "" {
		if lang == "el" {
			v.ChartNote = fmt.Sprintf("Η ροζ γραμμή είναι ο μέσος όρος: %s προβολές. Με μωβ τα βίντεο πάνω από τον μέσο όρο.", thousands(avg, lang))
		} else {
			v.ChartNote = fmt.Sprintf("The pink line is the average: %s views. Purple bars are above the average.", thousands(avg, lang))
		}
	}

	// What works: the most viewed videos, and the weakest of the last year.
	byViews := append([]model.Video(nil), long...)
	sort.SliceStable(byViews, func(i, j int) bool { return byViews[i].Views > byViews[j].Views })
	var max int64 = 1
	if len(byViews) > 0 && byViews[0].Views > 0 {
		max = byViews[0].Views
	}
	row := func(vd model.Video) pitchVideo {
		return pitchVideo{Title: vd.Title, Thumb: vd.ThumbnailURL, Views: thousands(vd.Views, lang), Date: longDate(vd.PublishedAt, lang), Width: math.Max(3, 100*float64(vd.Views)/float64(max))}
	}
	for i, vd := range byViews {
		if i >= 5 {
			break
		}
		v.Top = append(v.Top, row(vd))
	}
	var year []model.Video
	for _, vd := range long {
		if age := now.Sub(vd.PublishedAt); age <= 365*24*time.Hour && age >= 14*24*time.Hour {
			year = append(year, vd)
		}
	}
	if len(year) >= 8 {
		sort.SliceStable(year, func(i, j int) bool { return year[i].Views < year[j].Views })
		for i := 0; i < 4 && i < len(year); i++ {
			v.Weak = append(v.Weak, row(year[i]))
		}
	}

	if ex := d.Examples; ex != nil && len(ex.Moments) > 0 {
		v.Timeline = timeline(ex.Moments, ex.Length)
		for i, m := range ex.Moments {
			v.Moments = append(v.Moments, pitchMomentView{N: i + 1, Range: clockText(m.From) + "–" + clockText(m.To), What: m.What, Why: m.Why, Fix: m.Fix})
		}
	}
	// Before and after: the rating of the videos with our changes.
	if len(d.Rated) > 0 {
		var sb, sa float64
		for _, r := range d.Rated {
			rv := pitchRatedView{Old: r.Old, Thumb: r.Thumb, RingBefore: smallRing(r.Before, bandColor[band(r.Before)], lang, 74), RingAfter: smallRing(r.After, bandColor[band(r.After)], lang, 74)}
			if r.New != "" && r.New != r.Old {
				rv.New = r.New
			}
			dl := r.After - r.Before
			rv.Delta, rv.DeltaCol = "+"+dec(dl, lang), "#0ca30c"
			if dl < 0.05 {
				rv.Delta, rv.DeltaCol = "=", "#8a8794"
			}
			for _, e := range r.Elements {
				rv.Elements = append(rv.Elements, pitchRatedElView{Label: labels[lang][e.Key+"_el"], Before: dec(e.Before, lang), After: dec(e.After, lang),
					BColor: bandColor[band(e.Before)], AColor: bandColor[band(e.After)]})
			}
			v.Rated = append(v.Rated, rv)
			sb += r.Before
			sa += r.After
		}
		n := float64(len(d.Rated))
		v.RatedBefore = smallRing(sb/n, bandColor[band(sb/n)], lang, 96)
		v.RatedAfter = smallRing(sa/n, bandColor[band(sa/n)], lang, 96)
		if lang == "el" {
			v.RatedIntro = fmt.Sprintf("Σε %d βίντεο του καναλιού σου, ο μέσος βαθμός πάει από %s σε %s.", len(d.Rated), dec(sb/n, lang), dec(sa/n, lang))
		} else {
			v.RatedIntro = fmt.Sprintf("On %d videos of your channel, the average rating goes from %s to %s.", len(d.Rated), dec(sb/n, lang), dec(sa/n, lang))
		}
	}
	// The Shorts that we made.
	for _, sh := range d.Shorts {
		sv := pitchShortView{Title: sh.Title, Poster: sh.Poster, Media: sh.Media, LocalSrc: sh.LocalSrc, Trailer: sh.Trailer}
		if sh.Seconds > 0 {
			sv.Seconds = fmt.Sprintf("%.0f %s", sh.Seconds, T["secs"])
		}
		if sh.Score > 0 {
			sv.Rated = true
			sv.Color = bandColor[band(sh.Score)]
			sv.Ring = smallRing(sh.Score, sv.Color, lang, 64)
			sv.BandLabel = T[pageShortBand(sh.Score)]
		}
		v.Shorts = append(v.Shorts, sv)
	}
	v.ShortsURL = d.ShortsURL
	v.Findings = pitchFindings(d, long)
	if len(v.Findings) > 9 {
		v.Findings = v.Findings[:9]
	}
	if d.Examples != nil {
		v.Patterns = d.Examples.Patterns
	}
	for _, p := range d.Links {
		if p.Correct != "" {
			v.LinkFixes = append(v.LinkFixes, nameOf(p.Target)+": "+p.Correct)
		}
	}
	for _, is := range sc.TopIssues {
		if len(v.Rules) >= 5 {
			break
		}
		fix := is.Fix
		if lang == "el" {
			if g, ok := rulesEL[is.CheckID]; ok && g.Fix != "" {
				fix = g.Fix
			}
		}
		if fix != "" {
			v.Rules = append(v.Rules, fix)
		}
	}
	if len(byViews) >= 5 {
		n := len(byViews)
		if n > 20 {
			n = 20
		}
		if lang == "el" {
			v.OldVideos = fmt.Sprintf("Ξεκινάμε από τα %d βίντεο με τις περισσότερες προβολές, όπως το «%s» (%s), γιατί αυτά φέρνουν ακόμα κόσμο από την αναζήτηση και τις προτάσεις.", n, byViews[0].Title, thousands(byViews[0].Views, lang))
		} else {
			v.OldVideos = fmt.Sprintf("We start with the %d videos with the most views, such as %q (%s), because they still bring viewers from search and suggestions.", n, byViews[0].Title, thousands(byViews[0].Views, lang))
		}
	}
	v.OwnDeals = strings.Join(d.OwnDeals, ", ")

	var buf bytes.Buffer
	if err := pitchTpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var pitchTpl = template.Must(template.New("pitch").Funcs(template.FuncMap{
	"dec": dec,
	"inc": func(i int) int { return i + 1 },
}).Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>{{.Kicker}} · {{.C.Title}}</title>
<style>
:root{--ink:#16151d;--ink2:#4c4a57;--muted:#8a8794;--line:#e6e3ee;--bg:#fff;--plane:#f4f2fa;--accent:#7c5cff;--accent2:#ff5c8a;--soft:#f3efff}
*{box-sizing:border-box}html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--plane);color:var(--ink);font:15px/1.55 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
.page{max-width:920px;margin:24px auto;background:var(--bg);border:1px solid var(--line);border-radius:22px;overflow:hidden;box-shadow:0 10px 40px rgba(60,40,140,.08)}
.hero{position:relative;padding:34px 36px 30px;background:linear-gradient(135deg,#7c5cff 0%,#a35cff 55%,#ff5c8a 100%);color:#fff;display:flex;gap:24px;align-items:center;flex-wrap:wrap}
.hero .avatar{width:92px;height:92px;border-radius:50%;object-fit:cover;border:3px solid rgba(255,255,255,.85);background:#fff}
.kicker{font-size:12px;letter-spacing:.12em;text-transform:uppercase;font-weight:700;opacity:.9}
.hero h1{margin:4px 0 4px;font-size:30px;line-height:1.15}.hero .meta{opacity:.95}.grow{flex:1;min-width:220px}
.ringbox{background:#fff;border-radius:50%;padding:6px;line-height:0}
.band{display:inline-flex;align-items:center;gap:7px;margin-top:10px;padding:4px 11px;border-radius:999px;background:rgba(255,255,255,.18);font-weight:600;font-size:13px}
.dot{width:10px;height:10px;border-radius:50%;display:inline-block}
section{padding:28px 36px;border-bottom:1px solid var(--line)}section:last-of-type{border-bottom:0}
h2{font-size:19px;margin:0 0 16px;display:flex;align-items:center;gap:10px}h2:before{content:"";width:6px;height:22px;border-radius:3px;background:linear-gradient(var(--accent),var(--accent2))}
h3{font-size:15px;margin:22px 0 10px}
.stats{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px}
.stat{background:var(--soft);border-radius:16px;padding:14px 16px}.stat .l{font-size:12.5px;color:var(--ink2)}.stat .v{font-size:26px;font-weight:800;letter-spacing:-.02em;color:var(--accent)}.stat .h{font-size:12px;color:var(--muted)}
.chart{margin-top:6px}.chart.phone{display:none}.note{font-size:12.5px;color:var(--muted);margin-top:6px}
.el{display:grid;grid-template-columns:120px 1fr 44px;gap:12px;align-items:center;margin:10px 0}
.track{height:12px;background:#eeebf5;border-radius:7px;overflow:hidden}.fill{height:100%;border-radius:7px}.num{font-weight:800;text-align:right;font-variant-numeric:tabular-nums}
.find{display:flex;gap:14px;padding:14px 16px;border:1px solid var(--line);border-radius:14px;margin-bottom:10px}
.find .n{flex:0 0 30px;height:30px;border-radius:50%;background:var(--soft);color:var(--accent);font-weight:800;display:flex;align-items:center;justify-content:center}
.find.high .n{background:#ffe8ef;color:#e0245e}.find b{display:block;margin-bottom:2px}.find p{margin:0;color:var(--ink2)}
.vid{display:grid;grid-template-columns:120px 1fr;gap:14px;align-items:center;margin:10px 0}
.vid img{width:120px;height:68px;object-fit:cover;border-radius:10px;display:block;background:#eee}
.vid .t{font-weight:600;line-height:1.3}.vid .meta{font-size:12.5px;color:var(--muted)}
.vbar{height:8px;border-radius:5px;background:linear-gradient(90deg,var(--accent),var(--accent2));margin:6px 0 3px}.vbar.weak{background:#d9d4e6}
.pat{margin:0 0 14px;padding-left:20px}.pat li{margin:5px 0}
.ba{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin:10px 0}.ba div{padding:12px 14px;border-radius:12px;font-weight:600;line-height:1.35}
.ba .b{background:#f6f5f8;color:var(--ink2)}.ba .a{background:var(--soft);color:var(--ink)}.ba small{display:block;font-weight:500;font-size:11px;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);margin-bottom:4px}
.why{font-size:12.5px;color:var(--muted);margin:-4px 0 12px}
.moment{display:flex;gap:14px;padding:14px 16px;border:1px solid #ffd3e0;background:#fff8fa;border-radius:14px;margin-top:10px}
.moment .n{flex:0 0 30px;height:30px;border-radius:50%;background:#ff5c8a;color:#fff;font-weight:800;display:flex;align-items:center;justify-content:center}
.moment .r{font-size:12px;font-weight:700;color:#e0245e;letter-spacing:.02em}.moment b{display:block;margin:2px 0}.moment p{margin:2px 0 0;color:var(--ink2)}.moment .fx{color:var(--ink)}
.box{white-space:pre-wrap;background:#faf9fd;border:1px solid var(--line);border-radius:14px;padding:16px;font-size:14px}
.chip{display:inline-block;padding:5px 11px;border-radius:999px;background:var(--soft);color:#4b33c4;margin:4px 6px 0 0;font-size:13px;font-weight:600}
.chip small{font-weight:500;color:var(--ink2)}
ul.plain{margin:0;padding-left:20px}ul.plain li{margin:6px 0}
.lock{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:10px}
.lock div{border:1.5px dashed #cfc8e6;border-radius:14px;padding:12px 14px;font-weight:600;color:var(--ink2)}.lock div:before{content:"🔒 "}
.offer{background:linear-gradient(135deg,#f3efff,#ffeef4);border-radius:18px;padding:20px 22px}
.offer .txt{white-space:pre-wrap;font-size:16px;font-weight:600}.contact{margin-top:12px;font-weight:600;color:var(--accent)}
footer{padding:18px 36px;color:var(--muted);font-size:12px;display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;background:#fbfaff}
.rhead{display:flex;align-items:center;gap:18px;flex-wrap:wrap;background:var(--soft);border-radius:18px;padding:16px 20px;margin-bottom:14px}
.rhead .arr,.rc .arr{font-size:26px;color:var(--muted)}.rhead .lbl{font-size:12px;color:var(--ink2);text-align:center;font-weight:600}.rhead p{margin:0;flex:1;min-width:200px;font-weight:600}
.rc{display:grid;grid-template-columns:96px 1fr auto;gap:16px;align-items:center;border:1px solid var(--line);border-radius:16px;padding:12px 14px;margin-bottom:10px}
.rc img{width:96px;height:54px;object-fit:cover;border-radius:9px;display:block;background:#eee}
.rc .o{color:var(--muted);text-decoration:line-through;font-size:13px;line-height:1.3}.rc .n{font-weight:700;line-height:1.3;margin-top:2px}.rc .t1{font-weight:700;line-height:1.3}
.rc .els{margin-top:7px;display:flex;flex-wrap:wrap;gap:6px}.rc .els span{font-size:12px;background:#f6f5f8;border-radius:999px;padding:3px 10px;color:var(--ink2)}.rc .els b{font-variant-numeric:tabular-nums}
.rc .rr{display:flex;align-items:center;gap:6px;line-height:0}.rc .dl{font-weight:800;font-size:15px;line-height:1;min-width:34px;text-align:center}
.shorts{display:grid;grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:16px}
.short .ph{position:relative;aspect-ratio:9/16;border-radius:18px;overflow:hidden;background:#111;border:3px solid #1d1b27;box-shadow:0 6px 18px rgba(40,30,90,.18)}
.short .ph img,.short .ph video{width:100%;height:100%;object-fit:cover;display:block;background:#000}
.short .tag{position:absolute;left:8px;top:8px;background:#ff5c8a;color:#fff;font-size:11px;font-weight:800;letter-spacing:.06em;padding:3px 8px;border-radius:999px;text-transform:uppercase}
.short .sc{display:flex;align-items:center;gap:8px;margin-top:8px}.short .sc svg{flex:0 0 auto}.short .st{font-size:12.5px;font-weight:600;line-height:1.3;margin-top:6px}
.short .sb{font-size:12px;font-weight:700}.short .sm{font-size:11.5px;color:var(--muted)}
.dl-btn{display:inline-block;margin-top:16px;background:linear-gradient(135deg,var(--accent),var(--accent2));color:#fff;text-decoration:none;font-weight:700;padding:12px 20px;border-radius:12px}
@media (max-width:640px){.rc{grid-template-columns:64px 1fr}.rc img{width:64px;height:36px}.rc .rr{grid-column:1/3;justify-content:flex-start}.shorts{grid-template-columns:repeat(2,1fr)}.chart.wide{display:none}.chart.phone{display:block}.page{margin:0;border-radius:0;border:0}.hero,section{padding:22px 18px}footer{padding:16px 18px}.hero h1{font-size:24px}
 .el{grid-template-columns:96px 1fr 38px}.ba{grid-template-columns:1fr}.vid{grid-template-columns:96px 1fr}.vid img{width:96px;height:54px}}
@media print{body{background:#fff}.page{margin:0;border:0;border-radius:0;box-shadow:none}section{break-inside:avoid}.hero{-webkit-print-color-adjust:exact;print-color-adjust:exact}}
</style></head><body><div class="page">
<div class="hero">
 {{if .C.AvatarURL}}<img class="avatar" src="{{.C.AvatarURL}}" alt="" referrerpolicy="no-referrer">{{end}}
 <div class="grow"><div class="kicker">{{.Kicker}}</div><h1>{{.C.Title}}</h1><div class="meta">{{if .C.Handle}}{{.C.Handle}} · {{end}}{{.Meta}}</div>
 {{if .BandText}}<div class="band"><span class="dot" style="background:{{.BandColor}}"></span>{{.T.score}}: {{.BandText}}</div>{{end}}</div>
 {{if .Ring}}<div class="ringbox">{{.Ring}}</div>{{end}}
</div>
<section><h2>{{.T.numbers}}</h2><div class="stats">{{range .Stats}}<div class="stat"><div class="l">{{.Label}}</div><div class="v">{{.Value}}</div>{{if .Hint}}<div class="h">{{.Hint}}</div>{{end}}</div>{{end}}</div>
{{if .Chart}}<h3>{{.T.chart}}</h3><div class="chart{{if .ChartPhone}} wide{{end}}">{{.Chart}}</div>{{if .ChartPhone}}<div class="chart phone">{{.ChartPhone}}</div>{{end}}<div class="note">{{.ChartNote}}</div>{{end}}</section>
{{if .Rated}}<section><h2>{{.T.ba}}</h2>
<div class="rhead"><div><div class="lbl">{{.T.baNow}}</div>{{.RatedBefore}}</div><span class="arr">&rarr;</span><div><div class="lbl">{{.T.baNew}}</div>{{.RatedAfter}}</div><p>{{.RatedIntro}}</p></div>
{{range .Rated}}<div class="rc">{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{else}}<span></span>{{end}}
<div>{{if .New}}<div class="o">{{.Old}}</div><div class="n">{{.New}}</div>{{else}}<div class="t1">{{.Old}}</div>{{end}}
<div class="els">{{range .Elements}}<span>{{.Label}} <b style="color:{{.BColor}}">{{.Before}}</b> &rarr; <b style="color:{{.AColor}}">{{.After}}</b></span>{{end}}</div></div>
<div class="rr">{{.RingBefore}}<span class="arr">&rarr;</span>{{.RingAfter}}<span class="dl" style="color:{{.DeltaCol}}">{{.Delta}}</span></div></div>{{end}}
<div class="note">{{.T.baNote}}</div></section>{{end}}
{{if .Shorts}}<section><h2>{{.T.shorts}}</h2><p style="margin:0 0 16px;color:var(--ink2)">{{.T.shortsIntro}}</p>
<div class="shorts">{{range .Shorts}}<div class="short"><div class="ph">{{if or .Media .LocalSrc}}<video controls playsinline preload="none" poster="{{.Poster}}"{{if .Media}} data-vf-media="{{.Media}}"{{end}}>{{if .LocalSrc}}<source src="{{.LocalSrc}}" type="video/mp4">{{end}}</video>{{else}}<img src="{{.Poster}}" alt="">{{end}}{{if .Trailer}}<span class="tag">{{$.T.trailer}}</span>{{end}}</div>
<div class="st">{{.Title}}</div>{{if .Rated}}<div class="sc">{{.Ring}}<div><div class="sb" style="color:{{.Color}}">{{.BandLabel}}</div>{{if .Seconds}}<div class="sm">{{.Seconds}}</div>{{end}}</div></div>{{end}}</div>{{end}}</div>
{{if .ShortsURL}}<a class="dl-btn" href="{{.ShortsURL}}">{{.T.shortsDl}} &darr;</a>{{end}}
<div class="note" style="margin-top:14px">{{.T.shortsNote}}</div></section>{{end}}
{{if .Elements}}<section><h2>{{.T.score}}</h2>{{range .Elements}}<div class="el"><div>{{.Label}}</div><div class="track"><div class="fill" style="width:{{.Width}}%;background:{{.Color}}"></div></div><div class="num" style="color:{{.Color}}">{{dec .Score $.Lang}}</div></div>{{end}}
<div class="note">{{.T.scale}}</div></section>{{end}}
{{if .Findings}}<section><h2>{{.T.found}}</h2>{{range $i, $f := .Findings}}<div class="find{{if $f.High}} high{{end}}"><div class="n">{{inc $i}}</div><div><b>{{$f.Title}}</b><p>{{$f.Text}}</p></div></div>{{end}}</section>{{end}}
{{if .Top}}<section><h2>{{.T.works}}</h2>
{{if .Patterns}}<ul class="pat">{{range .Patterns}}<li>{{.}}</li>{{end}}</ul>{{end}}
<h3>{{.T.top}}</h3>{{range .Top}}<div class="vid">{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{else}}<span></span>{{end}}<div><div class="t">{{.Title}}</div><div class="vbar" style="width:{{.Width}}%"></div><div class="meta">{{.Views}} · {{.Date}}</div></div></div>{{end}}
{{if .Weak}}<h3>{{.T.weak}}</h3>{{range .Weak}}<div class="vid">{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{else}}<span></span>{{end}}<div><div class="t">{{.Title}}</div><div class="vbar weak" style="width:{{.Width}}%"></div><div class="meta">{{.Views}} · {{.Date}}</div></div></div>{{end}}{{end}}
</section>{{end}}
{{if .Moments}}<section><h2>{{.T.leave}}{{with .Ex}}{{if .Video}} «{{.Video}}»{{end}}{{end}}</h2>
<div class="chart">{{.Timeline}}</div>
{{range .Moments}}<div class="moment"><div class="n">{{.N}}</div><div><span class="r">{{.Range}}</span><b>{{.What}}</b>{{if .Why}}<p>{{.Why}}</p>{{end}}{{if .Fix}}<p class="fx"><b style="display:inline">{{$.T.fixIt}}:</b> {{.Fix}}</p>{{end}}</div></div>{{end}}
<div class="note" style="margin-top:12px">{{.T.leaveNote}}</div></section>{{end}}
<section><h2>{{.T.improve}}</h2>
{{with .Ex}}{{if .Titles}}<h3>{{$.T.titles}}</h3>{{range .Titles}}<div class="ba"><div class="b"><small>{{$.T.before}}</small>{{.Old}}</div><div class="a"><small>{{$.T.after}}</small>{{.New}}</div></div>{{if .Why}}<div class="why">{{.Why}}</div>{{end}}{{end}}{{end}}
{{if .Description}}<h3>{{$.T.desc}}{{if .Video}}: «{{.Video}}»{{end}}</h3><div class="box">{{.Description}}</div>{{if .FromTranscript}}<div class="note">{{$.T.fromCaptions}}</div>{{end}}{{end}}
{{if .Tags}}<h3>{{$.T.tags}}</h3><div>{{range .Tags}}<span class="chip">{{.}}</span>{{end}}</div>{{end}}{{end}}
{{if .LinkFixes}}<h3>{{.T.links}}</h3><ul class="plain">{{range .LinkFixes}}<li>{{.}}</li>{{end}}</ul><div class="note">{{.T.linksHow}}</div>{{end}}
{{with .Ex}}{{if .About}}<h3>{{$.T.about}}</h3><div class="box">{{.About}}</div>{{end}}{{end}}
{{if .Rules}}<h3>{{.T.rules}}</h3><ul class="plain">{{range .Rules}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{if .OldVideos}}<h3>{{.T.old}}</h3><p style="margin:0">{{.OldVideos}}</p>{{end}}
</section>
{{if or .Brands .OwnDeals}}<section><h2>{{.T.brands}}</h2>{{if .Brands}}<div>{{range .Brands}}<span class="chip">{{.Name}} <small>· {{.Category}}</small></span>{{end}}</div>{{end}}
{{if .OwnDeals}}<p class="note" style="margin-top:12px"><b>{{.T.own}}:</b> {{.OwnDeals}}</p>{{end}}<div class="note">{{.T.brandsNote}}</div></section>{{end}}
<section><h2>{{.T.more}}</h2><div class="lock"><div>{{.T.ctr}}</div><div>{{.T.ret}}</div><div>{{.T.gender}}</div><div>{{.T.age}}</div><div>{{.T.country}}</div></div></section>
<section><h2>{{.T.monthly}}</h2><ul class="plain"><li>{{.T.s1}}</li><li>{{.T.s2}}</li><li>{{.T.s3}}</li><li>{{.T.s4}}</li><li>{{.T.s5}}</li><li>{{.T.s6}}</li></ul>
<div class="offer" style="margin-top:18px">{{if .Offer}}<div class="txt">{{.Offer}}</div>{{end}}<p style="margin:8px 0 0;color:var(--ink2)">{{.T.noPromise}}</p>
{{if or .Email .Website}}<div class="contact">{{.Agency}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}}</div>{{end}}</div></section>
<footer><span>{{.T.by}} {{.Agency}}</span><span>{{.T.footer}} {{.Date}}</span></footer>
</div></body></html>`))
