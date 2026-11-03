package insights

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

// Retention review: find the parts of a video where the audience changes
// quickly, and ask an AI what happens there. The times and the numbers come
// from YouTube; the model only reads them, it cannot change them.

const (
	retentionHookSec    = 30    // the opening of a video
	retentionTailShare  = 0.05  // the end screen: viewers always leave there
	retentionMaxDrops   = 3     // moments of each kind
	retentionMaxPeaks   = 2     //
	retentionMinDrop    = 0.015 // 1.5 % of the viewers in one part
	retentionMinPeak    = 0.01  // the audience grows only when viewers rewatch
	retentionWindowSec  = 30    // length of a part
	retentionWindowMin  = 2     // points (1 point = 1 % of the video)
	retentionWindowMax  = 5     //
	retentionMaxOpening = 0.25  // the opening is at most this share of the video
)

// AnalyzeRetention reads one retention curve.
func AnalyzeRetention(points []youtube.RetentionPoint, durationSec int) model.RetentionFacts {
	f := model.RetentionFacts{DurationSec: durationSec, Moments: []model.RetentionMoment{}}
	n := len(points)
	if n < 10 || durationSec <= 0 {
		return f
	}
	pts := append([]youtube.RetentionPoint(nil), points...)
	sort.Slice(pts, func(i, j int) bool { return pts[i].At < pts[j].At })
	sum := 0.0
	for _, p := range pts {
		sum += p.Watching
	}
	f.Average = sum / float64(n)

	secAt := func(i int) int { return int(math.Round(pts[i].At * float64(durationSec))) }
	// The opening: 30 seconds, or a quarter of a short video.
	hook := 0
	for i := range pts {
		if float64(secAt(i)) > retentionHookSec || pts[i].At > retentionMaxOpening {
			break
		}
		hook = i
	}
	f.HookSec, f.AtHook, f.HookVsPeers = secAt(hook), pts[hook].Watching, pts[hook].Relative

	// A part is about 30 seconds of the video.
	win := int(math.Ceil(retentionWindowSec / (float64(durationSec) / float64(n))))
	win = min(max(win, retentionWindowMin), retentionWindowMax)
	tail := n - int(math.Ceil(float64(n)*retentionTailShare))

	type part struct {
		i     int
		delta float64
	}
	var downs, ups []part
	var sizes []float64
	for i := hook; i+win < tail; i++ {
		d := pts[i].Watching - pts[i+win].Watching
		if d > 0 {
			downs = append(downs, part{i, d})
			sizes = append(sizes, d)
		} else if d < 0 {
			ups = append(ups, part{i, -d})
		}
	}
	// A drop must be clearly larger than the normal fall of this video.
	limit := retentionMinDrop
	if len(sizes) > 0 {
		sort.Float64s(sizes)
		limit = math.Max(limit, 2*sizes[len(sizes)/2])
	}
	pick := func(parts []part, limit float64, maxN int, kind, prefix string) {
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].delta > parts[j].delta })
		var used []int
		for _, p := range parts {
			if p.delta < limit || len(used) >= maxN {
				break
			}
			near := false
			for _, u := range used {
				if p.i < u+2*win && u < p.i+2*win {
					near = true
					break
				}
			}
			if near {
				continue
			}
			used = append(used, p.i)
			f.Moments = append(f.Moments, model.RetentionMoment{Kind: kind, FromSec: secAt(p.i), ToSec: secAt(p.i + win),
				Before: pts[p.i].Watching, After: pts[p.i+win].Watching})
		}
		// Numbered in the order of the video.
		start := len(f.Moments) - len(used)
		tailPart := f.Moments[start:]
		sort.Slice(tailPart, func(i, j int) bool { return tailPart[i].FromSec < tailPart[j].FromSec })
		for i := range tailPart {
			tailPart[i].ID = fmt.Sprintf("%s%d", prefix, i+1)
		}
	}
	pick(downs, limit, retentionMaxDrops, "drop", "D")
	pick(ups, retentionMinPeak, retentionMaxPeaks, "peak", "P")
	return f
}

