package analysis

import (
	"bytes"
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A thumbnail changed in YouTube Studio: the 24 h cache must not keep the old
// picture when Revalidate runs (audit, refresh, AI request).
func TestRevalidateReplacesChangedPicture(t *testing.T) {
	f, srv := newFakeYT(t)
	dir := t.TempDir()
	a := newTestAnalyzer(srv, dir)
	ctx := context.Background()
	const id = "BBBBBBBBBBB"
	path := "/vi/" + id + "/maxresdefault.jpg"

	first, err := a.CachedImage(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	// Same picture on YouTube: no change.
	if changed, err := a.Revalidate(ctx, id); err != nil || changed {
		t.Fatalf("unchanged picture: changed=%v err=%v", changed, err)
	}
	// The creator sets a new thumbnail.
	newPic := encodeJPEG(t, solid(1280, 720, color.RGBA{200, 40, 40, 255}))
	f.mu.Lock()
	f.files[path] = newPic
	f.mu.Unlock()
	if b, _ := a.CachedImage(ctx, id); !bytes.Equal(b, first) {
		t.Fatal("without Revalidate the 24 h cache serves the old picture (the bug)")
	}
	changed, err := a.Revalidate(ctx, id)
	if err != nil || !changed {
		t.Fatalf("new picture not detected: changed=%v err=%v", changed, err)
	}
	if b, _ := a.CachedImage(ctx, id); !bytes.Equal(b, newPic) {
		t.Fatal("the cache must now hold the new picture")
	}
}

// After an upload from ViewForge, YouTube can still serve the old picture: the
// uploaded image stays (pinned) and Revalidate does not overwrite it.
func TestReplacePinsUploadedPicture(t *testing.T) {
	_, srv := newFakeYT(t)
	dir := t.TempDir()
	a := newTestAnalyzer(srv, dir)
	ctx := context.Background()
	const id = "BBBBBBBBBBB"
	uploaded := encodeJPEG(t, solid(1280, 720, color.RGBA{10, 200, 90, 255}))
	if err := a.Replace(id, uploaded); err != nil {
		t.Fatal(err)
	}
	if changed, err := a.Revalidate(ctx, id); err != nil || changed {
		t.Fatalf("pinned picture: changed=%v err=%v", changed, err)
	}
	if b, _ := a.CachedImage(ctx, id); !bytes.Equal(b, uploaded) {
		t.Fatal("the uploaded picture must stay while pinned")
	}
	// After the pin expires, YouTube's current picture wins again.
	old := time.Now().Add(-3 * time.Hour)
	_ = os.Chtimes(filepath.Join(dir, id+"_pin"), old, old)
	if changed, _ := a.Revalidate(ctx, id); !changed {
		t.Fatal("after the pin, the picture on YouTube must replace the cached one")
	}
}
