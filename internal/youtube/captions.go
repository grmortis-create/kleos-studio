package youtube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Captions with their times, read with the owner's sign-in and the Data API
// (captions.list + captions.download, 250 quota units).

// CaptionLine is one timed line of a video's captions.
type CaptionLine struct {
	Start float64 `json:"start"` // seconds
	End   float64 `json:"end"`   // seconds
	Text  string  `json:"text"`
}

type captionTrack struct {
	ID       string
	Language string
	Kind     string // standard | asr | forced
}

// pickCaptionTrack prefers the creator's own track in the wanted language,
// then any own track, then the automatic captions. Forced tracks hold only a
// few lines, so they are not used.
func pickCaptionTrack(tracks []captionTrack, lang string) (captionTrack, bool) {
	best, bestRank := captionTrack{}, 0
	for _, t := range tracks {
		rank := 0
		same := lang != "" && strings.HasPrefix(strings.ToLower(t.Language), strings.ToLower(lang))
		switch strings.ToLower(t.Kind) {
		case "forced":
			continue
		case "asr":
			rank = 1
		default:
			rank = 3
		}
		if same {
			rank++
		}
		if rank > bestRank {
			best, bestRank = t, rank
		}
	}
	return best, bestRank > 0
}

// OwnerCaptions downloads the captions of a video of the signed-in channel.
// No usable track gives nil and no error.
func OwnerCaptions(ctx context.Context, t *Token, videoID, lang string) ([]CaptionLine, error) {
	var list struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Language  string `json:"language"`
				TrackKind string `json:"trackKind"`
			} `json:"snippet"`
		} `json:"items"`
	}
	u := apiBase + "/captions?" + url.Values{"part": {"snippet"}, "videoId": {videoID}}.Encode()
	if err := authedCall(ctx, t, http.MethodGet, u, "", nil, "captions.list", &list); err != nil {
		return nil, err
	}
	tracks := make([]captionTrack, 0, len(list.Items))
	for _, it := range list.Items {
		tracks = append(tracks, captionTrack{ID: it.ID, Language: it.Snippet.Language, Kind: it.Snippet.TrackKind})
	}
	track, ok := pickCaptionTrack(tracks, lang)
	if !ok {
		return nil, nil
	}
	if t == nil || t.AccessToken == "" {
		return nil, fmt.Errorf("%w: no access token", ErrUnauthorized)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/captions/"+url.PathEscape(track.ID)+"?"+url.Values{"tfmt": {"srt"}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	resp, err := analyticsHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("youtube captions.download: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("youtube captions.download: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, parseAPIError("captions.download", resp.StatusCode, data)
	}
	return ParseSRT(string(data)), nil
}

// ParseSRT reads an SRT caption file.
func ParseSRT(s string) []CaptionLine {
	s = strings.ReplaceAll(strings.TrimPrefix(s, "\uFEFF"), "\r\n", "\n")
	var out []CaptionLine
	for _, block := range strings.Split(s, "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		at := -1
		for i, l := range lines {
			if strings.Contains(l, "-->") {
				at = i
				break
			}
		}
		if at < 0 || at == len(lines)-1 {
			continue
		}
		from, to, ok := strings.Cut(lines[at], "-->")
		if !ok {
			continue
		}
		start, ok1 := parseSRTTime(from)
		end, ok2 := parseSRTTime(to)
		if !ok1 || !ok2 {
			continue
		}
		out = appendCaption(out, CaptionLine{Start: start, End: end, Text: strings.Join(lines[at+1:], " ")})
	}
	return out
}

// parseSRTTime reads 00:01:02,500.
func parseSRTTime(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	if i := strings.IndexByte(s, ' '); i > 0 { // position data after the time
		s = s[:i]
	}
	p := strings.Split(s, ":")
	if len(p) != 3 {
		return 0, false
	}
	h, e1 := strconv.Atoi(p[0])
	m, e2 := strconv.Atoi(p[1])
	sec, e3 := strconv.ParseFloat(p[2], 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	return float64(h)*3600 + float64(m)*60 + sec, true
}

// appendCaption drops empty lines and the repeats of rolling captions.
func appendCaption(out []CaptionLine, l CaptionLine) []CaptionLine {
	l.Text = strings.Join(strings.Fields(l.Text), " ")
	if l.Text == "" {
		return out
	}
	if n := len(out); n > 0 && out[n-1].Text == l.Text {
		out[n-1].End = l.End
		return out
	}
	return append(out, l)
}

// CaptionsBetween returns the words spoken between two seconds, with times,
// up to maxRunes characters.
func CaptionsBetween(lines []CaptionLine, from, to float64, maxRunes int) string {
	var b strings.Builder
	n := 0
	for _, l := range lines {
		if l.End < from || l.Start > to {
			continue
		}
		row := fmt.Sprintf("[%s] %s\n", ClockTime(int(l.Start)), l.Text)
		n += len([]rune(row))
		if maxRunes > 0 && n > maxRunes {
			break
		}
		b.WriteString(row)
	}
	return strings.TrimRight(b.String(), "\n")
}

// ClockTime writes seconds as m:ss or h:mm:ss.
func ClockTime(sec int) string {
	if sec < 0 {
		sec = 0
	}
	d := time.Duration(sec) * time.Second
	h, m, s := int(d.Hours()), int(d.Minutes())%60, sec%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
