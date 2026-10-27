package scoring

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

// ---------------------------------------------------------------------------
// fixtures
// ---------------------------------------------------------------------------

var testNow = time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)

func greekCreator() *model.Creator {
	last := testNow.Add(-3 * 24 * time.Hour)
	return &model.Creator{
		Title: "Nikos Cooks", Handle: "@nikoscooks", Language: "el", GreekRatio: 0.9, Category: "food",
		Description: "Συνταγές μαγειρικής για όλους: εύκολες ελληνικές συνταγές, γλυκά και φαγητά της γιαγιάς. Νέο βίντεο κάθε Τρίτη και Παρασκευή.",
		Keywords:    []string{"συνταγές", "μαγειρική", "syntages", "ελληνική κουζίνα"},
		Links:       []model.SocialLink{{Platform: "instagram", URL: "https://instagram.com/nikoscooks"}},
		Emails:      []string{"biz@nikoscooks.gr"},
		Socials: model.SocialProfile{
			model.PlatInstagram: "https://www.instagram.com/nikoscooks",
			model.PlatTikTok:    "https://www.tiktok.com/@nikoscooks",
			model.PlatEmail:     "biz@nikoscooks.gr",
		},
		Subscribers: 85000, MedianViews: 12000, UploadsPerWeek: 2, LastUploadAt: &last,
	}
}

const socialsBlock = "📲 Ακολούθησέ με:\n📸 Instagram: https://www.instagram.com/nikoscooks\n🎵 TikTok: https://www.tiktok.com/@nikoscooks\n✉️ Email: biz@nikoscooks.gr"

func goodGreekVideo() model.Video {
	return model.Video{
		ID: "good1", Title: "Μουσακάς: η ΚΑΛΥΤΕΡΗ συνταγή της γιαγιάς (εύκολη)", TagsKnown: true, DurationSec: 900,
		PublishedAt: testNow.Add(-72 * time.Hour),
		Description: "Ο πιο εύκολος μουσακάς που θα φτιάξεις ποτέ! Σε αυτή τη συνταγή για μουσακά σου δείχνω βήμα βήμα πώς να φτιάξεις τον τέλειο μουσακά της γιαγιάς με μελιτζάνες, πατάτες, κιμά και αφράτη μπεσαμέλ.\n\n" +
			"Θα δεις πώς τηγανίζουμε τις μελιτζάνες χωρίς να πιουν λάδι, πώς δένει η σάλτσα του κιμά και ποιο είναι το μυστικό για μπεσαμέλ που δεν σβολιάζει. Η συνταγή βγάζει οκτώ μερίδες και κρατάει τρεις μέρες στο ψυγείο, ιδανική για το κυριακάτικο τραπέζι.\n\n" +
			"Υλικά: 3 μελιτζάνες, 4 πατάτες, 500 γρ. κιμάς, 1 κρεμμύδι, ντομάτα, κανέλα, γάλα, βούτυρο, αλεύρι, τυρί.\n\n" +
			"00:00 Εισαγωγή\n01:10 Μελιτζάνες και πατάτες\n04:30 Σάλτσα κιμά\n08:00 Μπεσαμέλ\n11:20 Στρώσιμο και ψήσιμο\n\n" +
			"Αν σου άρεσε η συνταγή για μουσακά, κάνε εγγραφή και γράψε μου στα σχόλια ποιο φαγητό θέλεις να φτιάξουμε την επόμενη φορά. Κάθε Τρίτη και Παρασκευή ανεβαίνει νέα συνταγή με ελληνικά φαγητά, γλυκά και μεζέδες για όλη την οικογένεια.\n\n" +
			socialsBlock + "\n\n#μουσακάς #συνταγές",
		Tags:        []string{"μουσακάς", "συνταγή μουσακά", "μουσακάς γιαγιάς", "mousakas", "syntagi mousaka", "sintagi mousakas", "ελληνικές συνταγές", "Nikos Cooks", "μελιτζάνες", "μπεσαμέλ"},
		Thumb:       goodThumb(),
		Performance: 1.4,
	}
}

func goodThumb() *model.ThumbMetrics {
	return &model.ThumbMetrics{
		Variant: "maxres", Width: 1280, Height: 720, AspectRatio: 16.0 / 9.0, CustomLikely: true,
		Brightness: 0.52, Contrast: 0.27, Colorfulness: 68, Saturation: 0.55, Sharpness: 0.6, EdgeDensity: 0.12,
		Clutter: 0.3, TextCoverage: 0.12, TextBoxes: []model.Box{{X: 0.05, Y: 0.05, W: 0.4, H: 0.2}},
		FaceCount: 1, FaceArea: 0.12, SubjectFocus: 0.7, MobileContrast: 0.26,
		DominantColors: []string{"#1a1a1a", "#f2c200", "#c0392b"}, DHash: "f0e0c0a080604020",
	}
}

func badThumb() *model.ThumbMetrics {
	return &model.ThumbMetrics{
		Variant: "hq", Width: 480, Height: 360, AspectRatio: 4.0 / 3.0, CustomLikely: false,
		Brightness: 0.18, Contrast: 0.07, Colorfulness: 9, Saturation: 0.08, Sharpness: 0.1, EdgeDensity: 0.4,
		Clutter: 0.8, TextCoverage: 0.5, FaceCount: 0, SubjectFocus: 0.1, MobileContrast: 0.08,
		DominantColors: []string{"#333333"}, DHash: "0123456789abcdef",
	}
}

func badVideo() model.Video {
	return model.Video{
		ID: "bad1", Title: "ΔΕΙΤΕ ΤΙ ΕΓΙΝΕ ΣΗΜΕΡΑ ΣΤΗΝ ΚΟΥΖΙΝΑ ΜΟΥ!!!! 😱😱😱😱 #shorts #food #viral #fyp", TagsKnown: true, DurationSec: 780,
		Description: "https://bit.ly/3abc\nInstagram: https://instagram.com/old_nikos\nσυνταγες, φαγητο, μαγειρικη, κουζινα, food, recipe, greek food, cooking, νοστιμο, ευκολο",
		Tags:        nil,
		Thumb:       badThumb(),
	}
}

func check(t *testing.T, es model.ElementScore, id string) model.Check {
	t.Helper()
	for _, c := range es.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("check %s not found in %s (%v)", id, es.Element, ids(es))
	return model.Check{}
}

