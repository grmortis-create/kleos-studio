package social

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

var now = time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)

func creator() *model.Creator {
	return &model.Creator{ID: 1, ChannelID: "UCmaria", Handle: "@maria.cooks", Title: "Maria Cooks", Category: "food",
		Socials: model.SocialProfile{Instagram: "https://www.instagram.com/maria.cooks", TikTok: "https://www.tiktok.com/@maria.cooks"}}
}

func ctxFor(c *model.Creator) *Context {
	return &Context{Creator: c, Topics: []string{"συνταγές", "μαγειρική"}, Now: now}
}

func strongIG() (*Account, []Post) {
	acc := &Account{Platform: Instagram, Handle: "maria.cooks", DisplayName: "Maria | Συνταγές", AccountType: TypeCreator,
		Bio: "Εύκολες ελληνικές συνταγές κάθε εβδομάδα 🍲 Νέο βίντεο στο YouTube κάθε Παρασκευή 👇", Website: "https://www.youtube.com/@maria.cooks",
		AvatarURL: "https://cdn/a.jpg", Followers: 10000, Source: SourceOAuth, FetchedAt: now}
	var posts []Post
	for i := range 14 {
		posts = append(posts, Post{ID: fmt.Sprint("r", i), Platform: Instagram, Kind: KindReel, PostedAt: now.Add(-time.Duration(i*46+80) * time.Hour),
			Caption:     "Γεμιστά: η πιο εύκολη συνταγή για το καλοκαίρι 🍅\nΌλα τα υλικά στο βίντεο.\nΣτείλ' το σε κάποιον που λατρεύει τα γεμιστά! #συνταγες #γεμιστα #μαγειρικη",
			DurationSec: 50, Width: 1080, Height: 1920, Likes: 50, Comments: 4, HasCounts: true})
	}
	return acc, posts
}

func weakIG() (*Account, []Post) {
	acc := &Account{Platform: Instagram, Handle: "xx_maria_1987", AccountType: TypePersonal, Followers: 10000, Source: SourceOAuth, FetchedAt: now}
	posts := []Post{{ID: "w1", Platform: Instagram, Kind: KindVideo, PostedAt: now.Add(-40 * 24 * time.Hour),
		Caption:     "#explore #reels #viral #fyp #instagood #love #follow #like4like",
		DurationSec: 240, Width: 1920, Height: 1080, Likes: 3, Comments: 0, HasCounts: true}}
	return acc, posts
}

func element(rep Report, el string) model.ElementScore {
	for _, e := range rep.Elements {
		if e.Element == el {
			return e
		}
	}
	return model.ElementScore{}
}

func check(es model.ElementScore, id string) model.Check {
	for _, c := range es.Checks {
		if c.ID == id {
			return c
		}
	}
	return model.Check{ID: "missing:" + id}
}

func TestStrongAndWeakInstagram(t *testing.T) {
	c := creator()
	acc, posts := strongIG()
	rep := Score(acc, posts, ctxFor(c))
	if rep.Overall < 8 {
		for _, f := range rep.Fixes {
			t.Logf("fix %s %s %s: %s", f.Impact, f.Status, f.RuleID, f.Detail)
		}
		t.Fatalf("strong account scored %.1f", rep.Overall)
	}
	for _, e := range rep.Elements {
		if e.Available && (e.Score < 1 || e.Score > 10) {
			t.Errorf("%s score %.1f out of range", e.Element, e.Score)
		}
	}
	wacc, wposts := weakIG()
	w := Score(wacc, wposts, ctxFor(c))
	if w.Overall > 4.5 {
		t.Fatalf("weak account scored %.1f", w.Overall)
	}
	if len(w.Fixes) < 8 || w.Fixes[0].Impact != model.ImpactHigh {
		t.Errorf("fixes %d, first %+v", len(w.Fixes), w.Fixes[0])
	}
	for _, f := range w.Fixes {
		if f.Fix == "" || len(f.Sources) == 0 {
			t.Errorf("fix without text or sources: %+v", f)
		}
	}
	if ps := w.Posts["w1"]; ps.Hashtags.Score > 3 || check(ps.Hashtags, "ig.hashtags.count").Status != model.CheckFail {
		t.Errorf("8 hashtags must fail: %+v", ps.Hashtags)
	}
	if ch := check(element(w, ElFormat), "ig.reel.length_reach"); ch.Status != model.CheckFail || !strings.Contains(ch.Detail, "1 of 1") {
		t.Errorf("4-minute reel: %+v", ch)
	}
	if ch := check(element(w, ElCadence), "ig.cadence.weekly"); ch.Status != model.CheckFail {
		t.Errorf("no post in 28 days: %+v", ch)
	}
	if ch := check(element(w, ElProfile), "ig.profile.professional"); ch.Status != model.CheckFail {
		t.Errorf("personal account: %+v", ch)
	}
}

