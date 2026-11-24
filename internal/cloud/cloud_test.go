package cloud

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSealAndLink(t *testing.T) {
	id, key, err := NewLink()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 22 || len(key) != 43 {
		t.Fatalf("id %d, key %d characters", len(id), len(key))
	}
	if got := URL("https://x.example/", id, key); got != "https://x.example/c/"+id+"#"+key {
		t.Fatalf("url %s", got)
	}
	iv, ct, err := Seal(key, []byte("Γεια σου"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ct, "Γεια") {
		t.Fatal("not encrypted")
	}
	got, err := Open(key, iv, ct)
	if err != nil || string(got) != "Γεια σου" {
		t.Fatalf("open %q %v", got, err)
	}
	_, other, _ := NewLink()
	if _, err := Open(other, iv, ct); err == nil {
		t.Fatal("another key must not open the page")
	}
	if _, _, err := Seal("short", []byte("x")); err == nil {
		t.Fatal("a bad key must fail")
	}
}

func TestClient(t *testing.T) {
	pages := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/api/pages/")
		switch r.Method {
		case http.MethodPut:
			var b map[string]any
			if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			pages[id] = b
		case http.MethodDelete:
			delete(pages, id)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	ctx := context.Background()

	if err := (&Client{}).Check(ctx); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("no setup: %v", err)
	}
	if err := (&Client{BaseURL: srv.URL, Token: "bad"}).Check(ctx); err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("bad token: %v", err)
	}
	c := &Client{BaseURL: srv.URL, Token: "good"}
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	id, key, _ := NewLink()
	if err := c.Put(ctx, id, key, []byte("page")); err != nil {
		t.Fatal(err)
	}
	got, err := OpenPage(key, pages[id]["iv"].(string), pages[id]["ct"].(string))
	if err != nil || string(got) != "page" || pages[id]["z"] != "1" || pages[id]["card"] != nil {
		t.Fatalf("stored %q %v %v", got, err, pages[id]["card"])
	}
	// The preview card goes in plain text next to the encrypted page.
	card := &Card{Title: "Cholidou: η ανάλυση του καναλιού σου", Image: "https://i.ytimg.com/vi/v9-jWVYEZQI/maxresdefault.jpg", Site: "ViewForge", Lang: "el"}
	if err := c.PutPage(ctx, id, key, []byte("page 2"), card); err != nil {
		t.Fatal(err)
	}
	sent, _ := pages[id]["card"].(map[string]any)
	if sent["title"] != card.Title || sent["image"] != card.Image || sent["lang"] != "el" {
		t.Fatalf("card %v", pages[id]["card"])
	}
	if strings.Contains(pages[id]["ct"].(string), "page 2") {
		t.Fatal("the page must stay encrypted")
	}
	if err := c.Delete(ctx, id); err != nil || pages[id] != nil {
		t.Fatalf("delete: %v %v", err, pages[id])
	}
}

func TestSealRawRoundTrip(t *testing.T) {
	_, key, err := NewLink()
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("video bytes \x00\x01\x02")
	sealed, err := SealRaw(key, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sealed) != 12+len(data)+16 {
		t.Errorf("sealed length %d", len(sealed))
	}
	got, err := OpenRaw(key, sealed)
	if err != nil || string(got) != string(data) {
		t.Errorf("round trip: %q %v", got, err)
	}
	_, other, _ := NewLink()
	if _, err := OpenRaw(other, sealed); err == nil {
		t.Error("another key must not open the file")
	}
}
