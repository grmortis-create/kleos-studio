package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kleos/internal/api"
	"kleos/internal/app"
	"kleos/internal/cloud"
	"kleos/internal/model"
	"kleos/internal/youtube"
)

// fakeCloud is the online service in memory.
type fakeCloud struct {
	mu    sync.Mutex
	pages map[string]map[string]string
	token string
}

func newFakeCloud(t *testing.T) (*httptest.Server, *fakeCloud) {
	t.Helper()
	f := &fakeCloud{pages: map[string]map[string]string{}, token: "the-upload-token"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		id := strings.TrimPrefix(r.URL.Path, "/api/pages/")
		switch r.Method {
		case http.MethodPut:
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			f.pages[id] = b
		case http.MethodDelete:
			delete(f.pages, id)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return srv, f
}

// newFakeAnalytics answers the YouTube reports of the creator page.
func newFakeAnalytics(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("dimensions") {
		case "day":
			_, _ = w.Write([]byte(`{"columnHeaders":[{"name":"day"},{"name":"views"}],"rows":[["2026-10-31",777777]]}`))
		case "insightTrafficSourceType":
			_, _ = w.Write([]byte(`{"columnHeaders":[{"name":"s"},{"name":"views"}],"rows":[["YT_SEARCH",9]]}`))
		case "creatorContentType":
			_, _ = w.Write([]byte(`{"columnHeaders":[{"name":"s"},{"name":"views"}],"rows":[["videoOnDemand",9],["shorts",1]]}`))
		case "":
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write([]byte(`{"columnHeaders":[],"rows":[]}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Each connected channel gets its own link, the page goes online encrypted,
// and it goes away when the link is cancelled or the channel disconnected.
func TestPrivateLinks(t *testing.T) {
	ts, svc := newServer(t)
	c := ts.Client()
	ctx := t.Context()
	cloudSrv, fake := newFakeCloud(t)
	t.Cleanup(youtube.OverrideEndpoints(newFakeAnalytics(t)))

	const last = "2026-10-31"
	end, _ := time.Parse("2006-01-02", last)
	ids := map[string]int64{}
	for _, name := range []string{"Maria", "Nikos"} {
		ch := "UC" + strings.Repeat(name[:1], 22)
		cr := &model.Creator{ChannelID: ch, Title: name, Tracked: true, Language: "el"}
		if err := svc.Store.SaveCreator(ctx, cr); err != nil {
			t.Fatal(err)
		}
		ids[name] = cr.ID
		vid := name + "Video0001"
		if err := svc.Store.SaveVideo(ctx, &model.Video{ID: vid, CreatorID: cr.ID, ChannelID: ch, Title: "Video of " + name, PublishedAt: end.AddDate(0, -3, 0)}); err != nil {
			t.Fatal(err)
		}
		var rows []model.VideoDay
		for d := 0; d < 10; d++ {
			v, im, ctr := int64(50), int64(500), 0.05
			rows = append(rows, model.VideoDay{VideoID: vid, Day: end.AddDate(0, 0, -d).Format("2006-01-02"), Views: &v, Impressions: &im, CTR: &ctr})
		}
		if err := svc.Store.UpsertVideoDays(ctx, rows); err != nil {
			t.Fatal(err)
		}
		acc := &model.YouTubeAccount{ChannelID: ch, ChannelName: name + " TV", Analytics: true, SyncedThrough: last,
			Scopes: "https://www.googleapis.com/auth/yt-analytics.readonly"}
		if err := svc.Store.SaveYouTubeAccount(ctx, acc, `{"accessToken":"x"}`); err != nil {
			t.Fatal(err)
		}
	}
	linkURL := func(name string) string {
		return ts.URL + "/api/creators/" + strconv.FormatInt(ids[name], 10) + "/link"
	}

	// Not set up: a clear reason.
	code, body := call(t, c, "POST", linkURL("Maria"), map[string]any{})
	if code != 400 || !strings.Contains(string(body), "not set up") {
		t.Fatalf("no setup = %d %s", code, body)
	}

	// The setup code: a second PC needs only this one code.
	if code, _ := call(t, c, "GET", ts.URL+"/api/cloud/setup-code", nil); code != 400 {
		t.Fatalf("code without setup = %d", code)
	}
	if code, body := call(t, c, "PUT", ts.URL+"/api/settings", map[string]any{"cloudUrl": cloudSrv.URL, "cloudToken": fake.token}); code != 200 || strings.Contains(string(body), fake.token) {
		t.Fatalf("settings = %d, the answer must not hold the token", code)
	}
	code, body = call(t, c, "GET", ts.URL+"/api/cloud/setup-code", nil)
	var sc struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &sc)
	if code != 200 || !strings.HasPrefix(sc.Code, "vf1.") {
		t.Fatalf("setup code = %d %s", code, body)
	}
	other, otherSvc := newServer(t)
	if code, body := call(t, other.Client(), "POST", other.URL+"/api/cloud/setup", map[string]any{"code": "wrong"}); code != 400 || !strings.Contains(string(body), "not correct") {
		t.Fatalf("bad code = %d %s", code, body)
	}
	if code, body := call(t, other.Client(), "POST", other.URL+"/api/cloud/setup", map[string]any{"code": " " + sc.Code + "\n"}); code != 200 || strings.Contains(string(body), fake.token) {
		t.Fatalf("setup = %d %s", code, body)
	}
	if set := otherSvc.Settings.Get(); set.CloudURL != cloudSrv.URL || set.CloudToken != fake.token {
		t.Fatalf("the second PC has %q", set.CloudURL)
	}

	// Each channel has its own link.
	code, body = call(t, c, "POST", linkURL("Maria"), map[string]any{})
	var maria struct {
		URL   string `json:"url"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &maria)
	if code != 200 || maria.URL == "" || maria.Error != "" {
		t.Fatalf("maria = %d %s", code, body)
	}
	_, body = call(t, c, "POST", linkURL("Nikos"), map[string]any{})
	var nikos struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(body, &nikos)
	if nikos.URL == "" || nikos.URL == maria.URL {
		t.Fatalf("each channel needs its own link: %q %q", maria.URL, nikos.URL)
	}
	_, body = call(t, c, "GET", ts.URL+"/api/links", nil)
	if s := string(body); !strings.Contains(s, maria.URL) || !strings.Contains(s, nikos.URL) || !strings.Contains(s, "Maria TV") {
		t.Fatalf("links %s", s)
	}

	// The service holds only encrypted pages, and the key opens the right one.
	base, key, _ := strings.Cut(maria.URL, "#")
	pageID := base[strings.LastIndex(base, "/")+1:]
	fake.mu.Lock()
	stored := fake.pages[pageID]
	fake.mu.Unlock()
	if stored == nil || strings.Contains(stored["ct"], "Maria") {
		t.Fatalf("stored %v", stored)
	}
	page, err := cloud.OpenPage(key, stored["iv"], stored["ct"])
	if err != nil || !strings.Contains(string(page), "Maria") || strings.Contains(string(page), "Nikos") {
		t.Fatalf("page: %v", err)
	}
	// The totals of the whole channel and the audience reach the page.
	for _, want := range []string{"777.777", "Αναζήτηση στο YouTube", "Μεγάλα βίντεο"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("no %q on the page", want)
		}
	}

	// The key is encrypted at rest.
	if code, again := call(t, c, "POST", linkURL("Maria"), map[string]any{}); code != 200 || !strings.Contains(string(again), maria.URL) {
		t.Fatalf("an update keeps the link: %d %s", code, again)
	}

	// Cancel: the online copy goes, and the next link is a new one.
	if code, _ := call(t, c, "DELETE", linkURL("Maria"), nil); code != 200 {
		t.Fatalf("delete = %d", code)
	}
	fake.mu.Lock()
	_, still := fake.pages[pageID]
	fake.mu.Unlock()
	if still {
		t.Fatal("the online copy must go when the link is cancelled")
	}

	// Disconnect: the online copy goes, and the link stays for a new connection.
	base2, _, _ := strings.Cut(nikos.URL, "#")
	page2 := base2[strings.LastIndex(base2, "/")+1:]
	accs, _ := svc.Store.ListYouTubeAccounts(ctx)
	for _, a := range accs {
		if a.ChannelName == "Nikos TV" {
			if code, body := call(t, c, "DELETE", ts.URL+"/api/youtube/accounts/"+strconv.FormatInt(a.ID, 10), nil); code != 200 {
				t.Fatalf("disconnect = %d %s", code, body)
			}
		}
	}
	fake.mu.Lock()
	_, still = fake.pages[page2]
	fake.mu.Unlock()
	if still {
		t.Fatal("the online copy must go when the channel is disconnected")
	}
}

// A check (also a scheduled one) and a sync make the online page old, and the
// scheduled round uploads it. A page that is up to date is not uploaded again.
func TestLinkRoundUploadsAfterACheck(t *testing.T) {
	t.Cleanup(youtube.OverrideEndpoints(newFakeAnalytics(t)))
	dir := t.TempDir()
	svc, err := app.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Store.Close() })
	srv := api.New(api.Deps{Store: svc.Store, Settings: svc.Settings, Jobs: svc.Jobs, Hub: svc.Hub, Audit: svc.Audit,
		Discovery: svc.Disc, AI: svc.AI, Creative: svc.Creative, Links: svc.Links, HTTP: svc.HTTP, DataDir: dir,
		MediaDir: svc.MediaDir, Version: "test", BaseURL: "http://127.0.0.1:7654", StartedAt: time.Now()})
	ctx := t.Context()

	puts := 0
	var mu sync.Mutex
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			mu.Lock()
			puts++
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer service.Close()
	if _, err := svc.Settings.Update(json.RawMessage(`{"cloudUrl":"` + service.URL + `","cloudToken":"t"}`)); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return puts
	}

	const ch = "UCaaaaaaaaaaaaaaaaaaaaaa"
	last := "2026-10-31"
	cr := &model.Creator{ChannelID: ch, Title: "Maria", Tracked: true, Language: "el"}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.SaveVideo(ctx, &model.Video{ID: "Video000001", CreatorID: cr.ID, ChannelID: ch, Title: "One"}); err != nil {
		t.Fatal(err)
	}
	v := int64(5)
	if err := svc.Store.UpsertVideoDays(ctx, []model.VideoDay{{VideoID: "Video000001", Day: last, Views: &v}}); err != nil {
		t.Fatal(err)
	}
	synced := time.Now().UTC().Add(-time.Hour)
	acc := &model.YouTubeAccount{ChannelID: ch, ChannelName: "Maria TV", Analytics: true, SyncedThrough: last, SyncedAt: &synced,
		Scopes: "https://www.googleapis.com/auth/yt-analytics.readonly"}
	if err := svc.Store.SaveYouTubeAccount(ctx, acc, `{"accessToken":"x","expiry":"2099-01-01T00:00:00Z"}`); err != nil {
		t.Fatal(err)
	}
	published := time.Now().UTC().Add(-time.Minute)
	if err := svc.Store.SaveCreatorLink(ctx, &model.CreatorLink{CreatorID: cr.ID, ID: "AAAAAAAAAAAAAAAAAAAAAA", Key: strings.Repeat("A", 43), PublishedAt: &published}); err != nil {
		t.Fatal(err)
	}

	srv.PublishCreatorLinks(ctx)
	if n := count(); n != 0 {
		t.Fatalf("a fresh page must not be uploaded again: %d", n)
	}

	// A check finished after the last upload.
	now := time.Now().UTC()
	cr.LastAuditAt = &now
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	srv.PublishCreatorLinks(ctx)
	if n := count(); n != 1 {
		t.Fatalf("after a check: %d uploads", n)
	}
	srv.PublishCreatorLinks(ctx)
	if n := count(); n != 1 {
		t.Fatalf("the page is fresh again: %d uploads", n)
	}
}

