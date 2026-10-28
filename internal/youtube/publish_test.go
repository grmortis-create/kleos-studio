package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

var testApp = OAuthApp{ClientID: "client-1.apps.googleusercontent.com", ClientSecret: "secret", RedirectURL: "http://127.0.0.1:7654/api/youtube/oauth/callback"}

func validToken() *Token {
	return &Token{AccessToken: "access-1", RefreshToken: "refresh-1", Expiry: time.Now().Add(time.Hour), Scope: ScopeYouTubeForceSSL}
}

func TestAuthURL(t *testing.T) {
	newFake(t)
	u, err := url.Parse(testApp.AuthURL("st4te"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(u.Path, "/o/oauth2/v2/auth") {
		t.Errorf("path %s", u.Path)
	}
	q := u.Query()
	want := map[string]string{
		"client_id": testApp.ClientID, "redirect_uri": testApp.RedirectURL, "response_type": "code",
		"scope": ScopeYouTubeForceSSL + " " + ScopeAnalytics + " " + ScopeYouTubeRead, "access_type": "offline", "prompt": "consent",
		"include_granted_scopes": "true", "state": "st4te",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
}

func TestExchangeAndRefresh(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	tok, err := testApp.Exchange(ctx, fakeOAuthCode)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "access-1" || tok.RefreshToken != "refresh-1" || time.Until(tok.Expiry) < 50*time.Minute || tok.Scope != ScopeYouTubeForceSSL {
		t.Errorf("token %+v", tok)
	}
	form := f.lastTokenForm
	for k, v := range map[string]string{"code": fakeOAuthCode, "client_id": testApp.ClientID, "client_secret": "secret", "redirect_uri": testApp.RedirectURL, "grant_type": "authorization_code"} {
		if form.Get(k) != v {
			t.Errorf("exchange form %s = %q", k, form.Get(k))
		}
	}
	if _, err := testApp.Exchange(ctx, "bad-code"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("bad code: %v", err)
	}
	if _, err := testApp.Exchange(ctx, ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("empty code: %v", err)
	}

	// still valid: returned as is, no HTTP call
	calls := f.count("token")
	same, err := testApp.Refresh(ctx, tok)
	if err != nil || same != tok || f.count("token") != calls {
		t.Errorf("valid token refreshed: %v", err)
	}
	// expires within 60 s: refreshed, refresh token kept
	soon := &Token{AccessToken: "old", RefreshToken: "refresh-1", Expiry: time.Now().Add(30 * time.Second)}
	nt, err := testApp.Refresh(ctx, soon)
	if err != nil || nt.AccessToken != "access-1" || nt.RefreshToken != "refresh-1" || f.lastTokenForm.Get("grant_type") != "refresh_token" {
		t.Errorf("refresh: %+v %v", nt, err)
	}
	if _, err := testApp.Refresh(ctx, &Token{AccessToken: "x", RefreshToken: "revoked", Expiry: time.Now().Add(-time.Hour)}); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("revoked refresh token: %v", err)
	}
	if _, err := testApp.Refresh(ctx, &Token{AccessToken: "x", Expiry: time.Now().Add(-time.Hour)}); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("no refresh token: %v", err)
	}
	if _, err := (OAuthApp{ClientID: "x"}).Exchange(ctx, "c"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("missing secret: %v", err)
	}
}

func TestMyChannel(t *testing.T) {
	newFake(t)
	id, title, err := MyChannel(context.Background(), validToken())
	if err != nil || id != fakeChannel || title != "Unboxholics" {
		t.Fatalf("MyChannel = %q %q %v", id, title, err)
	}
	if _, _, err := MyChannel(context.Background(), &Token{AccessToken: "other", Expiry: time.Now().Add(time.Hour)}); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("bad token: %v", err)
	}
	if _, _, err := MyChannel(context.Background(), &Token{AccessToken: "access-1", Expiry: time.Now().Add(-time.Minute)}); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expired token: %v", err)
	}
	if _, _, err := MyChannel(context.Background(), nil); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("nil token: %v", err)
	}
}