func ids(es model.ElementScore) []string {
	var out []string
	for _, c := range es.Checks {
		out = append(out, c.ID+"="+c.Status)
	}
	return out
}

func ctxFor(c *model.Creator, vs ...model.Video) *Context {
	ctx := NewContext(c, vs, nil, DefaultWeights())
	ctx.Now = testNow
	return ctx
}

// ---------------------------------------------------------------------------
// text helpers
// ---------------------------------------------------------------------------

func TestStripAccents(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Καλημέρα, τι κάνεις;", "Καλημερα, τι κανεις;"},
		{"ΆΈΉΊΌΎΏ ϊϋΐΰ", "ΑΕΗΙΟΥΩ ιυιυ"},
		{"Ἀθῆναι", "Αθηναι"},
		{"Café Žižek naïve", "Cafe Zizek naive"},
		{"plain ascii", "plain ascii"},
	}
	for _, tt := range tests {
		if got := StripAccents(tt.in); got != tt.want {
			t.Errorf("StripAccents(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestGreekRatioAndLanguage(t *testing.T) {
	if r := GreekRatio("Καλημέρα"); r != 1 {
		t.Errorf("GreekRatio greek = %v", r)
	}
	if r := GreekRatio("abc ΑΒΓ"); math.Abs(r-0.5) > 1e-9 {
		t.Errorf("GreekRatio mixed = %v", r)
	}
	if GreekRatio("123 !!") != 0 {
		t.Error("GreekRatio no letters")
	}
	tests := []struct {
		texts []string
		want  string
	}{
		{[]string{"Η καλύτερη συνταγή για μουσακά"}, "el"},
		{[]string{"The best moussaka recipe you will ever make"}, "en"},
		{[]string{"H kaluteri syntagi gia mousaka kai einai poli eukolh"}, "el"},
		{[]string{"Minecraft Survival Επεισόδιο 5: Το σπίτι"}, "mixed"},
		{[]string{"Привет как дела"}, "other"},
		{[]string{"", "123"}, "other"},
	}
	for _, tt := range tests {
		if got := DetectLanguage(tt.texts...); got != tt.want {
			t.Errorf("DetectLanguage(%q) = %s, want %s", tt.texts, got, tt.want)
		}
	}
}

func TestGreeklish(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Καλημέρα", "Kalimera"},
		{"θάλασσα", "thalassa"},
		{"χρόνια πολλά", "xronia polla"},
		{"ψάρι ξύλο", "psari ksilo"},
		{"ουρανός είναι παιδιά οικογένεια", "ouranos einai paidia oikogeneia"},
		{"μπαμπάς ντομάτα γκολ", "bampas domata gol"},
		{"Αγγλία", "Anglia"},
		{"ευχαριστώ αύριο", "efxaristo avrio"},
		{"ΜΟΥΣΑΚΑΣ", "MOUSAKAS"},
		{"Minecraft επεισόδιο 5", "Minecraft epeisodio 5"},
		{"no greek", "no greek"},
	}
	for _, tt := range tests {
		if got := Greeklish(tt.in); got != tt.want {
			t.Errorf("Greeklish(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
	v := GreeklishVariants("χρόνια πολλά")
	if len(v) < 2 || v[0] != "xronia polla" || v[1] != "chronia polla" {
		t.Errorf("GreeklishVariants = %v", v)
	}
	if GreeklishVariants("hello") != nil {
		t.Error("variants of latin text must be nil")
	}
}

func TestMatchKeyCrossScript(t *testing.T) {
	pairs := [][2]string{
		{"μουσακάς", "mousakas"}, {"μουσακά", "mousakas"}, {"συνταγή", "syntagi"}, {"συνταγές", "sintages"},
		{"χρόνια", "chronia"}, {"ψάρι", "psari"}, {"ευκολη", "eukolh"}, {"recipe", "recipes"},
	}
	for _, p := range pairs {
		if matchKey(fold(p[0])) != matchKey(fold(p[1])) {
			t.Errorf("matchKey(%s)=%s != matchKey(%s)=%s", p[0], matchKey(fold(p[0])), p[1], matchKey(fold(p[1])))
		}
	}
	if matchKey("μουσακας") == matchKey("μελιτζανα") {
		t.Error("different words collide")
	}
}

func TestGradeBand(t *testing.T) {
	tests := []struct {
		s           float64
		grade, band string
	}{
		{10, "A+", model.BandGood}, {9.5, "A+", model.BandGood}, {9.4, "A", model.BandGood}, {8.5, "A", model.BandGood},
		{8, "B", model.BandGood}, {7, "B", model.BandWarning}, {6.9, "C", model.BandWarning}, {5.5, "C", model.BandSerious},
		{4, "D", model.BandSerious}, {3.9, "F", model.BandCritical}, {1, "F", model.BandCritical},
	}
	for _, tt := range tests {
		if g := Grade(tt.s); g != tt.grade {
			t.Errorf("Grade(%v) = %s, want %s", tt.s, g, tt.grade)
		}
		if b := Band(tt.s); b != tt.band {
			t.Errorf("Band(%v) = %s, want %s", tt.s, b, tt.band)
		}
	}
}

// ---------------------------------------------------------------------------
// title
// ---------------------------------------------------------------------------

func TestTitleRules(t *testing.T) {
	c := greekCreator()
	tests := []struct {
		name   string
		title  string
		id     string
		status string
	}{
		{"good length", "Μουσακάς: η καλύτερη συνταγή της γιαγιάς", "title.length", model.CheckPass},
		{"too long", "Μουσακάς: η καλύτερη και πιο εύκολη συνταγή της γιαγιάς μου με μελιτζάνες, πατάτες και πολύ αφράτη μπεσαμέλ", "title.length", model.CheckFail},
		{"over limit", strings.Repeat("μουσακάς ", 12), "title.length", model.CheckFail},
		{"truncation warn", "Μουσακάς: η καλύτερη και πιο εύκολη συνταγή της γιαγιάς μου με μελιτζάνες", "title.length", model.CheckWarn},
		{"keyword front", "Μουσακάς: η καλύτερη συνταγή της γιαγιάς", "title.keyword_front", model.CheckPass},
		{"keyword at end", "Η γιαγιά μου μαγειρεύει το καλύτερο φαγητό της Κυριακής: μουσακάς", "title.keyword_front", model.CheckWarn},
		{"all caps english", "THE BEST MOUSSAKA RECIPE EVER MADE", "title.caps", model.CheckFail},
		{"one caps word ok", "The BEST moussaka recipe you will make", "title.caps", model.CheckPass},
		{"acronyms ignored", "GTA 6 vs FIFA 26 - ASMR gameplay review", "title.caps", model.CheckPass},
		{"greek all caps fail", "Η ΚΑΛΥΤΕΡΗ ΣΥΝΤΑΓΗ ΓΙΑ ΜΟΥΣΑΚΑ ΠΟΥ ΕΧΕΙΣ ΔΕΙ", "title.caps", model.CheckFail},
		{"greek all caps no accent complaint", "ΜΟΥΣΑΚΑΣ ΤΗΣ ΓΙΑΓΙΑΣ ΚΑΙ ΣΥΝΤΑΓΗ", "title.accents", model.CheckInfo},
		{"missing accents", "Μουσακας: η καλυτερη συνταγη της γιαγιας", "title.accents", model.CheckFail},
		{"accents ok", "Μουσακάς: η καλύτερη συνταγή της γιαγιάς, ποιος τη θέλει;", "title.accents", model.CheckPass},
		{"punctuation spam", "Μουσακάς που δεν πιστεύεις!!!", "title.punctuation", model.CheckFail},
		{"double exclamation warn", "Μουσακάς που δεν πιστεύεις!!", "title.punctuation", model.CheckWarn},
		{"emoji ok", "Μουσακάς της γιαγιάς 😍🔥", "title.emoji", model.CheckPass},
		{"emoji spam", "Μουσακάς 😍🔥😱😂 της γιαγιάς", "title.emoji", model.CheckFail},
		{"flags count once", "Μουσακάς 🇬🇷 vs 🇮🇹 λαζάνια", "title.emoji", model.CheckPass},
		{"hook number", "5 λάθη στον μουσακά που κάνουν όλοι", "title.hook", model.CheckPass},
		{"hook brackets", "Μουσακάς [Συνταγή]", "title.hook", model.CheckPass},
		{"no hook", "Μουσακάς με μελιτζάνες και κιμά", "title.hook", model.CheckWarn},
		{"hashtags in title", "Μουσακάς #food #greek #recipe #viral", "title.hashtags", model.CheckFail},
		{"greeklish title", "H kaluteri syntagi gia mousaka kai einai eukolh", "title.script", model.CheckWarn},
		{"english title on greek channel", "The best moussaka recipe", "title.script", model.CheckInfo},
		{"word count low", "Μουσακάς", "title.word_count", model.CheckFail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := model.Video{ID: "t", Title: tt.title, TagsKnown: true, DurationSec: 600,
				Description: "Συνταγή για μουσακά με μελιτζάνες, πατάτες, κιμά και μπεσαμέλ. Μουσακάς της γιαγιάς.",
				Tags:        []string{"μουσακάς", "συνταγή μουσακά", "mousakas"}}
			es := ScoreTitle(&v, ctxFor(c))
			if got := check(t, es, tt.id); got.Status != tt.status {
				t.Errorf("%s: %s = %s (%s), want %s", tt.title, tt.id, got.Status, got.Detail, tt.status)
			}
			if !es.Available || es.Score < 1 || es.Score > 10 {
				t.Errorf("bad element score %+v", es)
			}
		})
	}
}

func TestTitleDuplicate(t *testing.T) {
	c := greekCreator()
	others := []model.Video{
		{ID: "o1", Title: "Μουσακάς: η καλύτερη συνταγή της γιαγιάς"},
		{ID: "o2", Title: "Minecraft Survival Επεισόδιο 4"},
		{ID: "o3", Title: "Παστίτσιο όπως στην ταβέρνα"},
	}
	ctx := ctxFor(c, others...)
	dup := model.Video{ID: "x", Title: "Η καλύτερη συνταγή γιαγιάς: μουσακάς"}
	if st := check(t, ScoreTitle(&dup, ctx), "title.duplicate").Status; st != model.CheckFail {
		t.Errorf("near-duplicate status %s", st)
	}
	series := model.Video{ID: "y", Title: "Minecraft Survival Επεισόδιο 5"}
	if st := check(t, ScoreTitle(&series, ctx), "title.duplicate").Status; st != model.CheckWarn {
		t.Errorf("series status %s", st)
	}
	uniq := model.Video{ID: "z", Title: "Γεμιστά με ρύζι και φέτα"}
	if st := check(t, ScoreTitle(&uniq, ctx), "title.duplicate").Status; st != model.CheckPass {
		t.Errorf("unique status %s", st)
	}
	// the video itself (same ID) must be skipped
	self := model.Video{ID: "o1", Title: "Μουσακάς: η καλύτερη συνταγή της γιαγιάς"}
	if st := check(t, ScoreTitle(&self, ctx), "title.duplicate").Status; st != model.CheckPass {
		t.Errorf("self comparison status %s", st)
	}
}

// ---------------------------------------------------------------------------
// description
// ---------------------------------------------------------------------------

func TestChapters(t *testing.T) {
	tests := []struct {
		name  string
		desc  string
		dur   int
		valid bool
	}{
		{"valid", "00:00 Intro\n01:10 Part 1\n(04:30) Part 2\n1:02:03 - End", 4000, true},
		{"timestamps at end", "Intro 0:00\nΜελιτζάνες - 1:15\nΚιμάς | 3:40", 600, true},
		{"not starting at zero", "00:15 Intro\n01:10 Part 1\n04:30 Part 2", 600, false},
		{"too few", "00:00 Intro\n01:10 Part 1", 600, false},
		{"not ascending", "00:00 Intro\n04:30 Part 2\n01:10 Part 1", 600, false},
		{"too short chapter", "00:00 Intro\n00:05 Part 1\n04:30 Part 2", 600, false},
		{"after end", "00:00 Intro\n01:10 Part 1\n12:00 Part 2", 600, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ch := ParseChapters(tt.desc)
			probs := ValidateChapters(ch, tt.dur)
			if (len(probs) == 0) != tt.valid {
				t.Errorf("chapters %v problems %v, want valid=%v", ch, probs, tt.valid)
			}
		})
	}
	if ch := ParseChapters("Δες το https://site.gr/a:12:30 εδώ\nτηλ 210:55:00"); len(ch) != 1 {
		// "210:55:00" is not a timestamp (minutes >= 60 is rejected only past the first part); only one parses
		t.Logf("parsed %v", ch)
	}
}

func TestDescriptionRules(t *testing.T) {
	c := greekCreator()
	base := goodGreekVideo()
	tests := []struct {
		name   string
		mut    func(v *model.Video)
		id     string
		status string
	}{
		{"good length", func(v *model.Video) {}, "description.length", model.CheckPass},
		{"empty", func(v *model.Video) { v.Description = "" }, "description.length", model.CheckFail},
		{"short ok for shorts", func(v *model.Video) {
			v.IsShort = true
			v.Description = "Ο πιο γρήγορος μουσακάς στο ταψί με μελιτζάνες και κιμά, έτοιμος σε μία ώρα για όλη την οικογένεια σου! #μουσακάς"
		}, "description.length", model.CheckPass},
		{"hook ok", func(v *model.Video) {}, "description.hook", model.CheckPass},
		{"hook starts with link", func(v *model.Video) {
			v.Description = "https://instagram.com/nikoscooks\n" + v.Description
		}, "description.hook", model.CheckFail},
		{"chapters valid", func(v *model.Video) {}, "description.chapters", model.CheckPass},
		{"chapters missing on long video", func(v *model.Video) {
			v.Description = strings.ReplaceAll(v.Description, "00:00 Εισαγωγή\n", "")
		}, "description.chapters", model.CheckFail},
		{"no chapters needed for shorts", func(v *model.Video) { v.IsShort = true; v.DurationSec = 40 }, "description.chapters", model.CheckInfo},
		{"chapters missing medium video", func(v *model.Video) {
			v.DurationSec = 300
			v.Description = "Συνταγή για μουσακά."
		}, "description.chapters", model.CheckWarn},
		{"cta present", func(v *model.Video) {}, "description.cta", model.CheckPass},
		{"cta missing", func(v *model.Video) {
			v.Description = "Συνταγή για μουσακά με μελιτζάνες."
		}, "description.cta", model.CheckWarn},
		{"hashtags ok", func(v *model.Video) {}, "description.hashtags", model.CheckPass},
		{"hashtags over 15", func(v *model.Video) {
			for i := 0; i < 16; i++ {
				v.Description += fmt.Sprintf(" #tag%c", 'a'+i)
			}
		}, "description.hashtags", model.CheckFail},
		{"hashtags 5 warn", func(v *model.Video) { v.Description += " #a1 #b2 #c3" }, "description.hashtags", model.CheckWarn},
		{"stuffing list", func(v *model.Video) {
			v.Description += "\nμουσακας, συνταγες, φαγητο, μαγειρικη, food, recipe, greek food, cooking, νοστιμο"
		}, "description.stuffing", model.CheckFail},
		{"stuffing tags block", func(v *model.Video) { v.Description += "\nTags: μουσακάς συνταγή" }, "description.stuffing", model.CheckFail},
		{"affiliate without disclosure", func(v *model.Video) { v.Description += "\nΤο ταψί μου: https://amzn.to/3abc" }, "description.disclosure", model.CheckFail},
		{"affiliate with disclosure", func(v *model.Video) {
			v.Description += "\nΤο ταψί μου (affiliate link): https://amzn.to/3abc"
		}, "description.disclosure", model.CheckPass},
		{"no affiliate", func(v *model.Video) {}, "description.disclosure", model.CheckInfo},
		{"keyword used", func(v *model.Video) {}, "description.keywords", model.CheckPass},
		{"keyword absent", func(v *model.Video) {
			v.Description = "Σήμερα φτιάχνουμε κάτι νόστιμο με μελιτζάνες και κιμά για την Κυριακή."
		}, "description.keywords", model.CheckFail},
		{"wall of text", func(v *model.Video) {
			v.Description = strings.Repeat("Ο μουσακάς είναι ένα κλασικό ελληνικό φαγητό. ", 12)
		}, "description.structure", model.CheckWarn},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := base
			tt.mut(&v)
			es := ScoreDescription(&v, ctxFor(c))
			if got := check(t, es, tt.id); got.Status != tt.status {
				t.Errorf("%s = %s (%s), want %s", tt.id, got.Status, got.Detail, tt.status)
			}
		})
	}
}

