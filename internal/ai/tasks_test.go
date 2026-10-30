package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"kleos/internal/model"
)

func TestParseTitles(t *testing.T) {
	in := greekFixture()
	in.Task, in.Count = model.TaskTitles, 3
	long := strings.Repeat("α", 101)
	text := "```json\n{\"titles\":[" +
		"{\"text\":\"«Κοτόπουλο στο φούρνο με πατάτες: η μαρινάδα που αλλάζει τα πάντα»\",\"angle\":\"Curiosity\",\"why\":\"keyword first\"}," +
		"{\"text\":\"" + long + "\",\"angle\":\"list\"}," +
		"{\"text\":\"κοτόπουλο στο φούρνο με πατάτες: η μαρινάδα που αλλάζει τα πάντα\"}," +
		"\"Κοτόπουλο λεμονάτο στο φούρνο σε 3 βήματα\"," +
		"{\"title\":\"Πώς να φτιάξεις τραγανό κοτόπουλο στον φούρνο\",\"angle\":\"how-to\"}," +
		"{\"text\":\"Extra one beyond the count\"}" +
		"]}\n```"
	c, err := ParseTaskOutput(in, text)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Titles) != 3 {
		t.Fatalf("titles = %d %+v", len(c.Titles), c.Titles)
	}
	if c.Titles[0].Text != "Κοτόπουλο στο φούρνο με πατάτες: η μαρινάδα που αλλάζει τα πάντα" || c.Titles[0].Angle != "curiosity" {
		t.Fatalf("title 0 = %+v (quotes must be stripped, angle lower-cased)", c.Titles[0])
	}
	if c.Titles[1].Text != "Κοτόπουλο λεμονάτο στο φούρνο σε 3 βήματα" || c.Titles[2].Angle != "how-to" {
		t.Fatalf("titles = %+v (too long and duplicate must be dropped)", c.Titles)
	}
}

func TestParseDescriptionGuards(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskDescription
	// The model dropped the original chapters and invented a link.
	answer := `{"description":"Κοτόπουλο στο φούρνο με πατάτες λεμονάτες, ζουμερό και τραγανό.\n\nΔες πώς...\n\n📲 Ακολούθησέ με:\nInstagram: https://www.instagram.com/elena.cooks.gr\nTikTok: https://www.tiktok.com/@elenacooksgr\nPinterest: https://pinterest.com/elena-invented\n\n#συνταγές #κοτόπουλο #φούρνος","hashtags":["συνταγές","#κοτόπουλο","#φούρνος","#extra"],"rationale":"Πρόσθεσα hook."}`
	c, err := ParseTaskOutput(in, answer)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range []string{"00:00 Εισαγωγή", "01:15 Το μαρινάρισμα", "04:30 Οι πατάτες", "08:10 Ψήσιμο και σερβίρισμα"} {
		if !strings.Contains(c.Description, ch) {
			t.Errorf("chapter %q not restored", ch)
		}
	}
	if strings.Index(c.Description, "08:10") > strings.Index(c.Description, "#συνταγές #κοτόπουλο") {
		t.Error("chapters must be restored before the hashtag line")
	}
	if strings.Contains(c.Description, "pinterest.com/elena-invented") {
		t.Error("invented link not removed")
	}
	if !strings.Contains(c.Description, "https://www.instagram.com/elena.cooks.gr") {
		t.Error("canonical link removed")
	}
	if strings.Join(c.Hashtags, " ") != "#συνταγές #κοτόπουλο #φούρνος" {
		t.Errorf("hashtags = %v", c.Hashtags)
	}
	if !strings.Contains(c.Rationale, "restored the original chapters") || !strings.Contains(c.Rationale, "elena-invented") {
		t.Errorf("rationale = %q", c.Rationale)
	}

	// No chapters in the source: invented timestamps are removed.
	in.Video.Description = "Κοτόπουλο στο φούρνο."
	answer = `{"description":"Hook\n\n00:00 Intro\n02:00 Μαρινάδα\n\nText","hashtags":["#a"]}`
	c, err = ParseTaskOutput(in, answer)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(c.Description, "00:00") || strings.Contains(c.Description, "02:00") {
		t.Errorf("invented chapters kept: %q", c.Description)
	}
	if c.Description != "Hook\n\nText" {
		t.Errorf("description = %q", c.Description)
	}
}

