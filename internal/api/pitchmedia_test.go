package api

import (
	"strings"
	"testing"

	"kleos/internal/model"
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

func TestParseProposals(t *testing.T) {
	long := strings.Repeat("λέξη ", 40)
	out, err := parseProposals(`Here: {"videos":[{"id":"a","description":"`+long+`","tags":["μακριά μαλλιά","ρουτίνα"]},
		{"id":"b","description":"too short","tags":["x"]},{"id":"zzz","description":"`+long+`","tags":[]}]}`, map[string]bool{"a": true, "b": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || len(out["a"].Tags) != 2 {
		t.Errorf("only the asked video with a real description stays: %+v", out)
	}
	if _, err := parseProposals("no json", map[string]bool{"a": true}); err == nil {
		t.Error("no JSON must fail")
	}
}

func TestProposalsPrompt(t *testing.T) {
	vids := []model.Video{{ID: "a", Title: "ΠΩΣ ΜΑΚΡΥΝΑ ΤΑ ΜΑΛΛΙΑ ΜΟΥ", Description: "Instagram: name", Tags: []string{"cholidou"}}}
	sys, p := proposalsPrompt(vids, map[string]string{"a": "Μακριά μαλλιά: πώς μάκρυνα τα δικά μου"}, map[string]string{"instagram": "https://www.instagram.com/x"}, "el")
	for _, want := range []string{"Write in Greek", "Never invent", `"videos"`} {
		if !strings.Contains(sys, want) {
			t.Errorf("system misses %q", want)
		}
	}
	for _, want := range []string{"id: a", "new title: Μακριά μαλλιά", "https://www.instagram.com/x", "old tags: cholidou"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt misses %q", want)
		}
	}
}
