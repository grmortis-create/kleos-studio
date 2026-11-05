package youtube

import (
	"testing"
	"time"
)

func TestParseCaptions(t *testing.T) {
	classic := []byte(`<?xml version="1.0" encoding="utf-8" ?><transcript><text start="0.48" dur="2.1">Λοιπόν, σήμερα το πρωί</text><text start="2.58" dur="3">&amp;gt;&amp;gt; πήγα στο &amp;quot;Μαγαζί&amp;quot;</text><text start="5" dur="1">   </text></transcript>`)
	got := parseCaptions(classic)
	if len(got) != 2 || got[0].Text != "Λοιπόν, σήμερα το πρωί" || got[1].Start != 2580*time.Millisecond || got[1].Text != `>> πήγα στο "Μαγαζί"` {
		t.Fatalf("classic %+v", got)
	}
	srv3 := []byte(`<timedtext format="3"><body><p t="1230" d="2000"><s>Πήγα</s><s t="400"> σε όλα</s></p><p t="64000" d="10">τέλος</p></body></timedtext>`)
	got = parseCaptions(srv3)
	if len(got) != 2 || got[0].Text != "Πήγα σε όλα" || got[0].Start != 1230*time.Millisecond || got[1].Start != 64*time.Second {
		t.Fatalf("srv3 %+v", got)
	}
	if len(parseCaptions([]byte("not xml"))) != 0 {
		t.Error("not xml")
	}
}

func TestPickTrack(t *testing.T) {
	tracks := []any{
		map[string]any{"languageCode": "en", "baseUrl": "en"},
		map[string]any{"languageCode": "el", "kind": "asr", "baseUrl": "el-auto"},
		map[string]any{"languageCode": "el", "baseUrl": "el-own"},
	}
	if pickTrack(tracks, "el")["baseUrl"] != "el-own" {
		t.Error("the creator's own captions come first")
	}
	if pickTrack(tracks[:2], "el")["baseUrl"] != "el-auto" {
		t.Error("then the automatic captions")
	}
	if pickTrack(tracks[:1], "el")["baseUrl"] != "en" {
		t.Error("else the first track")
	}
	if pickTrack(nil, "el") != nil {
		t.Error("no tracks")
	}
}
