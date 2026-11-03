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

// The monthly results report: what the agency changed, and the real numbers
// before and after each change, for the creator. All numbers come from the
// YouTube Analytics of this one channel.

// ResultItem is one changed field, with the text before and after.
type ResultItem struct {
	Field    string
	Old, New string
}

// ResultRow is one day of changes on one video, with its measured result.
type ResultRow struct {
	VideoID string
	Title   string
	Thumb   string
	Day     string
	Fields  []string // title | description | tags | thumbnail
	// OldTitle and NewTitle are set when the title changed.
	OldTitle string
	NewTitle string
	Items    []ResultItem
	// Result is the longest finished window (28 days, else 7). Measuring is
	// true when no window has finished.
	Result    insights.Comparison
	Measuring bool
}

// ResultVideo is a row of the most viewed videos.
type ResultVideo struct {
	ID          string
	Title       string
	Thumb       string
	Views       int64
	CTR         float64
	HasCTR      bool
	Impressions int64
}

// BestThumbMinImpressions: with fewer impressions, a high CTR can be chance.
const BestThumbMinImpressions = 200

// BestThumbs returns the long videos with the highest thumbnail CTR in a
// period. All numbers come from this one channel.
func BestThumbs(videos []model.Video, byVideo map[string][]model.VideoDay, from, to string, n int) []ResultVideo {
	var out []ResultVideo
	for _, v := range videos {
		if v.IsShort {
			continue
		}
		s := insights.Summarize(byVideo[v.ID], from, to, 0)
		if !s.HasReach || s.Impressions < BestThumbMinImpressions {
			continue
		}
		out = append(out, ResultVideo{ID: v.ID, Title: v.Title, Thumb: v.ThumbnailURL, Views: s.Views, CTR: s.CTR, HasCTR: true, Impressions: s.Impressions})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CTR > out[j].CTR })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ResultsData is the input of the results report.
type ResultsData struct {
	Creator  *model.Creator
	Month    string // 2026-10
	From, To string
	Current  insights.Summary
	Previous insights.Summary
	Rows     []ResultRow
	Top      []ResultVideo
	Best     []ResultVideo
	Next     []model.Alert
	Agency   string
	Email    string
	Website  string
	Lang     string
	Now      time.Time
}