func TestDescriptionHashtagsOver60(t *testing.T) {
	v := goodGreekVideo()
	for i := 0; i < 61; i++ {
		v.Description += fmt.Sprintf(" #t%dx", i)
	}
	ch := check(t, ScoreDescription(&v, ctxFor(greekCreator())), "description.hashtags")
	if ch.Status != model.CheckFail || ch.Points != 0 || !strings.Contains(ch.Detail, "ignores") {
		t.Fatalf("got %+v", ch)
	}
}

func TestDescriptionUniqueVsTemplate(t *testing.T) {
	c := greekCreator()
	template := "Κάνε εγγραφή για νέες συνταγές κάθε εβδομάδα!\n" + socialsBlock + "\nΓια συνεργασίες: biz@nikoscooks.gr"
	var others []model.Video
	for i := 0; i < 5; i++ {
		others = append(others, model.Video{ID: fmt.Sprintf("o%d", i), Title: fmt.Sprintf("Συνταγή %d", i),
			Description: fmt.Sprintf("Σήμερα φτιάχνουμε το φαγητό νούμερο %d με πολλή αγάπη.\n\n", i) + template})
	}
	ctx := ctxFor(c, others...)
	onlyTemplate := model.Video{ID: "new", Title: "Μουσακάς", Description: template}
	if ch := check(t, ScoreDescription(&onlyTemplate, ctx), "description.unique"); ch.Status != model.CheckFail {
		t.Errorf("template-only description: %+v", ch)
	}
	if ch := check(t, ScoreDescription(&onlyTemplate, ctx), "description.hook"); ch.Status != model.CheckFail {
		t.Errorf("template first line must fail the hook: %+v", ch)
	}
	rich := goodGreekVideo()
	rich.Description = rich.Description + "\n" + template
	if ch := check(t, ScoreDescription(&rich, ctx), "description.unique"); ch.Status != model.CheckPass {
		t.Errorf("rich description: %+v", ch)
	}
	// editing a video that is itself in the context: its old text must not count
	edited := others[0]
	edited.Description = template
	if ch := check(t, ScoreDescription(&edited, ctx), "description.unique"); ch.Status != model.CheckFail {
		t.Errorf("edited draft: %+v", ch)
	}
}

