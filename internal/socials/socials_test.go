package socials

import (
	"strings"
	"testing"
	"time"

	"kleos/internal/model"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		url, platform, handle string
	}{
		{"instagram.com/nikos_cooks/", model.PlatInstagram, "nikos_cooks"},
		{"https://www.instagram.com/Nikos.Cooks?igsh=MWx0eGp", model.PlatInstagram, "nikos.cooks"},
		{"https://instagr.am/nikos", model.PlatInstagram, "nikos"},
		{"https://www.instagram.com/p/C9xYz/", model.PlatInstagram, ""},
		{"https://www.instagram.com/reel/C9xYz/", model.PlatInstagram, ""},
		{"https://www.tiktok.com/@nikos?lang=el", model.PlatTikTok, "nikos"},
		{"https://www.tiktok.com/@nikos/video/7300000000000000000", model.PlatTikTok, "nikos"},
		{"https://vm.tiktok.com/ZMhAbCdE/", model.PlatTikTok, ""},
		{"https://m.facebook.com/profile.php?id=1000123", model.PlatFacebook, "id:1000123"},
		{"https://www.facebook.com/NikosCooksGR/", model.PlatFacebook, "nikoscooksgr"},
		{"fb.me/nikospage", model.PlatFacebook, "nikospage"},
		{"https://fb.com/nikospage", model.PlatFacebook, "nikospage"},
		{"https://www.facebook.com/watch/?v=123", model.PlatFacebook, ""},
		{"https://twitter.com/Nikos", model.PlatX, "nikos"},
		{"https://mobile.twitter.com/nikos", model.PlatX, "nikos"},
		{"https://x.com/nikos/status/1234567890", model.PlatX, "nikos"},
		{"https://www.threads.net/@nikos", model.PlatThreads, "nikos"},
		{"https://www.threads.com/@nikos", model.PlatThreads, "nikos"},
		{"https://youtube.com/@NikosCooks", model.PlatYouTube, "nikoscooks"},
		{"https://m.youtube.com/@NikosCooks/videos", model.PlatYouTube, "nikoscooks"},
		{"https://www.youtube.com/channel/UCabcDEF123", model.PlatYouTube, "channel/UCabcDEF123"},
		{"https://www.youtube.com/c/NikosCooks", model.PlatYouTube, "c/nikoscooks"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", model.PlatYouTube, ""},
		{"https://youtu.be/dQw4w9WgXcQ?si=abc", model.PlatYouTube, ""},
		{"https://www.youtube.com/shorts/abc123", model.PlatYouTube, ""},
		{"https://www.youtube.com/playlist?list=PL123", model.PlatYouTube, ""},
		{"https://discord.gg/AbC123", model.PlatDiscord, "AbC123"},
		{"https://discord.com/invite/AbC123", model.PlatDiscord, "AbC123"},
		{"twitch.tv/nikos_live", model.PlatTwitch, "nikos_live"},
		{"https://kick.com/nikos", model.PlatKick, "nikos"},
		{"https://www.patreon.com/nikoscooks", model.PlatPatreon, "nikoscooks"},
		{"https://www.patreon.com/c/nikoscooks", model.PlatPatreon, "nikoscooks"},
		{"https://open.spotify.com/show/4rOoJ6Egrf8K2IrywzwOMk?si=1", model.PlatSpotify, "show/4rOoJ6Egrf8K2IrywzwOMk"},
		{"https://www.linkedin.com/in/nikos-p/", model.PlatLinkedIn, "in/nikos-p"},
		{"https://www.linkedin.com/company/kleos", model.PlatLinkedIn, "company/kleos"},
		{"https://www.snapchat.com/add/nikos", model.PlatSnapchat, "nikos"},
		{"https://www.pinterest.com/nikos/", model.PlatPinterest, "nikos"},
		{"https://gr.pinterest.com/nikos/", model.PlatPinterest, "nikos"},
		{"https://t.me/nikoschannel", model.PlatTelegram, "nikoschannel"},
		{"https://wa.me/306900000000", model.PlatWhatsApp, "306900000000"},
		{"https://api.whatsapp.com/send?phone=+30 690 000 0000", model.PlatWhatsApp, "306900000000"},
		{"https://linktr.ee/nikos", model.PlatLinktree, "nikos"},
		{"https://beacons.ai/nikos", model.PlatLinktree, "nikos"},
		{"https://campsite.bio/nikos", model.PlatLinktree, "nikos"},
		{"mailto:Nikos@Cooks.gr", model.PlatEmail, "nikos@cooks.gr"},
		{"nikos@cooks.gr", model.PlatEmail, "nikos@cooks.gr"},
		{"https://nikos.teespring.com/", model.PlatShop, ""},
		{"https://nikos-merch.myshopify.com/products/tee", model.PlatShop, ""},
		{"https://shop.nikoscooks.gr", model.PlatShop, ""},
		{"https://nikos.fourthwall.com", model.PlatShop, ""},
		{"https://www.spreadshirt.gr/shop/user/nikos", model.PlatShop, ""},
		{"https://nikoscooks.gr/syntages", model.PlatWebsite, ""},
		{"https://bit.ly/3abcde", model.PlatWebsite, ""},
		{"https://amzn.to/3xyz", model.PlatWebsite, ""},
		{"", model.PlatOther, ""},
	}
	for _, tt := range tests {
		p, h := Classify(tt.url)
		if p != tt.platform || h != tt.handle {
			t.Errorf("Classify(%q) = (%q, %q), want (%q, %q)", tt.url, p, h, tt.platform, tt.handle)
		}
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct{ in, want string }{
		{"HTTP://WWW.Instagram.com/Nikos/?igsh=xyz&utm_source=ig", "https://instagram.com/nikos"},
		{"instagram.com/nikos", "https://instagram.com/nikos"},
		{"https://twitter.com/nikos?s=20&t=abc", "https://x.com/nikos"},
		{"https://youtu.be/AbC?si=xyz", "https://youtube.com/watch?v=AbC"},
		{"https://www.youtube.com/watch?v=AbC&feature=shared&t=10", "https://youtube.com/watch?v=AbC"},
		{"https://www.youtube.com/shorts/AbC", "https://youtube.com/watch?v=AbC"},
		{"https://www.youtube.com/@NikosCooks?sub_confirmation=1", "https://youtube.com/@nikoscooks"},
		{"https://www.threads.net/@Nikos", "https://threads.com/@nikos"},
		{"https://nikoscooks.gr/Syntages/?b=2&a=1&fbclid=x", "https://nikoscooks.gr/Syntages?a=1&b=2"},
		{"mailto:Nikos@Cooks.GR", "mailto:nikos@cooks.gr"},
		{"Nikos@Cooks.GR", "mailto:nikos@cooks.gr"},
	}
	for _, tt := range tests {
		if got := Normalize(tt.in); got != tt.want {
			t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSameTarget(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"https://twitter.com/Nikos", "x.com/nikos", true},
		{"https://www.snapchat.com/add/nikos", "https://snapchat.com/@nikos", true},
		{"instagram.com/nikos", "https://www.instagram.com/NIKOS/?igsh=1", true},
		{"https://www.threads.net/@nikos", "https://www.threads.com/@nikos", true},
		{"https://instagram.com/nikos", "https://instagram.com/nikos2", false},
		{"https://www.youtube.com/channel/UCabc", "https://www.youtube.com/channel/UCABC", false},
		{"https://nikoscooks.gr/a", "https://nikoscooks.gr/a/", true},
		{"", "", false},
	}
	for _, tt := range tests {
		if got := SameTarget(tt.a, tt.b); got != tt.want {
			t.Errorf("SameTarget(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestExtract(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string // URLs as written (e-mails as mailto:)
	}{
		{"greek glued", "Instagram:instagram.com/nikos_cooks.Ακολούθησέ με!", []string{"instagram.com/nikos_cooks"}},
		{"greek glued with scheme", "δες εδώhttps://nikoscooks.gr/syntagesεδώ", []string{"https://nikoscooks.gr/syntages"}},
		{"parenthesis", "(δες εδώ: https://nikoscooks.gr/syntages)", []string{"https://nikoscooks.gr/syntages"}},
		{"wiki parenthesis kept", "https://en.wikipedia.org/wiki/Moussaka_(food).", []string{"https://en.wikipedia.org/wiki/Moussaka_(food)"}},
		{"not links", "e.g. this, Node.js and ASP.NET. Thanks.It was great, 3.14 and 1.000.000", nil},
		{"email not url", "Συνεργασίες: info@nikos.gr, ευχαριστώ", []string{"mailto:info@nikos.gr"}},
		{"mailto", "mailto:Biz@Nikos.gr", []string{"mailto:biz@nikos.gr"}},
		{"duplicates removed", "https://instagram.com/nikos and instagram.com/nikos/?igsh=1 and www.instagram.com/nikos", []string{"https://instagram.com/nikos"}},
		{"bare domain", "Website: nikoscooks.gr - έλα!", []string{"nikoscooks.gr"}},
		{"short links", "t.me/nikos wa.me/306900000000 fb.me/nikos", []string{"t.me/nikos", "wa.me/306900000000", "fb.me/nikos"}},
		{"trailing punctuation", "Follow: https://x.com/nikos!!! και https://tiktok.com/@nikos,", []string{"https://x.com/nikos", "https://tiktok.com/@nikos"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Extract(tt.text)
			var urls []string
			for _, l := range got {
				urls = append(urls, l.URL)
				if l.Source != "description" || l.Label == "" {
					t.Errorf("bad link metadata %+v", l)
				}
			}
			if strings.Join(urls, "|") != strings.Join(tt.want, "|") {
				t.Errorf("Extract(%q) = %v, want %v", tt.text, urls, tt.want)
			}
		})
	}
}

func TestExtractEmails(t *testing.T) {
	got := ExtractEmails("Email: Info@Nikos.gr ή info@nikos.gr, mailto:biz@nikos.gr")
	if len(got) != 2 || got[0] != "Info@Nikos.gr" || got[1] != "biz@nikos.gr" {
		t.Fatalf("ExtractEmails = %v", got)
	}
}

func TestPlatformLabel(t *testing.T) {
	if PlatformLabel(model.PlatTikTok) != "TikTok" || PlatformLabel(model.PlatX) != "X (Twitter)" || PlatformLabel("foo") != "Foo" {
		t.Fatal("unexpected labels")
	}
	for _, p := range Platforms() {
		if PlatformLabel(p) == "" || PlatformEmoji(p) == "" {
			t.Errorf("platform %s lacks label or emoji", p)
		}
	}
}

func TestBlock(t *testing.T) {
	profile := model.SocialProfile{
		model.PlatTikTok:    "@nikos",
		model.PlatInstagram: "instagram.com/nikos?igsh=1",
		model.PlatEmail:     "mailto:biz@nikos.gr",
		model.PlatYouTube:   "https://www.youtube.com/@nikos",
	}
	el := Block(profile, "el")
	want := "📲 Ακολούθησέ με:\n▶️ YouTube: https://www.youtube.com/@nikos\n📸 Instagram: https://instagram.com/nikos\n🎵 TikTok: https://www.tiktok.com/@nikos\n✉️ Email: biz@nikos.gr"
	if el != want {
		t.Fatalf("Block el =\n%s\nwant\n%s", el, want)
	}
	if en := Block(profile, "en"); !strings.HasPrefix(en, "📲 Follow me:\n") {
		t.Fatalf("Block en heading: %q", en)
	}
	if Block(nil, "el") != "" {
		t.Fatal("empty profile must give empty block")
	}
}

func TestHealthState(t *testing.T) {
	now := time.Now()
	tests := []struct {
		h    model.LinkHealth
		url  string
		want string
	}{
		{model.LinkHealth{Status: 200, OK: true, CheckedAt: now}, "https://nikos.gr", HealthOK},
		{model.LinkHealth{Status: 404, CheckedAt: now}, "https://nikos.gr/x", HealthBroken},
		{model.LinkHealth{Status: 403, CheckedAt: now}, "https://nikos.gr/x", HealthBroken},
		{model.LinkHealth{Status: 403, CheckedAt: now}, "https://instagram.com/nikos", HealthUnverifiable},
		{model.LinkHealth{Status: 429, CheckedAt: now}, "https://nikos.gr", HealthUnverifiable},
		{model.LinkHealth{Status: 999, CheckedAt: now}, "https://www.linkedin.com/in/nikos", HealthUnverifiable},
		{model.LinkHealth{Status: 0, Error: "dial tcp: no such host", CheckedAt: now}, "https://old-domain.gr", HealthBroken},
		{model.LinkHealth{}, "https://nikos.gr", HealthUnknown},
	}
	for _, tt := range tests {
		if got := HealthState(tt.h, tt.url); got != tt.want {
			t.Errorf("HealthState(%d, %s) = %s, want %s", tt.h.Status, tt.url, got, tt.want)
		}
	}
}

func TestIsShortenerAffiliate(t *testing.T) {
	if !IsShortener("https://bit.ly/abc") || !IsShortener("tinyurl.com/x") || IsShortener("https://youtu.be/abc") || IsShortener("https://fb.me/x") {
		t.Fatal("shortener detection")
	}
	for _, u := range []string{"https://amzn.to/3abc", "https://www.amazon.de/dp/B0?tag=nikos-21", "https://shop.example.com/p?aff=12", "https://go.skimresources.com/?id=1"} {
		if !IsAffiliate(u) {
			t.Errorf("IsAffiliate(%s) = false", u)
		}
	}
	for _, u := range []string{"https://www.amazon.de/dp/B0", "https://instagram.com/nikos", "https://nikos.gr"} {
		if IsAffiliate(u) {
			t.Errorf("IsAffiliate(%s) = true", u)
		}
	}
}

func TestCanonicalURL(t *testing.T) {
	tests := []struct{ p, in, want string }{
		{model.PlatInstagram, "@nikos", "https://www.instagram.com/nikos"},
		{model.PlatTikTok, "nikos", "https://www.tiktok.com/@nikos"},
		{model.PlatInstagram, "instagram.com/nikos?igsh=abc&utm_source=x", "https://instagram.com/nikos"},
		{model.PlatEmail, "mailto:Biz@Nikos.gr", "biz@nikos.gr"},
		{model.PlatWebsite, "https://nikos.gr/?ref=a", "https://nikos.gr/?ref=a"},
		{model.PlatX, "", ""},
	}
	for _, tt := range tests {
		if got := CanonicalURL(tt.p, tt.in); got != tt.want {
			t.Errorf("CanonicalURL(%s, %q) = %q, want %q", tt.p, tt.in, got, tt.want)
		}
	}
}

var profile = model.SocialProfile{
	model.PlatInstagram: "https://www.instagram.com/nikoscooks",
	model.PlatTikTok:    "https://www.tiktok.com/@nikoscooks",
	model.PlatEmail:     "biz@nikoscooks.gr",
}

func TestFixReplacesWrongAccount(t *testing.T) {
	desc := "Η καλύτερη συνταγή για μουσακά!\n\n📸 Instagram: https://instagram.com/old_nikos\n🎵 TikTok: tiktok.com/@nikoscooks\n✉️ biz@nikoscooks.gr\n🛒 Amazon: https://amzn.to/3abc"
	r := Fix(desc, profile, nil, "el")
	if len(r.Replaced) != 1 || r.Replaced[0].Platform != model.PlatInstagram || r.Replaced[0].Old != "https://instagram.com/old_nikos" || r.Replaced[0].New != "https://www.instagram.com/nikoscooks" {
		t.Fatalf("Replaced = %+v", r.Replaced)
	}
	if len(r.Added) != 0 || len(r.Broken) != 0 || !r.Changed {
		t.Fatalf("unexpected result %+v", r)
	}
	want := strings.Replace(desc, "https://instagram.com/old_nikos", "https://www.instagram.com/nikoscooks", 1)
	if r.Description != want {
		t.Fatalf("Description =\n%s\nwant\n%s", r.Description, want)
	}
}

func TestFixKeepsGuestCredits(t *testing.T) {
	desc := "Καλεσμένος: https://instagram.com/guest_chef\nΕμένα με βρίσκεις: https://instagram.com/nikoscooks\nhttps://www.tiktok.com/@nikoscooks\nbiz@nikoscooks.gr"
	r := Fix(desc, profile, nil, "el")
	if r.Changed || r.Description != desc {
		t.Fatalf("guest credit must be kept, got %+v", r)
	}
}

func TestFixAppendsMissingBlock(t *testing.T) {
	desc := "Σήμερα φτιάχνουμε μουσακά.\n\n#μουσακας\n\n"
	r := Fix(desc, profile, nil, "el")
	want := "Σήμερα φτιάχνουμε μουσακά.\n\n#μουσακας\n\n📲 Ακολούθησέ με:\n📸 Instagram: https://www.instagram.com/nikoscooks\n🎵 TikTok: https://www.tiktok.com/@nikoscooks\n✉️ Email: biz@nikoscooks.gr"
	if r.Description != want {
		t.Fatalf("Description =\n%q\nwant\n%q", r.Description, want)
	}
	if strings.Join(r.Added, ",") != "instagram,tiktok,email" {
		t.Fatalf("Added = %v", r.Added)
	}
	// empty description gets just the block
	if r2 := Fix("", profile, nil, "en"); !strings.HasPrefix(r2.Description, "📲 Follow me:") {
		t.Fatalf("empty desc: %q", r2.Description)
	}
}

func TestFixRemovesBroken(t *testing.T) {
	now := time.Now()
	health := map[string]model.LinkHealth{
		"https://old-blog.gr/recipes":    {URL: "https://old-blog.gr/recipes", Status: 404, CheckedAt: now},
		"https://www.facebook.com/nikos": {URL: "https://www.facebook.com/nikos", Status: 403, CheckedAt: now}, // bot wall: keep
		"nikoscooks.gr/shop-old":         {URL: "https://nikoscooks.gr/shop-old", Status: 0, Error: "timeout", CheckedAt: now},
	}
	desc := "Συνταγή!\n🌐 Blog: https://old-blog.gr/recipes\n👍 https://www.facebook.com/nikos\nΔες και το παλιό μου κατάστημα με πολλά προϊόντα κουζίνας εδώ στη σελίδα μου nikoscooks.gr/shop-old για όλους\nhttps://www.instagram.com/nikoscooks https://www.tiktok.com/@nikoscooks biz@nikoscooks.gr"
	r := Fix(desc, profile, health, "el")
	want := "Συνταγή!\n👍 https://www.facebook.com/nikos\nΔες και το παλιό μου κατάστημα με πολλά προϊόντα κουζίνας εδώ στη σελίδα μου για όλους\nhttps://www.instagram.com/nikoscooks https://www.tiktok.com/@nikoscooks biz@nikoscooks.gr"
	if r.Description != want {
		t.Fatalf("Description =\n%q\nwant\n%q", r.Description, want)
	}
	if len(r.Broken) != 2 {
		t.Fatalf("Broken = %v", r.Broken)
	}
}

func TestFixNeverTouchesNonSocial(t *testing.T) {
	p := model.SocialProfile{model.PlatWebsite: "https://nikoscooks.gr", model.PlatYouTube: "https://youtube.com/@nikoscooks"}
	desc := "Δες: https://other-site.gr/page και https://www.youtube.com/watch?v=abc και https://youtube.com/@guestchannel\nhttps://nikoscooks.gr\nhttps://youtube.com/@nikoscooks"
	r := Fix(desc, p, nil, "el")
	if r.Changed {
		t.Fatalf("non-social links must stay: %+v", r)
	}
}

func TestFixIdempotent(t *testing.T) {
	now := time.Now()
	health := map[string]model.LinkHealth{"https://dead.gr/x": {Status: 410, CheckedAt: now}}
	cases := []string{
		"",
		"Απλή περιγραφή χωρίς links",
		"📸 Instagram: https://instagram.com/old\n📸 Παλιό: instagram.com/older/\n🔗 https://dead.gr/x",
		"Line\r\nInstagram: https://instagram.com/old_nikos\r\nEmail: old@mail.gr\r\n",
		"Δες εδώhttps://www.tiktok.com/@oldtiktok.Ευχαριστώ\n\n\n",
		"mailto:old@mail.gr και https://bit.ly/abc και https://amzn.to/zzz",
	}
	for _, desc := range cases {
		r1 := Fix(desc, profile, health, "el")
		r2 := Fix(r1.Description, profile, health, "el")
		if r2.Description != r1.Description || r2.Changed {
			t.Errorf("not idempotent for %q:\n1: %q\n2: %q", desc, r1.Description, r2.Description)
		}
		// after a fix every canonical account is present exactly as required
		for _, pl := range []string{model.PlatInstagram, model.PlatTikTok, model.PlatEmail} {
			found := false
			for _, m := range Find(r1.Description) {
				if (m.IsEmail && pl == model.PlatEmail && m.Handle == "biz@nikoscooks.gr") || (!m.IsEmail && SameTarget(m.URL, profile[pl])) {
					found = true
				}
			}
			if !found {
				t.Errorf("%s missing after Fix of %q: %q", pl, desc, r1.Description)
			}
		}
	}
}

func TestFixEmailReplacement(t *testing.T) {
	desc := "Για συνεργασίες: old@mail.gr\nhttps://www.instagram.com/nikoscooks\nhttps://www.tiktok.com/@nikoscooks"
	r := Fix(desc, profile, nil, "el")
	if !strings.Contains(r.Description, "Για συνεργασίες: biz@nikoscooks.gr") || len(r.Replaced) != 1 {
		t.Fatalf("email not replaced: %+v", r)
	}
}
