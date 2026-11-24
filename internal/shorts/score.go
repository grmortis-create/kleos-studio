package shorts

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"kleos/internal/model"
)

// Features are the measured signals of one clip (from the clip engine).
// Nil / zero values mean "not measured"; such checks are skipped.
type Features struct {
	DurationSec       float64  `json:"durationSec"`
	Width             int      `json:"width"`
	Height            int      `json:"height"`
	FirstWordSec      *float64 `json:"firstWordSec,omitempty"`
	HookText          string   `json:"hookText,omitempty"`
	WordsPerSec       float64  `json:"wordsPerSec"`
	WordsPerSecHook   float64  `json:"wordsPerSecHook"`
	EndsOnSentence    *bool    `json:"endsOnSentence,omitempty"`
	SilenceRatio      *float64 `json:"silenceRatio,omitempty"`
	LongestSilenceSec *float64 `json:"longestSilenceSec,omitempty"`
	LoudnessLUFS      *float64 `json:"loudnessLufs,omitempty"`
	LoudnessPeakRatio *float64 `json:"loudnessPeakRatio,omitempty"`
	CutsPer10s        *float64 `json:"cutsPer10s,omitempty"`
	FaceCoverage      *float64 `json:"faceCoverage,omitempty"` // 0-1 of frames with a face
	FaceSize          *float64 `json:"faceSize,omitempty"`     // median face height / frame height
	FaceInHook        *bool    `json:"faceInHook,omitempty"`
	CaptionCoverage   *float64 `json:"captionCoverage,omitempty"` // 0-1 of speech covered
	ReplayPeakOverlap *float64 `json:"replayPeakOverlap,omitempty"`
	LoopHint          *float64 `json:"loopHint,omitempty"` // 0-1
	Layout            string   `json:"layout,omitempty"`   // single | split | fit | auto
	Variant           string   `json:"variant,omitempty"`  // captioned | clean
	Language          string   `json:"language,omitempty"` // el | en | ...
	TitleScore        *float64 `json:"titleScore,omitempty"`
}

// AIAnswer is one answer of the AI review.
type AIAnswer struct {
	ID     string  `json:"id"`
	Score  float64 `json:"score"` // 0, 1 or 2
	Reason string  `json:"reason,omitempty"`
	At     float64 `json:"at,omitempty"` // evidence timestamp (s)
}

// AIReview is the AI part of a score.
type AIReview struct {
	Answers  []AIAnswer `json:"answers"`
	Frames   int        `json:"frames"` // frames the model saw
	Summary  string     `json:"summary,omitempty"`
	Provider string     `json:"provider,omitempty"`
	Model    string     `json:"model,omitempty"`
}

// Value is the AI review on a 0-1 scale.
func (a *AIReview) Value() (float64, bool) {
	if a == nil || len(a.Answers) == 0 {
		return 0, false
	}
	sum := 0.0
	for _, x := range a.Answers {
		sum += math.Max(0, math.Min(2, x.Score))
	}
	return sum / float64(2*len(AIQuestions)), true
}

func (a *AIReview) answer(id string) (float64, bool) {
	if a == nil {
		return 0, false
	}
	for _, x := range a.Answers {
		if x.ID == id {
			return x.Score, true
		}
	}
	return 0, false
}

// PlatformScore is the score for one platform.
type PlatformScore struct {
	Platform string   `json:"platform"`
	Score    float64  `json:"score"`
	Band     string   `json:"band"`
	Caps     []string `json:"caps,omitempty"` // gates that capped the score
}

// ElementResult is one element of the measured score.
type ElementResult struct {
	Element string        `json:"element"`
	Score   float64       `json:"score"` // 1-10 (from the element's pass rate)
	Weight  float64       `json:"weight"`
	Checks  []model.Check `json:"checks"`
}

