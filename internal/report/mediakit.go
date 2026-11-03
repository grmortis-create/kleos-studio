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

// The media kit: one page with the real numbers of a channel, for sponsors.
// Everything comes from the channel's own YouTube Analytics and public
// statistics. Share it only with the creator's OK.

// MediaKitData is the input of the media kit.
type MediaKitData struct {
	Creator   *model.Creator
	Videos    []model.Video
	Summary   insights.Summary // the period
	Days      int
	Top       []ResultVideo
	AgeGender []youtube.AgeGenderRow
	Countries []youtube.CountryRow
	Agency    string
	Email     string
	Website   string
	Lang      string
	Now       time.Time
}

var kitLabels = map[string]map[string]string{
	"en": {
		"subs": "Subscribers", "views": "Views, last %d days", "avg": "Average views per video", "avgHint": "last %d videos", "shorts": "Average views per Short",
		"ctr": "Thumbnail CTR", "duration": "Average view", "watch": "Watch hours, last %d days", "engagement": "Engagement", "engagementHint": "likes, comments and shares per view", "uploads": "Videos per month",
		"audience": "The audience", "age": "Age", "gender": "Gender", "countries": "Countries", "male": "Men", "female": "Women", "other": "Other", "othersC": "Other countries",
		"noAudience": "YouTube gives no audience data for this period, because the channel has too few signed-in viewers.",
		"top":        "Top videos, last %d days", "links": "Channels", "contact": "Contact",
		"source": "Source: the YouTube Analytics of this channel, %s to %s. Age and gender are from signed-in viewers. Average views are the public view counts of the newest videos, at least 7 days old.",
		"views2": "views", "generated": "Generated",
	},
	"el": {
		"subs": "Συνδρομητές", "views": "Προβολές, τελευταίες %d ημέρες", "avg": "Μέσες προβολές ανά βίντεο", "avgHint": "τελευταία %d βίντεο", "shorts": "Μέσες προβολές ανά Short",
		"ctr": "CTR thumbnail", "duration": "Μέση προβολή", "watch": "Ώρες προβολής, τελευταίες %d ημέρες", "engagement": "Αλληλεπίδραση", "engagementHint": "likes, σχόλια και κοινοποιήσεις ανά προβολή", "uploads": "Βίντεο ανά μήνα",
		"audience": "Το κοινό", "age": "Ηλικία", "gender": "Φύλο", "countries": "Χώρες", "male": "Άνδρες", "female": "Γυναίκες", "other": "Άλλο", "othersC": "Άλλες χώρες",
		"noAudience": "Το YouTube δεν δίνει στοιχεία κοινού για αυτή την περίοδο, γιατί το κανάλι έχει λίγους συνδεδεμένους θεατές.",
		"top":        "Κορυφαία βίντεο, τελευταίες %d ημέρες", "links": "Κανάλια", "contact": "Επικοινωνία",
		"source": "Πηγή: το YouTube Analytics του καναλιού, %s έως %s. Η ηλικία και το φύλο αφορούν συνδεδεμένους θεατές. Οι μέσες προβολές είναι οι δημόσιες προβολές των πιο πρόσφατων βίντεο, τουλάχιστον 7 ημερών.",
		"views2": "προβολές", "generated": "Δημιουργήθηκε",
	},
}

