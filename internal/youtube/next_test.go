package youtube

import "testing"

func TestParseNextDescription(t *testing.T) {
	// "🔥" is two UTF-16 units, so the position of the link counts it as two.
	content := "🔥 Skroutz: https://skroutz.gr/... κανάλι   / unboxholics  τέλος"
	start := float64(2 + len(" Skroutz: "))
	resp := map[string]any{"contents": map[string]any{"videoSecondaryInfoRenderer": map[string]any{
		"attributedDescription": map[string]any{
			"content": content,
			"commandRuns": []any{
				map[string]any{"startIndex": start, "length": float64(len("https://skroutz.gr/...")),
					"onTap": map[string]any{"innertubeCommand": map[string]any{"urlEndpoint": map[string]any{
						"url": "https://www.youtube.com/redirect?event=video_description&q=https%3A%2F%2Fwww.skroutz.gr%2Fc%2F40%3Fa%3D1&v=abc"}}}},
				// A link inside YouTube stays as it is.
				map[string]any{"startIndex": start + 30, "length": float64(5),
					"onTap": map[string]any{"innertubeCommand": map[string]any{"browseEndpoint": map[string]any{"browseId": "UC1"}}}},
			},
		},
	}}}
	want := "🔥 Skroutz: https://www.skroutz.gr/c/40?a=1 κανάλι   / unboxholics  τέλος"
	if got := parseNextDescription(resp); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}

	// The first link has no startIndex: JSON leaves out a zero.
	resp = map[string]any{"a": map[string]any{"videoSecondaryInfoRenderer": map[string]any{"attributedDescription": map[string]any{
		"content":     "link x",
		"commandRuns": []any{map[string]any{"length": float64(4), "onTap": map[string]any{"innertubeCommand": map[string]any{"urlEndpoint": map[string]any{"url": "https://shop.example.com/a"}}}}},
	}}}}
	if got := parseNextDescription(resp); got != "https://shop.example.com/a x" {
		t.Errorf("zero start: %q", got)
	}

	// A wrong position must not break the text.
	resp = map[string]any{"a": map[string]any{"videoSecondaryInfoRenderer": map[string]any{"attributedDescription": map[string]any{
		"content":     "abc",
		"commandRuns": []any{map[string]any{"startIndex": float64(50), "length": float64(4), "onTap": map[string]any{"innertubeCommand": map[string]any{"urlEndpoint": map[string]any{"url": "https://e.com"}}}}},
	}}}}
	if got := parseNextDescription(resp); got != "abc" {
		t.Errorf("wrong position: %q", got)
	}

	// The older form, and no description at all.
	resp = map[string]any{"videoSecondaryInfoRenderer": map[string]any{"description": map[string]any{"runs": []any{map[string]any{"text": "παλιά "}, map[string]any{"text": "μορφή"}}}}}
	if got := parseNextDescription(resp); got != "παλιά μορφή" {
		t.Errorf("runs: %q", got)
	}
	if got := parseNextDescription(map[string]any{}); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestExternalLink(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.youtube.com/redirect?q=https%3A%2F%2Fa.gr%2Fb": "https://a.gr/b",
		"/redirect?q=https%3A%2F%2Fa.gr":                            "https://a.gr",
		"https://shop.example.com/x":                                "https://shop.example.com/x",
		"https://www.youtube.com/watch?v=abc":                       "",
		"https://youtu.be/abc":                                      "",
		"/watch?v=abc":                                              "",
		"":                                                          "",
	} {
		if got := externalLink(raw); got != want {
			t.Errorf("externalLink(%q) = %q, want %q", raw, got, want)
		}
	}
}
