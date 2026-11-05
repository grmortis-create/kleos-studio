package brands

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

func video(title, desc string) model.Video {
	return model.Video{ID: "v1", Title: title, Description: desc, PublishedAt: time.Now()}
}

func TestFind(t *testing.T) {
	cases := []struct {
		name, title, desc string
		want, strong      bool
		brand             string
	}{
		{"greek partner", "iPhone", "Κάτι άλλο\n*Το βίντεο έγινε σε συνεργασία με το Skroutz\nτέλος", true, true, "Skroutz"},
		{"accents and caps", "x", "ΣΕ ΣΥΝΕΡΓΑΣΊΑ ΜΕ ΤΟΝ ΓΕΡΜΑΝΟ, ο Αλέξανδρος", true, true, "ΓΕΡΜΑΝΟ"},
		{"mention", "x", "σε συνεργασία με τον ‪@germanosgr‬ τα iPhone", true, true, "germanosgr"},
		{"sponsor word", "x", "Χορηγός: Trade Republic", true, true, "Trade Republic"},
		{"hash ad", "x", "#ad Στο GTA τα λεφτά γίνονται αμάξια\nhttps://traderepublic.com/x", true, true, ""},
		{"code is weak", "x", "Με τον κωδικό MARIA έχεις έκπτωση", true, false, ""},
		{"nothing", "Vlog", "Γεια σας φίλοι\nΔείτε το βίντεο\nhttps://instagram.com/x", false, false, ""},
		{"no false ad", "x", "Το bad και το dad #adventure", false, false, ""},
	}
	for _, c := range cases {
		s, ok := Find(video(c.title, c.desc), "Κανάλι", 1000)
		if ok != c.want || s.Strong != c.strong {
			t.Errorf("%s: found %v, strong %v", c.name, ok, s.Strong)
			continue
		}
		if c.brand != "" {
			if got := RuleBrand(s); got != c.brand {
				t.Errorf("%s: brand %q, want %q", c.name, got, c.brand)
			}
		}
	}
	// Social links are not brands, and the brand's link stays.
	s, _ := Find(video("x", "σε συνεργασία με το Skroutz\nhttps://www.skroutz.gr/a?b=1\nhttps://instagram.com/me\nhttps://youtu.be/abc"), "Κ", 1)
	if strings.Join(s.Domains, ",") != "skroutz.gr" {
		t.Errorf("domains %v", s.Domains)
	}
}

func TestKey(t *testing.T) {
	for _, pair := range [][2]string{{Key("Germanos", ""), Key("ΓΕΡΜΑΝΟΣ", "")}, {Key("Germanos", ""), Key("germanosgr", "")}, {Key("Skroutz", ""), Key("anything", "https://www.skroutz.gr/")}, {Key("Trade Republic", ""), Key("TRADE REPUBLIC", "")}} {
		if pair[0] != pair[1] || pair[0] == "" {
			t.Errorf("%q != %q", pair[0], pair[1])
		}
	}
	if !IsGreekSite("https://www.skroutz.gr") || IsGreekSite("traderepublic.com") {
		t.Error("Greek site")
	}
	// A subdomain is not the brand: app.temu.com must not be "app".
	for _, c := range [][2]string{{"lp.freedom24.com", "freedom24"}, {"freedom24.club", "freedom24"}, {"https://app.temu.com/x?y=1", "temu"}, {"eu.libernovo.com", "libernovo"}, {"public.com.gr", "public"}, {"shop.public.com.gr", "public"}, {"lidl-hellas.gr", "lidl"}} {
		if got := Key("whatever", c[0]); got != c[1] {
			t.Errorf("Key of %s = %q, want %q", c[0], got, c[1])
		}
	}
	for _, c := range [][2]string{{"lp.freedom24.com", "freedom24.com"}, {"public.com.gr", "public.com.gr"}, {"https://www.skroutz.gr/a", "skroutz.gr"}, {"Skroutz", ""}} {
		if got := RootDomain(c[0]); got != c[1] {
			t.Errorf("RootDomain of %s = %q, want %q", c[0], got, c[1])
		}
	}
	// Words in brackets and a country do not make another brand.
	for _, c := range [][2]string{{"Elais (Unilever Hellas)", "Elais"}, {"Vodafone Greece", "Vodafone"}, {"Lidl Hellas", "Lidl"}, {"L'Oréal", "L'Oreal"}, {"Nescafé", "NESCAFE"}, {"Lancôme", "Lancome"}} {
		if NameKey(c[0]) != NameKey(c[1]) {
			t.Errorf("%q and %q are one brand: %q, %q", c[0], c[1], NameKey(c[0]), NameKey(c[1]))
		}
	}
}

