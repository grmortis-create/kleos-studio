// Package cloud uploads the encrypted creator pages to the online service
// (cloud/ in this repository, a Cloudflare Worker). The key stays in the private
// link, in the part after "#", which browsers do not send. So the service
// stores only encrypted pages and cannot read them.
package cloud

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrNotConfigured means that the studio has no address or token of the service.
var ErrNotConfigured = errors.New("the online service is not set up - see Settings → Publishing → Private links for creators")

var enc = base64.RawURLEncoding

// Client talks to the online service.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// Configured reports whether the client has an address and a token.
func (c *Client) Configured() bool { return c.BaseURL != "" && c.Token != "" }

// NewLink makes a random page id (128 bits) and a random key (256 bits).
func NewLink() (id, key string, err error) {
	b := make([]byte, 16+32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	return enc.EncodeToString(b[:16]), enc.EncodeToString(b[16:]), nil
}

// URL is the private link of a page.
func URL(base, id, key string) string {
	return strings.TrimRight(base, "/") + "/c/" + id + "#" + key
}

// Seal encrypts a page with AES-256-GCM.
func Seal(key string, page []byte) (iv, ct string, err error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	return enc.EncodeToString(nonce), enc.EncodeToString(gcm.Seal(nil, nonce, page, nil)), nil
}

// Open decrypts a page.
func Open(key, iv, ct string) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce, err := enc.DecodeString(iv)
	if err != nil || len(nonce) != gcm.NonceSize() {
		return nil, errors.New("cloud: bad iv")
	}
	data, err := enc.DecodeString(ct)
	if err != nil {
		return nil, fmt.Errorf("cloud: bad data: %w", err)
	}
	return gcm.Open(nil, nonce, data, nil)
}

// OpenPage decrypts and decompresses a page that Put uploaded.
func OpenPage(key, iv, ct string) ([]byte, error) {
	data, err := Open(key, iv, ct)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(zr)
}

func newGCM(key string) (cipher.AEAD, error) {
	k, err := enc.DecodeString(key)
	if err != nil || len(k) != 32 {
		return nil, errors.New("cloud: bad key")
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) error {
	return c.send(ctx, method, path, body, "application/json", 45*time.Second)
}

func (c *Client) send(ctx context.Context, method, path string, body []byte, ctype string, timeout time.Duration) error {
	if !c.Configured() {
		return ErrNotConfigured
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: timeout}
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("online service: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errors.New("online service: the upload token is not correct")
	case resp.StatusCode >= 400:
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return fmt.Errorf("online service: HTTP %d %s", resp.StatusCode, e.Error)
	}
	return nil
}

// Card is the preview of a link in Instagram, WhatsApp, Messenger and other
// apps. It is NOT encrypted, so that these apps can read it: put only public
// data in it (the channel name, the title of a public video, its thumbnail).
type Card struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"` // https://i.ytimg.com/... or yt3.googleusercontent.com/...
	Site        string `json:"site,omitempty"`  // the name of the agency
	Lang        string `json:"lang,omitempty"`  // el | en
}

// Put compresses and encrypts a page and uploads it, without a preview card.
func (c *Client) Put(ctx context.Context, id, key string, page []byte) error {
	return c.PutPage(ctx, id, key, page, nil)
}

// PutPage compresses and encrypts a page and uploads it with its preview card
// (nil: the link shows the plain ViewForge card). Encrypted data does not
// compress, so the compression must happen before the encryption.
func (c *Client) PutPage(ctx context.Context, id, key string, page []byte, card *Card) error {
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	if _, err := zw.Write(page); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	iv, ct, err := Seal(key, zipped.Bytes())
	if err != nil {
		return err
	}
	msg := map[string]any{"iv": iv, "ct": ct, "z": "1"}
	if card != nil && card.Title != "" {
		msg["card"] = card
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, "/api/pages/"+id, body)
}

// MaxMedia is the largest video that the service keeps (a value of its storage is at most 25 MiB).
const MaxMedia = 24 << 20

// SealRaw encrypts a file with AES-256-GCM: the 12 bytes of the nonce, then the encrypted data.
func SealRaw(key string, data []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, data, nil), nil
}

// OpenRaw decrypts a file that SealRaw made.
func OpenRaw(key string, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("cloud: the file is too short")
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

// PutMedia encrypts a video of a page with the key of the page and uploads it as file n
// (1, 2, ...). The page opens it at /c/<id>/m/<n> and decrypts it in the browser.
func (c *Client) PutMedia(ctx context.Context, id, key string, n int, video []byte) error {
	if len(video) > MaxMedia-64 {
		return fmt.Errorf("online service: the video is too large (%d MB)", len(video)>>20)
	}
	sealed, err := SealRaw(key, video)
	if err != nil {
		return err
	}
	return c.send(ctx, http.MethodPut, fmt.Sprintf("/api/media/%s/%d", id, n), sealed, "application/octet-stream", 5*time.Minute)
}

// Delete removes a page from the service.
func (c *Client) Delete(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/pages/"+id, nil)
}

// Check tests the address and the token.
func (c *Client) Check(ctx context.Context) error {
	return c.do(ctx, http.MethodGet, "/api/health", nil)
}