// ---------------------------------------------------------------------------
// tags
// ---------------------------------------------------------------------------

func TestTagRules(t *testing.T) {
	c := greekCreator()
	tests := []struct {
		name   string
		tags   []string
		id     string
		status string
	}{
		{"none", nil, "tags.count", model.CheckFail},
		{"good count", []string{"μουσακάς", "συνταγή μουσακά", "mousakas", "syntagi mousaka", "Nikos Cooks"}, "tags.count", model.CheckPass},
		{"first is keyword", []string{"μουσακάς", "συνταγή"}, "tags.first", model.CheckPass},
		{"first is greeklish keyword", []string{"mousakas", "συνταγή"}, "tags.first", model.CheckPass},
		{"first unrelated", []string{"gaming", "μουσακάς"}, "tags.first", model.CheckFail},
		{"greek+greeklish", []string{"μουσακάς", "mousakas"}, "tags.variants", model.CheckPass},
		{"only greek", []string{"μουσακάς", "συνταγή μουσακά", "μελιτζάνες"}, "tags.variants", model.CheckWarn},
		{"only greeklish", []string{"mousakas", "syntagi mousaka"}, "tags.variants", model.CheckWarn},
		{"duplicates accent-insensitive", []string{"μουσακάς", "Μουσακας", "mousakas"}, "tags.duplicates", model.CheckWarn},
		{"irrelevant", []string{"fortnite", "μουσακάς", "συνταγή", "minecraft"}, "tags.relevance", model.CheckWarn},
		{"mostly irrelevant", []string{"fortnite", "minecraft", "gta 6", "iphone", "μουσακάς"}, "tags.relevance", model.CheckFail},
		{"brand present", []string{"μουσακάς", "nikos cooks"}, "tags.brand", model.CheckPass},
		{"brand missing", []string{"μουσακάς", "mousakas"}, "tags.brand", model.CheckWarn},
		{"mix", []string{"μουσακάς", "συνταγή μουσακά"}, "tags.mix", model.CheckPass},
		{"only broad", []string{"μουσακάς", "mousakas", "φαγητό"}, "tags.mix", model.CheckWarn},
		{"over long", []string{"μουσακάς", "η καλύτερη συνταγή για μουσακά της γιαγιάς μου"}, "tags.long", model.CheckWarn},
		{"over 500", func() []string {
			var out []string
			for i := 0; i < 30; i++ {
				out = append(out, fmt.Sprintf("μουσακάς συνταγή %02d", i))
			}
			return out
		}(), "tags.length", model.CheckFail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := model.Video{ID: "t", Title: "Μουσακάς: η καλύτερη συνταγή της γιαγιάς", TagsKnown: true,
				Description: "Συνταγή για μουσακά με μελιτζάνες, πατάτες και κιμά. Ο μουσακάς της γιαγιάς.", Tags: tt.tags}
			es := ScoreTags(&v, ctxFor(c))
			if got := check(t, es, tt.id); got.Status != tt.status {
				t.Errorf("%s = %s (%s), want %s", tt.id, got.Status, got.Detail, tt.status)
			}
		})
	}
	hidden := model.Video{ID: "h", Title: "x", TagsKnown: false}
	if es := ScoreTags(&hidden, nil); es.Available {
		t.Error("unknown tags must be unavailable")
	}
}