func TestCaptionRules(t *testing.T) {
	acc := &Account{Platform: Instagram, Handle: "maria.cooks"}
	ctx := ctxFor(creator())
	score := func(caption string) (model.ElementScore, model.ElementScore) {
		p := &Post{ID: "p", Kind: KindReel, Caption: caption}
		return ScoreCaption(acc, p, ctx, ctx.topics(nil))
	}
	c, h := score("Συνταγή για γεμιστά σε 20 λεπτά. Ποιο είναι το αγαπημένο σου; #γεμιστα #συνταγες #food")
	if check(c, "ig.caption.first_line").Status != model.CheckPass || check(c, "ig.caption.cta").Status != model.CheckPass {
		t.Errorf("keyword + Greek question: %+v", c.Checks)
	}
	if check(h, "ig.hashtags.count").Status != model.CheckPass {
		t.Errorf("3 topical hashtags: %+v", h.Checks)
	}
	// Greeklish caption matches the Greek topic; keyword late in the caption warns
	c, _ = score("Paw gia mpanio shmera kai meta... " + strings.Repeat("bla ", 30) + "syntages")
	if ch := check(c, "ig.caption.first_line"); ch.Status != model.CheckWarn {
		t.Errorf("late Greeklish keyword: %+v", ch)
	}
	c, h = score("#explore #reels #συνταγες")
	if ch := check(c, "ig.caption.first_line"); ch.Status != model.CheckFail {
		t.Errorf("hashtags only: %+v", ch)
	}
	if ch := check(h, "ig.hashtags.count"); ch.Status != model.CheckWarn || !strings.Contains(ch.Detail, "#explore") {
		t.Errorf("generic hashtags: %+v", ch)
	}
	c, _ = score(strings.Repeat("α", 2201))
	if check(c, "ig.caption.length").Status != model.CheckFail {
		t.Error("caption over 2,200")
	}
	c, _ = score("")
	if c.Score > 2 {
		t.Errorf("empty caption scored %.1f", c.Score)
	}
	// unknown caption (Instagram Login without captions): not rated
	cu, hu := ScoreCaption(acc, &Post{ID: "x", Kind: KindReel, NoCaption: true}, ctx, nil)
	if cu.Available || hu.Available {
		t.Error("unknown caption must not be rated")
	}
}