// Report is the full rating of a clip.
type Report struct {
	Overall   float64         `json:"overall"` // YouTube Shorts score
	Band      string          `json:"band"`
	Platforms []PlatformScore `json:"platforms"`
	Measured  float64         `json:"measured"` // M, 0-1
	AI        *float64        `json:"ai,omitempty"`
	Disputed  bool            `json:"disputed"` // measured and AI disagree a lot
	Elements  []ElementResult `json:"elements"`
	Fixes     []model.Check   `json:"fixes"` // failing / warning checks, most important first
	Review    *AIReview       `json:"review,omitempty"`
	Version   int             `json:"version"`
}

func band(s float64) string { return Band(s) }

// Band is the label of a Shorts score: viral, strong, good (6 - 6.9),
// average (5 - 5.9), weak or poor.
func Band(s float64) string {
	switch {
	case s >= 8.5:
		return "viral"
	case s >= 7:
		return "strong"
	case s >= 6:
		return "good"
	case s >= 5:
		return "average"
	case s >= 3:
		return "weak"
	}
	return "poor"
}

func ruleByID(id string) Rule {
	for _, r := range rules {
		if r.ID == id {
			return r
		}
	}
	return Rule{ID: id}
}

// grade returns a check for a rule: v = 1 pass, 0.5 warn, 0 fail.
func grade(id string, v float64, detail string) model.Check {
	r := ruleByID(id)
	max := map[string]float64{"high": 3, "medium": 2, "low": 1}[r.Impact]
	if max == 0 {
		max = 1
	}
	c := model.Check{ID: id, Label: r.Label, Impact: r.Impact, Detail: detail, Points: max * v, Max: max}
	switch {
	case v >= 0.999:
		c.Status = "pass"
	case v > 0:
		c.Status = "warn"
		c.Fix = r.Fix
	default:
		c.Status = "fail"
		c.Fix = r.Fix
	}
	return c
}

func between(x, lo, hi float64) bool { return x >= lo && x <= hi }

var (
	forwardRe = regexp.MustCompile(`(?i)\b(this|that's why|why|what happens|what happened|here's|the reason|secret|nobody|never|you won't believe|wait|watch|until)\b`)
	forwardEl = []string{"αυτό", "αυτη", "αυτή", "γιατί", "τι έγινε", "τι θα", "πώς", "ο λόγος", "το μυστικό", "κανείς", "ποτέ", "δεν θα πιστέψ", "περίμενε", "κοίτα", "μέχρι", "να σου πω", "ξέρεις τι"}
	claimEl   = []string{"καλύτερ", "χειρότερ", "πιο ", "όλοι", "τίποτα", "μοναδικ", "σοκ", "απίστευτ", "τρελ"}
	claimEn   = regexp.MustCompile(`(?i)\b(best|worst|most|everyone|nobody|crazy|insane|shocking|biggest|only)\b`)
	stakesEl  = []string{"λάθος", "πρόβλημα", "κίνδυν", "φοβ", "πόνο", "χάσ", "τσακ", "καβγά", "μίσ"}
	stakesEn  = regexp.MustCompile(`(?i)\b(mistake|problem|danger|wrong|lost|lose|fight|hate|scared|never again)\b`)
	numberRe  = regexp.MustCompile(`\d`)
	numberEl  = []string{"ένα ", "δύο", "τρία", "τρεις", "πέντε", "δέκα", "εκατό", "χίλια", "εκατομμύρι", "πρώτ"}
)

func containsAny(s string, list []string) bool {
	for _, w := range list {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// hookType classifies the opening words: 1 strong, 0.5 question only, 0 none.
func hookType(text string) (float64, string) {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" {
		return 0, "no words in the first 3 seconds"
	}
	var kinds []string
	if forwardRe.MatchString(t) || containsAny(t, forwardEl) {
		kinds = append(kinds, "curiosity gap")
	}
	if claimEn.MatchString(t) || containsAny(t, claimEl) {
		kinds = append(kinds, "bold claim")
	}
	if stakesEn.MatchString(t) || containsAny(t, stakesEl) {
		kinds = append(kinds, "stakes")
	}
	if numberRe.MatchString(t) || containsAny(t, numberEl) {
		kinds = append(kinds, "number")
	}
	if len(kinds) > 0 {
		return 1, strings.Join(kinds, ", ") + ": “" + trim(text, 70) + "”"
	}
	if strings.Contains(t, "?") || strings.Contains(t, ";") { // Greek question mark is ";"
		return 0.5, "only a question: “" + trim(text, 70) + "”"
	}
	return 0, "no curiosity, claim or stakes: “" + trim(text, 70) + "”"
}

func trim(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

func isGreek(s string) bool {
	g, l := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			l++
			if unicode.Is(unicode.Greek, r) {
				g++
			}
		}
	}
	return l > 0 && float64(g)/float64(l) > 0.4
}

