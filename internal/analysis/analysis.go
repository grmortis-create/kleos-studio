// Package analysis computes thumbnail image metrics (brightness, contrast,
// colorfulness, faces, text, clutter, perceptual hash ...) and checks link health.
//
// Everything is pure Go: face detection uses pigo (github.com/esimov/pigo,
// MIT, cascade embedded from cascade/facefinder), text detection is a
// stroke-width heuristic without OCR, saliency is a center-surround color
// contrast map. AnalyzeImage takes ~15 ms for a 1280x720 thumbnail (~50 ms
// of CPU on one core): metrics run on a 480 px wide area-averaged copy and
// face detection, text detection and the global statistics run concurrently.
package analysis

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"kleos/internal/model"
)

const (
	ytImageBase        = "https://i.ytimg.com/vi/"
	fetchTimeout       = 10 * time.Second
	fetchConcurrency   = 6
	maxDownloadBytes   = 8 << 20
	defaultCacheTTL    = 24 * time.Hour
	missTTL            = 12 * time.Hour
	thumbUserAgent     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36 ViewForge/1.0"
	defaultFrameMatchD = 10
)

// Thumbnail variants (model.ThumbMetrics.Variant).
const (
	VariantMaxRes    = "maxres"    // maxresdefault.jpg 1280x720
	VariantSD        = "sd"        // sddefault.jpg 640x480 (letterboxed)
	VariantHQ        = "hq"        // hqdefault.jpg 480x360 (letterboxed)
	VariantMQ        = "mq"        // mqdefault.jpg 320x180
	VariantDefault   = "default"   // default.jpg 120x90 (letterboxed)
	VariantGenerated = "generated" // AI-generated / uploaded candidate
)

// ErrThumbnailNotFound means YouTube has no image for that video/variant.
var ErrThumbnailNotFound = errors.New("analysis: thumbnail not found")

var (
	videoIDRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	variantFiles  = map[string]string{VariantMaxRes: "maxresdefault", VariantSD: "sddefault", VariantHQ: "hqdefault", VariantMQ: "mqdefault", VariantDefault: "default", "hq1": "hq1", "hq2": "hq2", "hq3": "hq3"}
	preferred     = []string{VariantMaxRes, VariantSD, VariantHQ}
	autoFrames    = []string{"hq1", "hq2", "hq3"}
	minVariantW   = map[string]int{VariantMaxRes: 640, VariantSD: 400, VariantHQ: 240}
	letterboxed   = map[string]bool{VariantSD: true, VariantHQ: true, VariantDefault: true, "hq1": true, "hq2": true, "hq3": true}
	autoFrameVars = map[string]bool{"hq1": true, "hq2": true, "hq3": true, "frame": true}
)

// ValidVideoID reports whether s looks like a YouTube video id.
func ValidVideoID(s string) bool { return videoIDRe.MatchString(s) }

// ThumbAnalyzer downloads and analyzes YouTube thumbnails. Safe for concurrent use.
type ThumbAnalyzer struct {
	http     *http.Client
	cacheDir string
	base     string        // image host prefix, overridable in tests
	sem      chan struct{} // bounds concurrent downloads over all calls

	// CacheTTL is how long downloaded images are reused (default 24 h,
	// negative = forever). Set before first use.
	CacheTTL time.Duration
	// FrameMatchDistance is the max dHash Hamming distance between the
	// thumbnail and one of the auto-generated frames hq1-hq3 for the
	// thumbnail to count as auto-generated (default 10 of 64).
	FrameMatchDistance int
}

// NewThumbAnalyzer creates an analyzer; cacheDir stores downloaded images
// (empty = no disk cache). A nil client uses a default client.
func NewThumbAnalyzer(httpClient *http.Client, cacheDir string) *ThumbAnalyzer {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &ThumbAnalyzer{
		http:               httpClient,
		cacheDir:           cacheDir,
		base:               ytImageBase,
		sem:                make(chan struct{}, fetchConcurrency),
		CacheTTL:           defaultCacheTTL,
		FrameMatchDistance: defaultFrameMatchD,
	}
}

