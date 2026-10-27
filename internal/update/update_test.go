package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.1.0", "1.0.0", true},
		{"v1.0.10", "1.0.9", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "1.1.0", false},
		{"2.0.0", "1.9.9+abc123", true},
		{"1.0.1", "1.0.0-dev", true},
		{"garbage", "1.0.0", false},
		{"1.2.0", "", true},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestCheckFindsAssetAndChecksum(t *testing.T) {
	bin := []byte("new program")
	sum := sha256.Sum256(bin)
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/acme/kleos/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "nope", http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `{"tag_name":"v9.9.9","body":"notes","html_url":"https://x","assets":[
			{"name":%q,"url":"%s/assets/1"},{"name":"checksums.txt","url":"%s/assets/2"}]}`, AssetName(), srv.URL, srv.URL)
	})
	mux.HandleFunc("/assets/2", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), AssetName())
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	u := New("1.0.0")
	u.API = srv.URL
	info := u.Check(context.Background(), "acme/kleos", "tok")
	if info.Error != "" || !info.Available || info.Latest != "9.9.9" {
		t.Fatalf("info = %+v", info)
	}
	if bad := u.Check(context.Background(), "acme/kleos", ""); bad.Error == "" {
		t.Fatal("a private repo without a token must report an error")
	}
	got, err := u.checksum(context.Background(), srv.URL+"/assets/2", "tok", AssetName())
	if err != nil || got != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum = %q, %v", got, err)
	}
}
