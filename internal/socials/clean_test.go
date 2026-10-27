package socials

import (
	"strings"
	"testing"

	"kleos/internal/model"
)

// Real links from a Greek creator's About section.
const (
	wrappedTikTok = "https://l.instagram.com/?u=https%3A%2F%2Fwww.tiktok.com%2F%40cholidouu%3F_t%3D8oxb8rOXpjM%26_r%3D1%26fbclid%3DPAZXh0bgNhZW0&e=AT2A8"
	igProfileCard = "https://www.instagram.com/cholidou_maria/profilecard/?igsh=MWN2bGduYXYzdWprcw%3D%3D"
)

func TestUnwrapAndProfileURL(t *testing.T) {
	if got := Unwrap(wrappedTikTok); !strings.HasPrefix(got, "https://www.tiktok.com/@cholidouu") {
		t.Fatalf("Unwrap = %q", got)
	}
	cases := []struct{ in, platform, clean string }{
		{wrappedTikTok, model.PlatTikTok, "https://www.tiktok.com/@cholidouu"},
		{igProfileCard, model.PlatInstagram, "https://www.instagram.com/cholidou_maria"},
		{"https://www.youtube.com/redirect?q=https%3A%2F%2Finstagram.com%2Fabc&v=1", model.PlatInstagram, "https://www.instagram.com/abc"},
		{"https://l.facebook.com/l.php?u=https%3A%2F%2Fx.com%2Fsomeone", model.PlatX, "https://x.com/someone"},
	}
	for _, c := range cases {
		p, u := ProfileURL(c.in)
		if p != c.platform || u != c.clean {
			t.Errorf("ProfileURL(%q) = %s %s, want %s %s", c.in, p, u, c.platform, c.clean)
		}
	}
	if p, _ := Classify(wrappedTikTok); p != model.PlatTikTok {
		t.Errorf("Classify of a wrapped TikTok link = %s", p)
	}
}

func TestFindPlainHandles(t *testing.T) {
	text := "Instagram: cholidou_maria🤍\nTikTok: cholidouu\nShot by: Timos | IG: @timoskoni\n" +
		"Instagram cholidou_maria\nΜου αρέσει το instagram πολύ\nInstagram: https://www.instagram.com/x\nmail: a@b.gr\n" +
		"5 x 3 = 15\nFacebook: Maria Cholidou"
	got := FindPlainHandles(text)
	var keys []string
	for _, h := range got {
		keys = append(keys, h.Platform+":"+h.Handle)
	}
	want := []string{"instagram:cholidou_maria", "tiktok:cholidouu", "instagram:timoskoni", "instagram:cholidou_maria"}
	if strings.Join(keys, ",") != strings.Join(want, ",") {
		t.Fatalf("FindPlainHandles = %v, want %v", keys, want)
	}
}

func TestFixLinksPlainHandles(t *testing.T) {
	profile := model.SocialProfile{
		model.PlatInstagram: "https://www.instagram.com/cholidou_maria",
		model.PlatTikTok:    "https://www.tiktok.com/@cholidouu",
	}
	desc := "Καινούριο vlog!\n\nInstagram: cholidou_maria🤍\nTikTok: cholidouu\nShot by: IG @timoskoni"
	res := Fix(desc, profile, nil, "el")
	for _, want := range []string{
		"Instagram: https://www.instagram.com/cholidou_maria 🤍",
		"TikTok: https://www.tiktok.com/@cholidouu",
		"Shot by: IG https://www.instagram.com/timoskoni",
	} {
		if !strings.Contains(res.Description, want) {
			t.Errorf("fixed description lacks %q:\n%s", want, res.Description)
		}
	}
	if len(res.Added) != 0 {
		t.Errorf("no block should be added when the accounts are now linked, added %v", res.Added)
	}
	if again := Fix(res.Description, profile, nil, "el"); again.Changed {
		t.Errorf("Fix is not idempotent:\n%s", again.Description)
	}
}