func TestIndex(t *testing.T) {
	x := NewIndex([]model.Brand{{Key: "traderepublic", Name: "Trade Republic", Website: "traderepublic.com"}, {Key: "skroutz", Name: "Skroutz"}})
	// The same name with another website, and the same website with another name.
	if k, ok := x.Resolve("Trade Republic", "trade.re"); !ok || k != "traderepublic" {
		t.Errorf("same name: %q %v", k, ok)
	}
	if k, ok := x.Resolve("TR Bank", "https://www.traderepublic.com/x"); !ok || k != "traderepublic" {
		t.Errorf("same website: %q %v", k, ok)
	}
	if k, ok := x.Resolve("Germanos", "germanos.gr"); ok || k != "germanos" {
		t.Errorf("new brand: %q %v", k, ok)
	}
	x.Add("germanos", "Germanos", "germanos.gr")
	if k, ok := x.Resolve("ΓΕΡΜΑΝΟΣ", ""); !ok || k != "germanos" {
		t.Errorf("after add: %q %v", k, ok)
	}
}

func TestPlatformIsWholeDomain(t *testing.T) {
	for d, want := range map[string]bool{"x.com": true, "www.x.com": true, "netflix.com": false, "t.me": true, "market.media": false, "m.youtube.com": true, "youtube.com": true, "bit.ly": true, "skroutz.gr": false} {
		if isPlatform(d) != want {
			t.Errorf("isPlatform(%s) = %v", d, !want)
		}
	}
}

func TestTitleAloneDeclares(t *testing.T) {
	s, ok := Find(video("Σε συνεργασία με το Skroutz: το νέο κινητό", "Γεια σας φίλοι"), "Κ", 1)
	if !ok || !s.Strong || RuleBrand(s) != "Skroutz" {
		t.Errorf("title: %+v %v", s, ok)
	}
}

func TestMentions(t *testing.T) {
	s, _ := Find(video("Vlog", "*Το βίντεο έγινε σε συνεργασία με την MyProtein*\nhttps://www.germanos.gr"), "Κ", 1)
	for _, c := range []struct {
		name, key string
		want      bool
	}{{"Myprotein", "myprotein", true}, {"ΓΕΡΜΑΝΟΣ", "germanos", true}, {"Skroutz", "skroutz", false}, {"LG", "lg", false}} {
		if mentions(c.name, c.key, s) != c.want {
			t.Errorf("mentions %s != %v", c.name, c.want)
		}
	}
	s, _ = Find(video("Το νέο LG", "σε συνεργασία με την LG"), "Κ", 1)
	if !mentions("LG", "lg", s) {
		t.Error("a whole short word")
	}
}