// measure runs the measured checks for one platform.
func measure(f Features, platform string) map[string][]model.Check {
	out := map[string][]model.Check{}
	add := func(el string, c model.Check) { out[el] = append(out[el], c) }

	// hook
	if f.FirstWordSec != nil {
		v := 0.0
		switch s := *f.FirstWordSec; {
		case s <= 0.5:
			v = 1
		case s <= 1.5:
			v = 0.5
		}
		add("hook", grade("shorts.hook.speech_start", v, fmt.Sprintf("first word at %.1f s", *f.FirstWordSec)))
	}
	if f.HookText != "" || f.FirstWordSec != nil {
		v, d := hookType(f.HookText)
		add("hook", grade("shorts.hook.text_type", v, d))
	}
	if f.WordsPerSec > 0 && f.WordsPerSecHook > 0 {
		ratio := f.WordsPerSecHook / f.WordsPerSec
		v := 0.0
		switch {
		case ratio >= 1:
			v = 1
		case ratio >= 0.85:
			v = 0.5
		}
		add("hook", grade("shorts.hook.pace_first3", v, fmt.Sprintf("%.1f words/s in the opening vs %.1f overall", f.WordsPerSecHook, f.WordsPerSec)))
	}
	if f.FaceInHook != nil && f.FaceCoverage != nil && *f.FaceCoverage >= 0.2 {
		v := 0.0
		if *f.FaceInHook {
			v = 1
		}
		add("hook", grade("shorts.hook.face_first3", v, map[bool]string{true: "face visible in the opening", false: "no face in the first 3 seconds"}[*f.FaceInHook]))
	}

	// length
	if f.DurationSec > 0 {
		vertical := f.Height == 0 || f.Width == 0 || f.Height >= f.Width
		v := 1.0
		if f.DurationSec > 180 || !vertical {
			v = 0
		}
		add("length", grade("shorts.length.hard_max", v, fmt.Sprintf("%.0f s, %dx%d", f.DurationSec, f.Width, f.Height)))
		d := f.DurationSec
		switch platform {
		case YouTube:
			v = 0
			switch {
			case between(d, 15, 60):
				v = 1
			case between(d, 10, 15) || between(d, 60, 90):
				v = 0.5
			}
			add("length", grade("shorts.length.band", v, fmt.Sprintf("%.0f s", d)))
		case Reels:
			v = 0
			switch {
			case between(d, 30, 90):
				v = 1
			case between(d, 15, 30) || between(d, 90, 180):
				v = 0.5
			}
			add("length", grade("reels.length.band", v, fmt.Sprintf("%.0f s", d)))
		case TikTok:
			v = 0
			switch {
			case between(d, 61, 180):
				v = 1
			case between(d, 15, 61):
				v = 0.5
			}
			add("length", grade("tiktok.length.band", v, fmt.Sprintf("%.0f s", d)))
		}
	}

	// pacing
	if f.WordsPerSec > 0 {
		lo, hi, floor := 2.6, 4.0, 2.0
		if f.Language == "el" || isGreek(f.HookText) {
			lo, hi, floor = lo*0.85, hi*0.85, floor*0.85
		}
		v := 0.0
		switch w := f.WordsPerSec; {
		case between(w, lo, hi):
			v = 1
		case w >= floor:
			v = 0.5
		}
		add("pacing", grade("shorts.pacing.speech_rate", v, fmt.Sprintf("%.1f words per second", f.WordsPerSec)))
	}
	if f.SilenceRatio != nil && f.LongestSilenceSec != nil {
		r, l := *f.SilenceRatio, *f.LongestSilenceSec
		v := 0.0
		switch {
		case r <= 0.10 && l <= 0.8:
			v = 1
		case r <= 0.20 && l <= 1.5:
			v = 0.5
		}
		add("pacing", grade("shorts.pacing.silence", v, fmt.Sprintf("%.0f%% silence, longest pause %.1f s", r*100, l)))
	}
	if f.CutsPer10s != nil {
		c := *f.CutsPer10s
		v := 0.0
		switch {
		case between(c, 2, 5):
			v = 1
		case between(c, 1, 2) || between(c, 5, 8):
			v = 0.5
		}
		add("pacing", grade("shorts.pacing.cuts", v, fmt.Sprintf("%.1f visual changes per 10 s", c)))
	}

	// visual
	if f.FaceCoverage != nil && *f.FaceCoverage >= 0.05 {
		v := 0.0
		switch fc := *f.FaceCoverage; {
		case fc >= 0.6:
			v = 1
		case fc >= 0.3:
			v = 0.5
		}
		add("visual", grade("shorts.visual.face_coverage", v, fmt.Sprintf("face in %.0f%% of the frames", *f.FaceCoverage*100)))
		if f.FaceSize != nil {
			v = 0
			switch fs := *f.FaceSize; {
			case fs >= 0.20:
				v = 1
			case fs >= 0.10:
				v = 0.5
			}
			add("visual", grade("shorts.visual.face_size", v, fmt.Sprintf("face is %.0f%% of the frame height", *f.FaceSize*100)))
		}
	}
	if f.Height > 0 {
		v := 0.0
		switch {
		case f.Height >= 1920:
			v = 1
		case f.Height >= 1280:
			v = 0.5
		}
		add("visual", grade("shorts.visual.quality", v, fmt.Sprintf("%dx%d", f.Width, f.Height)))
	}
	if (platform == Reels || platform == TikTok) && f.Layout != "" {
		v := 1.0
		if f.Layout == "fit" {
			v = 0
		}
		add("visual", grade("shorts.visual.fills_screen", v, "layout "+f.Layout))
	}

	// captions (the clean variant has none on purpose: not scored)
	if f.CaptionCoverage != nil && f.Variant != "clean" {
		v := 0.0
		switch cc := *f.CaptionCoverage; {
		case cc >= 0.9:
			v = 1
		case cc >= 0.5:
			v = 0.5
		}
		add("captions", grade("shorts.captions.coverage", v, fmt.Sprintf("captions cover %.0f%% of the speech", *f.CaptionCoverage*100)))
	}

	// audio
	if f.LoudnessLUFS != nil {
		l := *f.LoudnessLUFS
		v := 0.0
		switch {
		case between(l, -16, -12):
			v = 1
		case between(l, -20, -16) || between(l, -12, -9):
			v = 0.5
		case l < -23:
			v = 0
		default:
			v = 0.25
		}
		add("audio", grade("shorts.audio.loudness", v, fmt.Sprintf("%.1f LUFS", l)))
	}
	if f.LoudnessPeakRatio != nil {
		p := *f.LoudnessPeakRatio
		v := 0.0
		switch {
		case between(p, 1.3, 3):
			v = 1
		case between(p, 1.1, 1.3) || between(p, 3, 5):
			v = 0.5
		}
		add("audio", grade("shorts.audio.energy", v, fmt.Sprintf("loudest moments %.1fx the median", p)))
	}

	// story
	if f.EndsOnSentence != nil {
		v := 0.0
		if *f.EndsOnSentence {
			v = 1
		}
		add("story", grade("shorts.story.ends_sentence", v, map[bool]string{true: "ends on a full sentence", false: "ends mid-sentence"}[*f.EndsOnSentence]))
	}

	// replay
	if f.ReplayPeakOverlap != nil {
		o := *f.ReplayPeakOverlap
		v := 0.0
		switch {
		case o >= 0.3:
			v = 1
		case o > 0:
			v = 0.5
		}
		add("replay", grade("shorts.replay.most_replayed", v, fmt.Sprintf("%.0f%% overlap with the most replayed parts", o*100)))
	}

	// loop (bonus: never a failure)
	if f.LoopHint != nil {
		v := 0.5
		if *f.LoopHint >= 0.5 {
			v = 1
		}
		add("loop", grade("shorts.loop.hint", v, fmt.Sprintf("loop similarity %.0f%%", *f.LoopHint*100)))
	}

	// metadata
	if f.TitleScore != nil {
		v := 0.0
		switch t := *f.TitleScore; {
		case t >= 7:
			v = 1
		case t >= 5:
			v = 0.5
		}
		add("metadata", grade("shorts.metadata.title", v, fmt.Sprintf("title %.1f / 10", *f.TitleScore)))
	}
	return out
}