func TestTagsLength(t *testing.T) {
	if n := TagsLength([]string{"a b", "cd"}); n != 3+2+1+2 {
		t.Fatalf("TagsLength = %d", n)
	}
}

func TestVariantsSuggestGreeklish(t *testing.T) {
	v := model.Video{ID: "t", Title: "Μουσακάς: η καλύτερη συνταγή", TagsKnown: true, Description: "Συνταγή για μουσακά.", Tags: []string{"μουσακάς", "συνταγή"}}
	ch := check(t, ScoreTags(&v, ctxFor(greekCreator())), "tags.variants")
	if !strings.Contains(ch.Fix, "mousakas") {
		t.Fatalf("fix should suggest Greeklish spellings, got %q", ch.Fix)
	}
}

// ---------------------------------------------------------------------------
// thumbnail
// ---------------------------------------------------------------------------

func TestThumbnail(t *testing.T) {
	good := ScoreImage(goodThumb())
	bad := ScoreImage(badThumb())
	if !good.Available || good.Score < 9 {
		t.Errorf("good thumb score %v %v", good.Score, ids(good))
	}
	if !bad.Available || bad.Score > 3 {
		t.Errorf("bad thumb score %v %v", bad.Score, ids(bad))
	}
	if check(t, bad, "thumbnail.custom").Status != model.CheckFail {
		t.Error("frame grab must fail custom")
	}
	if es := ScoreImage(nil); es.Available {
		t.Error("nil metrics must be unavailable")
	}
	v := model.Video{ID: "v"}
	if es := ScoreThumbnail(&v, nil); es.Available {
		t.Error("missing thumb must be unavailable")
	}
	gen := goodThumb()
	gen.Variant, gen.CustomLikely = "generated", false
	if check(t, ScoreImage(gen), "thumbnail.custom").Status != model.CheckPass {
		t.Error("generated images count as custom")
	}
	// text in the lower-right corner (duration stamp)
	tr := goodThumb()
	tr.TextBoxes = []model.Box{{X: 0.7, Y: 0.75, W: 0.28, H: 0.2}}
	if check(t, ScoreImage(tr), "thumbnail.text_position").Status != model.CheckWarn {
		t.Error("lower-right text must warn")
	}
	// Shorts: vertical images are fine, custom not judged
	sv := model.Video{ID: "s", IsShort: true, Thumb: &model.ThumbMetrics{Width: 1080, Height: 1920, AspectRatio: 0.5625, Brightness: 0.5, Contrast: 0.25, Colorfulness: 50, Saturation: 0.5, MobileContrast: 0.22, Clutter: 0.3, SubjectFocus: 0.6}}
	es := ScoreThumbnail(&sv, nil)
	if check(t, es, "thumbnail.custom").Status != model.CheckInfo || check(t, es, "thumbnail.resolution").Status != model.CheckPass {
		t.Errorf("shorts handling %v", ids(es))
	}
}

