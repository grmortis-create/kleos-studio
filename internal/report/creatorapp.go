package report

import (
	"bytes"
	"fmt"
	"html/template"
	"sort"
	"strings"
	"time"

	"kleos/internal/insights"
	"kleos/internal/model"
	"kleos/internal/youtube"
)

// The creator app: one page for a creator, on a phone or a PC, that looks like
// an app. It has no server and needs no script (tabs, filters and sorting are
// pure CSS), so the agency can open it or send it as a file. It holds the
// numbers of this one channel and nothing about the agency's other clients.

// AppAudience is who watches the channel, from YouTube Analytics. Every part
// is optional: YouTube sends no rows for too few viewers.
type AppAudience struct {
	AgeGender  []youtube.AgeGenderRow
	Countries  []youtube.CountryRow
	Traffic    []youtube.NamedViews
	Devices    []youtube.NamedViews
	Subscribed []youtube.NamedViews
	Content    []youtube.NamedViews // views per kind of content, last 28 days
}

// AppData is the input of the creator app.
type AppData struct {
	Creator *model.Creator
	Videos  []model.Video
	Rows    []model.VideoDay
	// ChannelRows are the totals of the whole channel per day, live streams
	// included. Without them, the totals come from Rows.
	ChannelRows []model.VideoDay
	LastDay     string
	Results     []ResultRow   // the recent changes, with their results
	Alerts      []model.Alert // only what the creator may see
	Audience    AppAudience
	Reviews     map[string]*model.RetentionReview // by video id
	Agency      string
	Email       string
	Website     string
	Lang        string
	Now         time.Time
}

var appLabels = map[string]map[string]string{
	"en": {
		"home": "Home", "alerts": "Alerts", "changes": "Changes", "videos": "Videos", "audience": "Audience",
		"until": "Data until %s", "made": "Updated", "by": "From",
		"subs": "Subscribers", "totalViews": "Total views", "videoCount": "Videos", "score": "ViewForge score", "scoreShort": "Score",
		"p7": "7 days", "p28": "28 days", "p90": "90 days", "vs": "Against the %d days before",
		"views": "Views", "impressions": "Impressions", "ctr": "Thumbnail CTR", "watch": "Watch hours", "avg": "Average view", "avgPct": "Average % viewed",
		"subsNet": "Net new subscribers", "likes": "Likes", "comments": "Comments", "shares": "Shares", "engaged": "Engaged views", "viewsDay": "Views per day",
		"chartViews": "Views per day", "chartCTR": "Thumbnail CTR per day", "peak": "Highest",
		"split": "Where the views come from", "splitHint": "Last 28 days, the whole channel.", "long": "Long videos", "short": "Shorts", "live": "Live", "posts": "Posts", "perVideo": "%d videos · %s views per video",
		"rank": "Highest and lowest", "rViews": "Views", "rCTR": "CTR", "rScore": "Score", "top": "Highest", "low": "Lowest",
		"rViewsHint": "Highest: views in 28 days. Lowest: total views among the 30 newest long videos.", "rCTRHint": "Last 90 days, long videos with at least 200 impressions.", "rScoreHint": "ViewForge score from 1 to 10, long videos.",
		"best": "Your best thumbnails", "best_hint": "Last 90 days, long videos with at least 200 impressions.", "bestCTR": "Highest CTR", "bestViews": "Most views", "impr": "impressions", "views2": "views",
		"keep": "What to keep for the next thumbnails", "keepLead": "Keep your next thumbnails consistent with these: the same style, the same colors, and the text in the same place.",
		"tFace": "%d of the top %d show a face (the others: %d%%).", "tNoFace": "%d of the top %d show no face (the others: %d%%).", "tText": "%d of the top %d have text on the image (the others: %d%%).", "tNoText": "%d of the top %d have no text on the image (the others: %d%%).",
		"tBright": "They are brighter than your other thumbnails.", "tDark": "They are darker than your other thumbnails.", "tColor": "They have stronger colors.", "tContrast": "They have more contrast.", "tClean": "They are cleaner, with fewer things on the image.",
		"score_hint": "How well the titles, thumbnails, descriptions, tags and links are optimized (1-10).",
		"title":      "Title", "description": "Description", "tags": "Tags", "thumbnail": "Thumbnail", "links": "Links",
		"latest": "Latest", "seeAll": "See all", "noAlerts": "Nothing new. We let you know here when something needs attention.",
		"noChanges": "No changes yet. Each change that we publish on your channel appears here, with its result.",
		"noVideos":  "No video data yet.",
		"changed":   "We changed: %s", "improved": "Improved", "worse": "Worse", "no_change": "No clear change", "too_small": "Too little data", "waiting": "Still measuring",
		"ctr_drop": "CTR dropped", "low_ctr": "Low CTR", "ab_test": "A/B test idea", "revival": "Old video with room to grow",
		"usual": "usually %s", "beforeWas": "before %s", "extra": "about %s more clicks in 28 days",
		"before": "Before", "after": "After", "show": "See what changed", "newThumb": "New thumbnail", "days": "%d days before and after", "measuring": "%d of %d days after the change so far",
		"all": "All", "fLong": "Long", "sViews": "Most views", "sFew": "Fewest views", "sTotal": "Total views", "sCTRh": "Highest CTR", "sCTRl": "Lowest CTR", "sScoreH": "Highest score", "sScoreL": "Lowest score", "sNew": "Newest", "sOld": "Oldest",
		"views28": "views in 28 days", "more": "More", "published": "Published", "duration": "Length", "gained": "New subscribers", "open": "Open on YouTube", "videoHint": "The numbers are from the last 28 days, except total views.",
		"review": "Where viewers leave", "nextVideo": "For the next video",
		"audHint": "Last 90 days, the whole channel. Age and gender are from signed-in viewers.", "age": "Age", "gender": "Gender", "countries": "Countries", "male": "Men", "female": "Women", "other": "Other", "othersC": "Other countries",
		"traffic": "How viewers find you", "devices": "Devices", "subShare": "Subscribers and others", "noAudience": "YouTube gives no audience data for this period, because the channel has too few signed-in viewers.",
		"note": "The numbers come from the YouTube Analytics of your channel, about 2 days late. CTR and views also depend on other things, such as the topic, the season and the traffic of YouTube.",
	},
	"el": {
		"home": "Αρχική", "alerts": "Ειδοποιήσεις", "changes": "Αλλαγές", "videos": "Βίντεο", "audience": "Κοινό",
		"until": "Δεδομένα μέχρι %s", "made": "Ενημέρωση", "by": "Από",
		"subs": "Συνδρομητές", "totalViews": "Συνολικές προβολές", "videoCount": "Βίντεο", "score": "Βαθμός ViewForge", "scoreShort": "Βαθμός",
		"p7": "7 ημέρες", "p28": "28 ημέρες", "p90": "90 ημέρες", "vs": "Σε σχέση με τις %d προηγούμενες ημέρες",
		"views": "Προβολές", "impressions": "Εμφανίσεις", "ctr": "CTR thumbnail", "watch": "Ώρες προβολής", "avg": "Μέση διάρκεια προβολής", "avgPct": "Μέσο ποσοστό προβολής",
		"subsNet": "Καθαροί νέοι συνδρομητές", "likes": "Likes", "comments": "Σχόλια", "shares": "Κοινοποιήσεις", "engaged": "Ενεργές προβολές", "viewsDay": "Προβολές ανά ημέρα",
		"chartViews": "Προβολές ανά ημέρα", "chartCTR": "CTR thumbnail ανά ημέρα", "peak": "Μέγιστο",
		"split": "Από πού έρχονται οι προβολές", "splitHint": "Τελευταίες 28 ημέρες, όλο το κανάλι.", "long": "Μεγάλα βίντεο", "short": "Shorts", "live": "Live", "posts": "Αναρτήσεις", "perVideo": "%d βίντεο · %s προβολές ανά βίντεο",
		"rank": "Τα υψηλότερα και τα χαμηλότερα", "rViews": "Προβολές", "rCTR": "CTR", "rScore": "Βαθμός", "top": "Υψηλότερα", "low": "Χαμηλότερα",
		"rViewsHint": "Υψηλότερα: προβολές σε 28 ημέρες. Χαμηλότερα: σύνολο προβολών από τα 30 πιο πρόσφατα μεγάλα βίντεο.", "rCTRHint": "Τελευταίες 90 ημέρες, μεγάλα βίντεο με τουλάχιστον 200 εμφανίσεις.", "rScoreHint": "Βαθμός ViewForge από 1 έως 10, μεγάλα βίντεο.",
		"best": "Τα καλύτερα thumbnails σου", "best_hint": "Τελευταίες 90 ημέρες, μεγάλα βίντεο με τουλάχιστον 200 εμφανίσεις.", "bestCTR": "Υψηλότερο CTR", "bestViews": "Περισσότερες προβολές", "impr": "εμφανίσεις", "views2": "προβολές",
		"keep": "Τι να κρατήσεις στα επόμενα thumbnails", "keepLead": "Κράτα τα επόμενα thumbnails συνεπή με αυτά: ίδιο στυλ, ίδια χρώματα και το κείμενο στην ίδια θέση.",
		"tFace": "Τα %d από τα %d καλύτερα δείχνουν πρόσωπο (τα υπόλοιπα: %d%%).", "tNoFace": "Τα %d από τα %d καλύτερα δεν δείχνουν πρόσωπο (τα υπόλοιπα: %d%%).", "tText": "Τα %d από τα %d καλύτερα έχουν κείμενο στην εικόνα (τα υπόλοιπα: %d%%).", "tNoText": "Τα %d από τα %d καλύτερα δεν έχουν κείμενο στην εικόνα (τα υπόλοιπα: %d%%).",
		"tBright": "Είναι πιο φωτεινά από τα υπόλοιπα thumbnails σου.", "tDark": "Είναι πιο σκούρα από τα υπόλοιπα thumbnails σου.", "tColor": "Έχουν πιο έντονα χρώματα.", "tContrast": "Έχουν περισσότερη αντίθεση.", "tClean": "Είναι πιο καθαρά, με λιγότερα στοιχεία πάνω στην εικόνα.",
		"score_hint": "Πόσο καλά είναι οι τίτλοι, τα thumbnails, οι περιγραφές, τα tags και τα links (1-10).",
		"title":      "Τίτλος", "description": "Περιγραφή", "tags": "Tags", "thumbnail": "Thumbnail", "links": "Links",
		"latest": "Τελευταία", "seeAll": "Όλα", "noAlerts": "Τίποτα νέο. Θα το δεις εδώ όταν κάτι θέλει προσοχή.",
		"noChanges": "Καμία αλλαγή ακόμα. Κάθε αλλαγή που δημοσιεύουμε στο κανάλι σου εμφανίζεται εδώ, με το αποτέλεσμά της.",
		"noVideos":  "Δεν υπάρχουν ακόμα στοιχεία για τα βίντεο.",
		"changed":   "Αλλάξαμε: %s", "improved": "Βελτιώθηκε", "worse": "Χειροτέρεψε", "no_change": "Χωρίς καθαρή διαφορά", "too_small": "Λίγα δεδομένα", "waiting": "Μετράμε ακόμα",
		"ctr_drop": "Έπεσε το CTR", "low_ctr": "Χαμηλό CTR", "ab_test": "Ιδέα για A/B test", "revival": "Παλιό βίντεο με περιθώριο",
		"usual": "συνήθως %s", "beforeWas": "πριν %s", "extra": "περίπου %s παραπάνω κλικ σε 28 ημέρες",
		"before": "Πριν", "after": "Μετά", "show": "Δες τι άλλαξε", "newThumb": "Νέο thumbnail", "days": "%d ημέρες πριν και μετά", "measuring": "%d από %d ημέρες μετά την αλλαγή μέχρι τώρα",
		"all": "Όλα", "fLong": "Μεγάλα", "sViews": "Περισσότερες προβολές", "sFew": "Λιγότερες προβολές", "sTotal": "Σύνολο προβολών", "sCTRh": "Υψηλό CTR", "sCTRl": "Χαμηλό CTR", "sScoreH": "Υψηλός βαθμός", "sScoreL": "Χαμηλός βαθμός", "sNew": "Νεότερα", "sOld": "Παλιότερα",
		"views28": "προβολές σε 28 ημέρες", "more": "Περισσότερα", "published": "Δημοσίευση", "duration": "Διάρκεια", "gained": "Νέοι συνδρομητές", "open": "Άνοιγμα στο YouTube", "videoHint": "Τα νούμερα είναι των τελευταίων 28 ημερών, εκτός από τις συνολικές προβολές.",
		"review": "Πού φεύγουν οι θεατές", "nextVideo": "Για το επόμενο βίντεο",
		"audHint": "Τελευταίες 90 ημέρες, όλο το κανάλι. Η ηλικία και το φύλο αφορούν συνδεδεμένους θεατές.", "age": "Ηλικία", "gender": "Φύλο", "countries": "Χώρες", "male": "Άνδρες", "female": "Γυναίκες", "other": "Άλλο", "othersC": "Άλλες χώρες",
		"traffic": "Πώς σε βρίσκουν οι θεατές", "devices": "Συσκευές", "subShare": "Συνδρομητές και άλλοι", "noAudience": "Το YouTube δεν δίνει στοιχεία κοινού για αυτή την περίοδο, γιατί το κανάλι έχει λίγους συνδεδεμένους θεατές.",
		"note": "Οι αριθμοί είναι από το YouTube Analytics του καναλιού σου, με περίπου 2 ημέρες καθυστέρηση. Το CTR και οι προβολές εξαρτώνται και από άλλα πράγματα, όπως το θέμα, η εποχή και η κίνηση του YouTube.",
	},
}