func TestTikTokRules(t *testing.T) {
	c := creator()
	ctx := ctxFor(c)
	acc := &Account{Platform: TikTok, Handle: "maria.cooks", DisplayName: "Maria | Συνταγές", Bio: "Εύκολες συνταγές 🍲 Όλο το βίντεο στο YouTube 👇",
		Website: "https://www.youtube.com/@maria.cooks", AvatarURL: "x", Followers: 25000, Source: SourceOAuth, FetchedAt: now}
	var posts []Post
	for i := range 10 {
		posts = append(posts, Post{ID: fmt.Sprint("v", i), Platform: TikTok, Kind: KindVideo, PostedAt: now.Add(-time.Duration(i*60+80) * time.Hour),
			Caption: "Μουσακάς: η συνταγή της γιαγιάς #μουσακας #συνταγες", DurationSec: 25, Width: 1080, Height: 1920,
			Views: 1000, Likes: 55, Comments: 3, Shares: 2, HasCounts: true})
	}
	rep := Score(acc, posts, ctx)
	if rep.Overall < 8 {
		for _, f := range rep.Fixes {
			t.Logf("fix %s %s: %s", f.RuleID, f.Status, f.Detail)
		}
		t.Fatalf("strong TikTok scored %.1f", rep.Overall)
	}
	if ch := check(element(rep, ElEngagement), "tt.engagement.rate"); ch.Status != model.CheckPass {
		t.Errorf("6%% per view on 25 s videos: %+v", ch)
	}
	// monetisation length only counts from 10K followers: 25 s videos warn
	if ch := check(element(rep, ElFormat), "tt.reel.monetize_len"); ch.Status != model.CheckWarn {
		t.Errorf("monetize length: %+v", ch)
	}

	bad := &Account{Platform: TikTok, Handle: "Maria..Cooks.", Bio: strings.Repeat("x", 81), Website: "https://bit.ly/abc", Followers: 5000, FetchedAt: now}
	r := Score(bad, []Post{{ID: "b", Kind: KindVideo, PostedAt: now.Add(-20 * 24 * time.Hour), Caption: "#fyp #foryou", DurationSec: 45, Width: 1920, Height: 1080}}, ctx)
	if ch := check(element(r, ElProfile), "tt.profile.username"); ch.Status != model.CheckFail {
		t.Errorf("invalid username: %+v", ch)
	}
	if ch := check(element(r, ElBio), "tt.bio.length"); ch.Status != model.CheckFail {
		t.Errorf("81-character bio: %+v", ch)
	}
	if ch := check(element(r, ElLinks), "tt.links.direct"); ch.Status != model.CheckFail {
		t.Errorf("shortener link: %+v", ch)
	}
	ps := r.Posts["b"]
	if ch := check(ps.Hashtags, "tt.hashtags.count"); ch.Status != model.CheckFail {
		t.Errorf("only generic hashtags: %+v", ch)
	}
	if ch := check(ps.Format, "tt.reel.format"); ch.Status != model.CheckFail {
		t.Errorf("landscape video: %+v", ch)
	}
	if ch := check(element(r, ElCadence), "tt.cadence.weekly"); ch.Status != model.CheckFail {
		t.Errorf("1 video in 28 days: %+v", ch)
	}
	if ch := check(element(r, ElEngagement), "tt.engagement.rate"); ch.Status != model.CheckInfo {
		t.Errorf("no view counts: %+v", ch)
	}
	// under 1,000 followers the missing link is not counted
	small := &Account{Platform: TikTok, Handle: "new.one", Followers: 400}
	if ch := check(scoreLinks(small, ctx), "tt.links.eligible"); ch.Status != model.CheckInfo {
		t.Errorf("link not yet available: %+v", ch)
	}
}

func TestProfileLinksAndConsistency(t *testing.T) {
	c := creator()
	ctx := ctxFor(c)
	acc := &Account{Platform: Instagram, Handle: "maria.cooks", Website: "https://linktr.ee/maria", Bio: "Συνταγές"}
	if ch := check(scoreLinks(acc, ctx), "ig.links.own_hub"); ch.Status != model.CheckWarn {
		t.Errorf("link hub: %+v", ch)
	}
	acc.Website = "https://www.youtube.com/@someoneelse"
	if ch := check(scoreLinks(acc, ctx), "ig.links.own_hub"); ch.Status == model.CheckPass {
		t.Errorf("someone else's channel passed: %+v", ch)
	}
	acc.Website = ""
	if ch := check(scoreLinks(acc, ctx), "ig.links.count"); ch.Status != model.CheckFail {
		t.Errorf("no link: %+v", ch)
	}

	// handle differs from YouTube only by the period: warn
	acc = &Account{Platform: Instagram, Handle: "mariacooks", Website: "https://youtube.com/@maria.cooks"}
	cons := scoreConsistency(acc, ctx)
	if ch := check(cons, "cross.handle.same"); ch.Status != model.CheckWarn {
		t.Errorf("near-identical handle: %+v", ch)
	}
	// official socials point at maria.cooks, not mariacooks
	if ch := check(cons, "cross.links.mesh"); ch.Status == model.CheckPass || !strings.Contains(ch.Detail, "YouTube links to @maria.cooks") {
		t.Errorf("mesh: %+v", ch)
	}
	acc.Handle = "maria.cooks"
	acc.Bio = "Βίντεο στο YouTube, κι εδώ στο TikTok"
	cons = scoreConsistency(acc, ctx)
	if ch := check(cons, "cross.handle.same"); ch.Status != model.CheckPass {
		t.Errorf("same handle: %+v", ch)
	}
	if ch := check(cons, "cross.links.mesh"); ch.Points <= 0 {
		t.Errorf("mesh credit: %+v", ch)
	}
	// no creator: nothing to compare
	if es := scoreConsistency(&Account{Platform: TikTok, Handle: "a"}, &Context{}); es.Available {
		t.Errorf("no creator must be unavailable: %+v", es)
	}
}