// BuildResultRows groups the published changes by video and day, because
// changes of one day have one result. It keeps the changes made in the period
// and the changes whose 28 days of measurement end in the period.
func BuildResultRows(changes []model.Change, videos map[string]model.Video, byVideo map[string][]model.VideoDay, from, to, lastDay string) []ResultRow {
	in := func(day string) bool { return day >= from && day <= to }
	index := map[string]int{}
	var rows []ResultRow
	sorted := append([]model.Change(nil), changes...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	for _, ch := range sorted {
		if !ch.Published {
			continue
		}
		day := ch.At.UTC().Format("2006-01-02")
		end := ch.At.UTC().AddDate(0, 0, 28).Format("2006-01-02")
		if !in(day) && !in(end) {
			continue
		}
		key := ch.VideoID + "|" + day
		i, ok := index[key]
		if !ok {
			v := videos[ch.VideoID]
			r := ResultRow{VideoID: ch.VideoID, Title: v.Title, Thumb: v.ThumbnailURL, Day: day}
			if r.Title == "" {
				r.Title = ch.VideoID
			}
			vr := byVideo[ch.VideoID]
			month := insights.Compare(vr, ch, 28, lastDay)
			week := insights.Compare(vr, ch, 7, lastDay)
			switch {
			case month.Verdict != insights.VerdictWaiting:
				r.Result = month
			case week.Verdict != insights.VerdictWaiting:
				r.Result = week
			default:
				r.Result, r.Measuring = week, true
			}
			rows = append(rows, r)
			i = len(rows) - 1
			index[key] = i
		}
		r := &rows[i]
		seen := false
		for _, f := range r.Fields {
			seen = seen || f == ch.Field
		}
		if !seen {
			r.Fields = append(r.Fields, ch.Field)
			r.Items = append(r.Items, ResultItem{Field: ch.Field, Old: ch.OldValue, New: ch.NewValue})
		} else {
			// A second change of the field on the same day: keep the first
			// old text and the last new text.
			for k := range r.Items {
				if r.Items[k].Field == ch.Field {
					r.Items[k].New = ch.NewValue
				}
			}
		}
		if ch.Field == "title" {
			if r.OldTitle == "" {
				r.OldTitle = ch.OldValue
			}
			r.NewTitle = ch.NewValue
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Day > rows[j].Day })
	return rows
}

// TopVideos returns the most viewed videos in a period.
func TopVideos(videos []model.Video, byVideo map[string][]model.VideoDay, from, to string, n int, shorts bool) []ResultVideo {
	var out []ResultVideo
	for _, v := range videos {
		if v.IsShort && !shorts {
			continue
		}
		s := insights.Summarize(byVideo[v.ID], from, to, 0)
		if s.Views <= 0 {
			continue
		}
		out = append(out, ResultVideo{ID: v.ID, Title: v.Title, Thumb: v.ThumbnailURL, Views: s.Views, CTR: s.CTR, HasCTR: s.HasReach && s.Impressions > 0 && !v.IsShort, Impressions: s.Impressions})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Views > out[j].Views })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

var resultLabels = map[string]map[string]string{
	"en": {
		"kicker": "Monthly results report", "partial": "so far", "vs": "against the %d days before",
		"views": "Views", "impressions": "Impressions", "ctr": "Thumbnail CTR", "watch": "Watch hours", "avg": "Average view", "subs": "Net new subscribers",
		"changes": "What we changed and what it gave", "none": "We published no changes in this period.",
		"title": "Title", "description": "Description", "tags": "Tags", "thumbnail": "Thumbnail",
		"improved": "Improved", "worse": "Worse", "no_change": "No clear change", "too_small": "Too little data", "waiting": "Still measuring",
		"days": "%d days before and after", "viewsDay": "Views per day", "measuring": "%d of %d days after the change so far",
		"oldTitle": "Before", "newTitle": "After", "top": "Most viewed videos", "best": "Best thumbnails by CTR", "impr": "impressions", "video": "Video", "next": "What we look at next",
		"nextNone": "Nothing needs attention now.", "ctr_drop": "CTR dropped", "low_ctr": "Low CTR", "ab_test": "A/B test idea", "revival": "Old video with room to grow",
		"note": "The numbers come from the YouTube Analytics of this channel. Each change is compared with the same number of days before it (the day of the change does not count). \"Improved\" and \"Worse\" need a difference with 95% statistical significance. CTR and views also depend on other things, such as the topic, the season and the traffic of YouTube.",
		"by":   "Prepared by", "generated": "Generated",
	},
	"el": {
		"kicker": "Μηνιαία αναφορά αποτελεσμάτων", "partial": "μέχρι τώρα", "vs": "σε σχέση με τις %d προηγούμενες ημέρες",
		"views": "Προβολές", "impressions": "Εμφανίσεις", "ctr": "CTR thumbnail", "watch": "Ώρες προβολής", "avg": "Μέση προβολή", "subs": "Καθαροί νέοι συνδρομητές",
		"changes": "Τι αλλάξαμε και τι έφερε", "none": "Αυτή την περίοδο δεν δημοσιεύσαμε αλλαγές.",
		"title": "Τίτλος", "description": "Περιγραφή", "tags": "Tags", "thumbnail": "Thumbnail",
		"improved": "Βελτιώθηκε", "worse": "Χειροτέρεψε", "no_change": "Χωρίς καθαρή διαφορά", "too_small": "Λίγα δεδομένα", "waiting": "Μετράμε ακόμα",
		"days": "%d ημέρες πριν και μετά", "viewsDay": "Προβολές ανά ημέρα", "measuring": "%d από %d ημέρες μετά την αλλαγή μέχρι τώρα",
		"oldTitle": "Πριν", "newTitle": "Μετά", "top": "Τα βίντεο με τις περισσότερες προβολές", "best": "Τα καλύτερα thumbnails σε CTR", "impr": "εμφανίσεις", "video": "Βίντεο", "next": "Τι κοιτάμε στη συνέχεια",
		"nextNone": "Τώρα δεν υπάρχει κάτι που θέλει προσοχή.", "ctr_drop": "Έπεσε το CTR", "low_ctr": "Χαμηλό CTR", "ab_test": "Ιδέα για A/B test", "revival": "Παλιό βίντεο με περιθώριο",
		"note": "Οι αριθμοί είναι από το YouTube Analytics του καναλιού. Κάθε αλλαγή συγκρίνεται με τις ίδιες ημέρες πριν από αυτή (η ημέρα της αλλαγής δεν μετράει). «Βελτιώθηκε» και «Χειροτέρεψε» σημαίνουν διαφορά με στατιστική σημασία 95%. Το CTR και οι προβολές εξαρτώνται και από άλλα πράγματα, όπως το θέμα, η εποχή και η κίνηση του YouTube.",
		"by":   "Από", "generated": "Δημιουργήθηκε",
	},
}

var monthNames = map[string][]string{
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	"el": {"Ιανουάριος", "Φεβρουάριος", "Μάρτιος", "Απρίλιος", "Μάιος", "Ιούνιος", "Ιούλιος", "Αύγουστος", "Σεπτέμβριος", "Οκτώβριος", "Νοέμβριος", "Δεκέμβριος"},
}

var monthShort = map[string][]string{
	"en": {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"el": {"Ιαν", "Φεβ", "Μαρ", "Απρ", "Μαΐ", "Ιουν", "Ιουλ", "Αυγ", "Σεπ", "Οκτ", "Νοε", "Δεκ"},
}

func normLang(lang string) string {
	if lang == "el" {
		return "el"
	}
	return "en"
}

// fmtInt writes 12345 as 12.345 (el) or 12,345 (en).
func fmtInt(n int64, lang string) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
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
	if neg {
		return "−" + b.String()
	}
	return b.String()
}

// fmtDec writes a number with one decimal.
func fmtDec(x float64, lang string) string {
	s := fmt.Sprintf("%.1f", x)
	if lang == "el" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func fmtShare(x float64, lang string) string { return fmtDec(x*100, lang) + "%" }

// fmtDay writes 2026-10-12 as "12 Oct".
func fmtDay(day, lang string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return fmt.Sprintf("%d %s", t.Day(), monthShort[lang][t.Month()-1])
}

func fmtDuration(sec float64) string {
	s := int(sec + 0.5)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

type kpi struct {
	Label, Value, Delta, Class string
}

// kpiDelta writes the change against the earlier period.
func kpiDelta(cur, prev float64) (string, string) {
	if prev <= 0 {
		return "", ""
	}
	d := (cur/prev - 1) * 100
	switch {
	case d >= 0.5:
		return fmt.Sprintf("+%.0f%%", d), "good"
	case d <= -0.5:
		return fmt.Sprintf("−%.0f%%", -d), "bad"
	}
	return "±0%", "flat"
}

type resultCell struct {
	ResultRow
	FieldText  string
	Verdict    string
	Class      string
	Lines      []string
	WindowText string
	DayText    string
}

type nextRow struct {
	Kind, Title string
}

type resultChip struct {
	Label, Class string
	Count        int
}

type resultsView struct {
	L        map[string]string
	Lang     string
	C        *model.Creator
	Period   string
	VsText   string
	KPIs     []kpi
	Cells    []resultCell
	Count    string
	Chips    []resultChip
	Top      []topCell
	Best     []topCell
	Next     []nextRow
	Agency   string
	Email    string
	Website  string
	Date     string
	SubsText string
}

type topCell struct {
	ID, Title, Thumb, Views, CTR, Impressions string
}

// bestCells formats the best thumbnails.
func bestCells(list []ResultVideo, lang string) []topCell {
	var out []topCell
	for _, t := range list {
		c := topCell{ID: t.ID, Title: t.Title, Thumb: t.Thumb, Views: fmtInt(t.Views, lang), Impressions: fmtInt(t.Impressions, lang)}
		if t.HasCTR {
			c.CTR = fmtShare(t.CTR, lang)
		}
		out = append(out, c)
	}
	return out
}

// RenderResults builds the results report page.
func RenderResults(d ResultsData) ([]byte, error) {
	lang := normLang(d.Lang)
	L := resultLabels[lang]
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	v := resultsView{L: L, Lang: lang, C: d.Creator, Agency: d.Agency, Email: d.Email, Website: d.Website,
		Date: fmt.Sprintf("%d %s %d", now.Day(), monthShort[lang][now.Month()-1], now.Year())}

	if t, err := time.Parse("2006-01", d.Month); err == nil {
		v.Period = fmt.Sprintf("%s %d", monthNames[lang][t.Month()-1], t.Year())
		if end := t.AddDate(0, 1, -1).Format("2006-01-02"); d.To < end {
			v.Period += " (" + L["partial"] + ", " + fmtDay(d.To, lang) + ")"
		}
	} else {
		v.Period = fmtDay(d.From, lang) + " - " + fmtDay(d.To, lang)
	}
	if d.Previous.Days > 0 {
		v.VsText = fmt.Sprintf(L["vs"], periodDays(d.From, d.To))
	}

	cur, prev := d.Current, d.Previous
	add := func(label, value string, c, p float64) {
		k := kpi{Label: label, Value: value}
		k.Delta, k.Class = kpiDelta(c, p)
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

	counts := map[string]int{}
	videos := map[string]bool{}
	for _, r := range d.Rows {
		verdict := r.Result.Verdict
		if r.Measuring {
			verdict = insights.VerdictWaiting
		}
		counts[verdict]++
		videos[r.VideoID] = true
		cell := resultCell{ResultRow: r, Verdict: L[verdict], DayText: fmtDay(r.Day, lang)}
		var names []string
		for _, f := range r.Fields {
			names = append(names, L[f])
		}
		cell.FieldText = strings.Join(names, ", ")
		switch verdict {
		case insights.VerdictImproved:
			cell.Class = "good"
		case insights.VerdictWorse:
			cell.Class = "bad"
		case insights.VerdictWaiting:
			cell.Class = "info"
		default:
			cell.Class = "flat"
		}
		c := r.Result
		if r.Measuring {
			cell.WindowText = fmt.Sprintf(L["measuring"], c.AfterDays, c.Window)
		} else {
			cell.WindowText = fmt.Sprintf(L["days"], c.Window)
		}
		if c.Metric == "ctr" {
			cell.Lines = append(cell.Lines, fmt.Sprintf("CTR %s → %s", fmtShare(c.Before.CTR, lang), fmtShare(c.After.CTR, lang)))
		}
		cell.Lines = append(cell.Lines, fmt.Sprintf("%s %s → %s", L["viewsDay"], fmtInt(int64(c.Before.ViewsPerDay+0.5), lang), fmtInt(int64(c.After.ViewsPerDay+0.5), lang)))
		v.Cells = append(v.Cells, cell)
	}
	v.Count = changeCount(len(d.Rows), len(videos), lang)
	for _, k := range []struct{ key, class string }{{insights.VerdictImproved, "good"}, {insights.VerdictWorse, "bad"}, {insights.VerdictNoChange, "flat"}, {insights.VerdictTooSmall, "flat"}, {insights.VerdictWaiting, "info"}} {
		if n := counts[k.key]; n > 0 {
			v.Chips = append(v.Chips, resultChip{Label: L[k.key], Class: k.class, Count: n})
		}
	}
	for _, t := range d.Top {
		c := topCell{Title: t.Title, Thumb: t.Thumb, Views: fmtInt(t.Views, lang), CTR: "–"}
		if t.HasCTR {
			c.CTR = fmtShare(t.CTR, lang)
		}
		v.Top = append(v.Top, c)
	}
	v.Best = bestCells(d.Best, lang)
	for _, a := range d.Next {
		v.Next = append(v.Next, nextRow{Kind: L[a.Kind] + " · CTR " + fmtShare(a.CTR, lang), Title: a.Title})
	}
	var buf bytes.Buffer
	if err := resultsTpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// changeCount writes "1 change on 1 video" with the correct plural.
func changeCount(changes, videos int, lang string) string {
	if lang == "el" {
		word := "αλλαγές"
		if changes == 1 {
			word = "αλλαγή"
		}
		return fmt.Sprintf("%d %s σε %d βίντεο", changes, word, videos)
	}
	cw, vw := "changes", "videos"
	if changes == 1 {
		cw = "change"
	}
	if videos == 1 {
		vw = "video"
	}
	return fmt.Sprintf("%d %s on %d %s", changes, cw, videos, vw)
}

func signed(n int64, lang string) string {
	if n > 0 {
		return "+" + fmtInt(n, lang)
	}
	return fmtInt(n, lang)
}

func periodDays(from, to string) int {
	a, err1 := time.Parse("2006-01-02", from)
	b, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(b.Sub(a).Hours()/24) + 1
}

// printCSS is the shared look of the printable pages (A4).
const printCSS = `
@page{size:A4;margin:11mm}
:root{--ink:#0b0b0b;--ink2:#52514e;--muted:#898781;--line:#e1e0d9;--bg:#fcfcfb;--plane:#f4f4f1;--good:#0a7f0a;--bad:#c13232;--info:#2563a8}
*{box-sizing:border-box}body{margin:0;background:var(--plane);color:var(--ink);font:13.5px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;-webkit-print-color-adjust:exact;print-color-adjust:exact}
.page{max-width:880px;margin:20px auto;background:var(--bg);border:1px solid var(--line);border-radius:14px;overflow:hidden}
.hero{padding:26px 30px;display:flex;gap:20px;align-items:center;border-bottom:1px solid var(--line)}
.hero img{width:72px;height:72px;border-radius:50%;object-fit:cover;flex:none}
.kicker{font-size:11.5px;letter-spacing:.08em;text-transform:uppercase;color:var(--muted);font-weight:600}
h1{margin:3px 0 4px;font-size:25px;line-height:1.2}h2{font-size:15.5px;margin:0 0 11px}
.meta{color:var(--ink2)}.small{font-size:11.5px}.muted{color:var(--muted)}
section{padding:20px 30px;border-bottom:1px solid var(--line)}
.kpis{display:grid;grid-template-columns:repeat(3,1fr);gap:10px}
.kpi{border:1px solid var(--line);border-radius:10px;padding:10px 12px}
.kpi .l{font-size:11.5px;color:var(--ink2)}.kpi .v{font-size:21px;font-weight:700;font-variant-numeric:tabular-nums;line-height:1.3}
.kpi .d{font-size:11.5px;font-weight:600;color:var(--muted)}
.good{color:var(--good)}.bad{color:var(--bad)}.info{color:var(--info)}.flat{color:var(--muted)}
.chip{display:inline-block;padding:2px 9px;border:1px solid var(--line);border-radius:999px;margin:0 5px 5px 0;font-size:12px;font-weight:600}
table{width:100%;border-collapse:collapse;font-size:12.5px}th{text-align:left;color:var(--muted);font-weight:600;font-size:11px;padding:5px 6px}
td{padding:7px 6px;border-top:1px solid var(--line);vertical-align:top}tr{break-inside:avoid}
td img{width:88px;height:50px;object-fit:cover;border-radius:6px;display:block}td.n{text-align:right;font-variant-numeric:tabular-nums;white-space:nowrap}
.tt{font-weight:600}.old{color:var(--muted)}
footer{padding:15px 30px;color:var(--muted);font-size:11.5px;display:flex;justify-content:space-between;gap:16px}
@media print{body{background:#fff}.page{margin:0;border:0;border-radius:0;max-width:none}section{break-inside:auto}h2{break-after:avoid}}
@media screen and (max-width:640px){
 .page{margin:0;border:0;border-radius:0}
 .hero{padding:18px;gap:14px}.hero img{width:56px;height:56px}h1{font-size:21px}
 section{padding:16px 18px}footer{padding:14px 18px;flex-direction:column;gap:4px}
 .kpis{grid-template-columns:repeat(2,1fr)}.kpi .v{font-size:18px}
 td img{width:64px;height:36px}td{padding:7px 4px}
 table.rows tr{display:grid;grid-template-columns:72px 1fr;gap:0 6px;border-top:1px solid var(--line)}
 table.rows td{border-top:0}table.rows td:nth-child(1){width:auto!important}
 table.rows td:nth-child(3){grid-column:1/3;width:auto!important;padding-top:0}
}
`

var resultsTpl = template.Must(template.New("results").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.L.kicker}} · {{.C.Title}} · {{.Period}}</title><style>` + printCSS + `</style></head><body><div class="page">
<div class="hero">{{if .C.AvatarURL}}<img src="{{.C.AvatarURL}}" alt="" referrerpolicy="no-referrer">{{end}}
<div><div class="kicker">{{.L.kicker}}</div><h1>{{.C.Title}}</h1><div class="meta">{{.Period}}</div></div></div>
<section><div class="kpis">{{range .KPIs}}<div class="kpi"><div class="l">{{.Label}}</div><div class="v">{{.Value}}</div><div class="d {{.Class}}">{{if .Delta}}{{.Delta}}{{else}}&nbsp;{{end}}</div></div>{{end}}</div>
{{if .VsText}}<p class="small muted" style="margin:9px 0 0">{{.VsText}}</p>{{end}}</section>
<section><h2>{{.L.changes}}</h2>
{{if .Cells}}<p class="meta" style="margin:0 0 7px">{{.Count}}</p>
<div style="margin-bottom:6px">{{range .Chips}}<span class="chip {{.Class}}">{{.Count}} {{.Label}}</span>{{end}}</div>
<table class="rows"><tbody>{{range .Cells}}<tr><td style="width:96px">{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{end}}</td>
<td><div class="tt">{{.Title}}</div><div class="small muted">{{.DayText}} · {{.FieldText}}</div>
{{if .NewTitle}}<div class="small" style="margin-top:3px"><span class="old">{{$.L.oldTitle}}: {{.OldTitle}}</span><br>{{$.L.newTitle}}: {{.NewTitle}}</div>{{end}}</td>
<td style="width:190px"><div class="{{.Class}}" style="font-weight:600">{{.Verdict}}</div>{{range .Lines}}<div class="small">{{.}}</div>{{end}}<div class="small muted">{{.WindowText}}</div></td></tr>{{end}}</tbody></table>
{{else}}<p class="meta" style="margin:0">{{.L.none}}</p>{{end}}</section>
{{if .Top}}<section><h2>{{.L.top}}</h2><table><thead><tr><th></th><th>{{.L.video}}</th><th style="text-align:right">{{.L.views}}</th><th style="text-align:right">CTR</th></tr></thead><tbody>
{{range .Top}}<tr><td style="width:96px">{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{end}}</td><td>{{.Title}}</td><td class="n">{{.Views}}</td><td class="n">{{.CTR}}</td></tr>{{end}}</tbody></table></section>{{end}}
{{if .Best}}<section><h2>{{.L.best}}</h2><table><thead><tr><th></th><th>{{.L.video}}</th><th style="text-align:right">CTR</th><th style="text-align:right">{{.L.impressions}}</th></tr></thead><tbody>
{{range .Best}}<tr><td style="width:96px">{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{end}}</td><td>{{.Title}}</td><td class="n" style="font-weight:700">{{.CTR}}</td><td class="n">{{.Impressions}}</td></tr>{{end}}</tbody></table></section>{{end}}
<section><h2>{{.L.next}}</h2>{{if .Next}}<table><tbody>{{range .Next}}<tr><td style="width:190px;font-weight:600">{{.Kind}}</td><td>{{.Title}}</td></tr>{{end}}</tbody></table>{{else}}<p class="meta" style="margin:0">{{.L.nextNone}}</p>{{end}}</section>
<section><p class="small muted" style="margin:0">{{.L.note}}</p></section>
<footer><span>{{.L.by}} {{.Agency}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}}</span><span>{{.L.generated}} {{.Date}}</span></footer>
</div></body></html>`))