func curve(r float64) float64 {
	r = math.Max(0, math.Min(1, r))
	return math.Round((1+9*math.Pow(r, 1.5))*10) / 10
}

// Score rates a clip. review may be nil (measured signals only).
func Score(f Features, review *AIReview) Report {
	rep := Report{Version: Version, Review: review}
	var yt PlatformScore
	for _, p := range []string{YouTube, Reels, TikTok} {
		checks := measure(f, p)
		m, elements := measured(checks)
		ps := platformScore(p, f, m, review, checks)
		rep.Platforms = append(rep.Platforms, ps)
		if p == YouTube {
			yt = ps
			rep.Measured = math.Round(m*1000) / 1000
			rep.Elements = elements
			for _, e := range elements {
				for _, c := range e.Checks {
					if c.Status != "pass" {
						rep.Fixes = append(rep.Fixes, c)
					}
				}
			}
		}
	}
	rep.Overall, rep.Band = yt.Score, yt.Band
	if a, ok := review.Value(); ok {
		a = math.Round(a*1000) / 1000
		rep.AI = &a
		rep.Disputed = math.Abs(rep.Measured-a) > 0.35
	}
	impact := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(rep.Fixes, func(i, j int) bool {
		a, b := rep.Fixes[i], rep.Fixes[j]
		if a.Status != b.Status {
			return a.Status == "fail"
		}
		return impact[a.Impact] < impact[b.Impact]
	})
	return rep
}