func TestNameAndBio(t *testing.T) {
	ctx := ctxFor(creator())
	topics := ctx.topics(nil)
	acc := &Account{Platform: Instagram, Handle: "maria.cooks", DisplayName: "Maria Cooks"}
	if ch := check(scoreProfile(acc, ctx, topics), "ig.profile.name_keyword"); ch.Status != model.CheckFail {
		t.Errorf("name = username: %+v", ch)
	}
	acc.DisplayName = "Maria | Μαγειρική"
	if ch := check(scoreProfile(acc, ctx, topics), "ig.profile.name_keyword"); ch.Status != model.CheckPass {
		t.Errorf("name with topic: %+v", ch)
	}
	acc.Bio = "Hi"
	b := ScoreBio(acc, ctx, topics)
	if check(b, "ig.bio.length").Status != model.CheckWarn || check(b, "ig.bio.value_cta").Status != model.CheckFail {
		t.Errorf("short bio: %+v", b.Checks)
	}
	acc.Bio = "Συνταγές για όλη την οικογένεια. Δες το νέο βίντεο 👇"
	b = ScoreBio(acc, ctx, topics)
	if check(b, "ig.bio.value_cta").Status != model.CheckPass || b.Score < 9 {
		t.Errorf("good bio %.1f: %+v", b.Score, b.Checks)
	}
}

func TestEngagementBenchmarkAndSignals(t *testing.T) {
	ctx := ctxFor(creator())
	acc := &Account{Platform: Instagram, Handle: "m", Followers: 10000}
	posts := []Post{
		{ID: "a", Kind: KindReel, PostedAt: now.Add(-5 * 24 * time.Hour), DurationSec: 50, Likes: 30, Comments: 5, HasCounts: true, // 0.35% = 1.0x
			HasInsights: true, Reach: 2000, Shares: 20, AvgWatchSec: 9},
		{ID: "b", Kind: KindReel, PostedAt: now.Add(-6 * 24 * time.Hour), DurationSec: 200, Likes: 15, Comments: 0, HasCounts: true}, // 0.15% = 1.0x
		{ID: "fresh", Kind: KindReel, PostedAt: now.Add(-time.Hour), Likes: 0, HasCounts: true},                                      // too new
		{ID: "photo", Kind: KindImage, PostedAt: now.Add(-7 * 24 * time.Hour), Likes: 1, HasCounts: true},                            // no benchmark
	}
	es := scoreEngagement(acc, sortedPosts(posts), ctx)
	ch := check(es, "ig.engagement.rate")
	if ch.Status != model.CheckPass || !strings.Contains(ch.Detail, "2 Reels") {
		t.Errorf("benchmark: %+v", ch)
	}
	if sig := check(es, "ig.reel.signals"); sig.Status != model.CheckInfo || !strings.Contains(sig.Detail, "sends per reach 1.00%") || !strings.Contains(sig.Detail, "9.0 s") {
		t.Errorf("signals: %+v", sig)
	}
	acc.Followers = 0
	if ch := check(scoreEngagement(acc, posts, ctx), "ig.engagement.rate"); ch.Status != model.CheckInfo {
		t.Errorf("unknown followers: %+v", ch)
	}
}