// YouTube's names of traffic sources, devices and viewers.
var appNames = map[string][2]string{
	"YT_SEARCH": {"Αναζήτηση στο YouTube", "YouTube search"}, "RELATED_VIDEO": {"Προτεινόμενα βίντεο", "Suggested videos"},
	"SUBSCRIBER": {"Αρχική σελίδα και συνδρομές", "Home page and subscriptions"}, "SHORTS": {"Ροή Shorts", "Shorts feed"},
	"EXT_URL": {"Εξωτερικές σελίδες", "External pages"}, "NO_LINK_OTHER": {"Απευθείας ή άγνωστο", "Direct or unknown"},
	"PLAYLIST": {"Playlists", "Playlists"}, "YT_CHANNEL": {"Σελίδα καναλιού", "Channel page"}, "YT_OTHER_PAGE": {"Άλλες σελίδες YouTube", "Other YouTube pages"},
	"NOTIFICATION": {"Ειδοποιήσεις", "Notifications"}, "END_SCREEN": {"Οθόνες τέλους", "End screens"}, "ADVERTISING": {"Διαφήμιση", "Advertising"},
	"LIVE_REDIRECT": {"Ανακατεύθυνση από live", "Live redirect"}, "SOUND_PAGE": {"Σελίδες ήχου", "Sound pages"}, "HASHTAGS": {"Hashtags", "Hashtags"},
	"ANNOTATION": {"Κάρτες", "Cards"}, "CAMPAIGN_CARD": {"Κάρτες καμπάνιας", "Campaign cards"}, "VIDEO_REMIXES": {"Remixes", "Remixes"}, "PRODUCT_PAGE": {"Σελίδες προϊόντων", "Product pages"},
	"MOBILE": {"Κινητό", "Phone"}, "DESKTOP": {"Υπολογιστής", "Computer"}, "TV": {"Τηλεόραση", "TV"}, "TABLET": {"Tablet", "Tablet"}, "GAME_CONSOLE": {"Κονσόλα", "Game console"},
	"SUBSCRIBED": {"Συνδρομητές", "Subscribers"}, "UNSUBSCRIBED": {"Όχι συνδρομητές", "Not subscribers"},
}

func appName(code, lang string) string {
	if n, ok := appNames[code]; ok {
		if lang == "el" {
			return n[0]
		}
		return n[1]
	}
	return code
}

type appFeedItem struct {
	Day     string // sort key
	DayText string
	Label   string
	Number  string // the number of an alert, for example CTR 0,5%
	Detail  string // what it is compared with
	Class   string
	Title   string
	Thumb   string
	Text    string
}

type appItem struct {
	Label    string
	Old, New string
	IsLong   bool
	IsImage  bool
}

type appChange struct {
	Title, Thumb, DayText, FieldText, Verdict, Class, WindowText string
	Lines                                                        []string
	Items                                                        []appItem
}

type appStat struct {
	Label, Value string
}

type appReview struct {
	Summary string
	Next    []string
}

type appVideo struct {
	ID, Title, Thumb, Kind, KindLabel, Views, CTR, Avg, Published, Duration string
	Score, ScoreClass                                                       string
	Order                                                                   template.CSS
	Stats                                                                   []appStat
	Elements                                                                []appScore
	Review                                                                  *appReview

	views, total int64
	ctr, score   float64 // -1 = no data
	at           time.Time
}

type appScore struct {
	Label, Value, Class string
	Width               float64
}

type appPeriod struct {
	ID, Label, VsText          string
	KPIs                       []kpi
	ChartViews, ChartCTR       template.HTML
	PeakViews, PeakCTR, Lo, Hi string
}

type appFilter struct {
	ID, Label string
	Count     int
}

type appSort struct {
	ID, Label string
}

type appRankItem struct {
	ID, Title, Thumb, Value string
}

type appRankSet struct {
	ID, Label, Hint string
	Top, Low        []appRankItem
}

type appView struct {
	L         map[string]string
	Lang      string
	C         *model.Creator
	Until     string
	Strip     []appStat
	Periods   []appPeriod
	Overall   string
	Scores    []appScore
	Split     []kitBar
	Ranks     []appRankSet
	Best      []topCell
	BestViews []topCell
	Keep      []string
	Latest    []appFeedItem
	Feed      []appFeedItem
	Count     int
	Changes   []appChange
	Videos    []appVideo
	Filters   []appFilter
	Sorts     []appSort
	Age       []kitBar
	Gender    []kitBar
	Countries []kitBar
	Traffic   []kitBar
	Devices   []kitBar
	Subscr    []kitBar
	Agency    string
	Email     string
	Website   string
	Date      string
	Icons     map[string]template.HTML
}

