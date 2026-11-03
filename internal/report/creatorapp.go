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
)

// The creator app: one page for a creator, on a phone or a PC, that looks like
// an app. It has no server and needs no script (the tabs are pure CSS), so
// the agency can open it or send it as a file. It holds the numbers of this one
// channel and nothing about the agency's other clients.

// appMaxVideos is the most videos on the Videos tab.
const appMaxVideos = 100

// AppData is the input of the creator app.
type AppData struct {
	Creator *model.Creator
	Videos  []model.Video
	Rows    []model.VideoDay
	LastDay string
	Results []ResultRow   // the recent changes, with their results
	Alerts  []model.Alert // only what the creator may see
	Agency  string
	Email   string
	Website string
	Lang    string
	Now     time.Time
}

var appLabels = map[string]map[string]string{
	"en": {
		"home": "Home", "alerts": "Alerts", "changes": "Changes", "videos": "Videos",
		"until": "Data until %s", "period": "Last 28 days, against the 28 days before",
		"views": "Views", "impressions": "Impressions", "ctr": "Thumbnail CTR", "watch": "Watch hours", "avg": "Average view", "subs": "Net new subscribers",
		"best": "Your best thumbnails", "best_hint": "The highest CTR of the last 90 days. Keep what works in them for your next videos.", "impr": "impressions",
		"chart": "Views per day", "score": "ViewForge score", "score_hint": "How well the titles, thumbnails, descriptions, tags and links are optimized (1-10).",
		"title": "Title", "description": "Description", "tags": "Tags", "thumbnail": "Thumbnail", "links": "Links",
		"latest": "Latest", "seeAll": "See all", "noAlerts": "Nothing new. We let you know here when something needs attention.",
		"noChanges": "No changes yet. Each change that we publish on your channel appears here, with its result.",
		"noVideos":  "No video data yet.",
		"changed":   "We changed: %s", "improved": "Improved", "worse": "Worse", "no_change": "No clear change", "too_small": "Too little data", "waiting": "Still measuring",
		"ctr_drop": "CTR dropped", "low_ctr": "Low CTR", "ab_test": "A/B test idea", "revival": "Old video with room to grow",
		"before": "Before", "after": "After", "show": "See what changed", "newThumb": "New thumbnail", "days": "%d days before and after",
		"viewsDay": "Views per day", "measuring": "%d of %d days after the change so far", "views28": "views in 28 days", "short": "Short",
		"note": "The numbers come from the YouTube Analytics of your channel, about 2 days late. CTR and views also depend on other things, such as the topic, the season and the traffic of YouTube.",
		"by":   "From", "made": "Updated",
	},
	"el": {
		"home": "Αρχική", "alerts": "Ειδοποιήσεις", "changes": "Αλλαγές", "videos": "Βίντεο",
		"until": "Δεδομένα μέχρι %s", "period": "Τελευταίες 28 ημέρες, σε σχέση με τις 28 προηγούμενες",
		"views": "Προβολές", "impressions": "Εμφανίσεις", "ctr": "CTR thumbnail", "watch": "Ώρες προβολής", "avg": "Μέση προβολή", "subs": "Καθαροί νέοι συνδρομητές",
		"best": "Τα καλύτερα thumbnails σου", "best_hint": "Το υψηλότερο CTR των τελευταίων 90 ημερών. Κράτα ό,τι δουλεύει σε αυτά για τα επόμενα βίντεο.", "impr": "εμφανίσεις",
		"chart": "Προβολές ανά ημέρα", "score": "Βαθμός ViewForge", "score_hint": "Πόσο καλά είναι οι τίτλοι, τα thumbnails, οι περιγραφές, τα tags και τα links (1-10).",
		"title": "Τίτλος", "description": "Περιγραφή", "tags": "Tags", "thumbnail": "Thumbnail", "links": "Links",
		"latest": "Τελευταία", "seeAll": "Όλα", "noAlerts": "Τίποτα νέο. Θα το δεις εδώ όταν κάτι θέλει προσοχή.",
		"noChanges": "Καμία αλλαγή ακόμα. Κάθε αλλαγή που δημοσιεύουμε στο κανάλι σου εμφανίζεται εδώ, με το αποτέλεσμά της.",
		"noVideos":  "Δεν υπάρχουν ακόμα στοιχεία για τα βίντεο.",
		"changed":   "Αλλάξαμε: %s", "improved": "Βελτιώθηκε", "worse": "Χειροτέρεψε", "no_change": "Χωρίς καθαρή διαφορά", "too_small": "Λίγα δεδομένα", "waiting": "Μετράμε ακόμα",
		"ctr_drop": "Έπεσε το CTR", "low_ctr": "Χαμηλό CTR", "ab_test": "Ιδέα για A/B test", "revival": "Παλιό βίντεο με περιθώριο",
		"before": "Πριν", "after": "Μετά", "show": "Δες τι άλλαξε", "newThumb": "Νέο thumbnail", "days": "%d ημέρες πριν και μετά",
		"viewsDay": "Προβολές ανά ημέρα", "measuring": "%d από %d ημέρες μετά την αλλαγή μέχρι τώρα", "views28": "προβολές σε 28 ημέρες", "short": "Short",
		"note": "Οι αριθμοί είναι από το YouTube Analytics του καναλιού σου, με περίπου 2 ημέρες καθυστέρηση. Το CTR και οι προβολές εξαρτώνται και από άλλα πράγματα, όπως το θέμα, η εποχή και η κίνηση του YouTube.",
		"by":   "Από", "made": "Ενημέρωση",
	},
}