// VideoThumbReport is the detailed result of InspectVideo.
type VideoThumbReport struct {
	VideoID     string       `json:"videoId"`
	Variant     string       `json:"variant"`
	URL         string       `json:"url"`
	Letterboxed bool         `json:"letterboxed"` // black bars were cropped
	Image       *ImageReport `json:"image"`
	// FrameHashes are the dHashes of the auto-generated frames hq1-hq3
	// (after the same letterbox crop); FrameDistance is the smallest
	// Hamming distance between the thumbnail and them (-1 = unknown).
	FrameHashes   map[string]string `json:"frameHashes,omitempty"`
	FrameDistance int               `json:"frameDistance"`
	CustomLikely  bool              `json:"customLikely"`
	CustomKnown   bool              `json:"customKnown"` // false when no frame could be compared
}

// AnalyzeVideo fetches the best available thumbnail of a video
// (maxresdefault -> sddefault -> hqdefault; fallbackURL last) and analyzes it.
func (a *ThumbAnalyzer) AnalyzeVideo(ctx context.Context, videoID, fallbackURL string) (*model.ThumbMetrics, error) {
	rep, err := a.InspectVideo(ctx, videoID, fallbackURL)
	if err != nil {
		return nil, err
	}
	return rep.Image.Metrics, nil
}

// InspectVideo is AnalyzeVideo with details: chosen variant, letterbox crop,
// distances to the auto-generated frames and the face/color extras.
//
// CustomLikely: YouTube's auto-generated thumbnail candidates are the frames
// hq1/hq2/hq3. When the thumbnail's dHash is within FrameMatchDistance of
// one of them it is a frame grab (CustomLikely=false), otherwise it is a
// custom upload (true). If no frame can be fetched the result is
// CustomLikely=true with CustomKnown=false.
//
// Reliability (60 real videos, 2026-10): a match is always a plain frame
// grab (matches had distances 0-7, everything else 13+), and no designed
// thumbnail was ever flagged. But only ~1 in 4 plain-frame thumbnails
// matches: frames taken elsewhere in the video (live-stream recordings,
// creator-selected frames, uploaded stills) are reported as custom. Treat
// CustomLikely=false as certain and true as "not one of the default frames".
func (a *ThumbAnalyzer) InspectVideo(ctx context.Context, videoID, fallbackURL string) (*VideoThumbReport, error) {
	videoID = strings.TrimSpace(videoID)
	validID := ValidVideoID(videoID)
	if !validID && fallbackURL == "" {
		return nil, fmt.Errorf("analysis: invalid video id %q", videoID)
	}
	var (
		data    []byte
		variant string
		srcURL  string
		lastErr error
	)
	if validID {
		for _, v := range preferred {
			b, err := a.fetchVariant(ctx, videoID, v)
			if err == nil {
				data, variant, srcURL = b, v, a.variantURL(videoID, v)
				break
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !errors.Is(err, ErrThumbnailNotFound) {
				lastErr = err
			}
		}
	}
	if data == nil && fallbackURL != "" {
		b, err := a.fetchURL(ctx, fallbackURL, a.fallbackCacheName(videoID, validID, fallbackURL))
		if err != nil {
			if lastErr != nil {
				return nil, fmt.Errorf("analysis: thumbnail of %s: %w (fallback: %v)", videoID, lastErr, err)
			}
			return nil, fmt.Errorf("analysis: thumbnail of %s: %w", videoID, err)
		}
		data, variant, srcURL = b, variantFromURL(fallbackURL), fallbackURL
	}
	if data == nil {
		if lastErr == nil {
			lastErr = ErrThumbnailNotFound
		}
		return nil, fmt.Errorf("analysis: thumbnail of %s: %w", videoID, lastErr)
	}
	img, _, err := DecodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("analysis: thumbnail of %s: %w", videoID, err)
	}
	rep := &VideoThumbReport{VideoID: videoID, Variant: variant, URL: srcURL, FrameDistance: -1}
	if letterboxed[variant] {
		if r := DetectLetterbox(img); r != img.Bounds() {
			img = cropImage(img, r)
			rep.Letterboxed = true
		}
	}
	rep.Image = AnalyzeImageDetailed(img)
	m := rep.Image.Metrics
	m.Variant, m.URL = variant, srcURL

	rep.CustomLikely = true
	if validID {
		rep.FrameHashes = a.frameHashes(ctx, videoID)
		for _, hsh := range rep.FrameHashes {
			d := HashDistance(m.DHash, hsh)
			if rep.FrameDistance < 0 || d < rep.FrameDistance {
				rep.FrameDistance = d
			}
		}
		if rep.FrameDistance >= 0 {
			rep.CustomKnown = true
			rep.CustomLikely = rep.FrameDistance > a.FrameMatchDistance
		}
	}
	m.CustomLikely = rep.CustomLikely
	m.CustomKnown = rep.CustomKnown
	m.FrameDistance = rep.FrameDistance
	return rep, nil
}

