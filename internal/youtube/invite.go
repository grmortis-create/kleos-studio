package youtube

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
)

// Creator invites: the channel owner signs in on their own phone or PC.
// Google sends the code to a public page (RedirectURL, for example the
// ViewForge site on GitHub Pages), the owner sends the code to the agency, and
// the agency's studio exchanges it. PKCE ties the code to the studio that
// made the invite: without the verifier (and the client secret) the code is
// useless to anyone who sees it on the way.

// NewPKCE returns a random verifier and its S256 challenge (RFC 7636).
func NewPKCE() (verifier, challenge string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	verifier = base64.RawURLEncoding.EncodeToString(b)
	return verifier, PKCEChallenge(verifier)
}

// PKCEChallenge is the S256 code challenge of a verifier.
func PKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// InviteAuthURL builds the consent URL of an invite: the same permissions as
// AuthURL, an account chooser (the owner may have several channels) and the
// PKCE challenge.
func (a OAuthApp) InviteAuthURL(state, challenge string) string {
	q, _ := url.ParseQuery(strings.SplitN(a.AuthURL(state), "?", 2)[1])
	q.Set("prompt", "consent select_account")
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	return oauthAuthEndpoint + "?" + q.Encode()
}

// ExchangePKCE trades the code of an invite for a token.
func (a OAuthApp) ExchangePKCE(ctx context.Context, code, verifier string) (*Token, error) {
	code = strings.TrimSpace(code)
	if code == "" || verifier == "" {
		return nil, fmt.Errorf("%w: empty authorization code", ErrInvalidInput)
	}
	return a.tokenRequest(ctx, url.Values{
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {a.RedirectURL},
		"grant_type":    {"authorization_code"},
	})
}

// ParseInviteCode reads what the owner sent back: "<state>.<code>" as shown
// on the connect page, or the whole address of that page.
func ParseInviteCode(s string) (state, code string, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "`\"' ")
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", "", false
		}
		q := u.Query()
		state, code = q.Get("state"), q.Get("code")
		return state, code, state != "" && code != ""
	}
	// Chat apps may wrap long text: drop all white space.
	s = strings.Join(strings.Fields(s), "")
	i := strings.IndexByte(s, '.')
	if i <= 0 || i == len(s)-1 {
		return "", "", false
	}
	return s[:i], s[i+1:], true
}
