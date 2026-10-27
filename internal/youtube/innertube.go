package youtube

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Overridable endpoints (tests point them at httptest servers).
var (
	wwwBase = "https://www.youtube.com"
)

// defaultClientVersion is a recent WEB client version. It is refreshed from
// any YouTube HTML page we download (INNERTUBE_CLIENT_VERSION).
const defaultClientVersion = "2.20261026.01.00"

// Channel tab params (protobuf, base64). The real params are also read from
// the tabs of every browse response; these are the fallbacks.
const (
	tabVideos  = "videos"
	tabShorts  = "shorts"
	tabStreams = "streams"
)

var defaultTabParams = map[string]string{
	tabVideos:  "EgZ2aWRlb3PyBgQKAjoA",
	tabShorts:  "EgZzaG9ydHPyBgUKA5oBAA==",
	tabStreams: "EgdzdHJlYW1z8gYECgJ6AA==",
}

// Search filter params.
const (
	searchParamChannels       = "EgIQAg=="     // type = channel
	searchParamVideosWeekView = "CAMSBAgDEAE=" // sort = view count, upload date = this week, type = video
)

// innertube POSTs to /youtubei/v1/<endpoint> with a WEB client context and
// returns the decoded JSON. HTTP 404 maps to ErrNotFound.
func (c *Client) innertube(ctx context.Context, endpoint string, body map[string]any) (map[string]any, error) {
	c.init()
	ver, _ := c.clientVer.Load().(string)
	if body == nil {
		body = map[string]any{}
	}
	body["context"] = map[string]any{
		"client": map[string]any{
			"clientName":       "WEB",
			"clientVersion":    ver,
			"hl":               "en",
			"gl":               c.cfg.Region,
			"utcOffsetMinutes": 0,
		},
		"user": map[string]any{"lockedSafetyMode": false},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("youtube: encode innertube %s: %w", endpoint, err)
	}
	h := webHeaders()
	h.Set("Content-Type", "application/json")
	h.Set("Origin", "https://www.youtube.com")
	h.Set("X-Youtube-Client-Name", "1")
	h.Set("X-Youtube-Client-Version", ver)
	res, err := c.send(ctx, http.MethodPost, wwwBase+"/youtubei/v1/"+endpoint+"?prettyPrint=false", payload, h, sendOpts{keyless: true})
	if err != nil {
		return nil, err
	}
	switch {
	case res.status == http.StatusNotFound:
		return nil, fmt.Errorf("%w (innertube %s)", ErrNotFound, endpoint)
	case res.status >= 400:
		return nil, fmt.Errorf("youtube: innertube %s: HTTP %d: %s", endpoint, res.status, truncate(string(res.body), 200))
	}
	var out map[string]any
	if err := json.Unmarshal(res.body, &out); err != nil {
		return nil, fmt.Errorf("youtube: decode innertube %s: %w", endpoint, err)
	}
	return out, nil
}

// fetchPage downloads a youtube.com HTML page (with consent cookies).
func (c *Client) fetchPage(ctx context.Context, rawURL string) (*httpResult, error) {
	res, err := c.send(ctx, http.MethodGet, rawURL, nil, webHeaders(), sendOpts{keyless: true})
	if err != nil {
		return nil, err
	}
	if res.status == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if res.status >= 400 {
		return nil, fmt.Errorf("youtube: GET %s: HTTP %d", redactURL(rawURL), res.status)
	}
	c.learnClientVersion(res.body)
	return res, nil
}

var clientVerRe = regexp.MustCompile(`"INNERTUBE_CLIENT_VERSION":"(2\.\d{8}\.\d{2}\.\d{2})"`)

func (c *Client) learnClientVersion(html []byte) {
	if m := clientVerRe.FindSubmatch(html); m != nil {
		c.clientVer.Store(string(m[1]))
	}
}

// extractJSONVar extracts the JSON object assigned to a JS variable in an HTML
// page, e.g. "ytInitialData" or "ytInitialPlayerResponse".
func extractJSONVar(html []byte, name string) map[string]any {
	for _, pat := range []string{"var " + name + " = ", "window[\"" + name + "\"] = ", name + " = "} {
		i := bytes.Index(html, []byte(pat))
		if i < 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(html[i+len(pat):]))
		var out map[string]any
		if err := dec.Decode(&out); err == nil {
			return out
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// protobuf helpers for continuation tokens
// ---------------------------------------------------------------------------

func pbVarint(n uint64) []byte {
	var out []byte
	for {
		b := byte(n & 0x7f)
		n >>= 7
		if n != 0 {
			out = append(out, b|0x80)
			continue
		}
		return append(out, b)
	}
}

func pbBytes(field int, data []byte) []byte {
	out := pbVarint(uint64(field<<3 | 2))
	out = append(out, pbVarint(uint64(len(data)))...)
	return append(out, data...)
}

// aboutToken builds the browse continuation token that opens a channel's
// About panel (what the "...more" link of the channel header sends):
// {80226972: {2: channelId, 3: urlenc(b64({110: {3: {19: {1: uuid}}}}))}}.
func aboutToken(channelID string) string {
	inner := pbBytes(110, pbBytes(3, pbBytes(19, pbBytes(1, []byte(newUUID())))))
	params := url.QueryEscape(base64.StdEncoding.EncodeToString(inner))
	tok := pbBytes(80226972, append(pbBytes(2, []byte(channelID)), pbBytes(3, []byte(params))...))
	return base64.URLEncoding.EncodeToString(tok)
}

func newUUID() string {
	var b [16]byte
	for i := range b {
		b[i] = byte(rand.Uint32())
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	const hexd = "0123456789abcdef"
	var sb strings.Builder
	for i, x := range b {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			sb.WriteByte('-')
		}
		sb.WriteByte(hexd[x>>4])
		sb.WriteByte(hexd[x&0x0f])
	}
	return sb.String()
}