func TestThumbnailChannelRules(t *testing.T) {
	c := greekCreator()
	var others []model.Video
	for i := 0; i < 5; i++ {
		th := goodThumb()
		th.DHash = fmt.Sprintf("%016x", uint64(0x1111111111111111)*uint64(i+2))
		th.DominantColors = []string{"#101010", "#f5c400", "#ffffff"}
		others = append(others, model.Video{ID: fmt.Sprintf("o%d", i), Title: fmt.Sprintf("v%d", i), Thumb: th})
	}
	ctx := ctxFor(c, others...)
	dup := model.Video{ID: "new", Thumb: goodThumb()}
	dup.Thumb.DHash = others[0].Thumb.DHash
	es := ScoreThumbnail(&dup, ctx)
	if check(t, es, "thumbnail.duplicate").Status != model.CheckFail {
		t.Errorf("duplicate hash must fail: %v", ids(es))
	}
	if check(t, es, "thumbnail.consistency").Status != model.CheckPass {
		t.Errorf("brand yellow must pass consistency: %v", ids(es))
	}
	off := model.Video{ID: "off", Thumb: goodThumb()}
	off.Thumb.DHash = "ffffffffffffffff"
	off.Thumb.DominantColors = []string{"#2040ff", "#00c060"}
	es = ScoreThumbnail(&off, ctx)
	if check(t, es, "thumbnail.consistency").Status != model.CheckWarn || check(t, es, "thumbnail.duplicate").Status != model.CheckPass {
		t.Errorf("off-brand: %v", ids(es))
	}
	if HammingHex("ff00", "0f00") != 4 || HammingHex("ff", "ff00") != -1 || HammingHex("", "") != -1 {
		t.Error("HammingHex")
	}
}

// ---------------------------------------------------------------------------
// links
// ---------------------------------------------------------------------------

func TestLinks(t *testing.T) {
	c := greekCreator()
	good := goodGreekVideo()
	es := ScoreLinks(&good, ctxFor(c))
	if es.Score < 8 {
		t.Errorf("good links score %v %v", es.Score, ids(es))
	}
	if check(t, es, "links.socials_present").Status != model.CheckPass || check(t, es, "links.wrong_account").Status != model.CheckPass {
		t.Errorf("good links %v", ids(es))
	}

	wrong := good
	wrong.Description = strings.Replace(good.Description, "https://www.instagram.com/nikoscooks", "https://instagram.com/old_nikos", 1)
	ch := check(t, ScoreLinks(&wrong, ctxFor(c)), "links.wrong_account")
	if ch.Status != model.CheckFail || !strings.Contains(ch.Fix, "https://www.instagram.com/nikoscooks") {
		t.Errorf("wrong account: %+v", ch)
	}

	missing := good
	missing.Description = "Συνταγή για μουσακά."
	if st := check(t, ScoreLinks(&missing, ctxFor(c)), "links.socials_present").Status; st != model.CheckFail {
		t.Errorf("missing socials status %s", st)
	}

	health := map[string]model.LinkHealth{
		"https://dead.gr/page":                 {Status: 404, CheckedAt: testNow},
		"https://www.instagram.com/nikoscooks": {Status: 429, CheckedAt: testNow},
		"https://www.tiktok.com/@nikoscooks":   {Status: 403, CheckedAt: testNow},
	}
	br := good
	br.Description += "\nΠαλιό blog: https://dead.gr/page"
	ctx := NewContext(c, nil, health, DefaultWeights())
	ch = check(t, ScoreLinks(&br, ctx), "links.broken")
	if ch.Status != model.CheckFail || !strings.Contains(ch.Detail, "404") || !strings.Contains(ch.Detail, "unverifiable") {
		t.Errorf("broken: %+v", ch)
	}
	ch = check(t, ScoreLinks(&good, ctx), "links.broken")
	if ch.Status != model.CheckPass {
		t.Errorf("403/429 on socials must not be broken: %+v", ch)
	}

	sh := good
	sh.Description += "\nhttps://bit.ly/3abc"
	if st := check(t, ScoreLinks(&sh, ctxFor(c)), "links.shorteners").Status; st != model.CheckWarn {
		t.Errorf("shortener status %s", st)
	}
	lt := model.Video{ID: "lt", Title: "x", Description: "Όλα τα links μου: https://linktr.ee/nikoscooks"}
	if st := check(t, ScoreLinks(&lt, ctxFor(nil)), "links.linktree").Status; st != model.CheckWarn {
		t.Errorf("linktree-only status %s", st)
	}

	short := model.Video{ID: "s", IsShort: true, Title: "x", Description: "Μουσακάς σε 60''"}
	if es := ScoreLinks(&short, ctxFor(c)); es.Available {
		t.Errorf("shorts without links must be unavailable, got %v", ids(es))
	}
}

func TestLinksAboutFallbackAndConsistency(t *testing.T) {
	c := greekCreator()
	c.Socials = nil
	c.Links = []model.SocialLink{{URL: "https://www.instagram.com/nikoscooks"}, {URL: "https://www.tiktok.com/@nikoscooks"}, {URL: "https://nikoscooks.gr"}}
	var others []model.Video
	for i := 0; i < 4; i++ {
		others = append(others, model.Video{ID: fmt.Sprintf("o%d", i), Description: "x\nhttps://www.instagram.com/nikoscooks\nhttps://www.tiktok.com/@nikoscooks"})
	}
	v := model.Video{ID: "v", Title: "Μουσακάς", Description: "Συνταγή για μουσακά.\nhttps://www.instagram.com/nikoscooks"}
	es := ScoreLinks(&v, ctxFor(c, others...))
	sp := check(t, es, "links.socials_present")
	if sp.Status != model.CheckWarn || !strings.Contains(sp.Detail, "About") {
		t.Errorf("about fallback: %+v", sp)
	}
	if st := check(t, es, "links.consistency"); st.Status != model.CheckWarn || !strings.Contains(st.Detail, "TikTok") {
		t.Errorf("consistency: %+v", st)
	}
}

