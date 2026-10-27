// Package report renders a printable, self-contained HTML audit report of a
// creator (to send to a client or a lead). Print it to PDF from the browser.
package report

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
)

// Data is the report input.
type Data struct {
	Creator *model.Creator
	Videos  []model.Video
	Agency  string
	Email   string
	Website string
	Lang    string // el | en
}

var labels = map[string]map[string]string{
	"en": {
		"title": "YouTube Optimization Audit", "overall": "Overall optimization", "subs": "subscribers", "videos": "videos analyzed",
		"elements": "Score per element", "issues": "Biggest opportunities", "fix": "How to fix", "affects": "affects",
		"worst": "Videos that need the most work", "video": "Video", "views": "Views", "plan": "Recommended 30-day plan",
		"links": "Social links", "official": "Official links on the channel", "none": "No official links found",
		"generated": "Generated", "by": "Prepared by", "scale": "Scores are 1-10. 8+ optimized · 6-7.9 decent · 4-5.9 needs work · below 4 critical.",
		"title_el": "Titles", "thumbnail_el": "Thumbnails", "description_el": "Descriptions", "tags_el": "Tags", "links_el": "Links", "channel_el": "Channel",
		"good": "Optimized", "warning": "Decent", "serious": "Needs work", "critical": "Critical",
	},
	"el": {
		"title": "Έλεγχος Βελτιστοποίησης YouTube", "overall": "Συνολική βελτιστοποίηση", "subs": "συνδρομητές", "videos": "βίντεο αναλύθηκαν",
		"elements": "Βαθμός ανά στοιχείο", "issues": "Οι μεγαλύτερες ευκαιρίες", "fix": "Πώς διορθώνεται", "affects": "αφορά",
		"worst": "Βίντεο που χρειάζονται τη μεγαλύτερη δουλειά", "video": "Βίντεο", "views": "Προβολές", "plan": "Προτεινόμενο πλάνο 30 ημερών",
		"links": "Social links", "official": "Επίσημα links του καναλιού", "none": "Δεν βρέθηκαν επίσημα links",
		"generated": "Δημιουργήθηκε", "by": "Από", "scale": "Βαθμολογία 1-10. 8+ βελτιστοποιημένο · 6-7,9 καλό · 4-5,9 θέλει δουλειά · κάτω από 4 κρίσιμο.",
		"title_el": "Τίτλοι", "thumbnail_el": "Thumbnails", "description_el": "Περιγραφές", "tags_el": "Tags", "links_el": "Links", "channel_el": "Κανάλι",
		"good": "Βελτιστοποιημένο", "warning": "Καλό", "serious": "Θέλει δουλειά", "critical": "Κρίσιμο",
	},
}

var bandColor = map[string]string{
	model.BandGood: "#0ca30c", model.BandWarning: "#c98500", model.BandSerious: "#ec835a", model.BandCritical: "#d03b3b",
}

func band(score float64) string {
	switch {
	case score >= 8:
		return model.BandGood
	case score >= 6:
		return model.BandWarning
	case score >= 4:
		return model.BandSerious
	}
	return model.BandCritical
}

type elementRow struct {
	Key, Label, Band, BandLabel, Color string
	Score                              float64
	Width                              float64
}

type videoRow struct {
	Title, Thumb, Band, Color string
	Views                     string
	Overall                   float64
	Cells                     []elementRow
}

type view struct {
	L        map[string]string
	C        *model.Creator
	Overall  float64
	Band     string
	BandText string
	Color    string
	Ring     template.HTML
	Elements []elementRow
	Issues   []model.IssueAgg
	Worst    []videoRow
	Plan     []string
	Subs     string
	Agency   string
	Email    string
	Website  string
	Date     string
	Lang     string
}

func compact(n int64) string {
	f := float64(n)
	switch {
	case f >= 1e6:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", f/1e6), ".0") + "M"
	case f >= 1e3:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", f/1e3), ".0") + "K"
	}
	return fmt.Sprintf("%d", n)
}

func ring(score float64, color string) template.HTML {
	r := 54.0
	c := 2 * math.Pi * r
	frac := math.Max(0, math.Min(1, (score-1)/9))
	return template.HTML(fmt.Sprintf(`<svg width="140" height="140" viewBox="0 0 140 140" role="img" aria-label="%.1f out of 10">
<circle cx="70" cy="70" r="%.0f" fill="none" stroke="#ececea" stroke-width="12"/>
<circle cx="70" cy="70" r="%.0f" fill="none" stroke="%s" stroke-width="12" stroke-linecap="round" stroke-dasharray="%.2f %.2f" transform="rotate(-90 70 70)"/>
<text x="70" y="78" text-anchor="middle" font-size="34" font-weight="700" fill="#0b0b0b">%.1f</text></svg>`, score, r, r, color, c*frac, c, score))
}

