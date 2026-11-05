package brands

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

func titles(list ...string) []model.Video {
	out := make([]model.Video, 0, len(list))
	for _, t := range list {
		out = append(out, model.Video{Title: t})
	}
	return out
}

func TestGuessTopic(t *testing.T) {
	if got := GuessTopic(titles("House of Candy, Barcelona #vlog #funny", "Vlog Κυριακής", "ΖΩ 24 ΩΡΕΣ ΣΤΟ ΑΜΑΞΙ", "Πως να ξεπεράσεις τον χωρισμό", "#barcelona #vlog")); got != "vlog" {
		t.Errorf("vlog: %q", got)
	}
	if got := GuessTopic(titles("GTA 6 ελληνικά", "Minecraft επεισόδιο 2", "Fortnite με φίλους", "Το δωμάτιό μου")); got != "gaming" {
		t.Errorf("gaming: %q", got)
	}
	// Too little evidence: no guess is better than a wrong guess.
	if got := GuessTopic(titles("Ντρέπομαι", "Τι έγινε σήμερα", "Vlog Κυριακής")); got != "" {
		t.Errorf("no clear topic: %q", got)
	}
	if got := GuessTopic(nil); got != "" {
		t.Errorf("no videos: %q", got)
	}
}

func TestPick(t *testing.T) {
	list := []model.Brand{
		{Name: "Novibet", Category: "betting", ProofLevel: model.ProofCampaign},
		{Name: "Logo", Category: "food", ProofLevel: model.ProofClient},
		{Name: "Weak", Category: "food", ProofLevel: model.ProofWeak},
		{Name: "Refused", Category: "food", ProofLevel: model.ProofCampaign, Status: model.BrandNo},
		{Name: "Hers", Category: "food", Videos: 1, Evidence: []model.BrandEvidence{{ChannelID: "UC1"}}},
		{Name: "A", Category: "fashion", ProofLevel: model.ProofCampaign},
		{Name: "B", Category: "fashion", Videos: 2, Evidence: []model.BrandEvidence{{ChannelID: "UC2"}}},
		{Name: "C", Category: "fashion", ProofLevel: model.ProofCampaign},
		{Name: "D", Category: "food", ProofLevel: model.ProofCampaign},
	}
	var got []string
	for _, b := range Pick(list, "UC1", 6) {
		got = append(got, b.Name)
	}
	if strings.Join(got, ",") != "A,B,D" {
		t.Errorf("picks %v", got)
	}
	if n := len(Pick(list, "UC1", 2)); n != 2 {
		t.Errorf("max: %d", n)
	}
}

func TestProspectMessage(t *testing.T) {
	f := model.SponsorFacts{Subscribers: 63700, AvgViews: 101000}
	picks := []model.Brand{{Name: "Elais (Unilever Hellas)", Category: "food", ProofLevel: model.ProofCampaign}, {Name: "Myprotein", Category: "fitness", Videos: 3}}
	el := ProspectMessage("el", "Cholidou", f, picks, "Agency")
	for _, want := range []string{"Cholidou", "64K", "101K", "• Elais (τρόφιμα και ποτά): έχει κάνει καμπάνια", "• Myprotein (γυμναστική): το βρήκαμε σε δημόσια βίντεο", "Δεν υποσχόμαστε χορηγία", "Agency"} {
		if !strings.Contains(el, want) {
			t.Errorf("Greek message has no %q:\n%s", want, el)
		}
	}
	en := ProspectMessage("en", "Cholidou", f, picks, "")
	for _, want := range []string{"Hi Cholidou", "• Elais (food): it ran a campaign", "We do not promise"} {
		if !strings.Contains(en, want) {
			t.Errorf("English message has no %q:\n%s", want, en)
		}
	}
}

// A channel that is not connected: the reasons say so, and betting cannot rank high.
func TestMatchPublicOnly(t *testing.T) {
	f := model.SponsorFacts{Category: "vlog", Subscribers: 63700, AvgViews: 100000, PublicOnly: true}
	beauty := MatchBrand(model.Brand{Category: "beauty"}, f)
	got := strings.Join(beauty.Reasons, " | ")
	for _, want := range []string{"gender of the audience is known only after the channel connects", "age of the audience is known only after the channel connects"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	betting := MatchBrand(model.Brand{Category: "betting"}, f)
	if betting.Score >= beauty.Score/2+10 || !strings.Contains(strings.Join(betting.Warnings, " "), "not known") {
		t.Errorf("betting %+v against %d", betting, beauty.Score)
	}
	// Each topic of the studio has its brands.
	for _, topic := range sortedTopics() {
		if len(topicFit[topic]) == 0 {
			t.Errorf("topic %s has no brands", topic)
		}
	}
}
