package report

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"

	"kleos/internal/model"
)

// BriefData is the input of a client brief page.
type BriefData struct {
	Brief   *model.Brief
	Creator *model.Creator
	Agency  string
	Email   string
	Website string
	Sender  string
	Lang    string // el | en
}

var briefLabels = map[string]map[string]string{
	"en": {
		"kicker": "Optimization brief", "sample": "Sample fixes - not published", "summary": "Summary",
		"sampleAvg": "Average of the sample videos", "channel": "Projected channel score", "now": "Now", "after": "After",
		"before": "Before", "title": "Title", "description": "Description (first lines)", "tags": "Tags",
		"fixed": "What we fixed", "concept": "Thumbnail concept", "overlay": "Text on the image", "alts": "Other strong titles",
		"views": "views", "elements": "Score per element", "subs": "subscribers", "next": "Next step",
		"nextText": "We apply these changes to every video of the channel, check the links and redesign the weakest thumbnails. The scores update after every change.",
		"by":       "Prepared by", "scale": "Scores are 1-10 from Kleos Studio's research-based rubric.",
		"title_el": "Titles", "thumbnail_el": "Thumbnails", "description_el": "Descriptions", "tags_el": "Tags", "links_el": "Links", "channel_el": "Channel", "overall_el": "Overall",
		"why": "Why",
	},
	"el": {
		"kicker": "Πρόταση βελτιστοποίησης", "sample": "Δείγμα αλλαγών - δεν έχουν δημοσιευτεί", "summary": "Σύνοψη",
		"sampleAvg": "Μέση βαθμολογία των βίντεο του δείγματος", "channel": "Εκτίμηση για όλο το κανάλι", "now": "Τώρα", "after": "Μετά",
		"before": "Πριν", "title": "Τίτλος", "description": "Περιγραφή (πρώτες γραμμές)", "tags": "Tags",
		"fixed": "Τι διορθώσαμε", "concept": "Ιδέα για το thumbnail", "overlay": "Κείμενο πάνω στην εικόνα", "alts": "Άλλοι δυνατοί τίτλοι",
		"views": "προβολές", "elements": "Βαθμός ανά στοιχείο", "subs": "συνδρομητές", "next": "Επόμενο βήμα",
		"nextText": "Εφαρμόζουμε τις ίδιες αλλαγές σε όλα τα βίντεο του καναλιού, ελέγχουμε τα links και ξανασχεδιάζουμε τα πιο αδύναμα thumbnails. Οι βαθμολογίες ενημερώνονται μετά από κάθε αλλαγή.",
		"by":       "Από", "scale": "Βαθμολογία 1-10 με το ερευνητικό σύστημα αξιολόγησης του Kleos Studio.",
		"title_el": "Τίτλοι", "thumbnail_el": "Thumbnails", "description_el": "Περιγραφές", "tags_el": "Tags", "links_el": "Links", "channel_el": "Κανάλι", "overall_el": "Συνολικά",
		"why": "Γιατί",
	},
}

type briefFix struct {
	Label string
	Fix   string
	From  string
}

type briefRow struct {
	Key, Label     string
	Before, After  float64
	BW, AW         float64
	BColor, AColor string
	Delta          string
}

type briefItemView struct {
	Thumb, BeforeTitle, AfterTitle, BeforeDesc, AfterDesc string
	Tags                                                  []string
	Views                                                 string
	Before, After                                         float64
	BColor, AColor, Delta                                 string
	Fixes                                                 []briefFix
	Concept, Overlay, Why                                 string
	Alts                                                  []string
	Rows                                                  []briefRow
}

type briefView struct {
	L                   map[string]string
	C                   *model.Creator
	Lang, Summary, Date string
	Subs                string
	AvgBefore, AvgAfter float64
	RingBefore          template.HTML
	RingAfter           template.HTML
	Channel             []briefRow
	Items               []briefItemView
	Agency, Email       string
	Website, Sender     string
}

