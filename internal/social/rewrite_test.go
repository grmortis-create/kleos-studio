package social

import (
	"strings"
	"testing"
)

func TestBioPrompt(t *testing.T) {
	c := creator()
	acc := &Account{Platform: Instagram, Handle: "maria.cooks", DisplayName: "Maria", Bio: "Hi", Followers: 1200}
	sys, prompt, err := BioPrompt(RewriteInput{Account: acc, Creator: c, Context: ctxFor(c), Language: "el"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"at most 150 characters", "Bio: topic keyword and call to action", "→ fix:", "OUTPUT LANGUAGE: Greek", "συνταγές", "@maria.cooks", `"options"`} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt misses %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(sys, "Never invent") {
		t.Error("system prompt without the truth rule")
	}
	acc.Platform = TikTok
	_, prompt, _ = BioPrompt(RewriteInput{Account: acc, Creator: c, Context: ctxFor(c), Language: "en", Count: 9})
	if !strings.Contains(prompt, "at most 80 characters") || !strings.Contains(prompt, "at most 30 characters") || !strings.Contains(prompt, "Write 5 better TikTok bios") || !strings.Contains(prompt, "OUTPUT LANGUAGE: English") {
		t.Errorf("TikTok prompt:\n%s", prompt)
	}
	if _, _, err := BioPrompt(RewriteInput{}); err == nil {
		t.Error("no account accepted")
	}
}

func TestParseBioAnswer(t *testing.T) {
	c := creator()
	ctx := ctxFor(c)
	acc := &Account{Platform: Instagram, Handle: "maria.cooks", DisplayName: "Maria", Bio: "Hi"}
	answer := "```json\n{\"options\":[" +
		`{"bio":"` + strings.Repeat("λ", 160) + `","name":"Maria","why":"too long"},` +
		`{"bio":"Εύκολες συνταγές κάθε εβδομάδα 🍲 Δες το νέο βίντεο 👇","name":"Maria | Συνταγές","why":"keyword + CTA"},` +
		`{"bio":"Hello there","name":"Maria","why":"weak"}` + "]}\n```"
	opts, err := ParseBioAnswer(answer, acc, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts) != 3 || opts[0].Name != "Maria | Συνταγές" || opts[len(opts)-1].OverLimit != true {
		t.Fatalf("order: %+v", opts)
	}
	best := opts[0]
	if best.Score.Score <= best.ScoreBefore || best.Score.Score < 9 || best.Profile.Score < 9 || best.Chars != Runes(best.Bio) {
		t.Errorf("best option %.1f (before %.1f), profile %.1f", best.Score.Score, best.ScoreBefore, best.Profile.Score)
	}
	if _, err := ParseBioAnswer("no json here", acc, ctx); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := ParseBioAnswer(`{"options":[{"bio":""}]}`, acc, nil); err == nil {
		t.Error("empty options accepted")
	}
}

func TestCaptionPromptAndAnswer(t *testing.T) {
	c := creator()
	ctx := ctxFor(c)
	acc := &Account{Platform: TikTok, Handle: "maria.cooks"}
	p := &Post{ID: "v1", Platform: TikTok, Kind: KindVideo, Caption: "νέο βίντεο #fyp", DurationSec: 40}
	_, prompt, err := CaptionPrompt(RewriteInput{Account: acc, Post: p, Creator: c, Context: ctx, Language: "el"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"at most 2200 characters", "2-3 topical hashtags", "CAPTION AUDIT", "HASHTAG AUDIT", "40 s"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt misses %q", want)
		}
	}
	answer := `{"options":[{"caption":"Μουσακάς: η συνταγή της γιαγιάς σε 30 λεπτά. Ποιο φαγητό να δείξω μετά;","hashtags":["#μουσακας","συνταγες"],"why":"keyword first"},` +
		`{"caption":"Δες αυτό #fyp #foryou","hashtags":[],"why":"x"}]}`
	opts, err := ParseCaptionAnswer(answer, acc, p, ctx)
	if err != nil {
		t.Fatal(err)
	}
	best := opts[0]
	if !strings.HasSuffix(best.Caption, "#μουσακας #συνταγες") || len(best.Hashtags) != 2 || best.Score <= best.ScoreBefore {
		t.Errorf("best %+v (before %.1f)", best, best.ScoreBefore)
	}
	if opts[1].Hashtags[0] != "#fyp" || opts[1].Caption != "Δες αυτό #fyp #foryou" {
		t.Errorf("inline hashtags kept once: %+v", opts[1])
	}
	if _, _, err := CaptionPrompt(RewriteInput{Account: acc}); err == nil {
		t.Error("no post accepted")
	}
}
