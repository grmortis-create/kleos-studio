package social

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"
)

// State is the OAuth "state" parameter. It is signed (HMAC-SHA256) and
// carries the studio's local callback URL, so a static HTTPS relay page
// (docs/oauth-relay/index.html) can forward the code back to this computer:
// Meta only accepts HTTPS redirect URIs, the studio listens on plain
// http://127.0.0.1. The payload is base64url JSON readable by the relay; the
// signature makes it tamper-proof.
type State struct {
	Return    string `json:"r"` // local callback, e.g. http://127.0.0.1:7654/api/social/oauth/instagram/callback
	Nonce     string `json:"n"`
	Platform  string `json:"p"`
	CreatorID int64  `json:"c,omitempty"`
	Expires   int64  `json:"e"` // unix seconds
}

// ErrBadState is returned for a forged, foreign or expired state.
var ErrBadState = errors.New("the sign-in link expired or was not started here - try again")

// SignState encodes and signs a state.
func SignState(key []byte, st State) string {
	b, _ := json.Marshal(st)
	payload := base64.RawURLEncoding.EncodeToString(b)
	return payload + "." + sign(key, payload)
}

func sign(key []byte, payload string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// ParseState verifies the signature and expiry of a state.
func ParseState(key []byte, s string, now time.Time) (State, error) {
	payload, sig, ok := strings.Cut(strings.TrimSpace(s), ".")
	if !ok || payload == "" || !hmac.Equal([]byte(sig), []byte(sign(key, payload))) {
		return State{}, ErrBadState
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return State{}, ErrBadState
	}
	var st State
	if json.Unmarshal(b, &st) != nil || st.Nonce == "" {
		return State{}, ErrBadState
	}
	if st.Expires > 0 && now.Unix() > st.Expires {
		return State{}, ErrBadState
	}
	return st, nil
}

// LoopbackReturn reports whether a return URL points at this computer:
// host 127.0.0.1 or localhost, any port (the relay page applies the same
// rule before it redirects; TikTok's desktop flow allows the same hosts).
func LoopbackReturn(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "127.0.0.1" || h == "localhost"
}

// RandomToken returns n random bytes as hex.
func RandomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// PKCE (TikTok)
// ---------------------------------------------------------------------------

const verifierChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"

// NewVerifier returns a PKCE code verifier: 64 characters of the unreserved
// set (RFC 7636 allows 43-128).
func NewVerifier() string {
	b := make([]byte, 64)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = verifierChars[int(b[i])%len(verifierChars)]
	}
	return string(b)
}

// ChallengeHex is TikTok's PKCE code challenge for desktop apps: the
// HEX-encoded SHA-256 of the verifier (not base64url as in RFC 7636).
func ChallengeHex(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return hex.EncodeToString(sum[:])
}

// ---------------------------------------------------------------------------
// pending sign-ins
// ---------------------------------------------------------------------------

// Flow is a sign-in in progress (kept in memory for 10 minutes).
type Flow struct {
	Platform    string
	CreatorID   int64
	RedirectURI string // redirect_uri sent to the dialog (the token exchange repeats it)
	Return      string // local page to show afterwards
	Verifier    string // PKCE verifier (TikTok)
	User        string
	Expires     time.Time
}

// Flows holds pending sign-ins by nonce. Safe for concurrent use.
type Flows struct {
	mu sync.Mutex
	m  map[string]Flow
}

// NewFlows returns an empty set.
func NewFlows() *Flows { return &Flows{m: map[string]Flow{}} }

// FlowTTL is how long a sign-in may take.
const FlowTTL = 10 * time.Minute

// Put stores a flow under a nonce.
func (f *Flows) Put(nonce string, fl Flow) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	for k, v := range f.m {
		if now.After(v.Expires) {
			delete(f.m, k)
		}
	}
	if fl.Expires.IsZero() {
		fl.Expires = now.Add(FlowTTL)
	}
	f.m[nonce] = fl
}

// Take returns and removes a flow (each sign-in can be completed once).
func (f *Flows) Take(nonce string) (Flow, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fl, ok := f.m[nonce]
	delete(f.m, nonce)
	if !ok || time.Now().After(fl.Expires) {
		return Flow{}, false
	}
	return fl, true
}