// A group that fails goes again. "No brand" from the AI is an answer, so the rule
// must not bring that brand back. Only a group that never got an answer goes to the rule.
func TestReadWithAI(t *testing.T) {
	var list []Snippet
	for i := 0; i < aiBatchSize+1; i++ {
		s, ok := Find(video("x", "σε συνεργασία με το Skroutz"), "Κ", 1)
		if !ok {
			t.Fatal("no snippet")
		}
		list = append(list, s)
	}
	calls := 0
	scan := Scanner{RetryWait: time.Millisecond, Ask: func(_ context.Context, _, prompt string) (string, error) {
		calls++
		if calls == 1 {
			return `{"items":[{"i":1,"brand":"Skroutz","kind":"paid"}]}`, nil // the first group: an answer
		}
		if calls == 2 {
			return "", errors.New("HTTP 429") // the second group: it goes again
		}
		return `{"items":[{"i":1,"brand":"Germanos","kind":"paid"}]}`, nil
	}}
	var res Result
	found, unread, err := scan.readWithAI(context.Background(), list, &res, func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 3 || res.AIFailed != 0 || len(unread) != 0 || res.AIError != "" {
		t.Errorf("calls %d, failed %d, unread %d, error %q", calls, res.AIFailed, len(unread), res.AIError)
	}
	if found[0][0].Brand != "Skroutz" || found[aiBatchSize][0].Brand != "Germanos" {
		t.Errorf("findings %+v", found)
	}

	// The AI never answers for one group: only that group goes to the rule.
	calls = 0
	scan.Ask = func(_ context.Context, _, prompt string) (string, error) {
		calls++
		if strings.Contains(prompt, "ITEM 2") {
			return `{"items":[]}`, nil
		}
		return "", errors.New("HTTP 503")
	}
	res = Result{}
	_, unread, err = scan.readWithAI(context.Background(), list, &res, func(float64, string) {})
	if err != nil {
		t.Fatal(err)
	}
	if res.AIFailed != 1 || len(unread) != 1 || !unread[aiBatchSize] || unread[0] || !strings.Contains(res.AIError, "503") {
		t.Errorf("failed %d, unread %v, error %q", res.AIFailed, unread, res.AIError)
	}
	if calls != 1+1+aiRetryPasses {
		t.Errorf("calls %d", calls)
	}
}

func TestBatch(t *testing.T) {
	s, _ := Find(video("Τίτλος", "σε συνεργασία με το Skroutz\nhttps://skroutz.gr"), "Κανάλι", 10)
	sys, p := BatchPrompt([]Snippet{s})
	for _, want := range []string{"Never invent", "self"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system has no %q", want)
		}
	}
	for _, want := range []string{"ITEM 1", "Κανάλι", "σε συνεργασία με το Skroutz", "skroutz.gr"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt has no %q", want)
		}
	}
	got, err := ParseBatch(`Answer: {"items":[{"i":1,"brand":"Skroutz","website":"skroutz.gr","category":"retail","greek":true,"kind":"PAID","quote":"σε συνεργασία"},
	 {"i":1,"brand":"Own Shop","kind":"self"},{"i":1,"brand":"","kind":"paid"},{"i":9,"brand":"Bogus","kind":"paid"},{"i":1,"brand":"News","kind":"none"}]}`, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Brand != "Skroutz" || got[0].Kind != "paid" {
		t.Fatalf("findings %+v", got)
	}
	if _, err := ParseBatch("no json", 1); err == nil {
		t.Error("no JSON must fail")
	}
	// A quote that the text does not have is replaced by the real line.
	if q := quoteOf(Finding{Quote: "invented words"}, s); q != "σε συνεργασία με το Skroutz" {
		t.Errorf("quote %q", q)
	}
	if q := quoteOf(Finding{Quote: "ΣΕ ΣΥΝΕΡΓΑΣΊΑ"}, s); q != "ΣΕ ΣΥΝΕΡΓΑΣΊΑ" {
		t.Errorf("quote %q", q)
	}
}

func TestResearchListIsValid(t *testing.T) {
	list, err := ResearchBrands()
	if err != nil {
		t.Fatal(err)
	}
	cats := map[string]bool{}
	for _, c := range Categories {
		cats[c] = true
	}
	seen := map[string]bool{}
	for _, b := range list {
		if !cats[b.Category] {
			t.Errorf("%s: unknown category %q", b.Name, b.Category)
		}
		if !strings.HasPrefix(b.SourceURL, "http") || strings.TrimSpace(b.Proof) == "" {
			t.Errorf("%s: a researched brand needs a source and a proof", b.Name)
		}
		switch b.ProofLevel {
		case model.ProofCampaign, model.ProofClient, model.ProofWeak:
		default:
			t.Errorf("%s: proof level %q", b.Name, b.ProofLevel)
		}
		if b.Gender != "" && b.Gender != "male" && b.Gender != "female" && b.Gender != "any" {
			t.Errorf("%s: gender %q", b.Name, b.Gender)
		}
		if seen[b.Key] {
			t.Errorf("%s: the key %q is twice in the list", b.Name, b.Key)
		}
		seen[b.Key] = true
	}
	if len(list) < 150 {
		t.Errorf("the list has only %d brands", len(list))
	}
}
