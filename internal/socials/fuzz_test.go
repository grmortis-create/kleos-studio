package socials

import (
	"testing"
	"time"
	"unicode/utf8"

	"kleos/internal/model"
)

// FuzzFix checks that Fix never panics, is idempotent and that Find spans
// are valid for arbitrary text. Seeds run with plain `go test`.
func FuzzFix(f *testing.F) {
	for _, s := range []string{
		"",
		"📸 Instagram: https://instagram.com/old\nhttps://dead.gr/x",
		"Δες εδώhttps://www.tiktok.com/@old.Ευχαριστώ (https://x.com/a)",
		"mailto:a@b.gr και a@b.gr, www.youtube.com/@x?si=1 http://",
		"https://", "@@@", "....com", "a.b.c.d.e.f.g.com/((((", "\x00\xff\xfe",
	} {
		f.Add(s)
	}
	prof := model.SocialProfile{
		model.PlatInstagram: "https://www.instagram.com/nikoscooks",
		model.PlatTikTok:    "@nikoscooks",
		model.PlatX:         "x.com/nikos",
		model.PlatEmail:     "biz@nikoscooks.gr",
	}
	health := map[string]model.LinkHealth{"https://dead.gr/x": {Status: 404, CheckedAt: time.Now()}}
	f.Fuzz(func(t *testing.T, s string) {
		for _, m := range Find(s) {
			if m.Start < 0 || m.End > len(s) || m.Start >= m.End || s[m.Start:m.End] != m.Raw {
				t.Fatalf("bad span %+v in %q", m, s)
			}
		}
		r1 := Fix(s, prof, health, "el")
		if !utf8.ValidString(s) {
			return
		}
		r2 := Fix(r1.Description, prof, health, "el")
		if r2.Description != r1.Description {
			t.Fatalf("not idempotent:\nin  %q\n1   %q\n2   %q", s, r1.Description, r2.Description)
		}
	})
}