type appFeedItem struct {
	Day     string // sort key
	DayText string
	Label   string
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

type appVideo struct {
	ID, Title, Thumb, Views, CTR, Avg string
	Score                             string
	ScoreClass                        string
	IsShort                           bool
}

type appScore struct {
	Label, Value, Class string
	Width               float64
}

type appView struct {
	L        map[string]string
	Lang     string
	C        *model.Creator
	Until    string
	KPIs     []kpi
	Chart    template.HTML
	ChartLow string
	ChartEnd string
	Overall  string
	Scores   []appScore
	Best     []topCell
	Latest   []appFeedItem
	Feed     []appFeedItem
	Count    int
	Changes  []appChange
	Videos   []appVideo
	Agency   string
	Email    string
	Website  string
	Date     string
	Icons    map[string]template.HTML
}

var appIcons = map[string]template.HTML{
	"home":    `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 11l9-8 9 8v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/></svg>`,
	"alerts":  `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9a6 6 0 1 1 12 0c0 6 2.5 8 2.5 8h-17S6 15 6 9z"/><path d="M10 21a2 2 0 0 0 4 0"/></svg>`,
	"changes": `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z"/><path d="M13.5 6.5l4 4"/></svg>`,
	"videos":  `<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="3"/><path d="M10 9.5v5l4.5-2.5z"/></svg>`,
}

// appChart draws the views per day as an area chart (numbers only).
func appChart(points []insights.DayPoint) template.HTML {
	if len(points) < 2 {
		return ""
	}
	const w, h = 600.0, 120.0
	top := int64(1)
	for _, p := range points {
		if p.Views > top {
			top = p.Views
		}
	}
	var line strings.Builder
	for i, p := range points {
		x := float64(i) / float64(len(points)-1) * w
		y := h - float64(p.Views)/float64(top)*(h-6)
		fmt.Fprintf(&line, "%.1f,%.1f ", x, y)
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

// resultText writes the numbers of a change, for example "CTR 3,0% → 6,0%".
func resultLines(c insights.Comparison, L map[string]string, lang string) []string {
	var out []string
	if c.Metric == "ctr" {
		out = append(out, fmt.Sprintf("CTR %s → %s", fmtShare(c.Before.CTR, lang), fmtShare(c.After.CTR, lang)))
	}
	return append(out, fmt.Sprintf("%s %s → %s", L["viewsDay"], fmtInt(int64(c.Before.ViewsPerDay+0.5), lang), fmtInt(int64(c.After.ViewsPerDay+0.5), lang)))
}

// RenderCreatorApp builds the creator app page.
func RenderCreatorApp(d AppData) ([]byte, error) {
	lang := normLang(d.Lang)
	L := appLabels[lang]
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	c := d.Creator
	v := appView{L: L, Lang: lang, C: c, Agency: d.Agency, Email: d.Email, Website: d.Website, Icons: appIcons,
		Date:  fmt.Sprintf("%d %s %d", now.Day(), monthShort[lang][now.Month()-1], now.Year()),
		Until: fmt.Sprintf("%s · %s %d %s, %02d:%02d", fmt.Sprintf(L["until"], fmtDay(d.LastDay, lang)), L["made"], now.Day(), monthShort[lang][now.Month()-1], now.Hour(), now.Minute())}

	// Home: the last 28 days.
	end, err := time.Parse("2006-01-02", d.LastDay)
	if err != nil {
		return nil, fmt.Errorf("creator app: last day %q: %w", d.LastDay, err)
	}
	const day = "2006-01-02"
	const window = 28
	from := end.AddDate(0, 0, -(window - 1)).Format(day)
	cur := insights.Summarize(d.Rows, from, d.LastDay, window)
	prev := insights.Summarize(d.Rows, end.AddDate(0, 0, -(2*window-1)).Format(day), end.AddDate(0, 0, -window).Format(day), window)
	add := func(label, value string, a, b float64) {
		k := kpi{Label: label, Value: value}
		k.Delta, k.Class = kpiDelta(a, b)
		v.KPIs = append(v.KPIs, k)
	}
	add(L["views"], fmtInt(cur.Views, lang), float64(cur.Views), float64(prev.Views))
	if cur.HasReach {
		add(L["impressions"], fmtInt(cur.Impressions, lang), float64(cur.Impressions), float64(prev.Impressions))
		add(L["ctr"], fmtShare(cur.CTR, lang), cur.CTR, prev.CTR)
	}
	add(L["watch"], fmtInt(int64(cur.WatchHours+0.5), lang), cur.WatchHours, prev.WatchHours)
	if cur.AvgViewDuration > 0 {
		add(L["avg"], fmtDuration(cur.AvgViewDuration), cur.AvgViewDuration, prev.AvgViewDuration)
	}
	net := cur.SubscribersGained - cur.SubscribersLost
	add(L["subs"], signed(net, lang), float64(net), float64(prev.SubscribersGained-prev.SubscribersLost))

	series := insights.Series(d.Rows, from, d.LastDay)
	v.Chart = appChart(series)
	if len(series) > 1 {
		v.ChartLow, v.ChartEnd = fmtDay(series[0].Day, lang), fmtDay(series[len(series)-1].Day, lang)
	}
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
		v.Feed = append(v.Feed, appFeedItem{Day: a.To, DayText: fmtDay(a.To, lang), Label: L[a.Kind], Class: class, Title: a.Title, Thumb: a.Thumbnail, Text: a.Message})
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
	if len(v.Feed) > 40 {
		v.Feed = v.Feed[:40]
	}
	v.Count = len(d.Alerts)
	v.Latest = v.Feed
	if len(v.Latest) > 3 {
		v.Latest = v.Latest[:3]
	}

	byVideo := map[string][]model.VideoDay{}
	for _, r := range d.Rows {
		byVideo[r.VideoID] = append(byVideo[r.VideoID], r)
	}
	v.Best = bestCells(BestThumbs(d.Videos, byVideo, end.AddDate(0, 0, -89).Format(day), d.LastDay, 3), lang)

	// Videos: the most viewed of the last 28 days.
	type ranked struct {
		v model.Video
		s insights.Summary
	}
	var list []ranked
	for _, vid := range d.Videos {
		s := insights.Summarize(byVideo[vid.ID], from, d.LastDay, window)
		if s.Views > 0 {
			list = append(list, ranked{vid, s})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].s.Views > list[j].s.Views })
	if len(list) > appMaxVideos {
		list = list[:appMaxVideos]
	}
	for _, r := range list {
		a := appVideo{ID: r.v.ID, Title: r.v.Title, Thumb: r.v.ThumbnailURL, Views: fmtInt(r.s.Views, lang), IsShort: r.v.IsShort}
		if r.s.HasReach && r.s.Impressions > 0 && !r.v.IsShort {
			a.CTR = fmtShare(r.s.CTR, lang)
		}
		if r.s.AvgViewPercentage > 0 {
			a.Avg = fmt.Sprintf("%.0f%%", r.s.AvgViewPercentage)
		}
		if r.v.Scores != nil && r.v.Scores.Overall > 0 {
			a.Score, a.ScoreClass = fmtDec(r.v.Scores.Overall, lang), scoreClass(r.v.Scores.Overall)
		}
		v.Videos = append(v.Videos, a)
	}

	var buf bytes.Buffer
	if err := appTpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const appCSS = `
:root{color-scheme:light dark;--bg:#f5f5f7;--card:#fff;--ink:#14141a;--ink2:#55555f;--muted:#8a8a94;--line:#e6e6ea;--accent:#7c5cff;--good:#0a8a3a;--bad:#d03b3b;--warn:#b87a00;--serious:#d9682f;--info:#2f6fd0;--track:#ececf0}
@media (prefers-color-scheme:dark){:root{--bg:#0d0d11;--card:#17171d;--ink:#f3f3f6;--ink2:#b8b8c2;--muted:#85858f;--line:#2a2a33;--good:#3ecf76;--bad:#f06a6a;--warn:#e5ad3a;--serious:#ee8f5c;--info:#6ea4f5;--track:#2a2a33}}
*{box-sizing:border-box;-webkit-tap-highlight-color:transparent}
html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.45 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;padding-bottom:calc(74px + env(safe-area-inset-bottom))}
input.tab{display:none}
header.top{display:flex;align-items:center;gap:12px;padding:calc(14px + env(safe-area-inset-top)) 16px 12px;max-width:860px;margin:0 auto}
header.top img{width:46px;height:46px;border-radius:50%;object-fit:cover;flex:none}
header.top h1{margin:0;font-size:19px;line-height:1.2}
header.top .sub{font-size:12.5px;color:var(--muted)}
nav.tabs{position:fixed;left:0;right:0;bottom:0;z-index:5;display:grid;grid-template-columns:repeat(4,1fr);background:var(--card);border-top:1px solid var(--line);padding-bottom:env(safe-area-inset-bottom)}
nav.tabs label{display:flex;flex-direction:column;align-items:center;gap:2px;padding:9px 2px 8px;font-size:11px;color:var(--muted);cursor:pointer;position:relative;user-select:none}
nav.tabs svg{width:23px;height:23px;fill:none;stroke:currentColor;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round}
.badge{position:absolute;top:5px;left:calc(50% + 6px);min-width:17px;height:17px;padding:0 4px;border-radius:9px;background:var(--bad);color:#fff;font-size:10.5px;line-height:17px;font-weight:700;text-align:center}
main{max-width:860px;margin:0 auto;padding:0 12px}
.view{display:none}
#t-home:checked~main #v-home,#t-alerts:checked~main #v-alerts,#t-changes:checked~main #v-changes,#t-videos:checked~main #v-videos{display:block}
#t-home:checked~nav label[for=t-home],#t-alerts:checked~nav label[for=t-alerts],#t-changes:checked~nav label[for=t-changes],#t-videos:checked~nav label[for=t-videos]{color:var(--accent);font-weight:600}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:14px;margin:0 0 12px}
h2{font-size:16px;margin:4px 4px 10px}
.card h2{margin:0 0 10px}
.row{display:flex;align-items:center;justify-content:space-between;gap:10px}
.hint{font-size:12px;color:var(--muted);margin:4px 4px 10px}
.kpis{display:grid;grid-template-columns:repeat(2,1fr);gap:10px;margin:0 0 12px}
.kpi{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:11px 13px}
.kpi .l{font-size:12px;color:var(--ink2)}
.kpi .v{font-size:22px;font-weight:700;line-height:1.3;font-variant-numeric:tabular-nums}
.kpi .d{font-size:12px;font-weight:600;min-height:17px}
.good{color:var(--good)}.bad{color:var(--bad)}.warn{color:var(--warn)}.serious{color:var(--serious)}.info{color:var(--info)}.flat{color:var(--muted)}
.chart{display:block;width:100%;height:110px}
.chart .area{fill:var(--accent);opacity:.14}
.chart .line{fill:none;stroke:var(--accent);stroke-width:2;vector-effect:non-scaling-stroke}
.axis{display:flex;justify-content:space-between;font-size:11.5px;color:var(--muted);margin-top:4px}
.bar{display:grid;grid-template-columns:96px 1fr 34px;gap:8px;align-items:center;font-size:13px;margin:7px 0}
.track{height:7px;background:var(--track);border-radius:5px;overflow:hidden}
.fill{display:block;height:100%;border-radius:5px;background:currentColor}
.num{text-align:right;font-weight:700;font-variant-numeric:tabular-nums}
.big{font-size:26px;font-weight:700}
.see{font-size:13px;color:var(--accent);font-weight:600;cursor:pointer}
.item{display:grid;grid-template-columns:82px 1fr;gap:11px;padding:11px 0;border-top:1px solid var(--line)}
.item:first-of-type{border-top:0;padding-top:2px}
.item img,.vid img{width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:9px;display:block;background:var(--track)}
.item .lab{font-size:12.5px;font-weight:700}
.item .day{font-size:11.5px;color:var(--muted);font-weight:400;margin-left:5px}
.item .tt{font-size:13.5px;font-weight:600;margin-top:1px;overflow-wrap:anywhere}
.item .tx{font-size:13px;color:var(--ink2);margin-top:3px;white-space:pre-line}
.line2{font-size:13px;color:var(--ink2)}
details{margin-top:7px;font-size:13px}
summary{color:var(--accent);font-weight:600;cursor:pointer;list-style:none}
summary::-webkit-details-marker{display:none}
.diff{margin-top:7px;border-left:3px solid var(--line);padding-left:9px}
.diff b{display:block;font-size:12px;color:var(--muted);font-weight:600;margin-top:6px}
.diff .o{color:var(--muted);white-space:pre-line;overflow-wrap:anywhere}
.diff .n{white-space:pre-line;overflow-wrap:anywhere}
.vid{display:grid;grid-template-columns:110px 1fr auto;gap:11px;align-items:center;padding:10px 0;border-top:1px solid var(--line);color:inherit;text-decoration:none}
.vid:first-of-type{border-top:0;padding-top:2px}
.vid .tt{font-size:13.5px;font-weight:600;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
.vid .st{font-size:12px;color:var(--ink2);margin-top:2px}
.pill{font-size:13px;font-weight:700;font-variant-numeric:tabular-nums}
.best{display:grid;grid-template-columns:repeat(3,1fr);gap:10px}
.best img{width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:9px;display:block;background:var(--track)}
.best .c{font-size:17px;font-weight:700;margin-top:5px;color:var(--good);font-variant-numeric:tabular-nums}
.best .i{font-size:11.5px;color:var(--muted)}
.empty{text-align:center;color:var(--muted);padding:26px 14px;font-size:14px}
footer{max-width:860px;margin:6px auto 0;padding:0 16px 14px;font-size:11.5px;color:var(--muted)}
@media (min-width:760px){
 body{padding-bottom:20px}
 header.top{padding-top:22px}
 nav.tabs{position:sticky;top:0;bottom:auto;max-width:860px;margin:0 auto 14px;border:1px solid var(--line);border-radius:14px;grid-template-columns:repeat(4,1fr)}
 nav.tabs label{flex-direction:row;justify-content:center;gap:8px;font-size:13.5px;padding:11px 4px}
 nav.tabs svg{width:19px;height:19px}
 .badge{position:static}
 main{padding:0 16px}
 .kpis{grid-template-columns:repeat(3,1fr)}
 .item{grid-template-columns:128px 1fr}
 .vid{grid-template-columns:150px 1fr auto}
}
@media print{nav.tabs{display:none}body{padding:0}.view{display:block}}
`

var appTpl = template.Must(template.New("app").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="theme-color" content="#7c5cff"><meta name="apple-mobile-web-app-capable" content="yes"><meta name="mobile-web-app-capable" content="yes"><meta name="referrer" content="no-referrer">
<title>{{.C.Title}} · ViewForge</title><style>` + appCSS + `</style></head><body>
<input class="tab" type="radio" name="tab" id="t-home" checked><input class="tab" type="radio" name="tab" id="t-alerts"><input class="tab" type="radio" name="tab" id="t-changes"><input class="tab" type="radio" name="tab" id="t-videos">
<header class="top">{{if .C.AvatarURL}}<img src="{{.C.AvatarURL}}" alt="">{{end}}<div><h1>{{.C.Title}}</h1><div class="sub">{{.Until}}</div></div></header>
<nav class="tabs">
<label for="t-home">{{.Icons.home}}{{.L.home}}</label>
<label for="t-alerts">{{.Icons.alerts}}{{.L.alerts}}{{if .Count}}<span class="badge">{{.Count}}</span>{{end}}</label>
<label for="t-changes">{{.Icons.changes}}{{.L.changes}}</label>
<label for="t-videos">{{.Icons.videos}}{{.L.videos}}</label>
</nav>
<main>
<section class="view" id="v-home">
<p class="hint">{{.L.period}}</p>
<div class="kpis">{{range .KPIs}}<div class="kpi"><div class="l">{{.Label}}</div><div class="v">{{.Value}}</div><div class="d {{.Class}}">{{.Delta}}</div></div>{{end}}</div>
{{if .Chart}}<div class="card"><h2>{{.L.chart}}</h2>{{.Chart}}<div class="axis"><span>{{.ChartLow}}</span><span>{{.ChartEnd}}</span></div></div>{{end}}
<div class="card"><div class="row"><h2 style="margin:0">{{.L.latest}}</h2><label class="see" for="t-alerts">{{.L.seeAll}}</label></div>
{{if .Latest}}<div style="margin-top:8px">{{range .Latest}}<div class="item"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div><div class="lab {{.Class}}">{{.Label}}<span class="day">{{.DayText}}</span></div><div class="tt">{{.Title}}</div></div></div>{{end}}</div>{{else}}<p class="empty">{{.L.noAlerts}}</p>{{end}}</div>
{{if .Best}}<div class="card"><h2 style="margin-bottom:2px">{{.L.best}}</h2><p class="line2" style="margin:0 0 9px;font-size:12px">{{.L.best_hint}}</p><div class="best">{{range .Best}}<div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}<div class="c">{{.CTR}}</div><div class="i">{{.Impressions}} {{$.L.impr}}</div></div>{{end}}</div></div>{{end}}
{{if .Scores}}<div class="card"><div class="row"><h2 style="margin:0">{{.L.score}}</h2><span class="big">{{.Overall}}</span></div><p class="line2" style="margin:2px 0 8px;font-size:12px">{{.L.score_hint}}</p>
{{range .Scores}}<div class="bar"><span>{{.Label}}</span><span class="track {{.Class}}"><span class="fill" style="width:{{.Width}}%"></span></span><span class="num">{{.Value}}</span></div>{{end}}</div>{{end}}
</section>
<section class="view" id="v-alerts"><h2>{{.L.alerts}}</h2>
{{if .Feed}}<div class="card">{{range .Feed}}<div class="item"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div><div class="lab {{.Class}}">{{.Label}}<span class="day">{{.DayText}}</span></div><div class="tt">{{.Title}}</div><div class="tx">{{.Text}}</div></div></div>{{end}}</div>{{else}}<div class="card empty">{{.L.noAlerts}}</div>{{end}}
</section>
<section class="view" id="v-changes"><h2>{{.L.changes}}</h2>
{{if .Changes}}<div class="card">{{range .Changes}}<div class="item"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div>
<div class="lab {{.Class}}">{{.Verdict}}<span class="day">{{.DayText}}</span></div><div class="tt">{{.Title}}</div><div class="line2">{{.FieldText}}</div>
{{range .Lines}}<div class="line2">{{.}}</div>{{end}}<div class="line2" style="color:var(--muted);font-size:12px">{{.WindowText}}</div>
{{if .Items}}<details><summary>{{$.L.show}}</summary>{{range .Items}}<div class="diff"><b>{{.Label}}</b>{{if .IsImage}}<div class="n">{{$.L.newThumb}}</div>{{else}}{{if .Old}}<div class="o">{{$.L.before}}: {{.Old}}</div>{{end}}<div class="n">{{$.L.after}}: {{.New}}</div>{{end}}</div>{{end}}</details>{{end}}
</div></div>{{end}}</div>{{else}}<div class="card empty">{{.L.noChanges}}</div>{{end}}
</section>
<section class="view" id="v-videos"><h2>{{.L.videos}}</h2>
{{if .Videos}}<div class="card">{{range .Videos}}<a class="vid" href="https://youtu.be/{{.ID}}"><div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" loading="lazy">{{end}}</div><div><div class="tt">{{.Title}}</div><div class="st">{{.Views}} {{$.L.views28}}{{if .CTR}} · CTR {{.CTR}}{{end}}{{if .Avg}} · {{.Avg}}{{end}}{{if .IsShort}} · {{$.L.short}}{{end}}</div></div>{{if .Score}}<span class="pill {{.ScoreClass}}">{{.Score}}</span>{{end}}</a>{{end}}</div>{{else}}<div class="card empty">{{.L.noVideos}}</div>{{end}}
</section>
</main>
<footer>{{.L.note}}<br>{{.L.by}} {{.Agency}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}} · {{.L.made}} {{.Date}}</footer>
<script>addEventListener('change',function(){scrollTo(0,0)})</script>
</body></html>`))