// measured returns M (0-1) and the per-element results. Elements without
// data give their weight to the others.
func measured(checks map[string][]model.Check) (float64, []ElementResult) {
	var out []ElementResult
	total, wsum := 0.0, 0.0
	for _, el := range Elements {
		cs := checks[el]
		if len(cs) == 0 {
			continue
		}
		pts, max := 0.0, 0.0
		for _, c := range cs {
			pts += c.Points
			max += c.Max
		}
		r := pts / max
		w := elementWeights[el]
		total += w * r
		wsum += w
		out = append(out, ElementResult{Element: el, Score: curve(r), Weight: w, Checks: cs})
	}
	if wsum == 0 {
		return 0, out
	}
	return total / wsum, out
}

func platformScore(p string, f Features, m float64, review *AIReview, checks map[string][]model.Check) PlatformScore {
	r := m
	if a, ok := review.Value(); ok {
		if review.Frames < 3 {
			r = 0.7*m + 0.3*a
		} else {
			r = 0.6*m + 0.4*a
		}
	}
	s := curve(r)
	ps := PlatformScore{Platform: p}
	cap := func(max float64, why string) {
		if s > max {
			s = max
		}
		ps.Caps = append(ps.Caps, why)
	}
	// Gates (lowest wins).
	noHook := f.FirstWordSec != nil && *f.FirstWordSec > 2 && strings.TrimSpace(f.HookText) == ""
	if noHook {
		cap(5.9, "no speech and no hook in the first 2 seconds")
	}
	if f.DurationSec > 180 || (f.Width > 0 && f.Height > 0 && f.Height < f.Width) {
		cap(1, "not a Short (over 3 minutes or horizontal)")
	}
	if f.EndsOnSentence != nil && !*f.EndsOnSentence {
		cap(6.9, "ends mid-sentence")
	}
	if q, ok := review.answer("q2"); ok && q == 0 {
		cap(5.9, "AI: not understandable without the full video")
	}
	if q, ok := review.answer("q3"); ok && q == 0 {
		cap(6.9, "AI: no payoff before the end")
	}
	if f.CaptionCoverage != nil && *f.CaptionCoverage < 0.5 && f.Variant != "clean" {
		cap(7.9, "captions cover less than half of the speech")
	}
	if (p == Reels || p == TikTok) && f.Layout == "fit" {
		cap(4.9, "blurred bars (fit layout) look like a repost on "+map[string]string{Reels: "Reels", TikTok: "TikTok"}[p])
	}
	if p == Reels && f.DurationSec > 180 {
		cap(4.9, "Reels over 3 minutes are not recommended to new audiences")
	}
	highFails := 0
	for _, cs := range checks {
		for _, c := range cs {
			if c.Status == "fail" && c.Impact == "high" {
				highFails++
			}
		}
	}
	switch {
	case highFails >= 2:
		cap(4.9, fmt.Sprintf("%d high-impact checks fail", highFails))
	case highFails == 1:
		cap(6.9, "a high-impact check fails")
	}
	// 9+ needs both the signals and the AI to be strong.
	if s >= 9 {
		a, ok := review.Value()
		if !ok || m < 0.8 || a < 0.8 {
			cap(8.9, "9+ needs strong measured signals and a strong AI review")
		}
	}
	ps.Score, ps.Band = s, band(s)
	return ps
}

