package social

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Data exports ("Download your information" on Instagram, "Download your
// data" on TikTok). ParseExport accepts the ZIP or one JSON file from it and
// reads only the profile and the posts. Private parts (messages, comments,
// searches, watch history, contacts, login data ...) are never decoded, and
// follower lists are only counted.

// MaxExportJSON is the largest JSON file read from an export.
const MaxExportJSON = 96 << 20

// ErrNotJSON: the export was requested in HTML or TXT format.
var ErrNotJSON = errors.New("this export is not in JSON format - request it again and choose the JSON format")

// ErrNoExportData: nothing usable was found.
var ErrNoExportData = errors.New("no Instagram or TikTok profile or posts were found in this file")

// ParseExport reads an export file. platform may be "" (detected).
func ParseExport(name string, data []byte, platform string) (*Fetched, error) {
	return ParseExportReader(name, bytes.NewReader(data), int64(len(data)), platform)
}

// ParseExportReader reads an export without loading a ZIP into memory (only
// the JSON files it needs are decompressed).
func ParseExportReader(name string, r io.ReaderAt, size int64, platform string) (*Fetched, error) {
	head := make([]byte, 4)
	if n, _ := r.ReadAt(head, 0); n == 4 && bytes.Equal(head, []byte("PK\x03\x04")) {
		return parseZip(r, size, platform)
	}
	if size > MaxExportJSON {
		return nil, errors.New("this JSON file is too large - upload the export ZIP instead")
	}
	data := make([]byte, size)
	if n, err := r.ReadAt(data, 0); err != nil && !(errors.Is(err, io.EOF) && int64(n) == size) {
		return nil, fmt.Errorf("read file: %w", err)
	}
	trim := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(trim) == 0 || (trim[0] != '{' && trim[0] != '[') {
		if bytes.HasPrefix(trim, []byte("<")) {
			return nil, ErrNotJSON
		}
		return nil, errors.New("unsupported file: upload the export ZIP or one of its JSON files")
	}
	detected := detectJSON(trim, name)
	if platform == "" {
		platform = detected
	} else if detected != "" && detected != platform {
		return nil, wrongPlatform(detected, platform)
	}
	var f *Fetched
	var err error
	switch platform {
	case TikTok:
		f, err = parseTikTok(trim)
	case Instagram:
		ig := newIGExport()
		err = ig.add(path.Base(strings.ReplaceAll(name, "\\", "/")), trim)
		f = ig.result()
	default:
		return nil, ErrNoExportData
	}
	if err != nil {
		return nil, err
	}
	if f.Account.FetchedAt.IsZero() {
		f.Account.FetchedAt = time.Now().UTC()
	}
	return f, finish(f)
}

func finish(f *Fetched) error {
	if f == nil || (f.Account.Handle == "" && f.Account.Bio == "" && len(f.Posts) == 0 && f.Account.Followers == 0) {
		return ErrNoExportData
	}
	f.Account.Source = SourceImport
	for i := range f.Posts {
		f.Posts[i].Source = SourceImport
	}
	return nil
}

var reTikTokRoot = regexp.MustCompile(`^\{\s*"(Activity|Video|Profile|Post|Comment|Direct Messages?|App Settings)"`)

// detectJSON tells TikTok's user_data JSON from an Instagram export file.
func detectJSON(b []byte, name string) string {
	low := strings.ToLower(name)
	if strings.Contains(low, "user_data") {
		return TikTok
	}
	head := string(b[:min(len(b), 4096)])
	switch {
	case strings.Contains(head, `"ProfileMap"`), strings.Contains(head, `"Profile And Settings"`), strings.Contains(head, `"Your Activity"`),
		strings.Contains(head, `"VideoList"`), reTikTokRoot.MatchString(head):
		return TikTok
	case strings.Contains(head, `"profile_user"`), strings.Contains(head, `"ig_reels_media"`), strings.Contains(head, `"creation_timestamp"`),
		strings.Contains(head, `"organic_insights_`), strings.Contains(head, `"relationships_follow`), strings.Contains(head, `"string_list_data"`):
		return Instagram
	}
	return ""
}

func parseZip(r io.ReaderAt, size int64, platform string) (*Fetched, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("read ZIP: %w", err)
	}
	var newest time.Time
	jsons, others := 0, 0
	var tiktokFile *zip.File
	igFiles := map[string]*zip.File{}
	for _, f := range zr.File {
		name := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Modified.After(newest) {
			newest = f.Modified
		}
		switch path.Ext(name) {
		case ".json":
			jsons++
		case ".html", ".txt":
			others++
		}
		base := path.Base(name)
		if base == "user_data_tiktok.json" || base == "user_data.json" {
			tiktokFile = f
			continue
		}
		if igWanted(name) {
			igFiles[name] = f
		}
	}
	if jsons == 0 {
		if others > 0 {
			return nil, ErrNotJSON
		}
		return nil, ErrNoExportData
	}
	var out *Fetched
	switch {
	case tiktokFile != nil && platform != Instagram:
		b, err := readZipFile(tiktokFile)
		if err != nil {
			return nil, err
		}
		if out, err = parseTikTok(b); err != nil {
			return nil, err
		}
	case len(igFiles) > 0 && platform != TikTok:
		ig := newIGExport()
		for name, f := range igFiles {
			b, err := readZipFile(f)
			if err != nil {
				ig.warn(path.Base(name) + ": " + err.Error())
				continue
			}
			if err := ig.add(path.Base(name), b); err != nil {
				ig.warn(path.Base(name) + ": " + err.Error())
			}
		}
		out = ig.result()
	case tiktokFile != nil:
		return nil, wrongPlatform(TikTok, platform)
	case len(igFiles) > 0:
		return nil, wrongPlatform(Instagram, platform)
	default:
		return nil, ErrNoExportData
	}
	if !newest.IsZero() && newest.Before(time.Now().Add(time.Hour)) {
		out.Account.FetchedAt = newest.UTC()
	} else {
		out.Account.FetchedAt = time.Now().UTC()
	}
	return out, finish(out)
}