// frameHashes downloads hq1-hq3 concurrently and returns their dHashes.
func (a *ThumbAnalyzer) frameHashes(ctx context.Context, videoID string) map[string]string {
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = map[string]string{}
	)
	for _, v := range autoFrames {
		wg.Add(1)
		go func(v string) {
			defer wg.Done()
			b, err := a.fetchVariant(ctx, videoID, v)
			if err != nil {
				return
			}
			img, _, err := DecodeImage(b)
			if err != nil {
				return
			}
			img = cropImage(img, DetectLetterbox(img))
			h := DHash(img)
			mu.Lock()
			out[v] = h
			mu.Unlock()
		}(v)
	}
	wg.Wait()
	if len(out) == 0 {
		return nil
	}
	return out
}

// CachedImage returns the cached thumbnail bytes of a video, downloading it if needed.
func (a *ThumbAnalyzer) CachedImage(ctx context.Context, videoID string) ([]byte, error) {
	videoID = strings.TrimSpace(videoID)
	if !ValidVideoID(videoID) {
		return nil, fmt.Errorf("analysis: invalid video id %q", videoID)
	}
	var lastErr error = ErrThumbnailNotFound
	for _, v := range preferred {
		b, err := a.fetchVariant(ctx, videoID, v)
		if err == nil {
			return b, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !errors.Is(err, ErrThumbnailNotFound) {
			lastErr = err
		}
	}
	return nil, fmt.Errorf("analysis: thumbnail of %s: %w", videoID, lastErr)
}

// Invalidate removes every cached image of a video (e.g. after the creator
// changed the thumbnail).
func (a *ThumbAnalyzer) Invalidate(videoID string) error {
	if a.cacheDir == "" || !ValidVideoID(videoID) {
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(a.cacheDir, videoID+"_*"))
	if err != nil {
		return fmt.Errorf("analysis: invalidate %s: %w", videoID, err)
	}
	var errs []error
	for _, p := range matches {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// pinTTL: after an upload from ViewForge, YouTube can deliver the old picture for
// this long; Revalidate keeps the uploaded image meanwhile.
const pinTTL = 2 * time.Hour

// Replace stores b as the thumbnail of a video, for example the image that
// was just uploaded to YouTube: YouTube's image servers keep delivering the
// old picture for a while, so the cache holds the new one (pinned for pinTTL).
func (a *ThumbAnalyzer) Replace(videoID string, b []byte) error {
	if !ValidVideoID(videoID) {
		return fmt.Errorf("analysis: invalid video id %q", videoID)
	}
	if err := a.Invalidate(videoID); err != nil {
		return err
	}
	a.writeCache(videoID+"_"+VariantMaxRes+".jpg", b)
	a.writeCache(videoID+"_pin", []byte("uploaded"))
	return nil
}

// Revalidate downloads the thumbnail again, past YouTube's image cache (an
// extra query parameter), and replaces the cached copy when the picture
// changed, for example a new thumbnail set in YouTube Studio. It reports
// whether a cached picture was replaced. A picture uploaded from ViewForge in the
// last pinTTL is kept.
func (a *ThumbAnalyzer) Revalidate(ctx context.Context, videoID string) (bool, error) {
	videoID = strings.TrimSpace(videoID)
	if !ValidVideoID(videoID) {
		return false, fmt.Errorf("analysis: invalid video id %q", videoID)
	}
	if a.cacheDir != "" && a.cacheFresh(videoID+"_pin", pinTTL) {
		return false, nil
	}
	buster := "?kleos=" + strconv.FormatInt(time.Now().UnixNano(), 36)
	for _, v := range preferred {
		b, status, err := a.download(ctx, a.variantURL(videoID, v)+buster)
		if status == http.StatusNotFound || status == http.StatusGone {
			continue
		}
		if err != nil {
			return false, err
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width < minVariantW[v] { // placeholder served with 200
			continue
		}
		name := videoID + "_" + v + ".jpg"
		var old []byte
		if a.cacheDir != "" {
			old, _ = os.ReadFile(filepath.Join(a.cacheDir, name))
		}
		if bytes.Equal(old, b) {
			a.writeCache(name, b) // same picture: fresh for another CacheTTL
			return false, nil
		}
		// New picture: drop every cached copy of the old one.
		if err := a.Invalidate(videoID); err != nil {
			return false, err
		}
		a.writeCache(name, b)
		return len(old) > 0, nil
	}
	return false, nil
}

// AnalyzeBytes analyzes an encoded image (JPEG/PNG/WebP/GIF). Letterbox bars
// are cropped for the 4:3 YouTube variants (sd, hq, default). CustomLikely is
// true unless the variant names an auto-generated frame (hq1-hq3).
func (a *ThumbAnalyzer) AnalyzeBytes(b []byte, variant string) (*model.ThumbMetrics, error) {
	img, _, err := DecodeImage(b)
	if err != nil {
		return nil, err
	}
	if letterboxed[variant] {
		img = cropImage(img, DetectLetterbox(img))
	}
	m := AnalyzeImage(img)
	m.Variant = variant
	m.CustomLikely = !autoFrameVars[variant]
	return m, nil
}

// variantURL is the i.ytimg.com URL of a variant.
func (a *ThumbAnalyzer) variantURL(videoID, variant string) string {
	base := a.base
	if base == "" {
		base = ytImageBase
	}
	return base + videoID + "/" + variantFiles[variant] + ".jpg"
}

// fetchVariant returns the bytes of one YouTube variant, from the disk cache
// when fresh. A 404 is remembered (missTTL) and reported as ErrThumbnailNotFound.
func (a *ThumbAnalyzer) fetchVariant(ctx context.Context, videoID, variant string) ([]byte, error) {
	name := videoID + "_" + variant
	if b, ok := a.readCache(name + ".jpg"); ok {
		return b, nil
	}
	if a.cacheFresh(name+".missing", missTTL) {
		return nil, fmt.Errorf("%s %s: %w", videoID, variant, ErrThumbnailNotFound)
	}
	b, status, err := a.download(ctx, a.variantURL(videoID, variant))
	if status == http.StatusNotFound || status == http.StatusGone {
		a.writeCache(name+".missing", nil)
		return nil, fmt.Errorf("%s %s: %w", videoID, variant, ErrThumbnailNotFound)
	}
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("analysis: %s %s: not an image: %w", videoID, variant, err)
	}
	if cfg.Width < minVariantW[variant] { // placeholder served with 200
		a.writeCache(name+".missing", nil)
		return nil, fmt.Errorf("%s %s (%dx%d placeholder): %w", videoID, variant, cfg.Width, cfg.Height, ErrThumbnailNotFound)
	}
	a.writeCache(name+".jpg", b)
	return b, nil
}

// fetchURL downloads an arbitrary http(s) image URL with caching.
func (a *ThumbAnalyzer) fetchURL(ctx context.Context, rawURL, cacheName string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("analysis: invalid image url %q", rawURL)
	}
	if b, ok := a.readCache(cacheName); ok {
		return b, nil
	}
	b, status, err := a.download(ctx, rawURL)
	if err != nil {
		if status == http.StatusNotFound {
			return nil, fmt.Errorf("%s: %w", rawURL, ErrThumbnailNotFound)
		}
		return nil, err
	}
	a.writeCache(cacheName, b)
	return b, nil
}

func (a *ThumbAnalyzer) fallbackCacheName(videoID string, validID bool, rawURL string) string {
	sum := sha1.Sum([]byte(rawURL))
	if validID {
		return videoID + "_fallback_" + hex.EncodeToString(sum[:4]) + ".img"
	}
	return "url_" + hex.EncodeToString(sum[:8]) + ".img"
}

// download GETs a URL with the shared concurrency limit and a 10 s timeout.
// It returns the HTTP status (0 on network errors).
func (a *ThumbAnalyzer) download(ctx context.Context, rawURL string) ([]byte, int, error) {
	if a.sem != nil { // nil for a zero-value ThumbAnalyzer: no limit
		select {
		case a.sem <- struct{}{}:
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
		defer func() { <-a.sem }()
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("analysis: request %s: %w", rawURL, err)
	}
	req.Header.Set("User-Agent", thumbUserAgent)
	req.Header.Set("Accept", "image/avif,image/webp,image/jpeg,image/png,image/*;q=0.8,*/*;q=0.5")
	client := a.http
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("analysis: get %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, resp.StatusCode, fmt.Errorf("analysis: get %s: HTTP %d", rawURL, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("analysis: read %s: %w", rawURL, err)
	}
	if len(b) > maxDownloadBytes {
		return nil, resp.StatusCode, fmt.Errorf("analysis: %s larger than %d bytes", rawURL, maxDownloadBytes)
	}
	return b, resp.StatusCode, nil
}

func (a *ThumbAnalyzer) cacheFresh(name string, ttl time.Duration) bool {
	if a.cacheDir == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(a.cacheDir, name))
	if err != nil {
		return false
	}
	return ttl < 0 || time.Since(st.ModTime()) < ttl
}

func (a *ThumbAnalyzer) readCache(name string) ([]byte, bool) {
	if !a.cacheFresh(name, a.CacheTTL) {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(a.cacheDir, name))
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return b, true
}

// writeCache stores bytes atomically (temp file + rename). Errors are
// ignored: the cache is an optimization.
func (a *ThumbAnalyzer) writeCache(name string, b []byte) {
	if a.cacheDir == "" {
		return
	}
	if err := os.MkdirAll(a.cacheDir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(a.cacheDir, name+".*.tmp")
	if err != nil {
		return
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	if err := os.Rename(tmp.Name(), filepath.Join(a.cacheDir, name)); err != nil {
		_ = os.Remove(tmp.Name())
	}
}

// variantFromURL guesses the variant from a thumbnail URL file name.
func variantFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return VariantGenerated
	}
	base := strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
	switch {
	case strings.HasPrefix(base, "maxres") || base == "hq720":
		return VariantMaxRes
	case strings.HasPrefix(base, "sd"):
		return VariantSD
	case strings.HasPrefix(base, "hqdefault"):
		return VariantHQ
	case strings.HasPrefix(base, "mq"):
		return VariantMQ
	case base == "default":
		return VariantDefault
	}
	if strings.Contains(u.Host, "ytimg.com") || strings.Contains(u.Host, "ggpht.com") {
		return VariantHQ
	}
	return VariantGenerated
}

// AnalyzeVideoFast fetches the best available thumbnail of a video
// (maxresdefault -> sddefault -> hqdefault), crops letterbox bars and
// analyzes it, without comparing it to the auto-generated frames (one
// download instead of four). CustomLikely is true and CustomKnown false.
// Meant for bulk statistics (benchmarks), not for audits.
func (a *ThumbAnalyzer) AnalyzeVideoFast(ctx context.Context, videoID string) (*model.ThumbMetrics, error) {
	videoID = strings.TrimSpace(videoID)
	if !ValidVideoID(videoID) {
		return nil, fmt.Errorf("analysis: invalid video id %q", videoID)
	}
	var lastErr error = ErrThumbnailNotFound
	for _, v := range preferred {
		b, err := a.fetchVariant(ctx, videoID, v)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if !errors.Is(err, ErrThumbnailNotFound) {
				lastErr = err
			}
			continue
		}
		img, _, err := DecodeImage(b)
		if err != nil {
			return nil, fmt.Errorf("analysis: thumbnail of %s: %w", videoID, err)
		}
		if letterboxed[v] {
			img = cropImage(img, DetectLetterbox(img))
		}
		m := AnalyzeImage(img)
		m.Variant, m.URL = v, a.variantURL(videoID, v)
		m.CustomLikely, m.FrameDistance = true, -1
		return m, nil
	}
	return nil, fmt.Errorf("analysis: thumbnail of %s: %w", videoID, lastErr)
}
