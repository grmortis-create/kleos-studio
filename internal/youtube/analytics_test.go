package youtube

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseDailyTable(t *testing.T) {
	raw := `{"kind":"youtubeAnalytics#resultTable",
	 "columnHeaders":[{"name":"day"},{"name":"video"},{"name":"views"},{"name":"engagedViews"},{"name":"estimatedMinutesWatched"},
	  {"name":"averageViewDuration"},{"name":"averageViewPercentage"},{"name":"likes"},{"name":"comments"},{"name":"shares"},
	  {"name":"subscribersGained"},{"name":"subscribersLost"}],
	 "rows":[["2026-10-01","abc12345678",1234,1100,456.5,210,38.2,40,3,5,7,1]]}`
	var tab analyticsTable
	if err := json.Unmarshal([]byte(raw), &tab); err != nil {
		t.Fatal(err)
	}
	rows, err := parseDailyTable(tab)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %v %v", rows, err)
	}
	r := rows[0]
	if r.Day != "2026-10-01" || r.VideoID != "abc12345678" || *r.Views != 1234 || *r.MinutesWatched != 456.5 || *r.AvgViewPercentage != 38.2 || *r.SubscribersGained != 7 {
		t.Fatalf("row %+v", r)
	}
	if r.Impressions != nil || r.CTR != nil {
		t.Fatal("reach fields come only from the Reporting API")
	}
}

func TestParseReachCSV(t *testing.T) {
	csv := "\uFEFFdate,channel_id,video_id,video_thumbnail_impressions,video_thumbnail_impressions_ctr\n" +
		"20261025,UCx,abc12345678,15230,0.047\n20261026,UCx,abc12345678,9000,0.051\n"
	rows, err := ParseReachCSV(strings.NewReader(csv))
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows %v %v", rows, err)
	}
	if rows[0].Day != "2026-10-25" || *rows[0].Impressions != 15230 || *rows[0].CTR != 0.047 {
		t.Fatalf("row %+v", rows[0])
	}
	// A file with percentages is scaled to 0-1.
	pct := "date,channel_id,video_id,video_thumbnail_impressions,video_thumbnail_impressions_ctr\n20261025,UCx,v1,100,4.7\n"
	rows, err = ParseReachCSV(strings.NewReader(pct))
	if err != nil || *rows[0].CTR < 0.0469 || *rows[0].CTR > 0.0471 {
		t.Fatalf("percent file: %v %v", rows, err)
	}
	if _, err := ParseReachCSV(strings.NewReader("a,b\n1,2\n")); err == nil {
		t.Fatal("a file without the reach columns must fail")
	}
}

func TestHasAnalyticsScope(t *testing.T) {
	if HasAnalyticsScope(ScopeYouTubeForceSSL) || !HasAnalyticsScope(ScopeYouTubeForceSSL+" "+ScopeAnalytics) {
		t.Fatal("scope check")
	}
}