func TestParseTags(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskTags
	var tags []string
	tags = append(tags, `"#κοτόπουλο στο φούρνο"`, "Κοτόπουλο στο φούρνο", "kotopoulo sto fourno", "chicken, potatoes")
	for i := 0; i < 30; i++ {
		tags = append(tags, "συνταγή για κοτόπουλο με πατάτες στο φούρνο νούμερο "+strings.Repeat("x", i%3))
	}
	b := `{"tags":["` + strings.Join(tags, `","`) + `"],"rationale":"r"}`
	b = strings.ReplaceAll(b, `""#`, `"#`)
	b = strings.ReplaceAll(b, `φούρνο""`, `φούρνο"`)
	c, err := ParseTaskOutput(in, b)
	if err != nil {
		t.Fatal(err)
	}
	if c.Tags[0] != "κοτόπουλο στο φούρνο" {
		t.Fatalf("tag 0 = %q", c.Tags[0])
	}
	if c.Tags[1] != "kotopoulo sto fourno" { // case-insensitive duplicate dropped
		t.Fatalf("tag 1 = %q", c.Tags[1])
	}
	if c.Tags[2] != "chicken potatoes" {
		t.Fatalf("tag 2 = %q (commas are not allowed inside tags)", c.Tags[2])
	}
	if n := tagsLen(c.Tags); n > 480 || len(c.Tags) > 20 {
		t.Fatalf("tags too long: %d chars, %d tags", n, len(c.Tags))
	}
}

func TestParseThumbnail(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskThumbnail
	c, err := ParseTaskOutput(in, `{"critique":"Θολό","strengths":"Καλά χρώματα\nΚαθαρό φόντο","problems":["Χαμηλή αντίθεση"],"aiScore":"4/10","textOverlay":"ΤΡΑΓΑΝΟ ΚΟΤΟΠΟΥΛΟ","prompt":"Golden roast chicken, 16:9, no text"}`)
	if err != nil {
		t.Fatal(err)
	}
	th := c.Thumbnail
	if th == nil || th.AIScore != 4 || len(th.Strengths) != 2 || th.TextOverlay != "ΤΡΑΓΑΝΟ ΚΟΤΟΠΟΥΛΟ" || th.Prompt == "" {
		t.Fatalf("thumbnail = %+v", th)
	}
	c, _ = ParseTaskOutput(in, `{"concept":"x","aiScore":85}`)
	if c.Thumbnail.AIScore != 8.5 {
		t.Fatalf("0-100 scale not normalized: %v", c.Thumbnail.AIScore)
	}
	c, _ = ParseTaskOutput(in, `{"concept":"x","aiScore":null}`)
	if c.Thumbnail.AIScore != 0 {
		t.Fatalf("null score = %v", c.Thumbnail.AIScore)
	}

	// Text options: best first, the "why" of the best one kept, no duplicates.
	c, _ = ParseTaskOutput(in, `{"concept":"x","textOverlay":"ΤΡΑΓΑΝΟ","textStyle":"white caps, black outline",
		"textOptions":[{"text":"ΤΡΑΓΑΝΟ","why":"the result"},{"text":"«ΣΕ 10 ΛΕΠΤΑ»","why":"a number"},"ΜΥΣΤΙΚΟ;","τραγανο"]}`)
	th = c.Thumbnail
	if th.TextStyle != "white caps, black outline" || len(th.TextOptions) != 3 {
		t.Fatalf("text options = %+v style %q", th.TextOptions, th.TextStyle)
	}
	if th.TextOptions[0].Text != "ΤΡΑΓΑΝΟ" || th.TextOptions[0].Why != "the result" || th.TextOptions[1].Text != "ΣΕ 10 ΛΕΠΤΑ" {
		t.Fatalf("order or quotes: %+v", th.TextOptions)
	}
	// Options without textOverlay: the first option becomes the best text.
	c, _ = ParseTaskOutput(in, `{"concept":"x","textOptions":["ΠΡΩΤΟ","ΔΕΥΤΕΡΟ"]}`)
	if c.Thumbnail.TextOverlay != "ΠΡΩΤΟ" || len(c.Thumbnail.TextOptions) != 2 {
		t.Fatalf("fallback best text: %+v", c.Thumbnail)
	}
	// Only the best text: no list.
	c, _ = ParseTaskOutput(in, `{"concept":"x","textOverlay":"ΜΟΝΟ"}`)
	if c.Thumbnail.TextOptions != nil {
		t.Fatalf("single text must not make a list: %+v", c.Thumbnail.TextOptions)
	}
}

