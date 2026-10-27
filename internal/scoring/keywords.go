package scoring

import (
	"sort"
	"strings"

	"kleos/internal/model"
	"kleos/internal/socials"
)

type kwAgg struct {
	stat    model.KeywordStat
	forms   map[string]int
	perfSum float64
	perfN   int
	lastVid int
	fields  uint8 // per-current-video field flags
}

const (
	fTitle uint8 = 1 << iota
	fTags
	fDesc
)

// Keywords returns the top keywords of a channel with usage stats. Titles,
// tags and descriptions are tokenized (Greek + English stopwords removed,
// accents merged), unigrams and bigrams are counted, template lines shared
// by most descriptions are ignored. Sorted by number of videos, then title
// and tag usage. limit <= 0 means 30.
func Keywords(videos []model.Video, limit int) []model.KeywordStat {
	if limit <= 0 {
		limit = 30
	}
	if len(videos) == 0 {
		return nil
	}
	// template lines (in >= 50% of videos, at least 3)
	lineFreq := map[string]int{}
	for i := range videos {
		for l := range descLines(videos[i].Description) {
			lineFreq[l]++
		}
	}
	tmplMin := maxInt(3, (len(videos)+1)/2)

	agg := map[string]*kwAgg{}
	add := func(vi int, key, form string, field uint8, perf float64) {
		k := agg[key]
		if k == nil {
			k = &kwAgg{forms: map[string]int{}, lastVid: -1}
			agg[key] = k
		}
		k.stat.Count++
		k.forms[form]++
		if k.lastVid != vi {
			k.lastVid = vi
			k.fields = 0
			k.stat.Videos++
			k.perfSum += perf
			k.perfN++
		}
		if k.fields&field == 0 {
			k.fields |= field
			switch field {
			case fTitle:
				k.stat.InTitle++
			case fTags:
				k.stat.InTags++
			case fDesc:
				k.stat.InDesc++
			}
		}
	}
	emit := func(vi int, ws []word, field uint8, perf float64) {
		var prev *word
		for i := range ws {
			w := &ws[i]
			if !w.content() {
				continue
			}
			add(vi, w.fold, strings.ToLower(w.orig), field, perf)
			if prev != nil {
				add(vi, prev.fold+" "+w.fold, strings.ToLower(prev.orig+" "+w.orig), field, perf)
			}
			prev = w
		}
	}
	for vi := range videos {
		v := &videos[vi]
		emit(vi, words(v.Title), fTitle, v.Performance)
		for _, t := range v.Tags {
			emit(vi, words(t), fTags, v.Performance)
		}
		var kept []string
		for _, ln := range strings.Split(v.Description, "\n") {
			if n := normLine(ln); n != "" && lineFreq[n] >= tmplMin {
				continue
			}
			kept = append(kept, ln)
		}
		body := strings.Join(kept, "\n")
		emit(vi, words(maskLinks(body, socials.Find(body))), fDesc, v.Performance)
	}

	minVideos := 1
	if len(videos) >= 5 {
		minVideos = 2
	}
	out := make([]model.KeywordStat, 0, len(agg))
	for _, k := range agg {
		if k.stat.Videos < minVideos {
			continue
		}
		bigram := false
		best, bestN := "", -1
		for f, n := range k.forms {
			if n > bestN || (n == bestN && f < best) {
				best, bestN = f, n
			}
		}
		if strings.Contains(best, " ") {
			bigram = true
		}
		if bigram && k.stat.Count < 2 {
			continue
		}
		k.stat.Term = best
		if k.perfN > 0 {
			k.stat.AvgPerf = round2(k.perfSum / float64(k.perfN))
		}
		out = append(out, k.stat)
	}
	score := func(s model.KeywordStat) float64 {
		c := s.Count
		if c > 50 {
			c = 50
		}
		return float64(s.Videos)*3 + float64(s.InTitle)*2 + float64(s.InTags) + float64(c)*0.1
	}
	sort.Slice(out, func(i, j int) bool {
		si, sj := score(out[i]), score(out[j])
		if si != sj {
			return si > sj
		}
		return out[i].Term < out[j].Term
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
