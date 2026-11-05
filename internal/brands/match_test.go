package brands

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

func gamingFacts() model.SponsorFacts {
	return model.SponsorFacts{Category: "gaming", Subscribers: 100000, AvgViews: 20000,
		Genders:   []model.NamedShare{{Name: "male", Share: 0.85}, {Name: "female", Share: 0.15}},
		Ages:      []model.NamedShare{{Name: "18-24", Share: 0.5}, {Name: "25-34", Share: 0.4}, {Name: "35-44", Share: 0.1}},
		Countries: []model.NamedShare{{Name: "GR", Share: 0.9}}}
}

func TestMatchBrand(t *testing.T) {
	f := gamingFacts()
	gaming := MatchBrand(model.Brand{Category: "gaming", Greek: true}, f)
	beauty := MatchBrand(model.Brand{Category: "beauty", Greek: true}, f)
	if gaming.Score < 90 {
		t.Errorf("a gaming brand on a gaming channel: %+v", gaming)
	}
	if beauty.Score >= gaming.Score-30 {
		t.Errorf("a beauty brand must score far lower on a male gaming channel: %d against %d", beauty.Score, gaming.Score)
	}
	if !strings.Contains(strings.Join(beauty.Reasons, " | "), "15% of the audience are women") {
		t.Errorf("reasons %v", beauty.Reasons)
	}
	if gaming.Score > 100 || gaming.Score < 0 {
		t.Errorf("score %d", gaming.Score)
	}
}

// A brand can differ from its category: a men's brand fits a channel of men.
func TestMatchGender(t *testing.T) {
	f := gamingFacts()
	women := MatchBrand(model.Brand{Category: "beauty"}, f)
	men := MatchBrand(model.Brand{Category: "beauty", Gender: "male"}, f)
	both := MatchBrand(model.Brand{Category: "beauty", Gender: "any"}, f)
	if men.Score <= women.Score || both.Score <= women.Score {
		t.Errorf("women %d, men %d, any %d", women.Score, men.Score, both.Score)
	}
	if !strings.Contains(strings.Join(men.Reasons, " | "), "85% of the audience are men") {
		t.Errorf("reasons %v", men.Reasons)
	}
}

// A brand works with channels of a certain size.
func TestMatchSize(t *testing.T) {
	f := gamingFacts()
	big := model.Brand{Category: "gaming", Evidence: []model.BrandEvidence{{Channel: "A", Subscribers: 2000000}, {Channel: "B", Subscribers: 3000000}, {Channel: "C", Subscribers: 2500000}}}
	near := model.Brand{Category: "gaming", Evidence: []model.BrandEvidence{{Channel: "A", Subscribers: 120000}}}
	a, b := MatchBrand(big, f), MatchBrand(near, f)
	if a.Score >= b.Score {
		t.Errorf("a brand of much larger channels must score lower: %d against %d", a.Score, b.Score)
	}
	if !strings.Contains(strings.Join(a.Reasons, " | "), "Much smaller") || !strings.Contains(strings.Join(b.Reasons, " | "), "Its size fits") {
		t.Errorf("reasons %v | %v", a.Reasons, b.Reasons)
	}
}

// Betting and alcohol are for adults only.
func TestMatchRegulated(t *testing.T) {
	f := gamingFacts()
	adult := MatchBrand(model.Brand{Category: "betting"}, f)
	if !strings.Contains(strings.Join(adult.Warnings, " "), "check the law") {
		t.Errorf("warnings %v", adult.Warnings)
	}
	f.Ages = append(f.Ages, model.NamedShare{Name: "13-17", Share: 0.2})
	teen := MatchBrand(model.Brand{Category: "betting"}, f)
	if teen.Score >= adult.Score/2 || !strings.Contains(strings.Join(teen.Warnings, " "), "under 18") {
		t.Errorf("under 18: %+v", teen)
	}
}

// Missing data is said, and it does not break the score.
func TestMatchNoData(t *testing.T) {
	m := MatchBrand(model.Brand{}, model.SponsorFacts{})
	got := strings.Join(m.Reasons, " | ")
	for _, want := range []string{"no topic yet", "no age data"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if m.Score <= 0 || m.Score >= 80 {
		t.Errorf("score %d", m.Score)
	}
	// Paid views are a warning.
	w := MatchBrand(model.Brand{Category: "tech"}, model.SponsorFacts{AdShare: 0.97})
	if !strings.Contains(strings.Join(w.Warnings, " "), "97%") {
		t.Errorf("warnings %v", w.Warnings)
	}
}