func TestParseLinks(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskLinks
	c, err := ParseTaskOutput(in, `{"links":[
		{"platform":"Instagram","url":"https://www.instagram.com/elena.cooks.gr/","handle":"@elena.cooks.gr"},
		{"platform":"twitter","url":"https://x.com/invented_handle"},
		{"platform":"tiktok","url":"https://www.tiktok.com/@elenacooksgr"},
		{"platform":"mail","url":"mailto:collab@elenacooks.gr"},
		{"platform":"web","url":"https://elenacooks.gr"},
		{"platform":"instagram","url":"https://www.instagram.com/elena.cooks.gr"},
		{"platform":"x","url":"javascript:alert(1)"}
	],"rationale":"Το Instagram ήταν παλιό."}`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range c.Links {
		got = append(got, l.Platform+"="+l.URL)
		if l.Source != "ai" {
			t.Errorf("source = %q", l.Source)
		}
	}
	want := "instagram=https://www.instagram.com/elena.cooks.gr/|tiktok=https://www.tiktok.com/@elenacooksgr|email=mailto:collab@elenacooks.gr|website=https://elenacooks.gr"
	if strings.Join(got, "|") != want {
		t.Fatalf("links = %v", got)
	}
}

func TestParseJudge(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskJudge
	in.Candidates = []model.SuggestionContent{{}, {}, {}}
	c, err := ParseTaskOutput(in, `{"winner":2,"ranking":[{"index":2,"score":8.7,"reason":"Πιο συγκεκριμένο"},{"index":0,"score":6,"reason":"Γενικό"}],"rationale":"Το [2] κερδίζει."}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.Text, "WINNER: 2\n") || !strings.Contains(c.Text, "- [2] 8.7/10 - Πιο συγκεκριμένο") {
		t.Fatalf("text = %q", c.Text)
	}
	if n, ok := ParseJudgeWinner(c.Text); !ok || n != 2 {
		t.Fatalf("ParseJudgeWinner = %d %v", n, ok)
	}
	if _, err := ParseTaskOutput(in, `{"winner":7}`); err == nil {
		t.Fatal("out-of-range winner must fail")
	}
}

func TestParseOtherTasks(t *testing.T) {
	in := greekFixture()
	in.Task = model.TaskOutreach
	c, err := ParseTaskOutput(in, `{"subject":"3 γρήγορες ιδέες για το κανάλι σας","text":"Γεια σας Έλενα,\n\nΕίδα το βίντεο...\nhttps://calendly.com/invented\n\n[Όνομα]"}`)
	if err != nil || c.Subject == "" || !strings.HasPrefix(c.Text, "Γεια σας") || strings.Contains(c.Text, "calendly") {
		t.Fatalf("outreach = %+v err=%v", c, err)
	}
	in.Task = model.TaskChannelStrategy
	c, err = ParseTaskOutput(in, "{\"text\":\"## Διάγνωση\\n- Τίτλοι χωρίς τόνους\",\"rationale\":\"Σύνοψη\"}")
	if err != nil || !strings.HasPrefix(c.Text, "## Διάγνωση") || c.Rationale != "Σύνοψη" {
		t.Fatalf("strategy = %+v err=%v", c, err)
	}
	in.Task = model.TaskShortsMetadata
	c, err = ParseTaskOutput(in, `{"titles":[{"text":"Το μυστικό για τραγανό κοτόπουλο"},{"text":"`+strings.Repeat("β", 61)+`"}],"description":"Όλη η συνταγή στο κανάλι!\n#shorts #συνταγές","hashtags":["#shorts","#συνταγές"],"tags":["κοτόπουλο","kotopoulo","chicken"]}`)
	if err != nil || len(c.Titles) != 1 || len(c.Tags) != 3 || len(c.Hashtags) != 2 {
		t.Fatalf("shorts = %+v err=%v", c, err)
	}
	in.Task = model.TaskFull
	c, err = ParseTaskOutput(in, `{"titles":[{"text":"Α"},{"text":"Β"}],"description":"Hook\n00:00 Εισαγωγή\n01:15 Το μαρινάρισμα\n04:30 Οι πατάτες\n08:10 Ψήσιμο και σερβίρισμα","tags":["a","b"],"hashtags":["#a"],"thumbnail":{"concept":"c","textOverlay":"ΤΡΑΓΑΝΟ"},"rationale":"r"}`)
	if err != nil || len(c.Titles) != 2 || c.Thumbnail == nil || c.Thumbnail.TextOverlay != "ΤΡΑΓΑΝΟ" || strings.Contains(c.Rationale, "restored") {
		t.Fatalf("full = %+v err=%v", c, err)
	}
	if _, err := ParseTaskOutput(in, "not json"); err == nil {
		t.Fatal("want error for non-JSON")
	}
}

// customServer serves chat completions from a list of canned answers.
func customServer(t *testing.T, answers ...string) (*httptest.Server, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		n := int(atomic.AddInt32(&calls, 1)) - 1
		if n >= len(answers) {
			n = len(answers) - 1
		}
		chatOK(w, "local-model", answers[n], 100, 50)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestRunTaskRepairRound(t *testing.T) {
	srv, calls := customServer(t,
		"Here are titles: 1. Κοτόπουλο στο φούρνο 2. ...", // not JSON
		`{"titles":[{"text":"Κοτόπουλο στο φούρνο με πατάτες λεμονάτες","angle":"benefit","why":"keyword first"}]}`)
	store := newFakeStore(model.AIProviderConfig{ID: ProviderCustom, Enabled: true, BaseURL: srv.URL, DefaultModel: "local-model"})
	m := newTestManager(t, store, nil)
	in := greekFixture()
	in.Task, in.User = model.TaskTitles, "maria"
	out, err := m.RunTask(context.Background(), in, model.AITarget{Provider: ProviderCustom})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Content.Titles) != 1 || out.Content.Raw != "" {
		t.Fatalf("content = %+v", out.Content)
	}
	if *calls != 2 || out.Response.InTokens != 200 || out.Response.OutTokens != 100 {
		t.Fatalf("calls=%d response=%+v", *calls, out.Response)
	}
	if ev := store.usage(); len(ev) != 2 || ev[0].Task != model.TaskTitles || ev[0].User != "maria" {
		t.Fatalf("usage = %+v", ev)
	}
}

func TestRunTaskRawFallback(t *testing.T) {
	srv, calls := customServer(t, "Δεν μπορώ να δώσω JSON.", "Ακόμα όχι.")
	store := newFakeStore(model.AIProviderConfig{ID: ProviderCustom, Enabled: true, BaseURL: srv.URL, DefaultModel: "local-model"})
	m := newTestManager(t, store, nil)
	in := greekFixture()
	in.Task = model.TaskTags
	out, err := m.RunTask(context.Background(), in, model.AITarget{Provider: ProviderCustom})
	if err != nil {
		t.Fatalf("want nil error with Raw content, got %v", err)
	}
	if out.Content.Raw != "Δεν μπορώ να δώσω JSON." || *calls != 2 {
		t.Fatalf("content=%+v calls=%d", out.Content, *calls)
	}
}

func TestRunTaskThumbnailImageRejected(t *testing.T) {
	m := newTestManager(t, newFakeStore(), nil)
	in := greekFixture()
	in.Task = model.TaskThumbnailImage
	if _, err := m.RunTask(context.Background(), in, model.AITarget{Provider: ProviderCustom}); err == nil {
		t.Fatal("thumbnail_image must be rejected")
	}
}