func TestUpdateVideoMetadata(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	title := "  Νέος τίτλος: ΕΞΟΡΚΙΣΜΟΣ στο The Conjuring  "
	if err := UpdateVideoMetadata(ctx, validToken(), "BuqjgtOVrLw", &title, nil, nil); err != nil {
		t.Fatal(err)
	}
	var put struct {
		ID      string         `json:"id"`
		Snippet map[string]any `json:"snippet"`
	}
	if err := json.Unmarshal(f.lastPut, &put); err != nil {
		t.Fatal(err)
	}
	if put.ID != "BuqjgtOVrLw" || put.Snippet["title"] != strings.TrimSpace(title) {
		t.Errorf("put %+v", put)
	}
	if !strings.HasPrefix(put.Snippet["description"].(string), "ΓΙΝΕ SUBSCRIBER") || put.Snippet["categoryId"] != "24" ||
		put.Snippet["defaultLanguage"] != "el" || put.Snippet["defaultAudioLanguage"] != "el" || len(put.Snippet["tags"].([]any)) != 3 {
		t.Errorf("unchanged fields not kept: %+v", put.Snippet)
	}
	for _, ro := range []string{"thumbnails", "channelTitle", "channelId", "publishedAt", "localized", "liveBroadcastContent"} {
		if _, ok := put.Snippet[ro]; ok {
			t.Errorf("read-only field %s sent", ro)
		}
	}

	desc := "Νέα περιγραφή\nInstagram ► https://instagram.com/unboxholics"
	tags := []string{" unboxholics ", "Unboxholics", "", "σακης καρπας"}
	if err := UpdateVideoMetadata(ctx, validToken(), "cNXONn-vWNc", nil, &desc, tags); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(f.lastPut, &put)
	if put.Snippet["title"] != "Όλη η αλήθεια για το iPhone Duo" || put.Snippet["description"] != desc || put.Snippet["categoryId"] != "28" {
		t.Errorf("second update %+v", put.Snippet)
	}
	if got := put.Snippet["tags"].([]any); len(got) != 2 || got[0] != "unboxholics" || got[1] != "σακης καρπας" {
		t.Errorf("tags cleaned: %v", got)
	}

	// nothing to change: no HTTP at all
	puts := f.count("api:videos:PUT")
	if err := UpdateVideoMetadata(ctx, validToken(), "BuqjgtOVrLw", nil, nil, nil); err != nil || f.count("api:videos:PUT") != puts {
		t.Errorf("no-op update: %v", err)
	}
}

func TestUpdateVideoMetadataValidation(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	long := strings.Repeat("α", 101)
	angle := "Best <script> ever"
	bigDesc := strings.Repeat("ε", 2501) // 5002 bytes in UTF-8
	descAngle := "a > b"
	manyTags := make([]string, 0, 60)
	for i := 0; i < 60; i++ {
		manyTags = append(manyTags, "ελληνικό gaming")
	}
	for i := range manyTags {
		manyTags[i] += strings.Repeat("x", i) // unique
	}
	cases := []struct {
		name  string
		title *string
		desc  *string
		tags  []string
	}{
		{"title too long", &long, nil, nil},
		{"title angle", &angle, nil, nil},
		{"description bytes", nil, &bigDesc, nil},
		{"description angle", nil, &descAngle, nil},
		{"tags too long", nil, nil, manyTags},
		{"tag angle", nil, nil, []string{"<b>"}},
	}
	for _, tc := range cases {
		err := UpdateVideoMetadata(ctx, validToken(), "BuqjgtOVrLw", tc.title, tc.desc, tc.tags)
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if f.count("api:videos:GET")+f.count("api:videos:PUT") != 0 {
		t.Error("invalid input must not reach the API")
	}
	if err := UpdateVideoMetadata(ctx, validToken(), "bad", &angle, nil, nil); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("bad id: %v", err)
	}
	ok := strings.Repeat("α", 100)
	if err := ValidateTitle(ok); err != nil {
		t.Errorf("100 Greek letters must be accepted: %v", err)
	}
	if n := TagsLength([]string{"a b", "cd"}); n != 3+2+1+2 {
		t.Errorf("TagsLength = %d", n)
	}
	if err := UpdateVideoMetadata(ctx, &Token{AccessToken: "access-1", Expiry: time.Now().Add(-time.Second)}, "BuqjgtOVrLw", &ok, nil, nil); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expired token: %v", err)
	}
	title := "x"
	if err := UpdateVideoMetadata(ctx, validToken(), "zzzzzzzzzzz", &title, nil, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown video: %v", err)
	}
}

func TestSetThumbnail(t *testing.T) {
	f := newFake(t)
	ctx := context.Background()
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)
	if err := SetThumbnail(ctx, validToken(), "BuqjgtOVrLw", png, ""); err != nil {
		t.Fatal(err)
	}
	if f.lastUploadCT != "image/png" || !bytes.Equal(f.lastUpload, png) {
		t.Errorf("upload ct=%q len=%d", f.lastUploadCT, len(f.lastUpload))
	}
	u, _ := url.Parse(f.lastUploadURL)
	if u.Query().Get("videoId") != "BuqjgtOVrLw" || u.Query().Get("uploadType") != "media" {
		t.Errorf("upload url %s", f.lastUploadURL)
	}
	jpg := []byte("\xff\xd8\xff\xe0 fake jpeg")
	if err := SetThumbnail(ctx, validToken(), "BuqjgtOVrLw", jpg, "image/jpg"); err != nil || f.lastUploadCT != "image/jpeg" {
		t.Errorf("jpeg: %v ct=%q", err, f.lastUploadCT)
	}
	uploads := f.count("thumbnails.set")
	for name, tc := range map[string]struct {
		img  []byte
		mime string
	}{
		"empty": {nil, "image/png"},
		"big":   {make([]byte, MaxThumbnailBytes+1), "image/jpeg"},
		"gif":   {[]byte("GIF89a...."), ""},
	} {
		if err := SetThumbnail(ctx, validToken(), "BuqjgtOVrLw", tc.img, tc.mime); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f.count("thumbnails.set") != uploads {
		t.Error("invalid thumbnails must not be uploaded")
	}
	if err := SetThumbnail(ctx, &Token{AccessToken: "nope", Expiry: time.Now().Add(time.Hour)}, "BuqjgtOVrLw", png, "image/png"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("bad token: %v", err)
	}
}