var countryNames = map[string][2]string{
	"GR": {"Ελλάδα", "Greece"}, "CY": {"Κύπρος", "Cyprus"}, "DE": {"Γερμανία", "Germany"}, "GB": {"Ηνωμένο Βασίλειο", "United Kingdom"},
	"US": {"ΗΠΑ", "United States"}, "AU": {"Αυστραλία", "Australia"}, "CA": {"Καναδάς", "Canada"}, "NL": {"Ολλανδία", "Netherlands"},
	"BE": {"Βέλγιο", "Belgium"}, "SE": {"Σουηδία", "Sweden"}, "CH": {"Ελβετία", "Switzerland"}, "AT": {"Αυστρία", "Austria"},
	"FR": {"Γαλλία", "France"}, "IT": {"Ιταλία", "Italy"}, "ES": {"Ισπανία", "Spain"}, "AL": {"Αλβανία", "Albania"},
	"BG": {"Βουλγαρία", "Bulgaria"}, "RO": {"Ρουμανία", "Romania"}, "TR": {"Τουρκία", "Turkey"}, "ZA": {"Νότια Αφρική", "South Africa"},
	"IE": {"Ιρλανδία", "Ireland"}, "DK": {"Δανία", "Denmark"}, "NO": {"Νορβηγία", "Norway"}, "FI": {"Φινλανδία", "Finland"},
	"PL": {"Πολωνία", "Poland"}, "CZ": {"Τσεχία", "Czechia"}, "PT": {"Πορτογαλία", "Portugal"}, "RU": {"Ρωσία", "Russia"},
	"UA": {"Ουκρανία", "Ukraine"}, "RS": {"Σερβία", "Serbia"}, "MK": {"Βόρεια Μακεδονία", "North Macedonia"}, "HU": {"Ουγγαρία", "Hungary"},
	"AE": {"Ηνωμένα Αραβικά Εμιράτα", "United Arab Emirates"}, "IN": {"Ινδία", "India"}, "BR": {"Βραζιλία", "Brazil"}, "MX": {"Μεξικό", "Mexico"},
}

func countryName(code, lang string) string {
	if n, ok := countryNames[strings.ToUpper(code)]; ok {
		if lang == "el" {
			return n[0]
		}
		return n[1]
	}
	return code
}

// recentAverage is the average public view count of the newest public videos
// of one type that are at least 7 days old (live streams are not counted).
func recentAverage(videos []model.Video, shorts bool, now time.Time, maxN int) (int64, int) {
	var list []model.Video
	for _, v := range videos {
		if v.IsShort != shorts || v.IsLive || (v.Privacy != "" && v.Privacy != "public") || v.PublishedAt.IsZero() || now.Sub(v.PublishedAt) < 7*24*time.Hour {
			continue
		}
		list = append(list, v)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].PublishedAt.After(list[j].PublishedAt) })
	if len(list) > maxN {
		list = list[:maxN]
	}
	if len(list) == 0 {
		return 0, 0
	}
	var sum int64
	for _, v := range list {
		sum += v.Views
	}
	return sum / int64(len(list)), len(list)
}

// uploadsPerMonth counts the public uploads of the last 90 days.
func uploadsPerMonth(videos []model.Video, now time.Time) float64 {
	n := 0
	for _, v := range videos {
		if !v.PublishedAt.IsZero() && now.Sub(v.PublishedAt) <= 90*24*time.Hour && (v.Privacy == "" || v.Privacy == "public") {
			n++
		}
	}
	return float64(n) / 3
}

type kitBar struct {
	Label, Value, Hint string
	Width              float64
}

type kitTile struct {
	Label, Value, Hint string
}

type kitView struct {
	L         map[string]string
	Lang      string
	C         *model.Creator
	Tiles     []kitTile
	Age       []kitBar
	Gender    []kitBar
	Countries []kitBar
	Top       []topCell
	TopTitle  string
	Source    string
	Subs      string
	Agency    string
	Email     string
	Website   string
	Date      string
}