// RetentionPrompt builds the AI prompt (system, user) for a retention review.
// It sends only what the review needs: the facts of this one video and the
// words spoken in the opening and around each moment.
func RetentionPrompt(title string, f model.RetentionFacts, captions []youtube.CaptionLine, lang string) (string, string) {
	language := "Greek (Ελληνικά), natural and with correct accents"
	if lang == "en" {
		language = "English"
	}
	sys := "You are a YouTube retention coach for an agency that works with Greek creators. " +
		"You get the measured facts of one video's audience retention and the words spoken at those moments. " +
		"Explain where the viewers leave and give the creator concrete changes for the NEXT video.\n" +
		"Rules:\n" +
		"- Retention shows where viewers leave, not why. Write the reason as probable, never as certain.\n" +
		"- Use only the captions below for what happens in the video. Never invent scenes, words or numbers. If there are no captions for a moment, leave \"what\" empty and give only a general fix.\n" +
		"- Each fix must be one concrete action that the creator can do in the next video. No general advice like \"make better content\".\n" +
		"- Be short and direct: one or two sentences per field.\n" +
		"Write every text field in " + language + ".\n" +
		`Return only JSON: {"summary":"two sentences: the main finding","hook":{"verdict":"good|ok|weak","why":"...","fix":"..."},` +
		`"moments":[{"id":"the id from the facts","what":"what happens at this moment","why":"the probable reason","fix":"what to do in the next video (for a P moment: how to do more of this)"}],` +
		`"nextVideo":["3 to 5 concrete actions for the next video, most important first"]}`

	var b strings.Builder
	fmt.Fprintf(&b, "Video: %s\nDuration: %s\n", title, youtube.ClockTime(f.DurationSec))
	fmt.Fprintf(&b, "Audience on average over the whole video: %.0f%% of the viewers.\n", f.Average*100)
	fmt.Fprintf(&b, "Opening: %.0f%% of the viewers are still watching at %s.", f.AtHook*100, youtube.ClockTime(f.HookSec))
	if f.HookVsPeers > 0 {
		fmt.Fprintf(&b, " Against videos of similar length: %.2f (0.5 is usual, higher is better).", f.HookVsPeers)
	}
	b.WriteString("\n\nWords in the opening:\n")
	b.WriteString(orNone(youtube.CaptionsBetween(captions, 0, float64(f.HookSec+15), 2000)))
	b.WriteString("\n\nMoments (D = viewers leave quickly, P = viewers rewatch):\n")
	if len(f.Moments) == 0 {
		b.WriteString("None: the audience falls evenly after the opening.\n")
	}
	for _, m := range f.Moments {
		fmt.Fprintf(&b, "\n%s: %s to %s, audience %.0f%% to %.0f%%.\nWords:\n%s\n", m.ID, youtube.ClockTime(m.FromSec), youtube.ClockTime(m.ToSec),
			m.Before*100, m.After*100, orNone(youtube.CaptionsBetween(captions, float64(m.FromSec-25), float64(m.ToSec+10), 1500)))
	}
	return sys, b.String()
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(no captions)"
	}
	return s
}

// ParseRetentionReview reads the model's JSON answer. The numbers and times
// stay those of the facts: an answer about an unknown moment is dropped.
func ParseRetentionReview(text string, f model.RetentionFacts) (*model.RetentionReview, error) {
	t := strings.TrimSpace(text)
	if i := strings.Index(t, "{"); i > 0 {
		t = t[i:]
	}
	if j := strings.LastIndex(t, "}"); j >= 0 && j < len(t)-1 {
		t = t[:j+1]
	}
	var in struct {
		Summary string `json:"summary"`
		Hook    struct {
			Verdict string `json:"verdict"`
			Why     string `json:"why"`
			Fix     string `json:"fix"`
		} `json:"hook"`
		Moments []struct {
			ID   string `json:"id"`
			What string `json:"what"`
			Why  string `json:"why"`
			Fix  string `json:"fix"`
		} `json:"moments"`
		NextVideo []string `json:"nextVideo"`
	}
	if err := json.Unmarshal([]byte(t), &in); err != nil {
		return nil, fmt.Errorf("retention review: %w", err)
	}
	if strings.TrimSpace(in.Summary) == "" {
		return nil, errors.New("retention review: the AI answer has no summary")
	}
	r := &model.RetentionReview{Summary: in.Summary, HookWhy: in.Hook.Why, HookFix: in.Hook.Fix, Facts: f,
		Findings: []model.RetentionFinding{}, NextVideo: []string{}, At: time.Now().UTC()}
	switch v := strings.ToLower(strings.TrimSpace(in.Hook.Verdict)); v {
	case "good", "ok", "weak":
		r.HookVerdict = v
	default:
		r.HookVerdict = "ok"
	}
	said := map[string]int{}
	for i, m := range in.Moments {
		said[strings.ToUpper(strings.TrimSpace(m.ID))] = i + 1
	}
	for _, m := range f.Moments {
		i := said[m.ID]
		if i == 0 {
			continue
		}
		a := in.Moments[i-1]
		r.Findings = append(r.Findings, model.RetentionFinding{RetentionMoment: m, What: a.What, Why: a.Why, Fix: a.Fix})
	}
	for _, n := range in.NextVideo {
		if n = strings.TrimSpace(n); n != "" {
			r.NextVideo = append(r.NextVideo, n)
		}
	}
	return r, nil
}