func TestFixCleansWrappedLinks(t *testing.T) {
	profile := model.SocialProfile{model.PlatInstagram: "https://www.instagram.com/cholidou_maria"}
	desc := "IG: " + igProfileCard + "\nTikTok: " + wrappedTikTok
	res := Fix(desc, profile, nil, "en")
	if strings.Contains(res.Description, "igsh=") || strings.Contains(res.Description, "l.instagram.com") {
		t.Fatalf("messy links left:\n%s", res.Description)
	}
	if !strings.Contains(res.Description, "https://www.tiktok.com/@cholidouu") {
		t.Fatalf("wrapped TikTok not unwrapped:\n%s", res.Description)
	}
}

func TestCleanProfile(t *testing.T) {
	// The studio once stored the wrapped TikTok link as "instagram".
	p := model.SocialProfile{model.PlatInstagram: wrappedTikTok}
	about := []model.SocialLink{{Platform: model.PlatInstagram, URL: igProfileCard}}
	got, changed := CleanProfile(p, about, []string{"Instagram: cholidou_maria", "Instagram: cholidou_maria\nTikTok: cholidouu"})
	if !changed {
		t.Fatal("expected a change")
	}
	if got[model.PlatTikTok] != "https://www.tiktok.com/@cholidouu" || got[model.PlatInstagram] != "https://www.instagram.com/cholidou_maria" {
		t.Fatalf("CleanProfile = %v", got)
	}
	if again, ch := CleanProfile(got, about, nil); ch || len(again) != len(got) {
		t.Fatalf("CleanProfile is not stable: %v %v", again, ch)
	}
}

func TestFixMislabeledAndDuplicateLines(t *testing.T) {
	profile := model.SocialProfile{
		model.PlatInstagram: "https://www.instagram.com/cholidou_maria",
		model.PlatTikTok:    "https://www.tiktok.com/@cholidouu",
	}
	// What an earlier, wrong canonical produced: an "Instagram" line with the
	// TikTok link and an appended block that repeats Instagram.
	desc := "Νέο vlog!\n\nInstagram: " + wrappedTikTok + "\n\n📲 Ακολούθησέ με:\n📸 Instagram: https://www.instagram.com/cholidou_maria"
	res := Fix(desc, profile, nil, "el")
	if strings.Count(res.Description, "https://www.instagram.com/cholidou_maria") != 1 {
		t.Errorf("Instagram link should appear once:\n%s", res.Description)
	}
	if !strings.Contains(res.Description, "Instagram: https://www.instagram.com/cholidou_maria") {
		t.Errorf("the Instagram label should carry the Instagram link:\n%s", res.Description)
	}
	if !strings.Contains(res.Description, "https://www.tiktok.com/@cholidouu") {
		t.Errorf("TikTok must still be linked:\n%s", res.Description)
	}
	if again := Fix(res.Description, profile, nil, "el"); again.Changed {
		t.Errorf("not idempotent:\n%s\n---\n%s", res.Description, again.Description)
	}
}

func TestFixAddsMissingUnderExistingGroup(t *testing.T) {
	profile := model.SocialProfile{
		model.PlatInstagram: "https://www.instagram.com/cholidou_maria",
		model.PlatTikTok:    "https://www.tiktok.com/@cholidouu",
	}
	desc := "Vlog!\n\nΒρες με εδώ:\nInstagram: cholidou_maria\n\n#vlog #cholidou"
	res := Fix(desc, profile, nil, "el")
	want := "Βρες με εδώ:\nInstagram: https://www.instagram.com/cholidou_maria\n🎵 TikTok: https://www.tiktok.com/@cholidouu\n\n#vlog #cholidou"
	if !strings.Contains(res.Description, want) {
		t.Fatalf("missing account should join the group:\n%s", res.Description)
	}
	if again := Fix(res.Description, profile, nil, "el"); again.Changed {
		t.Fatalf("not idempotent:\n%s", again.Description)
	}
}