// ageBars adds up the age groups.
func ageBars(rows []youtube.AgeGenderRow) []kitBar {
	sum := map[string]float64{}
	for _, r := range rows {
		sum[r.Age] += r.Percent
	}
	keys := make([]string, 0, len(sum))
	for k := range sum {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return barsOf(keys, sum, func(k string) string {
		k = strings.TrimPrefix(k, "age")
		if strings.HasSuffix(k, "-") {
			return strings.TrimSuffix(k, "-") + "+"
		}
		return k
	})
}

// genderBars adds up the genders.
func genderBars(rows []youtube.AgeGenderRow, L map[string]string) []kitBar {
	sum := map[string]float64{}
	for _, r := range rows {
		k := "other"
		if r.Gender == "male" || r.Gender == "female" {
			k = r.Gender
		}
		sum[k] += r.Percent
	}
	return barsOf([]string{"male", "female", "other"}, sum, func(k string) string { return L[k] })
}

// barsOf makes bars from shares on a 0-100 scale, scaled to the largest.
func barsOf(keys []string, sum map[string]float64, label func(string) string) []kitBar {
	top := 0.0
	for _, k := range keys {
		if sum[k] > top {
			top = sum[k]
		}
	}
	var out []kitBar
	for _, k := range keys {
		if sum[k] < 0.5 || top <= 0 {
			continue
		}
		out = append(out, kitBar{Label: label(k), Value: fmt.Sprintf("%.0f%%", sum[k]), Width: sum[k] / top * 100})
	}
	return out
}

// countryBars shows the 5 largest countries and the rest together.
func countryBars(rows []youtube.CountryRow, lang string, L map[string]string) []kitBar {
	var total int64
	for _, r := range rows {
		total += r.Views
	}
	if total <= 0 {
		return nil
	}
	sorted := append([]youtube.CountryRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Views > sorted[j].Views })
	const shown = 5
	sum := map[string]float64{}
	var keys []string
	var rest int64
	for i, r := range sorted {
		if i >= shown {
			rest += r.Views
			continue
		}
		keys = append(keys, r.Country)
		sum[r.Country] = float64(r.Views) / float64(total) * 100
	}
	if rest > 0 {
		keys = append(keys, "*")
		sum["*"] = float64(rest) / float64(total) * 100
	}
	return barsOf(keys, sum, func(k string) string {
		if k == "*" {
			return L["othersC"]
		}
		return countryName(k, lang)
	})
}

