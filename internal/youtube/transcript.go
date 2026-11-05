package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// The public captions of a video: the creator's own, or the automatic ones that
// YouTube makes from the speech. The web player often answers with a bot check,
// so the captions come from the player of the Android app, which gives the same
// public caption tracks.

// TranscriptLine is one caption line.
type TranscriptLine struct {
	Start time.Duration
	Text  string
}

// Transcript is the captions of one video.
type Transcript struct {
	Lang  string
	Auto  bool // made by YouTube from the speech: names can be wrong
	Lines []TranscriptLine
}

// ErrNoCaptions means that the video has no public captions.
var ErrNoCaptions = errors.New("youtube: the video has no public captions")

const androidClientVersion = "20.10.38"

// Transcript returns the captions of a public video, in the language asked for
// if the video has it. Cached for the time of the cache.
func (c *Client) Transcript(ctx context.Context, videoID, lang string) (*Transcript, error) {
	c.init()
	id := ParseVideoID(videoID)
	if id == "" {
		return nil, fmt.Errorf("%w: %q is not a video id", ErrInvalidInput, videoID)
	}
	return cached(c.cache, "transcript:"+id+":"+lang, cacheTTL, func() (*Transcript, error) {
		body, _ := json.Marshal(map[string]any{
			"videoId": id, "contentCheckOk": true, "racyCheckOk": true,
			"context": map[string]any{"client": map[string]any{"clientName": "ANDROID", "clientVersion": androidClientVersion, "androidSdkVersion": 30, "hl": "el", "gl": c.cfg.Region}},
		})
		h := http.Header{}
		h.Set("Content-Type", "application/json")
		h.Set("User-Agent", "com.google.android.youtube/"+androidClientVersion+" (Linux; U; Android 11) gzip")
		res, err := c.send(ctx, http.MethodPost, wwwBase+"/youtubei/v1/player?prettyPrint=false", body, h, sendOpts{keyless: true, retries: 2})
		if err != nil {
			return nil, err
		}
		if res.status != http.StatusOK {
			return nil, fmt.Errorf("youtube: captions of %s: HTTP %d", id, res.status)
		}
		var player map[string]any
		if err := json.Unmarshal(res.body, &player); err != nil {
			return nil, fmt.Errorf("youtube: captions of %s: %w", id, err)
		}
		track := pickTrack(asSlice(dig(player, "captions", "playerCaptionsTracklistRenderer", "captionTracks")), lang)
		if track == nil {
			return nil, ErrNoCaptions
		}
		base, _ := track["baseUrl"].(string)
		if base == "" {
			return nil, ErrNoCaptions
		}
		file, err := c.send(ctx, http.MethodGet, strings.Replace(base, "&fmt=srv3", "", 1), nil, http.Header{}, sendOpts{keyless: true, retries: 2})
		if err != nil {
			return nil, err
		}
		lines := parseCaptions(file.body)
		if len(lines) == 0 {
			return nil, ErrNoCaptions
		}
		code, _ := track["languageCode"].(string)
		kind, _ := track["kind"].(string)
		return &Transcript{Lang: code, Auto: kind == "asr", Lines: lines}, nil
	})
}

// pickTrack prefers the creator's own captions, then the automatic ones, in the
// language asked for; else the first track.
func pickTrack(tracks []any, lang string) map[string]any {
	var own, auto, first map[string]any
	for _, t := range tracks {
		m := asMap(t)
		if m == nil {
			continue
		}
		if first == nil {
			first = m
		}
		code, _ := m["languageCode"].(string)
		if lang != "" && !strings.HasPrefix(code, lang) {
			continue
		}
		if kind, _ := m["kind"].(string); kind == "asr" {
			if auto == nil {
				auto = m
			}
		} else if own == nil {
			own = m
		}
	}
	switch {
	case own != nil:
		return own
	case auto != nil:
		return auto
	}
	return first
}

// parseCaptions reads a caption file: the classic format with <text start="1.5">,
// or the newer one with <p t="1500">. The text inside can be escaped two times.
func parseCaptions(data []byte) []TranscriptLine {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var out []TranscriptLine
	var cur *TranscriptLine
	var b strings.Builder
	flush := func() {
		if cur == nil {
			return
		}
		t := strings.Join(strings.Fields(html.UnescapeString(html.UnescapeString(b.String()))), " ")
		if t != "" {
			cur.Text = t
			out = append(out, *cur)
		}
		cur = nil
		b.Reset()
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF || (err != nil && len(out) > 0) {
			break
		}
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "text", "p":
				flush()
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "start":
						if f, err := strconv.ParseFloat(a.Value, 64); err == nil {
							cur = &TranscriptLine{Start: time.Duration(f * float64(time.Second))}
						}
					case "t":
						if ms, err := strconv.ParseInt(a.Value, 10, 64); err == nil {
							cur = &TranscriptLine{Start: time.Duration(ms) * time.Millisecond}
						}
					}
				}
			}
		case xml.CharData:
			if cur != nil {
				b.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "text" || t.Name.Local == "p" {
				flush()
			}
		}
	}
	flush()
	return out
}