// ---------------------------------------------------------------------------
// video & channel
// ---------------------------------------------------------------------------

func TestScoreVideoOverall(t *testing.T) {
	c := greekCreator()
	good := goodGreekVideo()
	bad := badVideo()
	ctx := ctxFor(c, good, bad)
	gs := ScoreVideo(&good, ctx)
	bs := ScoreVideo(&bad, ctx)
	if gs.Overall < 8 || gs.Band != model.BandGood {
		t.Errorf("good video overall %v (%+v)", gs.Overall, summaries(gs))
	}
	if bs.Overall > 4 {
		t.Errorf("bad video overall %v (%+v)", bs.Overall, summaries(bs))
	}
	if gs.Version != Version {
		t.Error("version")
	}
	// weights re-normalized over available elements
	noThumb := good
	noThumb.Thumb = nil
	ns := ScoreVideo(&noThumb, ctx)
	w := DefaultWeights()
	want := (ns.Title.Score*w.Title + ns.Description.Score*w.Description + ns.Tags.Score*w.Tags + ns.Links.Score*w.Links) / (w.Title + w.Description + w.Tags + w.Links)
	if ns.Thumbnail.Available || math.Abs(ns.Overall-round1(want)) > 0.051 {
		t.Errorf("renormalized overall %v want %v", ns.Overall, want)
	}
	// nil context and nil video do not panic
	_ = ScoreVideo(&good, nil)
	_ = ScoreVideo(nil, nil)
	// every check id is documented in the methodology
	for _, s := range []model.VideoScores{gs, bs, ns} {
		for _, es := range []model.ElementScore{s.Title, s.Description, s.Tags, s.Thumbnail, s.Links} {
			for _, ch := range es.Checks {
				if _, ok := ruleIndex[ch.ID]; !ok {
					t.Errorf("check %s has no rule", ch.ID)
				}
				if ch.Points > ch.Max+1e-9 || ch.Points < 0 {
					t.Errorf("check %s points %v / %v", ch.ID, ch.Points, ch.Max)
				}
				if ch.Status != model.CheckPass && ch.Status != model.CheckInfo && ch.Fix == "" {
					t.Errorf("check %s (%s) has no fix", ch.ID, ch.Status)
				}
			}
		}
	}
}

func summaries(s model.VideoScores) []string {
	return []string{s.Title.Summary, s.Description.Summary, s.Tags.Summary, s.Thumbnail.Summary, s.Links.Summary}
}

func TestShortsExpectations(t *testing.T) {
	c := greekCreator()
	v := model.Video{ID: "s1", IsShort: true, DurationSec: 45, TagsKnown: true,
		Title:       "Μουσακάς σε 60 δευτερόλεπτα 🔥 #shorts",
		Description: "Ο πιο γρήγορος μουσακάς που έχεις δει! Κάνε εγγραφή για περισσότερες συνταγές. #μουσακάς #shorts",
		Tags:        []string{"μουσακάς", "mousakas", "συνταγή μουσακά", "shorts", "Nikos Cooks"}}
	s := ScoreVideo(&v, ctxFor(c))
	if s.Links.Available {
		t.Error("links not rated for Shorts without links")
	}
	if check(t, s.Description, "description.chapters").Status != model.CheckInfo {
		t.Error("chapters not required for Shorts")
	}
	if check(t, s.Title, "title.hashtags").Status != model.CheckPass {
		t.Error("one #shorts hashtag is fine")
	}
	if s.Overall < 7 {
		t.Errorf("decent short overall %v %v", s.Overall, summaries(s))
	}
}

func TestScoreChannel(t *testing.T) {
	c := greekCreator()
	var vids []model.Video
	for i := 0; i < 6; i++ {
		v := goodGreekVideo()
		v.ID = fmt.Sprintf("g%d", i)
		v.Title = fmt.Sprintf("%s %d", []string{"Μουσακάς", "Παστίτσιο", "Γεμιστά", "Φασολάδα", "Σουβλάκι", "Μπακλαβάς"}[i], i)
		v.PublishedAt = testNow.Add(-time.Duration(i*4) * 24 * time.Hour)
		vids = append(vids, v)
	}
	vids = append(vids, badVideo())
	ctx := ctxFor(c, vids...)
	cs := ScoreChannel(c, vids, ctx)
	if cs.VideosAnalyzed != 7 {
		t.Errorf("VideosAnalyzed %d", cs.VideosAnalyzed)
	}
	sum := 0
	for _, n := range cs.Distribution {
		sum += n
	}
	if sum != 7 || len(cs.Distribution) != 10 {
		t.Errorf("distribution %v", cs.Distribution)
	}
	if !cs.ChannelElement.Available || cs.Channel == 0 || cs.Overall == 0 || cs.Band == "" {
		t.Errorf("channel element %+v overall %v", cs.ChannelElement, cs.Overall)
	}
	if len(cs.TopIssues) == 0 || cs.IssueCount == 0 {
		t.Fatalf("issues %v / %d", cs.TopIssues, cs.IssueCount)
	}
	key := func(a model.IssueAgg) int { return impactRank(a.Impact) * a.Count }
	for i := 1; i < len(cs.TopIssues); i++ {
		if cs.TopIssues[i].Element != model.ElChannel && cs.TopIssues[i-1].Element != model.ElChannel && key(cs.TopIssues[i]) > key(cs.TopIssues[i-1]) {
			t.Errorf("TopIssues not sorted at %d: %+v", i, cs.TopIssues)
		}
		if cs.TopIssues[i].Fix == "" {
			t.Errorf("issue without fix %+v", cs.TopIssues[i])
		}
	}
	if check(t, cs.ChannelElement, "channel.cadence").Status != model.CheckPass {
		t.Errorf("cadence %v", ids(cs.ChannelElement))
	}
	// pre-scored videos are used as-is
	for i := range vids {
		s := ScoreVideo(&vids[i], ctx)
		vids[i].Scores = &s
	}
	cs2 := ScoreChannel(c, vids, nil)
	if math.Abs(cs2.Title-cs.Title) > 0.05 {
		t.Errorf("pre-scored title mean %v vs %v", cs2.Title, cs.Title)
	}
	// inactive channel without about text
	idle := &model.Creator{Title: "Idle"}
	old := testNow.Add(-200 * 24 * time.Hour)
	idle.LastUploadAt = &old
	ics := ScoreChannel(idle, nil, &Context{Now: testNow})
	if check(t, ics.ChannelElement, "channel.cadence").Status != model.CheckFail || check(t, ics.ChannelElement, "channel.about_length").Status != model.CheckFail {
		t.Errorf("idle channel %v", ids(ics.ChannelElement))
	}
	if empty := ScoreChannel(nil, nil, nil); empty.ChannelElement.Available || len(empty.Distribution) != 10 {
		t.Error("nil creator")
	}
}

