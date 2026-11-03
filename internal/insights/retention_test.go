package insights

import (
	"strings"
	"testing"

	"kleos/internal/model"
	"kleos/internal/youtube"
)

// curve builds a slow, even fall with changes at some points (1 point = 1 %).
func curve(change func(i int) float64) []youtube.RetentionPoint {
	var out []youtube.RetentionPoint
	w := 1.0
	for i := 1; i <= 100; i++ {
		w += change(i)
		out = append(out, youtube.RetentionPoint{At: float64(i) / 100, Watching: w, Relative: 0.6})
	}
	return out
}

func TestAnalyzeRetention(t *testing.T) {
	// A 10-minute video: 1 % = 6 seconds.
	pts := curve(func(i int) float64 {
		switch {
		case i <= 5: // the opening: many leave
			return -0.06
		case i >= 40 && i < 43: // a clear drop at about 4:00
			return -0.06
		case i >= 70 && i < 72: // viewers rewatch at about 7:00
			return 0.03
		case i >= 96: // the end screen: must not count
			return -0.08
		}
		return -0.002
	})
	f := AnalyzeRetention(pts, 600)
	if f.HookSec != 30 || f.AtHook > 0.75 || f.AtHook < 0.65 || f.HookVsPeers != 0.6 {
		t.Fatalf("opening: %+v", f)
	}
	var drops, peaks int
	for _, m := range f.Moments {
		switch m.Kind {
		case "drop":
			drops++
			if m.ID != "D1" || m.FromSec < 200 || m.ToSec > 280 || m.After >= m.Before {
				t.Errorf("drop %+v", m)
			}
		case "peak":
			peaks++
			if m.ID != "P1" || m.FromSec < 380 || m.ToSec > 450 || m.After <= m.Before {
				t.Errorf("peak %+v", m)
			}
		}
	}
	if drops != 1 || peaks != 1 {
		t.Fatalf("moments %+v", f.Moments)
	}
}

// An even fall has no moments, and too few points give nothing.
func TestAnalyzeRetentionQuiet(t *testing.T) {
	f := AnalyzeRetention(curve(func(int) float64 { return -0.003 }), 600)
	if len(f.Moments) != 0 {
		t.Fatalf("moments %+v", f.Moments)
	}
	if f := AnalyzeRetention(nil, 600); f.Average != 0 || f.Moments == nil {
		t.Fatalf("empty: %+v", f)
	}
}

func TestRetentionPromptAndParse(t *testing.T) {
	pts := curve(func(i int) float64 {
		if i >= 40 && i < 43 {
			return -0.06
		}
		return -0.002
	})
	f := AnalyzeRetention(pts, 600)
	caps := []youtube.CaptionLine{{Start: 2, End: 5, Text: "Καλώς ήρθατε"}, {Start: 235, End: 239, Text: "τώρα μια διαφήμιση"}, {Start: 500, End: 505, Text: "μακριά"}}
	sys, p := RetentionPrompt("Τίτλος", f, caps, "el")
	for _, want := range []string{"Greek", "Never invent"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system has no %q", want)
		}
	}
	for _, want := range []string{"Τίτλος", "Καλώς ήρθατε", "τώρα μια διαφήμιση", "D1"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt has no %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "μακριά") {
		t.Errorf("the prompt must hold only the words near the moments:\n%s", p)
	}

	// A moment that the facts do not have is dropped, and the times stay ours.
	r, err := ParseRetentionReview("Here it is: "+`{"summary":"Φεύγουν στη διαφήμιση.","hook":{"verdict":"WEAK","why":"α","fix":"β"},
	 "moments":[{"id":"d1","what":"διαφήμιση","why":"γ","fix":"δ","fromSec":1},{"id":"D9","what":"bogus"}],"nextVideo":[" πρώτο ",""]}`, f)
	if err != nil {
		t.Fatal(err)
	}
	if r.HookVerdict != "weak" || len(r.Findings) != 1 || r.Findings[0].What != "διαφήμιση" || r.Findings[0].FromSec != f.Moments[0].FromSec {
		t.Fatalf("review %+v", r)
	}
	if len(r.NextVideo) != 1 || r.NextVideo[0] != "πρώτο" {
		t.Fatalf("next video %+v", r.NextVideo)
	}
	if _, err := ParseRetentionReview(`{"summary":""}`, f); err == nil {
		t.Fatal("an answer without a summary must fail")
	}
	if _, err := ParseRetentionReview("no json", f); err == nil {
		t.Fatal("no JSON must fail")
	}
}

func TestSplitByHistory(t *testing.T) {
	v := int64(5)
	i := int64(100)
	rows := []model.VideoDay{
		{VideoID: "old", Day: "2026-10-01", Views: &v},
		{VideoID: "reach", Day: "2026-10-01", Impressions: &i}, // impressions alone: no history yet
	}
	fresh, known := SplitByHistory([]string{"old", "reach", "new"}, rows)
	if strings.Join(fresh, ",") != "reach,new" || strings.Join(known, ",") != "old" {
		t.Fatalf("fresh %v, known %v", fresh, known)
	}
}
