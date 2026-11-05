package insights

import (
	"testing"

	"kleos/internal/model"
)

// The two real links of a channel: a TikTok link copied inside Instagram, and an
// Instagram profile card. Both must be found, each with the right address.
func TestChannelLinkProblems(t *testing.T) {
	links := []model.SocialLink{
		{Platform: "instagram", Label: "TIKTOK", Source: "about",
			URL: "https://l.instagram.com/?u=https%3A%2F%2Fwww.tiktok.com%2F%40cholidouu%3F_t%3D8oxb8rOXpjM%26_r%3D1%26fbclid%3DPAZXh0bgNhZW0&e=AT2A8WnU"},
		{Platform: "instagram", Label: "INSTAGRAM", Source: "about", URL: "https://www.instagram.com/cholidou_maria/profilecard/?igsh=MWN2bGduYXYzdWprcw%3D%3D"},
		{Platform: "instagram", Label: "Instagram", Source: "about", URL: "https://www.instagram.com/good_one"},
		{Platform: "youtube", Label: "Shop", Source: "about", URL: "https://shop.example.com/?utm_source=yt"},
		{Platform: "tiktok", Label: "TikTok", Source: "description", URL: "https://l.instagram.com/?u=x"},
	}
	got := ChannelLinkProblems(links)
	if len(got) != 3 {
		t.Fatalf("problems %+v", got)
	}
	w := got[0]
	if w.Kind != LinkWrapper || w.ShowsIcon != model.PlatInstagram || w.Target != model.PlatTikTok || w.Correct != "https://www.tiktok.com/@cholidouu" {
		t.Errorf("wrapper %+v", w)
	}
	p := got[1]
	if p.Kind != LinkProfileCard || p.Correct != "https://www.instagram.com/cholidou_maria" {
		t.Errorf("profile card %+v", p)
	}
	if got[2].Kind != LinkTracking || got[2].Correct != "https://shop.example.com" {
		t.Errorf("tracking %+v", got[2])
	}
}

func TestHostPlatform(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.tiktok.com/@a": model.PlatTikTok, "https://vm.tiktok.com/x": model.PlatTikTok, "https://l.instagram.com/?u=x": model.PlatInstagram,
		"https://x.com/a": model.PlatX, "https://netflix.com": "", "https://mytiktok.com": "",
	} {
		if got := HostPlatform(raw); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}
