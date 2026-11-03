package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseSRT(t *testing.T) {
	srt := "\uFEFF1\r\n00:00:01,000 --> 00:00:03,500\r\nΓεια σας\r\nφίλοι\r\n\r\n2\r\n00:01:02,250 --> 00:01:04,000\r\nδεύτερη\r\n\r\n3\r\n00:01:04,000 --> 00:01:05,000\r\nδεύτερη\r\n\r\nbad block\r\n\r\n4\r\n01:00:00,000 --> 01:00:01,000\r\n\r\n"
	got := ParseSRT(srt)
	if len(got) != 2 {
		t.Fatalf("lines %+v", got)
	}
	if got[0].Start != 1 || got[0].End != 3.5 || got[0].Text != "Γεια σας φίλοι" {
		t.Fatalf("first %+v", got[0])
	}
	// Repeats of rolling captions become one line.
	if got[1].Start != 62.25 || got[1].End != 65 {
		t.Fatalf("second %+v", got[1])
	}
	if s := CaptionsBetween(got, 60, 70, 0); s != "[1:02] δεύτερη" {
		t.Fatalf("between %q", s)
	}
	if ClockTime(3725) != "1:02:05" || ClockTime(65) != "1:05" || ClockTime(-1) != "0:00" {
		t.Fatal("clock time")
	}
}

func TestPickCaptionTrack(t *testing.T) {
	tracks := []captionTrack{{ID: "auto", Language: "el", Kind: "ASR"}, {ID: "en", Language: "en", Kind: "standard"}, {ID: "el", Language: "el-GR", Kind: "standard"}, {ID: "forced", Language: "el", Kind: "forced"}}
	if got, ok := pickCaptionTrack(tracks, "el"); !ok || got.ID != "el" {
		t.Fatalf("got %+v", got)
	}
	if got, ok := pickCaptionTrack(tracks[:1], "el"); !ok || got.ID != "auto" {
		t.Fatalf("got %+v", got)
	}
	if _, ok := pickCaptionTrack(tracks[3:], "el"); ok {
		t.Fatal("a forced track must not be used")
	}
}

func TestAudienceAndOwnerCaptions(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+" "+r.URL.Query().Get("dimensions"))
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.URL.Query().Get("dimensions") == "ageGroup,gender":
			_, _ = w.Write([]byte(`{"columnHeaders":[{"name":"ageGroup"},{"name":"gender"},{"name":"viewerPercentage"}],"rows":[["age18-24","male",61.5],["age25-34","female",38.5]]}`))
		case r.URL.Query().Get("dimensions") == "country":
			_, _ = w.Write([]byte(`{"columnHeaders":[{"name":"country"},{"name":"views"}],"rows":[["GR",900],["CY",100]]}`))
		case r.URL.Path == "/captions":
			_, _ = w.Write([]byte(`{"items":[{"id":"t1","snippet":{"language":"el","trackKind":"ASR"}}]}`))
		case strings.HasPrefix(r.URL.Path, "/captions/t1"):
			if r.URL.Query().Get("tfmt") != "srt" {
				t.Errorf("format %q", r.URL.Query().Get("tfmt"))
			}
			_, _ = w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\nΓεια\n"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	oldA, oldB := analyticsBase, apiBase
	analyticsBase, apiBase = srv.URL, srv.URL
	defer func() { analyticsBase, apiBase = oldA, oldB }()

	ctx := context.Background()
	tok := &Token{AccessToken: "tok"}
	end := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	ages, err := AudienceAgeGender(ctx, tok, end.AddDate(0, 0, -90), end)
	if err != nil || len(ages) != 2 || ages[0].Age != "age18-24" || ages[0].Gender != "male" || ages[0].Percent != 61.5 {
		t.Fatalf("ages %+v %v", ages, err)
	}
	cs, err := AudienceCountries(ctx, tok, end.AddDate(0, 0, -90), end, 0)
	if err != nil || len(cs) != 2 || cs[0].Country != "GR" || cs[0].Views != 900 {
		t.Fatalf("countries %+v %v", cs, err)
	}
	lines, err := OwnerCaptions(ctx, tok, "vid", "el")
	if err != nil || len(lines) != 1 || lines[0].Text != "Γεια" {
		t.Fatalf("captions %+v %v", lines, err)
	}
}