// RenderMediaKit builds the media kit page.
func RenderMediaKit(d MediaKitData) ([]byte, error) {
	lang := normLang(d.Lang)
	L := kitLabels[lang]
	now := d.Now
	if now.IsZero() {
		now = time.Now()
	}
	s := d.Summary
	c := d.Creator
	v := kitView{L: L, Lang: lang, C: c, Agency: d.Agency, Email: d.Email, Website: d.Website,
		Date: fmt.Sprintf("%d %s %d", now.Day(), monthShort[lang][now.Month()-1], now.Year())}
	tile := func(label, value, hint string) { v.Tiles = append(v.Tiles, kitTile{label, value, hint}) }

	if c.Subscribers > 0 {
		tile(L["subs"], fmtInt(c.Subscribers, lang), "")
	}
	tile(fmt.Sprintf(L["views"], d.Days), fmtInt(s.Views, lang), "")
	if avg, n := recentAverage(d.Videos, false, now, 10); n > 0 {
		tile(L["avg"], fmtInt(avg, lang), fmt.Sprintf(L["avgHint"], n))
	}
	if avg, n := recentAverage(d.Videos, true, now, 10); n > 0 {
		tile(L["shorts"], fmtInt(avg, lang), fmt.Sprintf(L["avgHint"], n))
	}
	if s.HasReach && s.Impressions > 0 {
		tile(L["ctr"], fmtShare(s.CTR, lang), "")
	}
	if s.AvgViewDuration > 0 {
		hint := ""
		if s.AvgViewPercentage > 0 {
			hint = fmt.Sprintf("%.0f%%", s.AvgViewPercentage)
		}
		tile(L["duration"], fmtDuration(s.AvgViewDuration), hint)
	}
	tile(fmt.Sprintf(L["watch"], d.Days), fmtInt(int64(s.WatchHours+0.5), lang), "")
	if s.Views > 0 && s.Likes+s.Comments+s.Shares > 0 {
		tile(L["engagement"], fmtShare(float64(s.Likes+s.Comments+s.Shares)/float64(s.Views), lang), L["engagementHint"])
	}
	if u := uploadsPerMonth(d.Videos, now); u > 0 {
		tile(L["uploads"], fmtDec(u, lang), "")
	}

	v.Age = ageBars(d.AgeGender)
	v.Gender = genderBars(d.AgeGender, L)
	v.Countries = countryBars(d.Countries, lang, L)
	for _, t := range d.Top {
		v.Top = append(v.Top, topCell{Title: t.Title, Thumb: t.Thumb, Views: fmtInt(t.Views, lang)})
	}
	v.TopTitle = fmt.Sprintf(L["top"], d.Days)
	v.Source = fmt.Sprintf(L["source"], fmtDay(s.From, lang), fmtDay(s.To, lang))

	var buf bytes.Buffer
	if err := kitTpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var kitTpl = template.Must(template.New("kit").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Media Kit · {{.C.Title}}</title><style>` + printCSS + `
.bars{display:grid;grid-template-columns:repeat(3,1fr);gap:22px}
.bar{display:grid;grid-template-columns:1fr auto;font-size:12.5px;margin:0 0 7px;gap:0 8px}
.track{grid-column:1/3;height:7px;background:#ececea;border-radius:5px;overflow:hidden;margin-top:2px}.fill{height:100%;background:#0b0b0b;border-radius:5px}
.bar b{font-variant-numeric:tabular-nums}h3{font-size:12.5px;margin:0 0 8px;color:var(--ink2);font-weight:600}
.tops{display:grid;grid-template-columns:repeat(3,1fr);gap:12px}.tops img{width:100%;aspect-ratio:16/9;object-fit:cover;border-radius:8px;display:block}
.tops .t{font-size:12px;font-weight:600;margin-top:5px;line-height:1.3}
.link{display:inline-block;padding:2px 9px;border:1px solid var(--line);border-radius:999px;margin:0 5px 5px 0;font-size:12px}
.kpi .h{font-size:11px;color:var(--muted)}
@media print{.page{zoom:.8}.hero{padding:14px 24px}section{padding:12px 24px}footer{padding:9px 24px}.kpi{padding:7px 11px}.bar{margin-bottom:5px}.tops img{aspect-ratio:2/1}}
@media screen and (max-width:640px){.bars{grid-template-columns:1fr;gap:16px}.tops{grid-template-columns:1fr 1fr}}
</style></head><body><div class="page">
<div class="hero">{{if .C.AvatarURL}}<img src="{{.C.AvatarURL}}" alt="" referrerpolicy="no-referrer">{{end}}
<div><div class="kicker">Media Kit</div><h1>{{.C.Title}}</h1><div class="meta">{{.C.Handle}}</div></div></div>
<section><div class="kpis">{{range .Tiles}}<div class="kpi"><div class="l">{{.Label}}</div><div class="v">{{.Value}}</div>{{if .Hint}}<div class="h">{{.Hint}}</div>{{end}}</div>{{end}}</div></section>
<section><h2>{{.L.audience}}</h2>
{{if or .Age .Countries}}<div class="bars">
<div><h3>{{.L.age}}</h3>{{range .Age}}<div class="bar"><span>{{.Label}}</span><b>{{.Value}}</b><div class="track"><div class="fill" style="width:{{.Width}}%"></div></div></div>{{end}}</div>
<div><h3>{{.L.gender}}</h3>{{range .Gender}}<div class="bar"><span>{{.Label}}</span><b>{{.Value}}</b><div class="track"><div class="fill" style="width:{{.Width}}%"></div></div></div>{{end}}</div>
<div><h3>{{.L.countries}}</h3>{{range .Countries}}<div class="bar"><span>{{.Label}}</span><b>{{.Value}}</b><div class="track"><div class="fill" style="width:{{.Width}}%"></div></div></div>{{end}}</div>
</div>{{else}}<p class="meta" style="margin:0">{{.L.noAudience}}</p>{{end}}</section>
{{if .Top}}<section><h2>{{.TopTitle}}</h2><div class="tops">{{range .Top}}<div>{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{end}}<div class="t">{{.Title}}</div><div class="small muted">{{.Views}} {{$.L.views2}}</div></div>{{end}}</div></section>{{end}}
{{if .C.Links}}<section><h2>{{.L.links}}</h2>{{range .C.Links}}<span class="link">{{.Platform}} · {{.URL}}</span>{{end}}</section>{{end}}
{{if or .Email .Website}}<section><h2>{{.L.contact}}</h2><div>{{if .Agency}}{{.Agency}}{{end}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}}</div></section>{{end}}
<section><p class="small muted" style="margin:0">{{.Source}}</p></section>
<footer><span>{{.C.Title}}</span><span>{{.L.generated}} {{.Date}}</span></footer>
</div></body></html>`))