func firstLines(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > n {
		return strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

func delta(a, b float64) string {
	d := b - a
	if d >= 0.05 {
		return fmt.Sprintf("+%.1f", d)
	}
	if d <= -0.05 {
		return fmt.Sprintf("−%.1f", -d)
	}
	return "±0"
}

func scoreRows(before, after map[string]float64, L map[string]string, keys []string) []briefRow {
	var rows []briefRow
	for _, k := range keys {
		b, okb := before[k]
		a := after[k]
		if !okb || b <= 0 {
			continue
		}
		if a <= 0 {
			a = b
		}
		rows = append(rows, briefRow{Key: k, Label: L[k+"_el"], Before: b, After: a, BW: b * 10, AW: a * 10,
			BColor: bandColor[band(b)], AColor: bandColor[band(a)], Delta: delta(b, a)})
	}
	return rows
}

// RenderBrief builds the client-facing HTML of a brief.
func RenderBrief(d BriefData) ([]byte, error) {
	lang := d.Lang
	if lang != "el" {
		lang = "en"
	}
	L := briefLabels[lang]
	b := d.Brief
	v := briefView{L: L, C: d.Creator, Lang: lang, Summary: b.Summary, Date: time.Now().Format("2 Jan 2006"), Subs: compact(d.Creator.Subscribers),
		Agency: d.Agency, Email: d.Email, Website: d.Website, Sender: d.Sender}
	var sb, sa float64
	n := 0
	for _, it := range b.Items {
		if it.Error != "" {
			continue
		}
		n++
		sb += it.Before.Scores["overall"]
		sa += it.After.Scores["overall"]
		iv := briefItemView{Thumb: it.ThumbnailURL, BeforeTitle: it.Before.Title, AfterTitle: it.After.Title,
			BeforeDesc: firstLines(it.Before.Description, 320), AfterDesc: firstLines(it.After.Description, 320), Tags: it.After.Tags,
			Views: compact(it.Views), Before: it.Before.Scores["overall"], After: it.After.Scores["overall"], Why: it.Rationale}
		iv.BColor, iv.AColor = bandColor[band(iv.Before)], bandColor[band(iv.After)]
		iv.Delta = delta(iv.Before, iv.After)
		if len(iv.Tags) > 14 {
			iv.Tags = iv.Tags[:14]
		}
		for _, alt := range it.AltTitles {
			iv.Alts = append(iv.Alts, alt.Text)
		}
		if it.Thumbnail != nil {
			iv.Concept, iv.Overlay = it.Thumbnail.Concept, it.Thumbnail.TextOverlay
		}
		for i, ch := range it.Improvements {
			if i >= 6 {
				break
			}
			f := briefFix{Label: ch.Label, Fix: ch.Fix}
			if lang == "el" {
				if g, ok := rulesEL[ch.CheckID]; ok {
					f.Label, f.Fix = g.Label, g.Fix
				}
			} else {
				f.From = ch.Detail
			}
			iv.Fixes = append(iv.Fixes, f)
		}
		iv.Rows = scoreRows(it.Before.Scores, it.After.Scores, L, []string{"title", "description", "tags", "links"})
		v.Items = append(v.Items, iv)
	}
	if n > 0 {
		v.AvgBefore, v.AvgAfter = round1(sb/float64(n)), round1(sa/float64(n))
	}
	v.RingBefore = ring(v.AvgBefore, bandColor[band(v.AvgBefore)])
	v.RingAfter = ring(v.AvgAfter, bandColor[band(v.AvgAfter)])
	v.Channel = scoreRows(b.ChannelBefore, b.ChannelAfter, L, []string{"overall", "title", "description", "tags", "links", "thumbnail"})
	var buf bytes.Buffer
	if err := briefTpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func round1(f float64) float64 {
	return float64(int(f*10+0.5)) / 10
}

var briefTpl = template.Must(template.New("brief").Funcs(template.FuncMap{
	"f1":  func(x float64) string { return fmt.Sprintf("%.1f", x) },
	"inc": func(i int) int { return i + 1 },
}).Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.L.kicker}} · {{.C.Title}}</title>
<style>
:root{--ink:#0b0b0b;--ink2:#52514e;--muted:#898781;--line:#e1e0d9;--bg:#fcfcfb;--plane:#f4f4f1;--accent:#6250d6}
*{box-sizing:border-box}body{margin:0;background:var(--plane);color:var(--ink);font:14px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
.page{max-width:960px;margin:24px auto;background:var(--bg);border:1px solid var(--line);border-radius:18px;overflow:hidden}
header{padding:34px 38px;display:flex;gap:22px;align-items:center;border-bottom:1px solid var(--line);background:linear-gradient(120deg,rgba(98,80,214,.07),rgba(226,69,122,.05))}
header img{width:76px;height:76px;border-radius:50%;object-fit:cover}
.kicker{font-size:12px;letter-spacing:.08em;text-transform:uppercase;color:var(--accent);font-weight:700}
h1{margin:4px 0 4px;font-size:27px}h2{font-size:18px;margin:0 0 14px}h3{font-size:15px;margin:18px 0 8px}
.meta{color:var(--ink2)}.badge{display:inline-block;margin-top:8px;padding:3px 10px;border-radius:999px;border:1px dashed var(--muted);font-size:12px;color:var(--ink2)}
section{padding:28px 38px;border-bottom:1px solid var(--line)}
.summary{display:grid;grid-template-columns:auto 1fr;gap:28px;align-items:center}
.rings{display:flex;align-items:center;gap:10px}.rings .lbl{text-align:center;font-size:12px;color:var(--muted);font-weight:600;text-transform:uppercase;letter-spacing:.06em}
.arrow{font-size:26px;color:var(--muted)}
.lead{font-size:15.5px;color:var(--ink2)}
.row{display:grid;grid-template-columns:120px 1fr 48px 1fr 48px 56px;gap:10px;align-items:center;margin:8px 0;font-size:13px}
.track{height:9px;background:#ececea;border-radius:6px;overflow:hidden}.fill{height:100%;border-radius:6px}
.num{font-weight:700;text-align:right;font-variant-numeric:tabular-nums}
.delta{font-weight:700;color:#006300;text-align:right}
.head{font-size:11px;color:var(--muted);text-transform:uppercase;letter-spacing:.06em;font-weight:600}
.video{padding:28px 38px;border-bottom:1px solid var(--line);break-inside:avoid}
.vhead{display:flex;gap:16px;align-items:center;margin-bottom:14px}
.vhead img{width:168px;height:94px;object-fit:cover;border-radius:10px}
.score{display:inline-flex;align-items:center;gap:8px;font-weight:700;font-size:15px}
.dot{width:10px;height:10px;border-radius:50%;display:inline-block}
.pill{display:inline-block;padding:2px 9px;border-radius:999px;background:rgba(12,163,12,.12);color:#006300;font-weight:700;font-size:13px}
.ba{display:grid;grid-template-columns:1fr 1fr;gap:14px}
.box{border:1px solid var(--line);border-radius:12px;padding:12px 14px}
.box.after{border-color:rgba(98,80,214,.35);background:rgba(98,80,214,.04)}
.box .t{font-size:11px;font-weight:700;text-transform:uppercase;letter-spacing:.07em;color:var(--muted);margin-bottom:6px}
.box.after .t{color:var(--accent)}
.vt{font-size:15.5px;font-weight:650}.desc{white-space:pre-line;color:var(--ink2);font-size:13px}
.chip{display:inline-block;padding:2px 8px;border:1px solid var(--line);border-radius:999px;margin:3px 4px 0 0;font-size:12px;background:#fff}
ul.fixes{list-style:none;padding:0;margin:0}ul.fixes li{padding:8px 0;border-top:1px solid var(--line)}ul.fixes li:first-child{border-top:0}
.ok{color:#0ca30c;font-weight:700;margin-right:6px}.fx{color:var(--ink2);font-size:13px}.from{color:var(--muted);font-size:12px}
.concept{background:#fff;border:1px solid var(--line);border-radius:12px;padding:12px 14px;margin-top:12px}
footer{padding:20px 38px;color:var(--muted);font-size:12px;display:flex;justify-content:space-between;gap:10px}
@media print{body{background:#fff}.page{margin:0;border:0;border-radius:0}}
@media(max-width:720px){.ba,.summary{grid-template-columns:1fr}.row{grid-template-columns:90px 1fr 40px 1fr 40px 46px}}
</style></head><body><div class="page">
<header>{{if .C.AvatarURL}}<img src="{{.C.AvatarURL}}" alt="" referrerpolicy="no-referrer">{{end}}
<div><div class="kicker">{{.L.kicker}}</div><h1>{{.C.Title}}</h1><div class="meta">{{.C.Handle}} · {{.Subs}} {{.L.subs}}</div>
<span class="badge">{{.L.sample}}</span></div></header>

<section><h2>{{.L.summary}}</h2><div class="summary">
<div class="rings"><div><div class="lbl">{{.L.now}}</div>{{.RingBefore}}</div><div class="arrow">→</div><div><div class="lbl">{{.L.after}}</div>{{.RingAfter}}</div></div>
<div><p class="lead">{{.Summary}}</p><div class="meta" style="font-size:12px">{{.L.sampleAvg}}</div></div></div></section>

{{if .Channel}}<section><h2>{{.L.channel}}</h2>
<div class="row head"><div></div><div>{{.L.now}}</div><div></div><div>{{.L.after}}</div><div></div><div></div></div>
{{range .Channel}}<div class="row"><div>{{.Label}}</div>
<div class="track"><div class="fill" style="width:{{.BW}}%;background:{{.BColor}}"></div></div><div class="num">{{f1 .Before}}</div>
<div class="track"><div class="fill" style="width:{{.AW}}%;background:{{.AColor}}"></div></div><div class="num">{{f1 .After}}</div>
<div class="delta">{{.Delta}}</div></div>{{end}}
<p class="meta" style="font-size:12px;margin-top:12px">{{.L.scale}}</p></section>{{end}}

{{range $i, $it := .Items}}<div class="video">
<div class="vhead">{{if $it.Thumb}}<img src="{{$it.Thumb}}" alt="" referrerpolicy="no-referrer">{{end}}
<div><div class="meta" style="font-size:12px">#{{inc $i}} · {{$it.Views}} {{$.L.views}}</div>
<div class="score"><span class="dot" style="background:{{$it.BColor}}"></span>{{f1 $it.Before}} → <span class="dot" style="background:{{$it.AColor}}"></span>{{f1 $it.After}} <span class="pill">{{$it.Delta}}</span></div></div></div>
<div class="ba">
<div class="box"><div class="t">{{$.L.before}} · {{$.L.title}}</div><div class="vt">{{$it.BeforeTitle}}</div></div>
<div class="box after"><div class="t">{{$.L.after}} · {{$.L.title}}</div><div class="vt">{{$it.AfterTitle}}</div></div>
<div class="box"><div class="t">{{$.L.before}} · {{$.L.description}}</div><div class="desc">{{$it.BeforeDesc}}</div></div>
<div class="box after"><div class="t">{{$.L.after}} · {{$.L.description}}</div><div class="desc">{{$it.AfterDesc}}</div></div>
</div>
{{if $it.Tags}}<h3>{{$.L.tags}}</h3><div>{{range $it.Tags}}<span class="chip">{{.}}</span>{{end}}</div>{{end}}
{{if $it.Rows}}<h3>{{$.L.elements}}</h3>{{range $it.Rows}}<div class="row"><div>{{.Label}}</div>
<div class="track"><div class="fill" style="width:{{.BW}}%;background:{{.BColor}}"></div></div><div class="num">{{f1 .Before}}</div>
<div class="track"><div class="fill" style="width:{{.AW}}%;background:{{.AColor}}"></div></div><div class="num">{{f1 .After}}</div>
<div class="delta">{{.Delta}}</div></div>{{end}}{{end}}
{{if $it.Fixes}}<h3>{{$.L.fixed}}</h3><ul class="fixes">{{range $it.Fixes}}<li><span class="ok">✓</span><b>{{.Label}}</b>{{if .Fix}}<div class="fx">{{.Fix}}</div>{{end}}{{if .From}}<div class="from">{{$.L.before}}: {{.From}}</div>{{end}}</li>{{end}}</ul>{{end}}
{{if $it.Alts}}<h3>{{$.L.alts}}</h3>{{range $it.Alts}}<div class="chip" style="font-size:13px">{{.}}</div>{{end}}{{end}}
{{if or $it.Concept $it.Overlay}}<div class="concept"><b>{{$.L.concept}}</b>{{if $it.Overlay}} · {{$.L.overlay}}: “{{$it.Overlay}}”{{end}}{{if $it.Concept}}<div class="fx">{{$it.Concept}}</div>{{end}}</div>{{end}}
</div>{{end}}

<section><h2>{{.L.next}}</h2><p class="lead">{{.L.nextText}}</p></section>
<footer><span>{{.L.by}} {{if .Sender}}{{.Sender}} · {{end}}{{.Agency}}{{if .Email}} · {{.Email}}{{end}}{{if .Website}} · {{.Website}}{{end}}</span><span>{{.Date}}</span></footer>
</div></body></html>`))
