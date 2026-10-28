package social

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// mojibake writes text the way Meta's exports do: every UTF-8 byte as its
// own code point (JSON then holds Î£ ... for "Σ").
func mojibake(s string) string {
	var r []rune
	for _, b := range []byte(s) {
		r = append(r, rune(b))
	}
	return string(r)
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const (
	tsPhoto    = 1760000000 // single photo
	tsCarousel = 1760100000
	tsVideo    = 1760200000
	tsReel     = 1760300000
)

func instagramExport(t *testing.T) []byte {
	root := "instagram-maria.cooks-2026-10-20-xYz/"
	profile := js(map[string]any{"profile_user": []any{map[string]any{
		"title":          "",
		"media_map_data": map[string]any{"Profile Photo": map[string]any{"uri": "media/profile/1.jpg", "creation_timestamp": 1700000000}},
		"string_map_data": map[string]any{
			"Username":      map[string]any{"href": "", "value": "maria.cooks", "timestamp": 0},
			"Name":          map[string]any{"value": mojibake("Μαρία | Συνταγές")},
			"Bio":           map[string]any{"value": mojibake("Ελληνικές συνταγές κάθε Παρασκευή 👇")},
			"Website":       map[string]any{"value": "https://www.youtube.com/@maria.cooks"},
			"Email":         map[string]any{"value": "secret-mail@example.com"},
			"Phone Number":  map[string]any{"value": "+306900000000"},
			"Date of birth": map[string]any{"value": "1990-01-01"},
		},
	}}, "retrieved_at": map[string]any{"utc": "2026-10-20"}})
	posts := js([]any{
		map[string]any{"media": []any{map[string]any{"uri": "media/posts/202510/1.jpg", "creation_timestamp": tsPhoto, "title": mojibake("Γεμιστά #συνταγες")}}},
		map[string]any{"title": "Carousel caption", "creation_timestamp": tsCarousel, "media": []any{
			map[string]any{"uri": "media/posts/202510/2.jpg", "creation_timestamp": tsCarousel, "title": ""},
			map[string]any{"uri": "media/posts/202510/3.jpg", "creation_timestamp": tsCarousel, "title": ""}}},
		map[string]any{"media": []any{map[string]any{"uri": "media/posts/202510/4.mp4", "creation_timestamp": tsVideo, "title": "Video post",
			"media_metadata": map[string]any{"video_metadata": map[string]any{"exif_data": []any{}}}}}},
	})
	reels := js(map[string]any{"ig_reels_media": []any{map[string]any{"media": []any{map[string]any{"uri": "media/reels/1.mp4", "creation_timestamp": tsReel, "title": "Reel caption #food"}}}}})
	followers := js([]any{
		map[string]any{"title": "", "string_list_data": []any{map[string]any{"href": "https://www.instagram.com/fan1", "value": "fan1", "timestamp": 1}}},
		map[string]any{"title": "", "string_list_data": []any{map[string]any{"href": "https://www.instagram.com/fan2", "value": "fan2", "timestamp": 1}}},
		map[string]any{"title": "", "string_list_data": []any{map[string]any{"href": "https://www.instagram.com/fan3", "value": "fan3", "timestamp": 1}}},
	})
	following := js(map[string]any{"relationships_following": []any{map[string]any{"string_list_data": []any{map[string]any{"value": "x"}}}}})
	insightsPosts := js(map[string]any{"organic_insights_posts": []any{map[string]any{
		"media_map_data":  map[string]any{"Media Thumbnail": map[string]any{"uri": "media/posts/202510/1.jpg", "creation_timestamp": tsPhoto}},
		"string_map_data": map[string]any{"Creation Timestamp": map[string]any{"value": "", "timestamp": tsPhoto}, "Likes": map[string]any{"value": "1,234"}, "Comments": map[string]any{"value": "56"}, "Accounts reached": map[string]any{"value": "9.800"}, "Saves": map[string]any{"value": "--"}},
	}}})
	insightsReels := js(map[string]any{"organic_insights_reels": []any{map[string]any{
		"string_map_data": map[string]any{"Upload Timestamp": map[string]any{"timestamp": tsReel}, "Duration": map[string]any{"value": "0:42"}, "Instagram Likes": map[string]any{"value": "300"},
			"Instagram Comments": map[string]any{"value": "12"}, "Instagram Plays": map[string]any{"value": "20000"}, "Instagram Shares": map[string]any{"value": "40"}, "Accounts reached": map[string]any{"value": "15000"}},
	}}})
	message := js(map[string]any{"participants": []any{map[string]any{"name": "Friend"}}, "messages": []any{map[string]any{"content": "SECRET MESSAGE TEXT", "sender_name": "Friend"}}})
	return zipOf(t, map[string]string{
		root + "personal_information/personal_information/personal_information.json":           profile,
		root + "your_instagram_activity/media/posts_1.json":                                    posts,
		root + "your_instagram_activity/media/reels.json":                                      reels,
		root + "connections/followers_and_following/followers_1.json":                          followers,
		root + "connections/followers_and_following/following.json":                            following,
		root + "logged_information/past_instagram_insights/posts.json":                         insightsPosts,
		root + "logged_information/past_instagram_insights/reels.json":                         insightsReels,
		root + "your_instagram_activity/messages/inbox/friend_123/message_1.json":              message,
		root + "your_instagram_activity/comments/post_comments_1.json":                         js([]any{map[string]any{"string_map_data": map[string]any{"Comment": map[string]any{"value": "SECRET COMMENT"}}}}),
		root + "your_instagram_activity/media/posts/202510/1.jpg":                              "binary",
		root + "security_and_login_information/login_and_profile_creation/login_activity.json": js(map[string]any{"ip": "SECRET IP"}),
	})
}

func assertNoSecrets(t *testing.T, f *Fetched) {
	t.Helper()
	out := js(f)
	for _, s := range []string{"SECRET", "secret-mail", "+306900000000", "1990-01-01", "fan1", "bob"} {
		if strings.Contains(out, s) {
			t.Errorf("private data %q leaked into the import: %s", s, out)
		}
	}
}

func TestInstagramExportZip(t *testing.T) {
	f, err := ParseExport("export.zip", instagramExport(t), "")
	if err != nil {
		t.Fatal(err)
	}
	a := f.Account
	if a.Platform != Instagram || a.Handle != "maria.cooks" || a.DisplayName != "Μαρία | Συνταγές" || a.Bio != "Ελληνικές συνταγές κάθε Παρασκευή 👇" {
		t.Errorf("profile %+v (mojibake not repaired?)", a)
	}
	if a.Website != "https://www.youtube.com/@maria.cooks" || !a.HasPhoto || a.Followers != 3 || a.Following != 1 || a.Source != SourceImport {
		t.Errorf("profile details %+v", a)
	}
	if !a.FetchedAt.Equal(time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("export date %v", a.FetchedAt)
	}
	if len(f.Posts) != 4 {
		t.Fatalf("posts %d: %+v", len(f.Posts), f.Posts)
	}
	byTS := map[int64]Post{}
	for _, p := range f.Posts {
		byTS[p.PostedAt.Unix()] = p
		if p.Source != SourceImport || !strings.HasPrefix(p.ID, "t") {
			t.Errorf("post id/source %+v", p)
		}
	}
	if p := byTS[tsPhoto]; p.Kind != KindImage || p.Caption != "Γεμιστά #συνταγες" || !p.HasCounts || p.Likes != 1234 || p.Comments != 56 || p.Reach != 9800 || !p.HasInsights {
		t.Errorf("photo %+v", p)
	}
	if p := byTS[tsCarousel]; p.Kind != KindCarousel || p.Caption != "Carousel caption" {
		t.Errorf("carousel %+v", p)
	}
	if p := byTS[tsVideo]; p.Kind != KindReel || p.Caption != "Video post" {
		t.Errorf("video %+v", p)
	}
	if p := byTS[tsReel]; p.Kind != KindReel || p.DurationSec != 42 || p.Likes != 300 || p.Views != 20000 || p.Shares != 40 || p.Reach != 15000 {
		t.Errorf("reel %+v", p)
	}
	assertNoSecrets(t, f)
}

func TestInstagramExportSingleJSONAndOldLayout(t *testing.T) {
	// one posts file uploaded on its own (2023 "content/" layout)
	posts := js([]any{map[string]any{"media": []any{map[string]any{"uri": "media/posts/1.jpg", "creation_timestamp": tsPhoto, "title": "Hello"}}}})
	f, err := ParseExport("posts_1.json", []byte(posts), "")
	if err != nil {
		t.Fatal(err)
	}
	if f.Account.Platform != Instagram || len(f.Posts) != 1 || f.Posts[0].Caption != "Hello" || f.Account.Posts != 0 {
		t.Fatalf("single file %+v", f)
	}
	z := zipOf(t, map[string]string{
		"content/posts_1.json": posts,
		"personal_information/personal_information.json": js(map[string]any{"profile_user": []any{map[string]any{"string_map_data": map[string]any{
			"Όνομα χρήστη": map[string]any{"value": "nikos"}, "Βιογραφικό": map[string]any{"value": "Bio"}}}}}),
	})
	f, err = ParseExport("old.zip", z, Instagram)
	if err != nil {
		t.Fatal(err)
	}
	if f.Account.Handle != "nikos" || f.Account.Bio != "Bio" || len(f.Posts) != 1 {
		t.Errorf("old layout %+v", f.Account)
	}
}

func tiktokExport2025() string {
	return js(map[string]any{
		"Profile": map[string]any{"Profile Info": map[string]any{"App": 1, "ProfileMap": map[string]any{
			"userName": "maria.cooks", "displayName": "Maria", "bioDescription": "Συνταγές 👇", "likesReceived": "12345", "profilePhoto": "https://p16/x.jpg",
			"emailAddress": "secret-mail@example.com", "telephoneNumber": "+306900000000", "birthDate": "1990-01-01", "PlatformInfo": []any{},
		}}},
		"Post": map[string]any{
			"Posts": map[string]any{"VideoList": []any{
				map[string]any{"Date": "2025-10-27 17:46:03", "Link": "https://video-xx.tiktokv.eu/storage/v1/abc.mp4?x-tos-expires=1&x-tos-signature=s", "Likes": "152", "Title": "Μουσακάς #συνταγες #fyp", "CoverImage": "https://p16/c"},
				map[string]any{"Date": "2025-10-20 10:00:00", "Link": "https://www.tiktokv.com/share/video/7412345678901234567/", "Likes": "1.234", "Title": ""},
			}},
			"Recently Deleted Posts": map[string]any{"PostList": nil},
		},
		"Your Activity": map[string]any{
			"Watch History": map[string]any{"VideoList": []any{map[string]any{"Date": "2025-10-01 10:00:00", "Link": "https://www.tiktokv.com/share/video/999999999999/"}}},
			"Follower":      map[string]any{"FansList": []any{map[string]any{"UserName": "bob"}, map[string]any{"UserName": "bob2"}}},
			"Following":     map[string]any{"Following": []any{map[string]any{"UserName": "bob3"}}},
			"Searches":      map[string]any{"SearchList": []any{map[string]any{"SearchTerm": "SECRET SEARCH"}}},
		},
		"Direct Message": map[string]any{"Direct Messages": map[string]any{"ChatHistory": map[string]any{"Chat History with bob:": []any{map[string]any{"Content": "SECRET DM"}}}}},
		"Comment":        map[string]any{"Comments": map[string]any{"CommentsList": []any{map[string]any{"comment": "SECRET COMMENT"}}}},
	})
}

func TestTikTokExport(t *testing.T) {
	f, err := ParseExport("user_data_tiktok.json", []byte(tiktokExport2025()), "")
	if err != nil {
		t.Fatal(err)
	}
	a := f.Account
	if a.Platform != TikTok || a.Handle != "maria.cooks" || a.DisplayName != "Maria" || a.Bio != "Συνταγές 👇" || a.Likes != 12345 || !a.HasPhoto {
		t.Errorf("profile %+v", a)
	}
	if a.Followers != 2 || a.Following != 1 {
		t.Errorf("counts from the lists: followers %d following %d", a.Followers, a.Following)
	}
	if len(f.Posts) != 2 {
		t.Fatalf("own posts %d (watch history must not count): %+v", len(f.Posts), f.Posts)
	}
	p0, p1 := f.Posts[0], f.Posts[1]
	if p0.Caption != "Μουσακάς #συνταγες #fyp" || p0.Likes != 152 || p0.Permalink != "" || !strings.HasPrefix(p0.ID, "t") || p0.HasCounts {
		t.Errorf("post with a file link %+v", p0)
	}
	if p1.ID != "7412345678901234567" || p1.Permalink == "" || p1.Likes != 1234 || !p1.PostedAt.Equal(time.Date(2025, 10, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("post with a share link %+v", p1)
	}
	assertNoSecrets(t, f)

	// inside a ZIP, 2026 layout
	j2026 := js(map[string]any{
		"Profile And Settings": map[string]any{
			"Profile Info": map[string]any{"ProfileMap": map[string]any{"userName": "nikos", "followerCount": 5400, "followingCount": 20, "bioDescription": "Gaming"}},
			"Follower":     map[string]any{"FansList": []any{map[string]any{"UserName": "a"}}},
			"Block List":   map[string]any{"BlockList": []any{map[string]any{"UserName": "SECRET BLOCKED"}}},
		},
		"Post": map[string]any{"Posts": map[string]any{"VideoList": []any{map[string]any{"Date": "2026-09-01 08:00:00 UTC", "Link": "https://www.tiktok.com/@nikos/video/7500000000000000001", "Likes": 9, "Title": "GTA"}}}},
	})
	f, err = ParseExport("TikTok_Data.zip", zipOf(t, map[string]string{"TikTok_Data_1/user_data_tiktok.json": j2026}), "")
	if err != nil {
		t.Fatal(err)
	}
	if f.Account.Handle != "nikos" || f.Account.Followers != 5400 || len(f.Posts) != 1 || f.Posts[0].ID != "7500000000000000001" {
		t.Errorf("2026 layout %+v posts %+v", f.Account, f.Posts)
	}
	assertNoSecrets(t, f)

	// 2024 layout: Video.Videos.VideoList with VideoLink, Activity sections
	j2024 := js(map[string]any{
		"Profile":  map[string]any{"Profile Information": map[string]any{"ProfileMap": map[string]any{"userName": "old.user"}}},
		"Video":    map[string]any{"Videos": map[string]any{"VideoList": []any{map[string]any{"Date": "2024-05-01 10:00:00", "VideoLink": "https://www.tiktokv.com/share/video/7300000000000000000/", "Likes": "5"}}}},
		"Activity": map[string]any{"Video Browsing History": map[string]any{"VideoList": []any{map[string]any{"Date": "2024-05-02 10:00:00", "VideoLink": "x"}}}, "Follower List": map[string]any{"FansList": []any{1, 2, 3}}},
	})
	f, err = ParseExport("user_data.json", []byte(j2024), "")
	if err != nil {
		t.Fatal(err)
	}
	if f.Account.Handle != "old.user" || len(f.Posts) != 1 || f.Posts[0].ID != "7300000000000000000" || f.Account.Followers != 3 {
		t.Errorf("2024 layout %+v %+v", f.Account, f.Posts)
	}
}

func TestExportErrors(t *testing.T) {
	if _, err := ParseExport("x.zip", zipOf(t, map[string]string{"start_here.html": "<html>", "your_instagram_activity/media/posts_1.html": "<html>"}), ""); !errors.Is(err, ErrNotJSON) {
		t.Errorf("HTML export: %v", err)
	}
	if _, err := ParseExport("x.zip", zipOf(t, map[string]string{"Profile and Settings/Profile Information.txt": "Username: x"}), ""); !errors.Is(err, ErrNotJSON) {
		t.Errorf("TXT export: %v", err)
	}
	if _, err := ParseExport("a.json", []byte(`{"hello":"world"}`), ""); !errors.Is(err, ErrNoExportData) {
		t.Errorf("unrelated JSON: %v", err)
	}
	if _, err := ParseExport("a.html", []byte("<html></html>"), ""); !errors.Is(err, ErrNotJSON) {
		t.Errorf("HTML file: %v", err)
	}
	if _, err := ParseExport("a.bin", []byte("\x00\x01garbage"), ""); err == nil {
		t.Error("garbage accepted")
	}
	// a TikTok file cannot be imported as Instagram
	if _, err := ParseExport("user_data_tiktok.json", []byte(tiktokExport2025()), Instagram); err == nil || !strings.Contains(err.Error(), "a TikTok data export") {
		t.Errorf("TikTok export as Instagram: %v", err)
	}
	if _, err := ParseExport("x.zip", instagramExport(t), TikTok); err == nil || !strings.Contains(err.Error(), "an Instagram data export") {
		t.Errorf("Instagram ZIP as TikTok: %v", err)
	}
}

func TestMatchImportedAndMerge(t *testing.T) {
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	stored := []Post{{ID: "1789", PostedAt: at, Permalink: "https://ig/p/1", Likes: 10, HasCounts: true, NoCaption: true}}
	imported := []Post{{ID: timeID(at.Add(30 * time.Second)), PostedAt: at.Add(30 * time.Second), Caption: "From the export"}, {ID: "t1", PostedAt: at.Add(time.Hour)}}
	m := MatchImported(stored, imported)
	if m[0].ID != "1789" || m[0].Permalink != "https://ig/p/1" || m[1].ID != "t1" {
		t.Fatalf("match %+v", m)
	}
	merged := MergePosts(map[string]Post{"1789": stored[0]}, m)
	if merged[0].Caption != "From the export" || !merged[0].HasCounts || merged[0].Likes != 10 {
		t.Errorf("merge kept counts and took the caption: %+v", merged[0])
	}
	// an API fetch without captions keeps the stored caption
	again := MergePosts(map[string]Post{"1789": merged[0]}, []Post{{ID: "1789", NoCaption: true, Likes: 12, HasCounts: true}})
	if again[0].Caption != "From the export" || again[0].NoCaption || again[0].Likes != 12 {
		t.Errorf("caption lost: %+v", again[0])
	}
	acc := Merge(&Account{Handle: "a", Followers: 100, Bio: "old", Manual: []string{"bio"}}, Account{Handle: "a", Bio: "new"})
	if acc.Followers != 100 || acc.Bio != "new" || acc.Manual != nil {
		t.Errorf("account merge %+v", acc)
	}
}

func TestCountValue(t *testing.T) {
	for in, want := range map[string]int64{"1,234": 1234, "1.234": 1234, "12 345": 12345, "152": 152, "1.2K": 1200, "3M": 3000000} {
		if n, ok := countValue(in); !ok || n != want {
			t.Errorf("countValue(%q) = %d %v", in, n, ok)
		}
	}
	if _, ok := countValue("--"); ok {
		t.Error("-- is unknown")
	}
	if durationValue("1:02") != 62 || durationValue("35.5") != 35.5 {
		t.Error("durations")
	}
}