func TestCadenceUsesExportDate(t *testing.T) {
	ctx := ctxFor(nil)
	exportDay := now.Add(-60 * 24 * time.Hour)
	acc := &Account{Platform: Instagram, Handle: "m", FetchedAt: exportDay}
	var posts []Post
	for i := range 12 {
		posts = append(posts, Post{ID: fmt.Sprint(i), Kind: KindReel, PostedAt: exportDay.Add(-time.Duration(i*2+1) * 24 * time.Hour)})
	}
	es := scoreCadence(acc, sortedPosts(posts), ctx)
	if ch := check(es, "ig.cadence.weekly"); ch.Status != model.CheckPass {
		t.Errorf("3 a week as of the export: %+v", ch)
	}
}

func TestMethodologyCoversEveryCheck(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range Methodology() {
		if seen[r.ID] {
			t.Errorf("duplicate rule %s", r.ID)
		}
		seen[r.ID] = true
		if r.Label == "" || r.Fix == "" || r.Rationale == "" || r.Pass == "" || len(r.Sources) == 0 {
			t.Errorf("rule %s incomplete", r.ID)
		}
		for _, s := range r.Sources {
			if !strings.HasPrefix(s.URL, "https://") || s.Title == "" {
				t.Errorf("rule %s source %+v", r.ID, s)
			}
		}
		switch r.Platform {
		case Instagram, TikTok, both:
		default:
			t.Errorf("rule %s platform %q", r.ID, r.Platform)
		}
		if _, ok := Weights[r.Element]; !ok {
			t.Errorf("rule %s element %q", r.ID, r.Element)
		}
		if r.Impact != model.ImpactHigh && r.Impact != model.ImpactMedium && r.Impact != model.ImpactLow {
			t.Errorf("rule %s impact %q", r.ID, r.Impact)
		}
	}
	sum := 0.0
	for _, w := range Weights {
		sum += w
	}
	if sum < 0.999 || sum > 1.001 {
		t.Errorf("weights sum %.3f", sum)
	}
	// every check the rubric emits is documented
	c := creator()
	collect := func(rep Report) {
		all := append([]model.ElementScore{}, rep.Elements...)
		for _, ps := range rep.Posts {
			all = append(all, ps.Caption, ps.Hashtags, ps.Format)
		}
		for _, e := range all {
			for _, ch := range e.Checks {
				if ruleIndex[ch.ID] == nil {
					t.Errorf("check %s has no rule", ch.ID)
				}
			}
		}
	}
	for _, f := range []func() (*Account, []Post){strongIG, weakIG} {
		a, p := f()
		collect(Score(a, p, ctxFor(c)))
		a.Platform = TikTok
		collect(Score(a, p, ctxFor(c)))
	}
	collect(Score(&Account{Platform: Instagram}, nil, nil))
}

func TestCalibrationGates(t *testing.T) {
	high := []model.Check{{Status: model.CheckFail, Impact: model.ImpactHigh}}
	if got := calibrate(0.95, high); got != 6.9 {
		t.Errorf("one high fail: %.1f", got)
	}
	if got := calibrate(0.95, append(high, high...)); got != 4.9 {
		t.Errorf("two high fails: %.1f", got)
	}
	if calibrate(1, nil) != 10 || calibrate(0, nil) != 1 {
		t.Error("ends of the scale")
	}
}

func TestMatchTopics(t *testing.T) {
	cases := []struct {
		text, topic string
		want        bool
	}{
		{"Η καλύτερη ΣΥΝΤΑΓΗ για μουσακά", "συνταγές", true}, // case, accents, inflection
		{"syntages gia olous", "συνταγές", true},             // Greeklish
		{"sintages", "συνταγές", true},                       // other Greeklish spelling
		{"Greek food at home", "greekfood", true},            // hashtag topic vs words
		{"Ταξίδι στη Νάξο", "συνταγές", false},
		{"#συνταγες", "μαγειρική", false},
	}
	for _, c := range cases {
		if got := len(MatchTopics(c.text, []string{c.topic})) > 0; got != c.want {
			t.Errorf("MatchTopics(%q, %q) = %v", c.text, c.topic, got)
		}
	}
	if !asksQuestion("Ποιο προτιμάς;") || !asksQuestion("Which one?") || asksQuestion("Hello; world") {
		t.Error("question detection")
	}
	if tags := Hashtags("A #Food #food #συνταγές #2026 x#y"); len(tags) != 3 {
		t.Errorf("hashtags %v", tags)
	}
}
