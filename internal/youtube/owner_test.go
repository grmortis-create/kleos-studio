package youtube

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ownerFake answers the owner calls: channels (mine), playlistItems (two
// pages), videos.list with status, and videos.update part=status.
func ownerFake(t *testing.T) (*httptest.Server, *[]byte) {
	t.Helper()
	var lastPut []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-1" {
			http.Error(w, `{"error":{"code":401,"message":"no"}}`, 401)
			return
		}
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/channels"):
			_, _ = io.WriteString(w, `{"items":[{"contentDetails":{"relatedPlaylists":{"uploads":"UUowner"}}}]}`)
		case strings.HasSuffix(r.URL.Path, "/search"):
			// a new upload that the uploads playlist does not show yet
			if q.Get("forMine") != "true" {
				t.Errorf("search without forMine: %v", q)
			}
			_, _ = io.WriteString(w, `{"items":[{"id":{"videoId":"Brandnew001"}},{"id":{"videoId":"Unlisted001"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/playlistItems"):
			if q.Get("pageToken") == "" {
				_, _ = io.WriteString(w, `{"items":[{"contentDetails":{"videoId":"Unlisted001"}},{"contentDetails":{"videoId":"Private0001"}}],"nextPageToken":"p2"}`)
			} else {
				_, _ = io.WriteString(w, `{"items":[{"contentDetails":{"videoId":"Public00001"}}]}`)
			}
		case strings.HasSuffix(r.URL.Path, "/videos") && r.Method == http.MethodGet:
			if q.Get("part") == "status" {
				_, _ = io.WriteString(w, `{"items":[{"status":{"privacyStatus":"unlisted","embeddable":false,"license":"creativeCommon","publicStatsViewable":true,"selfDeclaredMadeForKids":false,"uploadStatus":"processed"}}]}`)
				return
			}
			_, _ = io.WriteString(w, `{"items":[
			 {"id":"Unlisted001","snippet":{"channelId":"UCowner","title":"Draft","publishedAt":"2026-10-29T10:00:00Z"},"contentDetails":{"duration":"PT8M"},"status":{"privacyStatus":"unlisted"}},
			 {"id":"Brandnew001","snippet":{"channelId":"UCowner","title":"Just uploaded","publishedAt":"2026-11-23T08:00:00Z"},"contentDetails":{"duration":"PT5M"},"status":{"privacyStatus":"unlisted"}},
			 {"id":"Private0001","snippet":{"channelId":"UCowner","title":"Later"},"contentDetails":{"duration":"PT40S"},"status":{"privacyStatus":"private","publishAt":"2026-11-02T18:00:00Z"}},
			 {"id":"Public00001","snippet":{"channelId":"UCowner","title":"Live one"},"contentDetails":{"duration":"PT9M"},"status":{"privacyStatus":"public"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/videos") && r.Method == http.MethodPut:
			if q.Get("part") != "status" {
				t.Errorf("videos.update part=%q", q.Get("part"))
			}
			lastPut, _ = io.ReadAll(r.Body)
			_, _ = w.Write(lastPut)
		default:
			http.NotFound(w, r)
		}
	}))
	old := apiBase
	apiBase = srv.URL + "/youtube/v3"
	t.Cleanup(func() { apiBase = old; srv.Close() })
	return srv, &lastPut
}

func ownerToken() *Token {
	return &Token{AccessToken: "at-1", Expiry: time.Now().Add(time.Hour)}
}

func TestOwnerVideos(t *testing.T) {
	ownerFake(t)
	vs, err := OwnerVideos(context.Background(), ownerToken(), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 4 {
		t.Fatalf("videos %d, want 4 (two playlist pages and one new upload from the search)", len(vs))
	}
	by := map[string]string{}
	for _, v := range vs {
		by[v.ID] = v.Privacy
	}
	if by["Unlisted001"] != VisibilityUnlisted || by["Private0001"] != VisibilityPrivate || by["Public00001"] != VisibilityPublic {
		t.Fatalf("privacy %v", by)
	}
	// the new upload that only the search knows comes first (the newest)
	if vs[0].ID != "Brandnew001" || by["Brandnew001"] != VisibilityUnlisted {
		t.Fatalf("the newest upload first: %s %v", vs[0].ID, by)
	}
	for _, v := range vs {
		if v.ID == "Private0001" && (v.PublishAt == nil || v.PublishAt.Format(time.RFC3339) != "2026-11-02T18:00:00Z") {
			t.Fatalf("scheduled time %v", v.PublishAt)
		}
	}
}

func TestSetVisibilityKeepsStatus(t *testing.T) {
	_, last := ownerFake(t)
	if err := SetVisibility(context.Background(), ownerToken(), "Unlisted001", VisibilityPublic, nil); err != nil {
		t.Fatal(err)
	}
	var body struct {
		ID     string         `json:"id"`
		Status map[string]any `json:"status"`
	}
	_ = json.Unmarshal(*last, &body)
	st := body.Status
	if body.ID != "Unlisted001" || st["privacyStatus"] != "public" || st["license"] != "creativeCommon" || st["embeddable"] != false || st["publicStatsViewable"] != true {
		t.Fatalf("status sent %v", st)
	}
	if _, ok := st["uploadStatus"]; ok {
		t.Fatal("read-only fields must not be sent")
	}
	// Scheduling keeps the video private until the time.
	at := time.Now().Add(48 * time.Hour)
	if err := SetVisibility(context.Background(), ownerToken(), "Unlisted001", VisibilityPublic, &at); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(*last, &body)
	if body.Status["privacyStatus"] != "private" || body.Status["publishAt"] == nil {
		t.Fatalf("scheduled status %v", body.Status)
	}
	past := time.Now().Add(-time.Hour)
	if err := SetVisibility(context.Background(), ownerToken(), "Unlisted001", VisibilityPublic, &past); err == nil {
		t.Fatal("a past publish time must fail")
	}
	if err := SetVisibility(context.Background(), ownerToken(), "Unlisted001", "secret", nil); err == nil {
		t.Fatal("unknown visibility must fail")
	}
}