// Render builds the HTML report.
func Render(d Data) ([]byte, error) {
	lang := d.Lang
	if lang != "el" {
		lang = "en"
	}
	L := labels[lang]
	c := d.Creator
	sc := c.Scores
	v := view{L: L, C: c, Overall: sc.Overall, Band: band(sc.Overall), Agency: d.Agency, Email: d.Email, Website: d.Website,
		Date: time.Now().Format("2 Jan 2006"), Subs: compact(c.Subscribers), Lang: lang}
	v.BandText = L[v.Band]
	v.Color = bandColor[v.Band]
	v.Ring = ring(sc.Overall, v.Color)
	for _, e := range []struct {
		k string
		s float64
	}{{model.ElTitle, sc.Title}, {model.ElThumbnail, sc.Thumbnail}, {model.ElDescription, sc.Description}, {model.ElTags, sc.Tags}, {model.ElLinks, sc.Links}, {model.ElChannel, sc.Channel}} {
		if e.s <= 0 {
			continue
		}
		b := band(e.s)
		v.Elements = append(v.Elements, elementRow{Key: e.k, Label: L[e.k+"_el"], Score: e.s, Band: b, BandLabel: L[b], Color: bandColor[b], Width: e.s * 10})
	}
	v.Issues = append([]model.IssueAgg(nil), sc.TopIssues...)
	if len(v.Issues) > 6 {
		v.Issues = v.Issues[:6]
	}
	if lang == "el" {
		for i := range v.Issues {
			is := &v.Issues[i]
			if g, ok := rulesEL[is.CheckID]; ok {
				is.Label = g.Label
				if g.Fix != "" {
					is.Fix = g.Fix
				}
			}
			if e, ok := elementEL[is.Element]; ok {
				is.Element = e
			}
			if im, ok := impactEL[is.Impact]; ok {
				is.Impact = im
			}
		}
	}
	vids := append([]model.Video(nil), d.Videos...)
	sort.Slice(vids, func(i, j int) bool { return overall(vids[i]) < overall(vids[j]) })
	for _, vd := range vids {
		if vd.Scores == nil {
			continue
		}
		row := videoRow{Title: vd.Title, Thumb: vd.ThumbnailURL, Overall: vd.Scores.Overall, Views: compact(vd.Views)}
		row.Band = band(row.Overall)
		row.Color = bandColor[row.Band]
		for _, el := range []model.ElementScore{vd.Scores.Title, vd.Scores.Thumbnail, vd.Scores.Description, vd.Scores.Tags, vd.Scores.Links} {
			if !el.Available {
				row.Cells = append(row.Cells, elementRow{Key: el.Element})
				continue
			}
			b := band(el.Score)
			row.Cells = append(row.Cells, elementRow{Key: el.Element, Score: el.Score, Color: bandColor[b]})
		}
		v.Worst = append(v.Worst, row)
		if len(v.Worst) >= 10 {
			break
		}
	}
	for i, is := range v.Issues {
		if i >= 5 {
			break
		}
		if is.Fix != "" {
			v.Plan = append(v.Plan, is.Fix)
		}
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func overall(v model.Video) float64 {
	if v.Scores == nil {
		return 99
	}
	return v.Scores.Overall
}

var tpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"f1":  func(x float64) string { return fmt.Sprintf("%.1f", x) },
	"inc": func(i int) int { return i + 1 },
	"pct": func(a, b int) int {
		if b == 0 {
			return 0
		}
		return a * 100 / b
	},
}).Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.L.title}} · {{.C.Title}}</title>
<style>
:root{--ink:#0b0b0b;--ink2:#52514e;--muted:#898781;--line:#e1e0d9;--bg:#fcfcfb;--plane:#f4f4f1}
*{box-sizing:border-box}body{margin:0;background:var(--plane);color:var(--ink);font:14px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif}
.page{max-width:900px;margin:24px auto;background:var(--bg);border:1px solid var(--line);border-radius:16px;overflow:hidden}
.hero{padding:32px 36px;display:flex;gap:28px;align-items:center;border-bottom:1px solid var(--line)}
.hero img.avatar{width:84px;height:84px;border-radius:50%;object-fit:cover}
.kicker{font-size:12px;letter-spacing:.08em;text-transform:uppercase;color:var(--muted);font-weight:600}
h1{margin:4px 0 6px;font-size:26px}h2{font-size:17px;margin:0 0 14px}
.meta{color:var(--ink2)}.grow{flex:1}
.band{display:inline-flex;align-items:center;gap:6px;font-weight:600;font-size:13px}
.dot{width:10px;height:10px;border-radius:50%;display:inline-block}
section{padding:26px 36px;border-bottom:1px solid var(--line)}
.el{display:grid;grid-template-columns:130px 1fr 54px 120px;gap:12px;align-items:center;margin:9px 0}
.track{height:10px;background:#ececea;border-radius:6px;overflow:hidden}.fill{height:100%;border-radius:6px}
.num{font-weight:700;text-align:right;font-variant-numeric:tabular-nums}
.issue{padding:12px 14px;border:1px solid var(--line);border-radius:10px;margin-bottom:10px}
.issue b{display:block}.issue .fx{color:var(--ink2);margin-top:4px}.imp{font-size:11px;text-transform:uppercase;letter-spacing:.06em;color:var(--muted)}
table{width:100%;border-collapse:collapse;font-size:13px}th{text-align:left;color:var(--muted);font-weight:600;font-size:11px;text-transform:uppercase;letter-spacing:.05em;padding:6px}
td{padding:6px;border-top:1px solid var(--line);vertical-align:middle}td.s{text-align:center;font-weight:700;font-variant-numeric:tabular-nums;width:46px}
td img{width:96px;height:54px;object-fit:cover;border-radius:6px;display:block}
.chip{display:inline-block;padding:3px 9px;border:1px solid var(--line);border-radius:999px;margin:3px 4px 0 0;font-size:12px}
ol{margin:0;padding-left:20px}li{margin:6px 0}
footer{padding:20px 36px;color:var(--muted);font-size:12px;display:flex;justify-content:space-between}
@media print{body{background:#fff}.page{margin:0;border:0;border-radius:0}section{break-inside:avoid}}
</style></head><body><div class="page">
<div class="hero">
 {{if .C.AvatarURL}}<img class="avatar" src="{{.C.AvatarURL}}" alt="" referrerpolicy="no-referrer">{{end}}
 <div class="grow"><div class="kicker">{{.L.title}}</div><h1>{{.C.Title}}</h1>
  <div class="meta">{{.C.Handle}} · {{.Subs}} {{.L.subs}} · {{.C.Scores.VideosAnalyzed}} {{.L.videos}}</div>
  <div class="band" style="margin-top:10px"><span class="dot" style="background:{{.Color}}"></span>{{.L.overall}}: {{.BandText}}</div></div>
 <div>{{.Ring}}</div>
</div>
<section><h2>{{.L.elements}}</h2>
{{range .Elements}}<div class="el"><div>{{.Label}}</div><div class="track"><div class="fill" style="width:{{.Width}}%;background:{{.Color}}"></div></div><div class="num">{{f1 .Score}}</div>
<div class="band"><span class="dot" style="background:{{.Color}}"></span>{{.BandLabel}}</div></div>{{end}}
<p class="meta" style="font-size:12px;margin-top:14px">{{.L.scale}}</p></section>
{{if .Issues}}<section><h2>{{.L.issues}}</h2>
{{range .Issues}}<div class="issue"><span class="imp">{{.Impact}} · {{.Element}} · {{$.L.affects}} {{.Count}}/{{.Total}}</span><b>{{.Label}}</b>{{if .Fix}}<div class="fx">{{$.L.fix}}: {{.Fix}}</div>{{end}}</div>{{end}}
</section>{{end}}
{{if .Worst}}<section><h2>{{.L.worst}}</h2><table><thead><tr><th></th><th>{{.L.video}}</th><th>{{.L.views}}</th><th>{{.L.title_el}}</th><th>Thumb</th><th>{{.L.description_el}}</th><th>Tags</th><th>Links</th><th>Σ</th></tr></thead><tbody>
{{range .Worst}}<tr><td>{{if .Thumb}}<img src="{{.Thumb}}" alt="" referrerpolicy="no-referrer">{{end}}</td><td>{{.Title}}</td><td>{{.Views}}</td>
{{range .Cells}}<td class="s" style="color:{{if .Color}}{{.Color}}{{else}}#898781{{end}}">{{if .Score}}{{f1 .Score}}{{else}}–{{end}}</td>{{end}}
<td class="s" style="color:{{.Color}}">{{f1 .Overall}}</td></tr>{{end}}</tbody></table></section>{{end}}
<section><h2>{{.L.links}}</h2><div class="meta">{{.L.official}}:</div>
{{if .C.Links}}{{range .C.Links}}<span class="chip">{{.Platform}} · {{.URL}}</span>{{end}}{{else}}<p>{{.L.none}}</p>{{end}}</section>
{{if .Plan}}<section><h2>{{.L.plan}}</h2><ol>{{range .Plan}}<li>{{.}}</li>{{end}}</ol></section>{{end}}
<footer><span>{{.L.by}} {{.Agency}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}}</span><span>{{.L.generated}} {{.Date}}</span></footer>
</div></body></html>`))