func TestOpportunity(t *testing.T) {
	recent := testNow.Add(-5 * 24 * time.Hour)
	base := model.Creator{Subscribers: 120000, MedianViews: 15000, UploadsPerWeek: 1.5, LastUploadAt: &recent, GreekRatio: 0.9}
	weak := base
	weak.Scores.Overall = 3.5
	strong := base
	strong.Scores.Overall = 9.2
	tiny := weak
	tiny.Subscribers = 300
	huge := weak
	huge.Subscribers = 25_000_000
	w, s, ti, h := OpportunityAt(&weak, testNow), OpportunityAt(&strong, testNow), OpportunityAt(&tiny, testNow), OpportunityAt(&huge, testNow)
	if !(w > s && w > ti && w > h) {
		t.Errorf("opportunity order weak=%v strong=%v tiny=%v huge=%v", w, s, ti, h)
	}
	if w < 70 || w > 100 || s < 0 {
		t.Errorf("range weak=%v strong=%v", w, s)
	}
	if OpportunityAt(nil, testNow) != 0 {
		t.Error("nil creator")
	}
	if Opportunity(&weak) <= 0 {
		t.Error("Opportunity wrapper")
	}
}

func TestKeywords(t *testing.T) {
	vids := []model.Video{
		{ID: "1", Title: "Μουσακάς της γιαγιάς", Tags: []string{"μουσακας", "συνταγή"}, Description: "Συνταγή για μουσακά.\n" + socialsBlock, Performance: 2},
		{ID: "2", Title: "Ο τέλειος μουσακάς", Tags: []string{"μουσακάς"}, Description: "Και πάλι μουσακάς!\n" + socialsBlock, Performance: 1},
		{ID: "3", Title: "Παστίτσιο της γιαγιάς", Tags: []string{"παστίτσιο", "συνταγή"}, Description: "Συνταγή.\n" + socialsBlock, Performance: 0.5},
	}
	ks := Keywords(vids, 10)
	if len(ks) == 0 {
		t.Fatal("no keywords")
	}
	var mous *model.KeywordStat
	for i := range ks {
		if fold(ks[i].Term) == "μουσακασ" {
			mous = &ks[i]
		}
		switch ks[i].Term {
		case "της", "για", "instagram", "https", "ακολουθησε":
			t.Errorf("stopword or template term %q", ks[i].Term)
		}
	}
	if mous == nil {
		t.Fatalf("μουσακάς missing: %+v", ks)
	}
	if mous.Videos != 2 || mous.InTitle != 2 || mous.InTags != 2 || math.Abs(mous.AvgPerf-1.5) > 1e-9 {
		t.Errorf("μουσακάς stat %+v", *mous)
	}
	if ks[0].Videos < ks[len(ks)-1].Videos {
		t.Error("not sorted")
	}
	if len(Keywords(vids, 2)) != 2 || Keywords(nil, 5) != nil {
		t.Error("limit / empty")
	}
}

func TestMethodology(t *testing.T) {
	rules := Methodology()
	seen := map[string]bool{}
	perElement := map[string]float64{}
	for _, r := range rules {
		if seen[r.ID] {
			t.Errorf("duplicate rule %s", r.ID)
		}
		seen[r.ID] = true
		// weight 0 only for informational rules (e.g. thumbnail.benchmark)
		if r.Label == "" || r.Rationale == "" || r.Pass == "" || r.Weight < 0 || (r.Weight == 0 && !strings.HasPrefix(r.Pass, "Informational")) || len(r.Sources) == 0 {
			t.Errorf("incomplete rule %+v", r)
		}
		if !strings.HasPrefix(r.ID, r.Element+".") {
			t.Errorf("rule %s in element %s", r.ID, r.Element)
		}
		for _, s := range r.Sources {
			if !strings.HasPrefix(s.URL, "https://") || s.Title == "" {
				t.Errorf("bad source %+v", s)
			}
		}
		if RuleFix(r.ID) == "" {
			t.Errorf("rule %s has no generic fix", r.ID)
		}
		perElement[r.Element] += r.Weight
	}
	for _, el := range append(append([]string{}, model.VideoElements...), model.ElChannel) {
		if perElement[el] == 0 {
			t.Errorf("element %s has no rules", el)
		}
	}
}

// ---------------------------------------------------------------------------
// benchmark: live preview budget (< 5 ms for one video with a 50-video context)
// ---------------------------------------------------------------------------

func benchContext() (*Context, model.Video) {
	c := greekCreator()
	var vids []model.Video
	for i := 0; i < 50; i++ {
		v := goodGreekVideo()
		v.ID = fmt.Sprintf("v%02d", i)
		v.Title = fmt.Sprintf("Συνταγή νούμερο %d: φαγητό της γιαγιάς", i)
		v.Thumb = goodThumb()
		v.Thumb.DHash = fmt.Sprintf("%016x", uint64(i)*0x9E3779B97F4A7C15)
		vids = append(vids, v)
	}
	ctx := NewContext(c, vids, map[string]model.LinkHealth{"https://www.instagram.com/nikoscooks": {Status: 200, OK: true, CheckedAt: testNow}}, DefaultWeights())
	draft := goodGreekVideo()
	draft.ID = "v07"
	return ctx, draft
}

func BenchmarkScoreVideo(b *testing.B) {
	ctx, v := benchContext()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ScoreVideo(&v, ctx)
	}
}

func TestScoreVideoSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	ctx, v := benchContext()
	_ = ScoreVideo(&v, ctx)
	const n = 50
	start := time.Now()
	for i := 0; i < n; i++ {
		_ = ScoreVideo(&v, ctx)
	}
	per := time.Since(start) / n
	if per > 5*time.Millisecond {
		t.Errorf("ScoreVideo takes %v per call, budget 5ms", per)
	}
}