func wrongPlatform(got, want string) error {
	return fmt.Errorf("this is %s data export, not %s: switch the tab or upload the other file", map[string]string{Instagram: "an Instagram", TikTok: "a TikTok"}[got], platformTitle(want))
}

func platformTitle(p string) string {
	if p == TikTok {
		return "TikTok"
	}
	return "Instagram"
}

func readZipFile(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > MaxExportJSON {
		return nil, fmt.Errorf("file too large (%d MB)", f.UncompressedSize64>>20)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, MaxExportJSON+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxExportJSON {
		return nil, errors.New("file too large")
	}
	return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), nil
}

// ---------------------------------------------------------------------------
// shared value helpers
// ---------------------------------------------------------------------------

// fixMeta repairs Meta's export encoding: every UTF-8 byte is written as its
// own \u00XX escape, so "ά" arrives as "Î¬". Strings that are not mojibake
// are returned unchanged.
func fixMeta(s string) string {
	if s == "" {
		return s
	}
	b := make([]byte, 0, len(s))
	high := false
	for _, r := range s {
		if r > 0xFF {
			return s
		}
		if r >= 0x80 {
			high = true
		}
		b = append(b, byte(r))
	}
	if !high || !utf8.Valid(b) {
		return s
	}
	return string(b)
}

var reThousands = regexp.MustCompile(`[\s,.'\x{00a0}\x{202f}]`)

// countValue parses export numbers: 152, "1,234", "1.234", "--" (unknown).
func countValue(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		if f, err := x.Float64(); err == nil {
			return int64(f), true
		}
	case string:
		s := strings.TrimSpace(x)
		if s == "" || strings.Trim(s, "-–") == "" {
			return 0, false
		}
		low := strings.ToLower(s)
		mult := 1.0
		switch {
		case strings.HasSuffix(low, "k"):
			mult, s = 1e3, s[:len(s)-1]
		case strings.HasSuffix(low, "m"):
			mult, s = 1e6, s[:len(s)-1]
		}
		if mult > 1 {
			if f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64); err == nil {
				return int64(f * mult), true
			}
		}
		if n, err := strconv.ParseInt(reThousands.ReplaceAllString(s, ""), 10, 64); err == nil {
			return n, true
		}
	}
	return 0, false
}

// durationValue parses "35", "35.2", "0:35" or "1:02:03" as seconds.
func durationValue(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.Contains(s, ":") {
		total := 0.0
		for _, p := range strings.Split(s, ":") {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil {
				return 0
			}
			total = total*60 + f
		}
		return total
	}
	f, _ := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(s), "s"), 64)
	return f
}

// MatchImported gives imported posts the ID of a stored post published at the
// same time (within 2 minutes): exports carry no post IDs.
func MatchImported(stored []Post, imported []Post) []Post {
	out := make([]Post, len(imported))
	used := map[string]bool{}
	for i, p := range imported {
		out[i] = p
		if !strings.HasPrefix(p.ID, "t") || p.PostedAt.IsZero() {
			continue
		}
		for _, s := range stored {
			if used[s.ID] || s.PostedAt.IsZero() {
				continue
			}
			if d := s.PostedAt.Sub(p.PostedAt); d < 2*time.Minute && d > -2*time.Minute {
				out[i].ID = s.ID
				if out[i].Permalink == "" {
					out[i].Permalink = s.Permalink
				}
				used[s.ID] = true
				break
			}
		}
	}
	return out
}

func timeID(t time.Time) string { return "t" + strconv.FormatInt(t.Unix(), 10) }