var appIcons = map[string]template.HTML{
	"home":     `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 11l9-8 9 8v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/></svg>`,
	"alerts":   `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9a6 6 0 1 1 12 0c0 6 2.5 8 2.5 8h-17S6 15 6 9z"/><path d="M10 21a2 2 0 0 0 4 0"/></svg>`,
	"changes":  `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/><path d="M13.5 6.5l4 4"/></svg>`,
	"videos":   `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="3"/><path d="M10 9.5v5l4.5-2.5z"/></svg>`,
	"audience": `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0"/><path d="M16 4.8a3.5 3.5 0 0 1 0 6.4"/><path d="M18 14.2a6.5 6.5 0 0 1 3.5 5.8"/></svg>`,
}

// lineChart draws values as an area chart (numbers only).
func lineChart(vals []float64) template.HTML {
	if len(vals) < 2 {
		return ""
	}
	const w, h = 600.0, 120.0
	top := 0.0
	for _, v := range vals {
		if v > top {
			top = v
		}
	}
	if top <= 0 {
		top = 1
	}
	var line strings.Builder
	for i, v := range vals {
		fmt.Fprintf(&line, "%.1f,%.1f ", float64(i)/float64(len(vals)-1)*w, h-v/top*(h-6))
	}
	pts := strings.TrimSpace(line.String())
	return template.HTML(fmt.Sprintf(`<svg class="chart" viewBox="0 0 600 120" preserveAspectRatio="none" role="img"><polygon class="area" points="0,120 %s 600,120"/><polyline class="line" points="%s"/></svg>`, pts, pts))
}

func scoreClass(s float64) string {
	switch {
	case s >= 8:
		return "good"
	case s >= 6:
		return "warn"
	case s >= 4:
		return "serious"
	}
	return "bad"
}

func verdictClass(verdict string) string {
	switch verdict {
	case insights.VerdictImproved:
		return "good"
	case insights.VerdictWorse:
		return "bad"
	case insights.VerdictWaiting:
		return "info"
	}
	return "flat"
}

// resultLines writes the numbers of a change, for example "CTR 3,0% → 6,0%".
func resultLines(c insights.Comparison, L map[string]string, lang string) []string {
	var out []string
	if c.Metric == "ctr" {
		out = append(out, fmt.Sprintf("CTR %s → %s", fmtShare(c.Before.CTR, lang), fmtShare(c.After.CTR, lang)))
	}
	return append(out, fmt.Sprintf("%s %s → %s", L["viewsDay"], fmtInt(int64(c.Before.ViewsPerDay+0.5), lang), fmtInt(int64(c.After.ViewsPerDay+0.5), lang)))
}

// AlertNumber writes the number of an alert and what it is compared with.
func alertNumber(a model.Alert, L map[string]string, lang string) (number, detail string) {
	number = "CTR " + fmtShare(a.CTR, lang)
	key := "usual"
	if a.Kind == model.AlertCTRDrop {
		key = "beforeWas"
	}
	parts := []string{fmt.Sprintf(L[key], fmtShare(a.Reference, lang)), fmtInt(a.Impressions, lang) + " " + L["impr"]}
	if a.ExtraClicks > 0 {
		parts = append(parts, fmt.Sprintf(L["extra"], fmtInt(a.ExtraClicks, lang)))
	}
	return number, strings.Join(parts, " · ")
}

func fmtFullDay(t time.Time, lang string) string {
	if t.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d %s %d", t.Day(), monthShort[lang][t.Month()-1], t.Year())
}

// namedBars makes bars from views per name, the largest first.
func namedBars(rows []youtube.NamedViews, lang string, label func(string) string) []kitBar {
	var total int64
	for _, r := range rows {
		total += r.Views
	}
	if total <= 0 {
		return nil
	}
	sorted := append([]youtube.NamedViews(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Views > sorted[j].Views })
	sum := map[string]float64{}
	keys := make([]string, 0, len(sorted))
	for _, r := range sorted {
		keys = append(keys, r.Name)
		sum[r.Name] = float64(r.Views) / float64(total) * 100
	}
	return barsOf(keys, sum, label)
}