// Sponsors: each channel on its own, and no pitch without the creator's OK.
func TestSponsorsNeedConsent(t *testing.T) {
	t.Cleanup(youtube.OverrideEndpoints(newFakeAnalytics(t)))
	ts, svc := newServer(t)
	c := ts.Client()
	ctx := t.Context()
	const ch = "UCaaaaaaaaaaaaaaaaaaaaaa"
	last := "2026-10-31"
	cr := &model.Creator{ChannelID: ch, Title: "Maria", Tracked: true, Language: "el", Subscribers: 1000}
	if err := svc.Store.SaveCreator(ctx, cr); err != nil {
		t.Fatal(err)
	}
	end, _ := time.Parse("2006-01-02", last)
	if err := svc.Store.SaveVideo(ctx, &model.Video{ID: "Video000001", CreatorID: cr.ID, ChannelID: ch, Title: "One", Views: 500, PublishedAt: end.AddDate(0, 0, -20), Privacy: "public"}); err != nil {
		t.Fatal(err)
	}
	v := int64(5)
	if err := svc.Store.UpsertVideoDays(ctx, []model.VideoDay{{VideoID: "Video000001", Day: last, Views: &v}}); err != nil {
		t.Fatal(err)
	}
	acc := &model.YouTubeAccount{ChannelID: ch, ChannelName: "Maria TV", Analytics: true, SyncedThrough: last, Scopes: "https://www.googleapis.com/auth/yt-analytics.readonly"}
	if err := svc.Store.SaveYouTubeAccount(ctx, acc, `{"accessToken":"x"}`); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(cr.ID, 10)

	code, body := call(t, c, "GET", ts.URL+"/api/sponsors", nil)
	var rows []struct {
		CreatorID int64 `json:"creatorId"`
		SponsorOK bool  `json:"sponsorOk"`
		Facts     struct {
			AvgViews     int64 `json:"avgViews"`
			Subscribers  int64 `json:"subscribers"`
			LatestVideos []struct {
				Views int64 `json:"views"`
			} `json:"latestVideos"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(body, &rows); err != nil || code != 200 || len(rows) != 1 {
		t.Fatalf("sponsors = %d %s", code, body)
	}
	if rows[0].SponsorOK || rows[0].Facts.AvgViews != 500 || rows[0].Facts.Subscribers != 1000 || len(rows[0].Facts.LatestVideos) != 1 {
		t.Fatalf("row %+v", rows[0])
	}

	// A pitch needs the brand, and the creator's OK.
	code, body = call(t, c, "POST", ts.URL+"/api/creators/"+id+"/sponsor-pitch", map[string]any{"brand": "X", "product": "Y"})
	if code != 400 || !strings.Contains(string(body), "has not agreed") {
		t.Fatalf("no consent = %d %s", code, body)
	}
	call(t, c, "PATCH", ts.URL+"/api/creators/"+id, map[string]any{"sponsorOk": true})
	code, body = call(t, c, "POST", ts.URL+"/api/creators/"+id+"/sponsor-pitch", map[string]any{"brand": "", "product": "Y"})
	if code != 400 || !strings.Contains(string(body), "name of the brand") {
		t.Fatalf("no brand = %d %s", code, body)
	}
	if got, _ := svc.Store.GetCreator(ctx, cr.ID); !got.SponsorOK {
		t.Fatal("the OK was not saved")
	}
	// The store keeps pitches, the newest first.
	for _, b := range []string{"A", "B"} {
		if err := svc.Store.SaveSponsorPitch(ctx, &model.SponsorPitch{CreatorID: cr.ID, Brand: b, Email: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	_, body = call(t, c, "GET", ts.URL+"/api/creators/"+id+"/sponsor-pitches", nil)
	var list []model.SponsorPitch
	_ = json.Unmarshal(body, &list)
	if len(list) != 2 || list[0].Brand != "B" {
		t.Fatalf("pitches %s", body)
	}
	if code, _ := call(t, c, "DELETE", ts.URL+"/api/sponsor-pitches/"+strconv.FormatInt(list[0].ID, 10), nil); code != 200 {
		t.Fatalf("delete = %d", code)
	}
}