// ---------------------------------------------------------------------------
// AI review
// ---------------------------------------------------------------------------

// ReviewPrompt builds the AI review prompt (system, user) for a clip.
func ReviewPrompt(title, transcript string, durationSec float64, frameTimes []float64, variant string) (string, string) {
	var b strings.Builder
	b.WriteString("You review a YouTube Short cut from a longer video by a Greek creator. ")
	b.WriteString("Answer every question with 0, 1 or 2 as written, based only on the transcript and the frames. Be strict: 2 means clearly yes.\n")
	b.WriteString("Return only JSON: {\"answers\":[{\"id\":\"q1\",\"score\":0|1|2,\"reason\":\"one short sentence\",\"at\":seconds}], \"summary\":\"one sentence: the main reason it will or will not go viral\"}.\n\nQuestions:\n")
	for _, q := range AIQuestions {
		fmt.Fprintf(&b, "%s: %s\n", q.ID, q.Text)
	}
	sys := b.String()
	var u strings.Builder
	fmt.Fprintf(&u, "Title: %s\nDuration: %.0f s\nVersion: %s\n", title, durationSec, firstNonEmpty(variant, "captioned"))
	if len(frameTimes) > 0 {
		u.WriteString("Frames (in order) at seconds:")
		for _, t := range frameTimes {
			fmt.Fprintf(&u, " %.1f", t)
		}
		u.WriteString("\n")
	}
	u.WriteString("Transcript (Greek or Greeklish, with times):\n")
	u.WriteString(trim(transcript, 6000))
	return sys, u.String()
}

// ParseReview reads the model's JSON answer.
func ParseReview(text string, frames int) (*AIReview, error) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "{"); i > 0 {
		t = t[i:]
	}
	if j := strings.LastIndex(t, "}"); j >= 0 && j < len(t)-1 {
		t = t[:j+1]
	}
	var r AIReview
	if err := json.Unmarshal([]byte(t), &r); err != nil {
		return nil, fmt.Errorf("AI review: %w", err)
	}
	known := map[string]bool{}
	for _, q := range AIQuestions {
		known[q.ID] = true
	}
	var ok []AIAnswer
	seen := map[string]bool{}
	for _, a := range r.Answers {
		a.ID = strings.ToLower(strings.TrimSpace(a.ID))
		if !known[a.ID] || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		a.Score = math.Max(0, math.Min(2, math.Round(a.Score)))
		ok = append(ok, a)
	}
	if len(ok) < len(AIQuestions)/2 {
		return nil, fmt.Errorf("AI review: only %d of %d answers", len(ok), len(AIQuestions))
	}
	r.Answers, r.Frames = ok, frames
	return &r, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
