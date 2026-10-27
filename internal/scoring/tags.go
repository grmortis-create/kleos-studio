package scoring

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"kleos/internal/model"
)

// TagsLength is the length of a tag list as counted by YouTube: characters
// of every tag, plus commas between tags, plus two quote characters for each
// tag that contains a space. The limit is 500.
func TagsLength(tags []string) int {
	n := 0
	for i, t := range tags {
		t = strings.TrimSpace(t)
		n += utf8.RuneCountInString(t)
		if strings.Contains(t, " ") {
			n += 2
		}
		if i > 0 {
			n++
		}
	}
	return n
}

func scoreTags(v *model.Video, ctx *Context, p *prepared, a *analysis) model.ElementScore {
	e := newElem(model.ElTags)
	if !v.TagsKnown {
		return unavailable(model.ElTags, "tags could not be read for this video")
	}
	var tags []tagInfo
	for _, t := range a.tags {
		if strings.TrimSpace(t.raw) != "" {
			tags = append(tags, t)
		}
	}
	n := len(tags)

	// --- count
	switch {
	case n == 0:
		e.add("tags.count", 0, model.CheckFail, "No tags", "Add 5-15 tags: the main keyword first, Greek and Greeklish spellings, the channel name.")
	case n <= 2:
		e.add("tags.count", 0.4, model.CheckWarn, fmt.Sprintf("%d tags", n), "Add more tags to reach 5-15.")
	case n <= 4:
		e.add("tags.count", 0.7, model.CheckWarn, fmt.Sprintf("%d tags", n), "Add a few more tags to reach 5-15.")
	case n <= 15:
		e.add("tags.count", 1, model.CheckPass, fmt.Sprintf("%d tags", n), "")
	case n <= 25:
		e.add("tags.count", 0.85, model.CheckPass, fmt.Sprintf("%d tags", n), "")
	default:
		e.add("tags.count", 0.6, model.CheckWarn, fmt.Sprintf("%d tags - too many dilutes relevance", n), "Keep the 10-15 most relevant tags.")
	}
	if n == 0 {
		for _, id := range []string{"tags.length", "tags.first", "tags.relevance", "tags.variants", "tags.mix", "tags.brand", "tags.duplicates", "tags.long"} {
			e.info(id, "No tags")
		}
		return e.result("")
	}

	// --- total length
	raw := make([]string, n)
	for i, t := range tags {
		raw[i] = t.raw
	}
	tl := TagsLength(raw)
	switch {
	case tl > 500:
		e.add("tags.length", 0, model.CheckFail, fmt.Sprintf("%d / 500 characters - YouTube will reject the tags", tl), "Remove tags until the total is under 500 characters.")
	case tl >= 100:
		e.add("tags.length", 1, model.CheckPass, fmt.Sprintf("%d / 500 characters", tl), "")
	default:
		e.add("tags.length", 0.6, model.CheckWarn, fmt.Sprintf("%d / 500 characters", tl), "Use the space for long-tail phrases and spelling variants.")
	}

	// --- first tag
	first := tags[0]
	switch {
	case a.kw == nil:
		shared := false
		for _, k := range first.keys {
			if a.titleKeys[k] {
				shared = true
				break
			}
		}
		if shared {
			e.add("tags.first", 1, model.CheckPass, fmt.Sprintf("First tag '%s' matches the title", first.raw), "")
		} else {
			e.add("tags.first", 0.4, model.CheckWarn, fmt.Sprintf("First tag '%s' is not in the title", first.raw), "Make the title's main search phrase the first tag.")
		}
	case containsAll(first.keySet, a.kw.keys) || (len(first.keys) > 0 && containsAll(toSetKeys(a.kw.keys), first.keys)):
		e.add("tags.first", 1, model.CheckPass, fmt.Sprintf("First tag '%s' = main keyword", first.raw), "")
	default:
		shared := false
		for _, k := range first.keys {
			if a.titleKeys[k] {
				shared = true
				break
			}
		}
		fix := fmt.Sprintf("Make '%s' the first tag.", a.kw.display)
		if shared {
			e.add("tags.first", 0.6, model.CheckWarn, fmt.Sprintf("First tag '%s' only partly matches the main keyword '%s'", first.raw, a.kw.display), fix)
		} else {
			e.add("tags.first", 0.2, model.CheckFail, fmt.Sprintf("First tag '%s' is not the main keyword '%s'", first.raw, a.kw.display), fix)
		}
	}

	// --- relevance
	var irrelevant []string
	for _, t := range tags {
		if tagRelevant(t, a, p) {
			continue
		}
		irrelevant = append(irrelevant, t.raw)
	}
	share := 1 - float64(len(irrelevant))/float64(n)
	d := fmt.Sprintf("%.0f%% of tags relate to the title/description", share*100)
	fix := ""
	if len(irrelevant) > 0 {
		fix = "Remove or replace unrelated tags: " + quoteList(irrelevant, 5)
		d += "; unrelated: " + quoteList(irrelevant, 3)
	}
	switch {
	case share >= 0.7:
		e.add("tags.relevance", 1, model.CheckPass, d, "")
	case share >= 0.4:
		e.add("tags.relevance", lerp(share, 0.4, 0.7, 0.45, 0.8), model.CheckWarn, d, fix)
	default:
		e.add("tags.relevance", 0.2, model.CheckFail, d, fix)
	}

	// --- Greek / Greeklish variants
	if a.greek {
		greekKeys := map[string]bool{}
		addGreek := func(ws []word) {
			for _, w := range ws {
				if w.content() && hasGreek(w.orig) {
					greekKeys[w.key] = true
				}
			}
		}
		addGreek(a.title)
		addGreek(a.descWords)
		for _, t := range tags {
			addGreek(t.words)
		}
		gk, gl, en := 0, 0, 0
		for _, t := range tags {
			switch {
			case hasGreek(t.raw):
				gk++
			case isGreeklishText(t.raw) || anyKey(t.keys, greekKeys):
				gl++
			default:
				en++
			}
		}
		d := fmt.Sprintf("%d Greek, %d Greeklish, %d English/other tags", gk, gl, en)
		example := ""
		src := ""
		if a.kw != nil && hasGreek(a.kw.display) {
			src = a.kw.display
		} else {
			for _, t := range tags {
				if hasGreek(t.raw) {
					src = t.raw
					break
				}
			}
		}
		if src != "" {
			example = quoteList(GreeklishVariants(src), 3)
		}
		switch {
		case gk > 0 && gl > 0:
			e.add("tags.variants", 1, model.CheckPass, d, "")
		case gk > 0:
			fx := "Add Greeklish spellings of the main keyword."
			if example != "" {
				fx = "Add Greeklish spellings, e.g. " + example + "."
			}
			e.add("tags.variants", 0.5, model.CheckWarn, d+" - no Greeklish", fx)
		case gl > 0:
			fx := "Add the main keyword in Greek script as a tag."
			if a.kw != nil && hasGreek(a.kw.display) {
				fx = fmt.Sprintf("Add '%s' (Greek script) as a tag.", a.kw.display)
			}
			e.add("tags.variants", 0.5, model.CheckWarn, d+" - no Greek-script tags", fx)
		default:
			e.add("tags.variants", 0.35, model.CheckWarn, d+" - no Greek or Greeklish tags", "Add the main keyword in Greek script and in Greeklish.")
		}
	}

	// --- broad + long-tail mix
	broad, long := 0, 0
	for _, t := range tags {
		switch nw := len(t.words); {
		case nw == 1:
			broad++
		case nw >= 2 && nw <= 4:
			long++
		}
	}
	switch {
	case broad > 0 && long > 0:
		e.add("tags.mix", 1, model.CheckPass, fmt.Sprintf("%d broad, %d long-tail", broad, long), "")
	case long == 0:
		e.add("tags.mix", 0.5, model.CheckWarn, fmt.Sprintf("Only one-word tags (%d)", broad), "Add 2-4 word phrases people actually search.")
	default:
		e.add("tags.mix", 0.5, model.CheckWarn, fmt.Sprintf("Only multi-word tags (%d)", long), "Add 1-2 broad one-word tags for the topic.")
	}

	// --- brand
	if p != nil && len(p.brandKeys) > 0 {
		found := ""
		for _, t := range tags {
			if brandMatch(t.phrase, p.brandKeys) {
				found = t.raw
				break
			}
		}
		if found != "" {
			e.add("tags.brand", 1, model.CheckPass, fmt.Sprintf("Brand tag '%s'", found), "")
		} else {
			name := ""
			if ctx.Creator != nil {
				name = ctx.Creator.Title
			}
			e.add("tags.brand", 0.3, model.CheckWarn, "No tag with the channel name", fmt.Sprintf("Add '%s' as a tag.", name))
		}
	}

	// --- duplicates
	seen := map[string]string{}
	var dups []string
	for _, t := range tags {
		k := strings.Join(strings.Fields(fold(t.raw)), " ")
		if prev, ok := seen[k]; ok {
			dups = append(dups, fmt.Sprintf("%s = %s", t.raw, prev))
			continue
		}
		seen[k] = t.raw
	}
	if len(dups) > 0 {
		e.add("tags.duplicates", 0.4, model.CheckWarn, fmt.Sprintf("%d duplicate(s): %s", len(dups), quoteList(dups, 3)), "Remove tags that differ only by accents or capital letters.")
	} else {
		e.add("tags.duplicates", 1, model.CheckPass, "No duplicates", "")
	}

	// --- tag shape
	var bad []string
	for _, t := range tags {
		if utf8.RuneCountInString(strings.TrimSpace(t.raw)) > 30 || len(t.words) > 5 || strings.Contains(t.raw, "#") {
			bad = append(bad, t.raw)
		}
	}
	if len(bad) > 0 {
		e.add("tags.long", 0.5, model.CheckWarn, fmt.Sprintf("%d over-long or '#' tags: %s", len(bad), quoteList(bad, 3)), "Shorten them to the 1-4 word phrase people search, without '#'.")
	} else {
		e.add("tags.long", 1, model.CheckPass, "All tags are short phrases", "")
	}
	return e.result("")
}

func anyKey(keys []string, set map[string]bool) bool {
	for _, k := range keys {
		if set[k] {
			return true
		}
	}
	return false
}

func brandMatch(phrase string, brands []string) bool {
	if phrase == "" {
		return false
	}
	for _, b := range brands {
		if b == "" {
			continue
		}
		if strings.Contains(phrase, b) || (len(phrase) >= 4 && strings.Contains(b, phrase)) {
			return true
		}
	}
	return false
}

func tagRelevant(t tagInfo, a *analysis, p *prepared) bool {
	for _, k := range t.keys {
		if a.titleKeys[k] || a.descKeys[k] {
			return true
		}
	}
	if p != nil && brandMatch(t.phrase, p.brandKeys) {
		return true
	}
	// a tag written as one word for a multi-word title phrase ("mousakasyntagi")
	if t.phrase != "" && len(t.keys) <= 1 {
		var b strings.Builder
		for _, w := range a.titleContent {
			b.WriteString(w.key)
		}
		if len(t.phrase) >= 5 && strings.Contains(b.String(), t.phrase) {
			return true
		}
	}
	return false
}