// RenderCreatorApp builds the creator app page.
func RenderCreatorApp(d AppData) ([]byte, error) {
	lang := normLang(d.Lang)
	L := appLabels[lang]
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	end, err := time.Parse("2006-01-02", d.LastDay)
	if err != nil {
		return nil, fmt.Errorf("creator app: last day %q: %w", d.LastDay, err)
	}
	const day = "2006-01-02"
	c := d.Creator
	v := appView{L: L, Lang: lang, C: c, Agency: d.Agency, Email: d.Email, Website: d.Website, Icons: appIcons,
		Date:  fmt.Sprintf("%d %s %d", now.Day(), monthShort[lang][now.Month()-1], now.Year()),
		Until: fmt.Sprintf("%s · %s %d %s, %02d:%02d", fmt.Sprintf(L["until"], fmtDay(d.LastDay, lang)), L["made"], now.Day(), monthShort[lang][now.Month()-1], now.Hour(), now.Minute())}

	// The channel at a glance.
	if c.Subscribers > 0 {
		v.Strip = append(v.Strip, appStat{L["subs"], fmtInt(c.Subscribers, lang)})
	}
	if c.TotalViews > 0 {
		v.Strip = append(v.Strip, appStat{L["totalViews"], fmtInt(c.TotalViews, lang)})
	}
	if c.VideoCount > 0 {
		v.Strip = append(v.Strip, appStat{L["videoCount"], fmtInt(c.VideoCount, lang)})
	}
	if c.Scores.Overall > 0 {
		v.Strip = append(v.Strip, appStat{L["scoreShort"], fmtDec(c.Scores.Overall, lang)})
	}

	// Home: the numbers of 7, 28 and 90 days against the days before.
	for _, window := range []int{7, 28, 90} {
		v.Periods = append(v.Periods, appPeriodOf(d, end, window, L, lang))
	}

	// The score of each part.
	if c.Scores.Overall > 0 {
		v.Overall = fmtDec(c.Scores.Overall, lang)
		for _, e := range []struct {
			key string
			val float64
		}{{"title", c.Scores.Title}, {"thumbnail", c.Scores.Thumbnail}, {"description", c.Scores.Description}, {"tags", c.Scores.Tags}, {"links", c.Scores.Links}} {
			if e.val > 0 {
				v.Scores = append(v.Scores, appScore{Label: L[e.key], Value: fmtDec(e.val, lang), Class: scoreClass(e.val), Width: e.val * 10})
			}
		}
	}

	// Alerts and changes in one feed, and the changes in detail.
	for _, a := range d.Alerts {
		class := "warn"
		if a.Severity == "high" {
			class = "bad"
		} else if a.Kind == model.AlertABTest || a.Kind == model.AlertRevival {
			class = "info"
		}
		number, detail := alertNumber(a, L, lang)
		v.Feed = append(v.Feed, appFeedItem{Day: a.To, DayText: fmtDay(a.To, lang), Label: L[a.Kind], Number: number, Detail: detail, Class: class, Title: a.Title, Thumb: a.Thumbnail, Text: a.Message})
		if a.Kind != model.AlertRevival {
			v.Count++
		}
	}
	for _, r := range d.Results {
		verdict := r.Result.Verdict
		if r.Measuring {
			verdict = insights.VerdictWaiting
		}
		var names []string
		for _, f := range r.Fields {
			names = append(names, L[f])
		}
		fields := strings.Join(names, ", ")
		lines := resultLines(r.Result, L, lang)
		text := L[verdict]
		if !r.Measuring && verdict != insights.VerdictTooSmall {
			text += ": " + strings.Join(lines, " · ")
		}
		v.Feed = append(v.Feed, appFeedItem{Day: r.Day, DayText: fmtDay(r.Day, lang), Label: fmt.Sprintf(L["changed"], fields), Class: verdictClass(verdict), Title: r.Title, Thumb: r.Thumb, Text: text})

		ch := appChange{Title: r.Title, Thumb: r.Thumb, DayText: fmtDay(r.Day, lang), FieldText: fields, Verdict: L[verdict], Class: verdictClass(verdict), Lines: lines}
		if r.Measuring {
			ch.WindowText = fmt.Sprintf(L["measuring"], r.Result.AfterDays, r.Result.Window)
		} else {
			ch.WindowText = fmt.Sprintf(L["days"], r.Result.Window)
		}
		for _, it := range r.Items {
			ch.Items = append(ch.Items, appItem{Label: L[it.Field], Old: it.Old, New: it.New, IsLong: it.Field == "description", IsImage: it.Field == "thumbnail"})
		}
		v.Changes = append(v.Changes, ch)
	}
	sort.SliceStable(v.Feed, func(i, j int) bool { return v.Feed[i].Day > v.Feed[j].Day })
	if len(v.Feed) > 60 {
		v.Feed = v.Feed[:60]
	}
	v.Latest = v.Feed
	if len(v.Latest) > 3 {
		v.Latest = v.Latest[:3]
	}

	// All videos, with the numbers of 28 days.
	byVideo := map[string][]model.VideoDay{}
	for _, r := range d.Rows {
		byVideo[r.VideoID] = append(byVideo[r.VideoID], r)
	}
	from28 := end.AddDate(0, 0, -27).Format(day)
	counts := map[string]int{}
	views28 := map[string]int64{}
	list := make([]*appVideo, 0, len(d.Videos))
	for _, vid := range d.Videos {
		a := appVideoOf(vid, insights.Summarize(byVideo[vid.ID], from28, d.LastDay, 28), d.Reviews[vid.ID], L, lang)
		counts[a.Kind]++
		views28[a.Kind] += a.views
		list = append(list, a)
	}
	orderVideos(list)
	sort.SliceStable(list, func(i, j int) bool { return list[i].views > list[j].views })
	for _, a := range list {
		v.Videos = append(v.Videos, *a)
	}
	v.Filters = []appFilter{{"all", L["all"], len(list)}}
	for _, k := range [][2]string{{"long", "fLong"}, {"short", "short"}, {"live", "live"}} {
		if counts[k[0]] > 0 {
			v.Filters = append(v.Filters, appFilter{k[0], L[k[1]], counts[k[0]]})
		}
	}
	for _, s := range [][2]string{{"v", "sViews"}, {"w", "sFew"}, {"t", "sTotal"}, {"c", "sCTRh"}, {"d", "sCTRl"}, {"s", "sScoreH"}, {"u", "sScoreL"}, {"n", "sNew"}, {"o", "sOld"}} {
		v.Sorts = append(v.Sorts, appSort{s[0], L[s[1]]})
	}

	// Where the views come from: the whole channel, or the videos without it.
	content := d.Audience.Content
	if len(content) == 0 {
		for _, k := range [][2]string{{"long", "videoOnDemand"}, {"short", "shorts"}, {"live", "liveStream"}} {
			content = append(content, youtube.NamedViews{Name: k[1], Views: views28[k[0]]})
		}
	}
	kindOf := map[string]string{"videoOnDemand": "long", "shorts": "short", "liveStream": "live", "posts": "posts"}
	v.Split = namedBars(content, lang, func(name string) string {
		k := kindOf[name]
		if k == "" {
			return name
		}
		return L[k]
	})
	for i, name := range sortedNames(content) {
		if i >= len(v.Split) {
			break
		}
		k := kindOf[name.Name]
		if n := counts[k]; n > 0 {
			v.Split[i].Hint = fmt.Sprintf(L["perVideo"], n, fmtInt(views28[k]/int64(n), lang))
		}
		v.Split[i].Value += " · " + fmtInt(name.Views, lang)
	}

	v.Ranks = appRanks(d, byVideo, end, L, lang)
	from90 := end.AddDate(0, 0, -89).Format(day)
	best := BestThumbs(d.Videos, byVideo, from90, d.LastDay, appBestThumbs)
	v.Best = bestCells(best, lang)
	v.BestViews = bestCells(TopVideos(d.Videos, byVideo, from90, d.LastDay, appBestThumbs, false), lang)
	if len(best) > 0 {
		v.Keep = append([]string{L["keepLead"]}, thumbAdvice(best, d.Videos, L)...)
	}

	// Who watches.
	v.Age = ageBars(d.Audience.AgeGender)
	v.Gender = genderBars(d.Audience.AgeGender, L)
	v.Countries = countryBars(d.Audience.Countries, lang, L)
	name := func(s string) string { return appName(s, lang) }
	v.Traffic = namedBars(d.Audience.Traffic, lang, name)
	v.Devices = namedBars(d.Audience.Devices, lang, name)
	v.Subscr = namedBars(d.Audience.Subscribed, lang, name)

	var buf bytes.Buffer
	if err := appTpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// appSortMinImpressions: with fewer impressions in 28 days, a video does not
// count in the highest and lowest CTR. A CTR of 0% on 3 impressions says nothing.
const appSortMinImpressions = 100

// appBestThumbs is how many thumbnails the best lists show.
const appBestThumbs = 6

// thumbAdvice says what the best thumbnails have in common, from the measured
// facts of this channel's own thumbnails. It says nothing without a clear
// difference, or with too few other thumbnails to compare with.
func thumbAdvice(best []ResultVideo, videos []model.Video, L map[string]string) []string {
	top := map[string]bool{}
	for _, b := range best {
		top[b.ID] = true
	}
	var a, o []*model.ThumbMetrics
	for _, v := range videos {
		if v.Thumb == nil || v.IsShort || v.IsLive {
			continue
		}
		if top[v.ID] {
			a = append(a, v.Thumb)
		} else {
			o = append(o, v.Thumb)
		}
	}
	const minTop, minOthers = 3, 4
	if len(a) < minTop || len(o) < minOthers {
		return nil
	}
	share := func(list []*model.ThumbMetrics, has func(*model.ThumbMetrics) bool) (int, float64) {
		n := 0
		for _, t := range list {
			if has(t) {
				n++
			}
		}
		return n, float64(n) / float64(len(list))
	}
	mean := func(list []*model.ThumbMetrics, get func(*model.ThumbMetrics) float64) float64 {
		sum := 0.0
		for _, t := range list {
			sum += get(t)
		}
		return sum / float64(len(list))
	}
	var out []string
	yesNo := func(has func(*model.ThumbMetrics) bool, yes, no string) {
		const clearGap = 0.2
		n, sa := share(a, has)
		_, so := share(o, has)
		switch {
		case sa-so >= clearGap && sa >= 0.5:
			out = append(out, fmt.Sprintf(L[yes], n, len(a), int(so*100+0.5)))
		case so-sa >= clearGap && 1-sa >= 0.5:
			out = append(out, fmt.Sprintf(L[no], len(a)-n, len(a), int((1-so)*100+0.5)))
		}
	}
	yesNo(func(t *model.ThumbMetrics) bool { return t.FaceCount > 0 }, "tFace", "tNoFace")
	yesNo(func(t *model.ThumbMetrics) bool { return t.TextLines > 0 }, "tText", "tNoText")
	diff := func(get func(*model.ThumbMetrics) float64) float64 { return mean(a, get) - mean(o, get) }
	if d := diff(func(t *model.ThumbMetrics) float64 { return t.Brightness }); d >= 0.05 {
		out = append(out, L["tBright"])
	} else if d <= -0.05 {
		out = append(out, L["tDark"])
	}
	if diff(func(t *model.ThumbMetrics) float64 { return t.Saturation }) >= 0.05 {
		out = append(out, L["tColor"])
	}
	if diff(func(t *model.ThumbMetrics) float64 { return t.Contrast }) >= 0.03 {
		out = append(out, L["tContrast"])
	}
	if diff(func(t *model.ThumbMetrics) float64 { return t.Clutter }) <= -0.05 {
		out = append(out, L["tClean"])
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// sortedNames is the same order as namedBars, without the tiny rows.
func sortedNames(rows []youtube.NamedViews) []youtube.NamedViews {
	var total int64
	for _, r := range rows {
		total += r.Views
	}
	sorted := append([]youtube.NamedViews(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Views > sorted[j].Views })
	out := sorted[:0]
	for _, r := range sorted {
		if total > 0 && float64(r.Views)/float64(total)*100 >= 0.5 {
			out = append(out, r)
		}
	}
	return out
}

func appPeriodOf(d AppData, end time.Time, window int, L map[string]string, lang string) appPeriod {
	const day = "2006-01-02"
	from := end.AddDate(0, 0, -(window - 1)).Format(day)
	prevTo := end.AddDate(0, 0, -window).Format(day)
	prevFrom := end.AddDate(0, 0, -(2*window - 1)).Format(day)
	cur := insights.MergeChannel(insights.Summarize(d.ChannelRows, from, d.LastDay, window), insights.Summarize(d.Rows, from, d.LastDay, window), len(d.ChannelRows) > 0)
	prev := insights.MergeChannel(insights.Summarize(d.ChannelRows, prevFrom, prevTo, window), insights.Summarize(d.Rows, prevFrom, prevTo, window), len(d.ChannelRows) > 0)

	p := appPeriod{ID: fmt.Sprintf("%d", window), Label: L[fmt.Sprintf("p%d", window)], VsText: fmt.Sprintf(L["vs"], window), Lo: fmtDay(from, lang), Hi: fmtDay(d.LastDay, lang)}
	add := func(label, value string, a, b float64) {
		k := kpi{Label: label, Value: value}
		if prev.Days > 0 {
			k.Delta, k.Class = kpiDelta(a, b)
		}
		p.KPIs = append(p.KPIs, k)
	}
	add(L["views"], fmtInt(cur.Views, lang), float64(cur.Views), float64(prev.Views))
	if cur.HasReach {
		// YouTube gives impressions only from about 30 days before the first
		// connection. Part of a period is no fair base for a comparison.
		fair := reachDays(d.Rows, prevFrom, prevTo)*10 >= window*8
		base := func(x float64) float64 {
			if fair {
				return x
			}
			return 0
		}
		add(L["impressions"], fmtInt(cur.Impressions, lang), float64(cur.Impressions), base(float64(prev.Impressions)))
		add(L["ctr"], fmtShare(cur.CTR, lang), cur.CTR, base(prev.CTR))
	}
	add(L["watch"], fmtInt(int64(cur.WatchHours+0.5), lang), cur.WatchHours, prev.WatchHours)
	if cur.AvgViewDuration > 0 {
		add(L["avg"], fmtDuration(cur.AvgViewDuration), cur.AvgViewDuration, prev.AvgViewDuration)
	}
	if cur.AvgViewPercentage > 0 {
		add(L["avgPct"], fmt.Sprintf("%.0f%%", cur.AvgViewPercentage), cur.AvgViewPercentage, prev.AvgViewPercentage)
	}
	net := cur.SubscribersGained - cur.SubscribersLost
	add(L["subsNet"], signed(net, lang), float64(net), float64(prev.SubscribersGained-prev.SubscribersLost))
	if cur.Likes > 0 {
		add(L["likes"], fmtInt(cur.Likes, lang), float64(cur.Likes), float64(prev.Likes))
	}
	if cur.Comments > 0 {
		add(L["comments"], fmtInt(cur.Comments, lang), float64(cur.Comments), float64(prev.Comments))
	}
	if cur.Shares > 0 {
		add(L["shares"], fmtInt(cur.Shares, lang), float64(cur.Shares), float64(prev.Shares))
	}

	series := insights.SeriesWithChannel(d.ChannelRows, d.Rows, from, d.LastDay)
	var viewsVals, ctrVals []float64
	var peakV int64
	peakC := 0.0
	for _, s := range series {
		viewsVals = append(viewsVals, float64(s.Views))
		if s.Views > peakV {
			peakV = s.Views
		}
		if s.HasReach && s.Impressions > 0 {
			ctrVals = append(ctrVals, s.CTR)
			if s.CTR > peakC {
				peakC = s.CTR
			}
		}
	}
	p.ChartViews, p.PeakViews = lineChart(viewsVals), fmtInt(peakV, lang)
	p.ChartCTR, p.PeakCTR = lineChart(ctrVals), fmtShare(peakC, lang)
	return p
}

// reachDays counts the days of a period that have impressions.
func reachDays(rows []model.VideoDay, from, to string) int {
	days := map[string]bool{}
	for _, r := range rows {
		if r.Impressions != nil && r.Day >= from && r.Day <= to {
			days[r.Day] = true
		}
	}
	return len(days)
}

func appVideoOf(vid model.Video, s insights.Summary, review *model.RetentionReview, L map[string]string, lang string) *appVideo {
	kind := "long"
	switch {
	case vid.IsLive:
		kind = "live"
	case vid.IsShort:
		kind = "short"
	}
	a := &appVideo{ID: vid.ID, Title: vid.Title, Thumb: vid.ThumbnailURL, Kind: kind, KindLabel: L[kind], Views: fmtInt(s.Views, lang),
		Published: fmtFullDay(vid.PublishedAt, lang), views: s.Views, total: vid.Views, ctr: -1, score: -1, at: vid.PublishedAt}
	if vid.DurationSec > 0 {
		a.Duration = fmtDuration(float64(vid.DurationSec))
	}
	stat := func(label, value string) { a.Stats = append(a.Stats, appStat{label, value}) }
	stat(L["totalViews"], fmtInt(vid.Views, lang))
	if s.HasReach && s.Impressions > 0 {
		stat(L["impressions"], fmtInt(s.Impressions, lang))
		if kind != "short" {
			a.CTR = fmtShare(s.CTR, lang)
			stat(L["ctr"], a.CTR)
			if s.Impressions >= appSortMinImpressions {
				a.ctr = s.CTR
			}
		}
	}
	if s.AvgViewPercentage > 0 {
		a.Avg = fmt.Sprintf("%.0f%%", s.AvgViewPercentage)
		stat(L["avgPct"], a.Avg)
	}
	if s.AvgViewDuration > 0 {
		stat(L["avg"], fmtDuration(s.AvgViewDuration))
	}
	if s.WatchHours > 0 {
		stat(L["watch"], fmtDec(s.WatchHours, lang))
	}
	if s.Likes > 0 || vid.Likes > 0 {
		stat(L["likes"], fmtInt(max(s.Likes, vid.Likes), lang))
	}
	if s.Comments > 0 || vid.Comments > 0 {
		stat(L["comments"], fmtInt(max(s.Comments, vid.Comments), lang))
	}
	if s.Shares > 0 {
		stat(L["shares"], fmtInt(s.Shares, lang))
	}
	if s.SubscribersGained > 0 {
		stat(L["gained"], fmtInt(s.SubscribersGained, lang))
	}
	if a.Published != "" {
		stat(L["published"], a.Published)
	}
	if a.Duration != "" {
		stat(L["duration"], a.Duration)
	}
	if vid.Scores != nil && vid.Scores.Overall > 0 {
		a.score = vid.Scores.Overall
		a.Score, a.ScoreClass = fmtDec(a.score, lang), scoreClass(a.score)
		for _, e := range []struct {
			key string
			el  model.ElementScore
		}{{"title", vid.Scores.Title}, {"thumbnail", vid.Scores.Thumbnail}, {"description", vid.Scores.Description}, {"tags", vid.Scores.Tags}, {"links", vid.Scores.Links}} {
			if e.el.Available && e.el.Score > 0 {
				a.Elements = append(a.Elements, appScore{Label: L[e.key], Value: fmtDec(e.el.Score, lang), Class: scoreClass(e.el.Score), Width: e.el.Score * 10})
			}
		}
	}
	if review != nil && review.Summary != "" {
		a.Review = &appReview{Summary: review.Summary, Next: review.NextVideo}
	}
	return a
}

// orderVideos gives each video its place in each sorting. CSS uses the places,
// so the page can sort without a script. A video without data goes last.
func orderVideos(list []*appVideo) {
	places := func(less func(a, b *appVideo) bool) map[*appVideo]int {
		sorted := append([]*appVideo(nil), list...)
		sort.SliceStable(sorted, func(i, j int) bool { return less(sorted[i], sorted[j]) })
		out := make(map[*appVideo]int, len(sorted))
		for i, a := range sorted {
			out[a] = i
		}
		return out
	}
	high := func(get func(*appVideo) float64) map[*appVideo]int {
		return places(func(a, b *appVideo) bool { return get(a) > get(b) })
	}
	low := func(get func(*appVideo) float64) map[*appVideo]int {
		return places(func(a, b *appVideo) bool {
			x, y := get(a), get(b)
			if x < 0 || y < 0 {
				return x >= 0 && y < 0
			}
			return x < y
		})
	}
	ctr := func(a *appVideo) float64 { return a.ctr }
	score := func(a *appVideo) float64 { return a.score }
	v := places(func(a, b *appVideo) bool { return a.views > b.views })
	w := places(func(a, b *appVideo) bool { return a.views < b.views })
	t := places(func(a, b *appVideo) bool { return a.total > b.total })
	c, d := high(ctr), low(ctr)
	s, u := high(score), low(score)
	n := places(func(a, b *appVideo) bool { return a.at.After(b.at) })
	o := places(func(a, b *appVideo) bool { return a.at.Before(b.at) })
	for _, a := range list {
		a.Order = template.CSS(fmt.Sprintf("--v:%d;--w:%d;--t:%d;--c:%d;--d:%d;--s:%d;--u:%d;--n:%d;--o:%d", v[a], w[a], t[a], c[a], d[a], s[a], u[a], n[a], o[a]))
	}
}

// appRanks makes the highest and lowest lists of the main page (long videos).
func appRanks(d AppData, byVideo map[string][]model.VideoDay, end time.Time, L map[string]string, lang string) []appRankSet {
	const day, size = "2006-01-02", 3
	const minViewsAge = 7 * 24 * time.Hour
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	var long []model.Video
	for _, v := range d.Videos {
		if !v.IsShort && !v.IsLive {
			long = append(long, v)
		}
	}
	item := func(v model.Video, value string) appRankItem {
		return appRankItem{ID: v.ID, Title: v.Title, Thumb: v.ThumbnailURL, Value: value}
	}
	pick := func(list []model.Video, value func(model.Video) string) []appRankItem {
		var out []appRankItem
		for i, v := range list {
			if i >= size {
				break
			}
			out = append(out, item(v, value(v)))
		}
		return out
	}
	var sets []appRankSet

	// Views: the most in 28 days, the fewest among the newest uploads.
	from28 := end.AddDate(0, 0, -27).Format(day)
	views28 := func(v model.Video) int64 { return insights.Summarize(byVideo[v.ID], from28, d.LastDay, 0).Views }
	top := append([]model.Video(nil), long...)
	sort.SliceStable(top, func(i, j int) bool { return views28(top[i]) > views28(top[j]) })
	newest := append([]model.Video(nil), long...)
	sort.SliceStable(newest, func(i, j int) bool { return newest[i].PublishedAt.After(newest[j].PublishedAt) })
	var recent []model.Video
	for _, v := range newest {
		if now.Sub(v.PublishedAt) >= minViewsAge {
			recent = append(recent, v)
		}
		if len(recent) >= 30 {
			break
		}
	}
	sort.SliceStable(recent, func(i, j int) bool { return recent[i].Views < recent[j].Views })
	if len(top) > 0 {
		sets = append(sets, appRankSet{ID: "v", Label: L["rViews"], Hint: L["rViewsHint"],
			Top: pick(top, func(v model.Video) string { return fmtInt(views28(v), lang) }),
			Low: pick(recent, func(v model.Video) string { return fmtInt(v.Views, lang) })})
	}

	// CTR: only with enough impressions.
	from90 := end.AddDate(0, 0, -89).Format(day)
	var withCTR []model.Video
	ctrOf := map[string]float64{}
	for _, v := range long {
		s := insights.Summarize(byVideo[v.ID], from90, d.LastDay, 0)
		if s.HasReach && s.Impressions >= BestThumbMinImpressions {
			withCTR = append(withCTR, v)
			ctrOf[v.ID] = s.CTR
		}
	}
	if len(withCTR) > 0 {
		high := append([]model.Video(nil), withCTR...)
		sort.SliceStable(high, func(i, j int) bool { return ctrOf[high[i].ID] > ctrOf[high[j].ID] })
		lowest := append([]model.Video(nil), withCTR...)
		sort.SliceStable(lowest, func(i, j int) bool { return ctrOf[lowest[i].ID] < ctrOf[lowest[j].ID] })
		value := func(v model.Video) string { return fmtShare(ctrOf[v.ID], lang) }
		sets = append(sets, appRankSet{ID: "c", Label: L["rCTR"], Hint: L["rCTRHint"], Top: pick(high, value), Low: pick(lowest, value)})
	}

	// Score.
	var scored []model.Video
	for _, v := range long {
		if v.Scores != nil && v.Scores.Overall > 0 {
			scored = append(scored, v)
		}
	}
	if len(scored) > 0 {
		high := append([]model.Video(nil), scored...)
		sort.SliceStable(high, func(i, j int) bool { return high[i].Scores.Overall > high[j].Scores.Overall })
		lowest := append([]model.Video(nil), scored...)
		sort.SliceStable(lowest, func(i, j int) bool { return lowest[i].Scores.Overall < lowest[j].Scores.Overall })
		value := func(v model.Video) string { return fmtDec(v.Scores.Overall, lang) }
		sets = append(sets, appRankSet{ID: "s", Label: L["rScore"], Hint: L["rScoreHint"], Top: pick(high, value), Low: pick(lowest, value)})
	}
	return sets
}

const appCSSBase = `
:root{color-scheme:light dark;--bg:#f5f5f7;--card:#fff;--ink:#14141a;--ink2:#55555f;--muted:#8a8a94;--line:#e6e6ea;--accent:#7c5cff;--good:#0a8a3a;--bad:#d03b3b;--warn:#b87a00;--serious:#d9682f;--info:#2f6fd0;--track:#ececf0}
@media (prefers-color-scheme:dark){:root{--bg:#0d0d11;--card:#17171d;--ink:#f3f3f6;--ink2:#b8b8c2;--muted:#85858f;--line:#2a2a33;--good:#3ecf76;--bad:#f06a6a;--warn:#e5ad3a;--serious:#ee8f5c;--info:#6ea4f5;--track:#2a2a33}}
*{box-sizing:border-box;-webkit-tap-highlight-color:transparent}
html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.45 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;padding-bottom:calc(74px + env(safe-area-inset-bottom))}
input.tab{display:none}
a{color:inherit;text-decoration:none}
header.top{display:flex;align-items:center;gap:12px;padding:calc(14px + env(safe-area-inset-top)) 16px 10px;max-width:980px;margin:0 auto}
header.top img{width:46px;height:46px;border-radius:50%;object-fit:cover;flex:none}
header.top h1{margin:0;font-size:19px;line-height:1.2}
header.top .sub{font-size:12px;color:var(--muted)}
.strip{display:grid;grid-template-columns:repeat(auto-fit,minmax(70px,1fr));gap:8px;padding:0 12px 12px;max-width:980px;margin:0 auto}
.strip div{background:var(--card);border:1px solid var(--line);border-radius:12px;padding:8px 6px;text-align:center;min-width:0}
.strip b{display:block;font-size:15px;font-variant-numeric:tabular-nums;white-space:nowrap}
.strip span{display:block;font-size:10.5px;line-height:1.2;color:var(--muted)}
nav.tabs{position:fixed;left:0;right:0;bottom:0;z-index:5;display:grid;grid-template-columns:repeat(5,1fr);background:var(--card);border-top:1px solid var(--line);padding-bottom:env(safe-area-inset-bottom)}
nav.tabs label{display:flex;flex-direction:column;align-items:center;gap:2px;padding:9px 1px 8px;font-size:10.5px;color:var(--muted);cursor:pointer;position:relative;user-select:none}
nav.tabs svg{width:23px;height:23px;fill:none;stroke:currentColor;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round}
.badge{position:absolute;top:5px;left:calc(50% + 6px);min-width:17px;height:17px;padding:0 4px;border-radius:9px;background:var(--bad);color:#fff;font-size:10.5px;line-height:17px;font-weight:700;text-align:center}
main{max-width:980px;margin:0 auto;padding:0 12px}
.view,.pblock,.rblock{display:none}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:14px;margin:0 0 12px}
h2{font-size:16px;margin:4px 4px 10px}
.card h2{margin:0 0 10px}
.row{display:flex;align-items:center;justify-content:space-between;gap:10px}
.hint{font-size:12px;color:var(--muted);margin:2px 4px 10px}
.card .hint{margin:0 0 10px}
.seg{display:flex;gap:3px;background:var(--track);border-radius:11px;padding:3px;margin:0 0 12px}
.seg label{flex:1;text-align:center;padding:7px 4px;border-radius:9px;font-size:13px;font-weight:600;color:var(--ink2);cursor:pointer;white-space:nowrap;min-width:0}
.seg label small{font-weight:500;color:var(--muted);margin-left:3px}
.chips{display:flex;gap:6px;overflow-x:auto;padding:0 0 10px;margin:0 0 2px;scrollbar-width:none}
.chips::-webkit-scrollbar{display:none}
.chips label{flex:none;padding:6px 11px;border:1px solid var(--line);border-radius:999px;font-size:12.5px;color:var(--ink2);background:var(--card);cursor:pointer;white-space:nowrap}
.kpis{display:grid;grid-template-columns:repeat(2,1fr);gap:10px;margin:0 0 12px}
.kpi{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:11px 13px;min-width:0}
.kpi .l{font-size:12px;color:var(--ink2);line-height:1.25}
.kpi .v{font-size:21px;font-weight:700;line-height:1.3;font-variant-numeric:tabular-nums}
.kpi .d{font-size:12px;font-weight:600;min-height:17px}
.good{color:var(--good)}.bad{color:var(--bad)}.warn{color:var(--warn)}.serious{color:var(--serious)}.info{color:var(--info)}.flat{color:var(--muted)}
.charts{display:grid;gap:12px}
.chart{display:block;width:100%;height:100px}
.chart .area{fill:var(--accent);opacity:.14}
.chart .line{fill:none;stroke:var(--accent);stroke-width:2;vector-effect:non-scaling-stroke}
.axis{display:flex;justify-content:space-between;font-size:11.5px;color:var(--muted);margin-top:4px}
.peak{font-size:12px;color:var(--muted);font-weight:400}
.bar{display:grid;grid-template-columns:96px 1fr 34px;gap:8px;align-items:center;font-size:13px;margin:7px 0}
.track{height:7px;background:var(--track);border-radius:5px;overflow:hidden;display:block}
.fill{display:block;height:100%;border-radius:5px;background:currentColor}
.num{text-align:right;font-weight:700;font-variant-numeric:tabular-nums}
.big{font-size:26px;font-weight:700}
.see{font-size:13px;color:var(--accent);font-weight:600;cursor:pointer}
.abar{font-size:13px;margin:0 0 9px}
.abar .t{display:flex;justify-content:space-between;gap:8px}
.abar b{font-variant-numeric:tabular-nums;white-space:nowrap}
.abar .track{margin-top:3px;color:var(--accent)}
.abar .h{font-size:11.5px;color:var(--muted);margin-top:2px}
.item{display:grid;grid-template-columns:82px 1fr;gap:11px;padding:11px 0;border-top:1px solid var(--line)}
.item:first-of-type{border-top:0;padding-top:2px}
.item img,.vid img,.rk img{width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:9px;display:block;background:var(--track)}
.item .lab{font-size:12.5px;font-weight:700}
.item .numb{font-size:15px;font-weight:700;font-variant-numeric:tabular-nums}
.item .day{font-size:11.5px;color:var(--muted);font-weight:400;margin-left:5px}
.item .tt{font-size:13.5px;font-weight:600;margin-top:1px;overflow-wrap:anywhere}
.item .dt{font-size:12px;color:var(--ink2);margin-top:1px}
.item .tx{font-size:13px;color:var(--ink2);margin-top:3px;white-space:pre-line}
.line2{font-size:13px;color:var(--ink2)}
details{margin-top:7px;font-size:13px}
summary{color:var(--accent);font-weight:600;cursor:pointer;list-style:none}
summary::-webkit-details-marker{display:none}
.diff{margin-top:7px;border-left:3px solid var(--line);padding-left:9px}
.diff b{display:block;font-size:12px;color:var(--muted);font-weight:600;margin-top:6px}
.diff .o{color:var(--muted);white-space:pre-line;overflow-wrap:anywhere}
.diff .n{white-space:pre-line;overflow-wrap:anywhere}
.rks{display:grid;grid-template-columns:repeat(3,1fr);gap:9px;margin-bottom:10px}
.rk{min-width:0;display:block}
.rk .c{font-size:15px;font-weight:700;margin-top:4px;font-variant-numeric:tabular-nums}
.rk .t{font-size:11.5px;line-height:1.25;color:var(--ink2);display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
.sub2{font-size:12px;font-weight:700;color:var(--ink2);margin:2px 0 6px}
.best{display:grid;grid-template-columns:repeat(3,1fr);gap:10px}
.best>a{display:block;min-width:0}
.best .t{font-size:11.5px;line-height:1.25;color:var(--ink2);display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;margin-top:1px}
.bblock{display:none}
.keep{margin:12px 0 0;padding:10px 12px;border-radius:12px;background:var(--track);font-size:13px}
.keep b{display:block;margin-bottom:4px}
.keep ul{margin:0;padding-left:18px}
.keep li{margin:3px 0}
.best img{width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:9px;display:block;background:var(--track)}
.best .c{font-size:17px;font-weight:700;margin-top:5px;color:var(--good);font-variant-numeric:tabular-nums}
.best .i{font-size:11.5px;color:var(--muted)}
.list{display:flex;flex-direction:column;gap:8px}
.vid{display:grid;grid-template-columns:104px 1fr auto;gap:10px;background:var(--card);border:1px solid var(--line);border-radius:14px;padding:10px;min-width:0}
.vid .tt{font-size:13.5px;font-weight:600;line-height:1.3;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
.vid .st{font-size:12px;color:var(--ink2);margin-top:3px}
.vid .st b{color:var(--ink);font-variant-numeric:tabular-nums}
.vid .kd{font-size:11px;color:var(--muted);margin-top:2px}
.vid .b{min-width:0}
.vid details{grid-column:1/-1;margin-top:0}
.pill{font-size:13px;font-weight:700;font-variant-numeric:tabular-nums}
.dg{display:grid;grid-template-columns:repeat(2,1fr);gap:5px 14px;margin:8px 0}
.dg div{display:flex;justify-content:space-between;gap:8px;font-size:12.5px;border-bottom:1px dashed var(--line);padding-bottom:3px}
.dg span{color:var(--ink2)}
.dg b{font-variant-numeric:tabular-nums;white-space:nowrap}
.rv{margin-top:8px;font-size:12.5px;color:var(--ink2)}
.rv b{display:block;color:var(--ink);margin-top:5px}
.rv ol{margin:3px 0 0;padding-left:18px}
.empty{text-align:center;color:var(--muted);padding:26px 14px;font-size:14px}
footer{max-width:980px;margin:6px auto 0;padding:0 16px 14px;font-size:11.5px;color:var(--muted)}
@media (min-width:760px){
 body{padding-bottom:20px}
 header.top{padding-top:22px}
 .strip{grid-template-columns:repeat(4,1fr);padding:0 16px 14px}
 .strip b{font-size:19px}
 nav.tabs{position:sticky;top:0;bottom:auto;max-width:948px;margin:0 auto 14px;border:1px solid var(--line);border-radius:14px}
 nav.tabs label{flex-direction:row;justify-content:center;gap:8px;font-size:13.5px;padding:11px 4px}
 nav.tabs svg{width:19px;height:19px}
 .badge{position:static}
 main{padding:0 16px}
 .kpis{grid-template-columns:repeat(4,1fr)}
 .charts{grid-template-columns:1fr 1fr}
 .item{grid-template-columns:128px 1fr}
 .vid{grid-template-columns:170px 1fr auto;padding:12px}
 .dg{grid-template-columns:repeat(3,1fr)}
 .aud{display:grid;grid-template-columns:1fr 1fr;gap:12px}
 .aud .card{margin:0}
}
@media print{nav.tabs{display:none}body{padding:0}.view{display:block}}
`

// appCSS adds the rules of the radio buttons: tabs, periods, filters and sorting.
func appCSS() string {
	var b strings.Builder
	b.WriteString(appCSSBase)
	on := "background:var(--card);color:var(--ink);box-shadow:0 1px 3px rgba(0,0,0,.18)"
	for _, t := range []string{"home", "alerts", "changes", "videos", "audience"} {
		fmt.Fprintf(&b, "#t-%s:checked~main #v-%s{display:block}#t-%s:checked~nav label[for=t-%s]{color:var(--accent);font-weight:600}\n", t, t, t, t)
	}
	for _, p := range []string{"7", "28", "90"} {
		fmt.Fprintf(&b, "#p-%s:checked~.pblocks .p%s{display:block}#p-%s:checked~.seg label[for=p-%s]{%s}\n", p, p, p, p, on)
	}
	for _, x := range []string{"c", "v"} {
		fmt.Fprintf(&b, "#b-%s:checked~.bblocks .b%s{display:block}#b-%s:checked~.seg label[for=b-%s]{%s}\n", x, x, x, x, on)
	}
	for _, r := range []string{"v", "c", "s"} {
		fmt.Fprintf(&b, "#r-%s:checked~.rblocks .r%s{display:block}#r-%s:checked~.seg label[for=r-%s]{%s}\n", r, r, r, r, on)
	}
	for _, f := range []string{"long", "short", "live"} {
		fmt.Fprintf(&b, "#f-%s:checked~.list .vid:not(.%s){display:none}\n", f, f)
	}
	for _, f := range []string{"all", "long", "short", "live"} {
		fmt.Fprintf(&b, "#f-%s:checked~.seg label[for=f-%s]{%s}\n", f, f, on)
	}
	for _, s := range []string{"v", "w", "t", "c", "d", "s", "u", "n", "o"} {
		fmt.Fprintf(&b, "#s-%s:checked~.list .vid{order:var(--%s)}#s-%s:checked~.chips label[for=s-%s]{background:var(--accent);border-color:var(--accent);color:#fff}\n", s, s, s, s)
	}
	return b.String()
}

var appTpl = template.Must(template.New("app").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="theme-color" content="#7c5cff"><meta name="apple-mobile-web-app-capable" content="yes"><meta name="mobile-web-app-capable" content="yes"><meta name="referrer" content="no-referrer">
<title>{{.C.Title}} · ViewForge</title><style>` + appCSS() + `</style></head><body>
<input class="tab" type="radio" name="tab" id="t-home" checked><input class="tab" type="radio" name="tab" id="t-alerts"><input class="tab" type="radio" name="tab" id="t-changes"><input class="tab" type="radio" name="tab" id="t-videos"><input class="tab" type="radio" name="tab" id="t-audience">
<header class="top">{{if .C.AvatarURL}}<img src="{{.C.AvatarURL}}" alt="">{{end}}<div><h1>{{.C.Title}}</h1><div class="sub">{{.Until}}</div></div></header>
{{if .Strip}}<div class="strip">{{range .Strip}}<div><b>{{.Value}}</b><span>{{.Label}}</span></div>{{end}}</div>{{end}}
<nav class="tabs">
<label for="t-home">{{.Icons.home}}{{.L.home}}</label>
<label for="t-alerts">{{.Icons.alerts}}{{.L.alerts}}{{if .Count}}<span class="badge">{{.Count}}</span>{{end}}</label>
<label for="t-changes">{{.Icons.changes}}{{.L.changes}}</label>
<label for="t-videos">{{.Icons.videos}}{{.L.videos}}</label>
<label for="t-audience">{{.Icons.audience}}{{.L.audience}}</label>
</nav>
<main>

<section class="view" id="v-home">
<input class="tab" type="radio" name="p" id="p-7"><input class="tab" type="radio" name="p" id="p-28" checked><input class="tab" type="radio" name="p" id="p-90">
<div class="seg">{{range .Periods}}<label for="p-{{.ID}}">{{.Label}}</label>{{end}}</div>
<div class="pblocks">{{range .Periods}}<div class="pblock p{{.ID}}">
<p class="hint">{{.VsText}}</p>
<div class="kpis">{{range .KPIs}}<div class="kpi"><div class="l">{{.Label}}</div><div class="v">{{.Value}}</div><div class="d {{.Class}}">{{.Delta}}</div></div>{{end}}</div>
<div class="charts">
{{if .ChartViews}}<div class="card" style="margin:0"><div class="row"><h2 style="margin:0">{{$.L.chartViews}}</h2><span class="peak">{{$.L.peak}} {{.PeakViews}}</span></div>{{.ChartViews}}<div class="axis"><span>{{.Lo}}</span><span>{{.Hi}}</span></div></div>{{end}}
{{if .ChartCTR}}<div class="card" style="margin:0"><div class="row"><h2 style="margin:0">{{$.L.chartCTR}}</h2><span class="peak">{{$.L.peak}} {{.PeakCTR}}</span></div>{{.ChartCTR}}<div class="axis"><span>{{.Lo}}</span><span>{{.Hi}}</span></div></div>{{end}}
</div><div style="height:12px"></div>
</div>{{end}}</div>

<div class="card"><div class="row"><h2 style="margin:0">{{.L.latest}}</h2><label class="see" for="t-alerts">{{.L.seeAll}}</label></div>
{{if .Latest}}<div style="margin-top:8px">{{range .Latest}}<div class="item"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div><div class="lab {{.Class}}">{{.Label}}<span class="day">{{.DayText}}</span></div>{{if .Number}}<div class="numb {{.Class}}">{{.Number}}</div><div class="dt">{{.Detail}}</div>{{end}}<div class="tt">{{.Title}}</div></div></div>{{end}}</div>{{else}}<p class="empty">{{.L.noAlerts}}</p>{{end}}</div>

{{if .Split}}<div class="card"><h2 style="margin-bottom:2px">{{.L.split}}</h2><p class="hint">{{.L.splitHint}}</p>
{{range .Split}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span>{{if .Hint}}<div class="h">{{.Hint}}</div>{{end}}</div>{{end}}</div>{{end}}

{{if .Ranks}}<div class="card"><h2>{{.L.rank}}</h2>
<input class="tab" type="radio" name="r" id="r-v" checked><input class="tab" type="radio" name="r" id="r-c"><input class="tab" type="radio" name="r" id="r-s">
<div class="seg">{{range .Ranks}}<label for="r-{{.ID}}">{{.Label}}</label>{{end}}</div>
<div class="rblocks">{{range .Ranks}}<div class="rblock r{{.ID}}"><p class="hint">{{.Hint}}</p>
<div class="sub2 good">{{$.L.top}}</div><div class="rks">{{range .Top}}<a class="rk" href="https://youtu.be/{{.ID}}">{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}<div class="c good">{{.Value}}</div><div class="t">{{.Title}}</div></a>{{end}}</div>
{{if .Low}}<div class="sub2 bad">{{$.L.low}}</div><div class="rks">{{range .Low}}<a class="rk" href="https://youtu.be/{{.ID}}">{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}<div class="c bad">{{.Value}}</div><div class="t">{{.Title}}</div></a>{{end}}</div>{{end}}
</div>{{end}}</div></div>{{end}}

{{if or .Best .BestViews}}<div class="card"><h2 style="margin-bottom:2px">{{.L.best}}</h2><p class="hint">{{.L.best_hint}}</p>
<input class="tab" type="radio" name="b" id="b-c" checked><input class="tab" type="radio" name="b" id="b-v">
<div class="seg"><label for="b-c">{{.L.bestCTR}}</label><label for="b-v">{{.L.bestViews}}</label></div>
<div class="bblocks">
<div class="bblock bc"><div class="best">{{range .Best}}<a href="https://youtu.be/{{.ID}}">{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}<div class="c">{{.CTR}}</div><div class="i">{{.Impressions}} {{$.L.impr}}</div><div class="t">{{.Title}}</div></a>{{end}}</div></div>
<div class="bblock bv"><div class="best">{{range .BestViews}}<a href="https://youtu.be/{{.ID}}">{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}<div class="c">{{.Views}}</div><div class="i">{{$.L.views2}}{{if .CTR}} · CTR {{.CTR}}{{end}}</div><div class="t">{{.Title}}</div></a>{{end}}</div></div>
</div>
{{if .Keep}}<div class="keep"><b>{{.L.keep}}</b><ul>{{range .Keep}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
</div>{{end}}

{{if .Scores}}<div class="card"><div class="row"><h2 style="margin:0">{{.L.score}}</h2><span class="big">{{.Overall}}</span></div><p class="line2" style="margin:2px 0 8px;font-size:12px">{{.L.score_hint}}</p>
{{range .Scores}}<div class="bar"><span>{{.Label}}</span><span class="track {{.Class}}"><span class="fill" style="width:{{.Width}}%"></span></span><span class="num">{{.Value}}</span></div>{{end}}</div>{{end}}
</section>

<section class="view" id="v-alerts"><h2>{{.L.alerts}}</h2>
{{if .Feed}}<div class="card">{{range .Feed}}<div class="item"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div><div class="lab {{.Class}}">{{.Label}}<span class="day">{{.DayText}}</span></div>{{if .Number}}<div class="numb {{.Class}}">{{.Number}}</div><div class="dt">{{.Detail}}</div>{{end}}<div class="tt">{{.Title}}</div><div class="tx">{{.Text}}</div></div></div>{{end}}</div>{{else}}<div class="card empty">{{.L.noAlerts}}</div>{{end}}
</section>

<section class="view" id="v-changes"><h2>{{.L.changes}}</h2>
{{if .Changes}}<div class="card">{{range .Changes}}<div class="item"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div>
<div class="lab {{.Class}}">{{.Verdict}}<span class="day">{{.DayText}}</span></div><div class="tt">{{.Title}}</div><div class="line2">{{.FieldText}}</div>
{{range .Lines}}<div class="line2">{{.}}</div>{{end}}<div class="line2" style="color:var(--muted);font-size:12px">{{.WindowText}}</div>
{{if .Items}}<details><summary>{{$.L.show}}</summary>{{range .Items}}<div class="diff"><b>{{.Label}}</b>{{if .IsImage}}<div class="n">{{$.L.newThumb}}</div>{{else}}{{if .Old}}<div class="o">{{$.L.before}}: {{.Old}}</div>{{end}}<div class="n">{{$.L.after}}: {{.New}}</div>{{end}}</div>{{end}}</details>{{end}}
</div></div>{{end}}</div>{{else}}<div class="card empty">{{.L.noChanges}}</div>{{end}}
</section>

<section class="view" id="v-videos"><h2>{{.L.videos}}</h2>
{{if .Videos}}
<input class="tab" type="radio" name="f" id="f-all" checked><input class="tab" type="radio" name="f" id="f-long"><input class="tab" type="radio" name="f" id="f-short"><input class="tab" type="radio" name="f" id="f-live">
<input class="tab" type="radio" name="s" id="s-v" checked><input class="tab" type="radio" name="s" id="s-w"><input class="tab" type="radio" name="s" id="s-t"><input class="tab" type="radio" name="s" id="s-c"><input class="tab" type="radio" name="s" id="s-d"><input class="tab" type="radio" name="s" id="s-s"><input class="tab" type="radio" name="s" id="s-u"><input class="tab" type="radio" name="s" id="s-n"><input class="tab" type="radio" name="s" id="s-o">
<div class="seg">{{range .Filters}}<label for="f-{{.ID}}">{{.Label}}<small>{{.Count}}</small></label>{{end}}</div>
<div class="chips">{{range .Sorts}}<label for="s-{{.ID}}">{{.Label}}</label>{{end}}</div>
<p class="hint">{{.L.videoHint}}</p>
<div class="list">{{range .Videos}}<div class="vid {{.Kind}}" style="{{.Order}}">
<a href="https://youtu.be/{{.ID}}">{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</a>
<div class="b"><a class="tt" href="https://youtu.be/{{.ID}}">{{.Title}}</a><div class="st"><b>{{.Views}}</b> {{$.L.views28}}{{if .CTR}} · CTR <b>{{.CTR}}</b>{{end}}{{if .Avg}} · <b>{{.Avg}}</b>{{end}}</div><div class="kd">{{.KindLabel}}{{if .Published}} · {{.Published}}{{end}}</div></div>
{{if .Score}}<span class="pill {{.ScoreClass}}">{{.Score}}</span>{{else}}<span></span>{{end}}
<details><summary>{{$.L.more}}</summary><div class="dg">{{range .Stats}}<div><span>{{.Label}}</span><b>{{.Value}}</b></div>{{end}}</div>
{{range .Elements}}<div class="bar"><span>{{.Label}}</span><span class="track {{.Class}}"><span class="fill" style="width:{{.Width}}%"></span></span><span class="num">{{.Value}}</span></div>{{end}}
{{if .Review}}<div class="rv"><b>{{$.L.review}}</b>{{.Review.Summary}}{{if .Review.Next}}<b>{{$.L.nextVideo}}</b><ol>{{range .Review.Next}}<li>{{.}}</li>{{end}}</ol>{{end}}</div>{{end}}
</details></div>{{end}}</div>
{{else}}<div class="card empty">{{.L.noVideos}}</div>{{end}}
</section>

<section class="view" id="v-audience"><h2>{{.L.audience}}</h2><p class="hint">{{.L.audHint}}</p>
{{if or .Age .Countries .Traffic .Devices}}<div class="aud">
{{if .Traffic}}<div class="card"><h2>{{.L.traffic}}</h2>{{range .Traffic}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span></div>{{end}}</div>{{end}}
{{if .Age}}<div class="card"><h2>{{.L.age}}</h2>{{range .Age}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span></div>{{end}}</div>{{end}}
{{if .Gender}}<div class="card"><h2>{{.L.gender}}</h2>{{range .Gender}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span></div>{{end}}</div>{{end}}
{{if .Countries}}<div class="card"><h2>{{.L.countries}}</h2>{{range .Countries}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span></div>{{end}}</div>{{end}}
{{if .Devices}}<div class="card"><h2>{{.L.devices}}</h2>{{range .Devices}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span></div>{{end}}</div>{{end}}
{{if .Subscr}}<div class="card"><h2>{{.L.subShare}}</h2>{{range .Subscr}}<div class="abar"><div class="t"><span>{{.Label}}</span><b>{{.Value}}</b></div><span class="track"><span class="fill" style="width:{{.Width}}%"></span></span></div>{{end}}</div>{{end}}
</div>{{else}}<div class="card empty">{{.L.noAudience}}</div>{{end}}
</section>
</main>
<footer style="margin-top:12px">{{.L.note}}<br>{{.L.by}} {{.Agency}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}} · {{.L.made}} {{.Date}}</footer>
<script>addEventListener('change',function(e){if(e.target&&e.target.name==='tab')scrollTo(0,0)})</script>
</body></html>`))
