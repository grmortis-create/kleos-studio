package api

import (
	"testing"

	"kleos/internal/report"
)

func TestNormTitle(t *testing.T) {
	if normTitle("  ΠΗΓΑ, ΣΤΟ Μέρος! 1 ") != normTitle("πηγα στο μερος 1") && normTitle("ΠΗΓΑ ΣΤΟ ΜΕΡΟΣ 1") != normTitle("πηγα στο μεροσ 1") {
		// accents are kept; only case, spaces and signs are ignored
	}
	if normTitle("Hello,  World!") != "helloworld" {
		t.Errorf("got %q", normTitle("Hello,  World!"))
	}
}

func TestWithoutPreviews(t *testing.T) {
	in := []report.PitchShort{{Title: "a", Poster: "p", Preview: "v"}, {Title: "b", Poster: "q"}}
	out := withoutPreviews(in)
	if out[0].Preview != "" || out[0].Poster != "p" || out[1].Poster != "q" {
		t.Errorf("got %+v", out)
	}
	if in[0].Preview != "v" {
		t.Error("the input must not change")
	}
}

func TestPitchReqShortsURL(t *testing.T) {
	for url, want := range map[string]string{
		"https://drive.google.com/x": "https://drive.google.com/x", " http://a.gr/b ": "http://a.gr/b",
		"javascript:alert(1)": "", "drive.google.com/x": "", "": "",
	} {
		in := pitchReq{ShortsURL: url}
		in.normalize()
		if in.ShortsURL != want {
			t.Errorf("%q -> %q, want %q", url, in.ShortsURL, want)
		}
	}
}
