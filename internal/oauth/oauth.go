// Package oauth is notify's side of Google's OAuth 2.0 for installed
// applications: the consent URL with PKCE and state, reading back the address
// the browser ended on, and the two token-endpoint grants. Every endpoint is
// given, never hard-coded.
package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/mgreenly/notify/internal/diag"
)

// Scope is the one scope notify asks for: sending mail.
const Scope = "https://www.googleapis.com/auth/gmail.send"

// RedirectURI is the loopback redirect of an installed application.
const RedirectURI = "http://127.0.0.1"

// MaxResponseBytes bounds how much of a successful answer is read.
const MaxResponseBytes = 1048576

// randomBytes is how many random bytes a state or a verifier carries.
const randomBytes = 32

// notAbsolute is the summary of a consent endpoint that is not an absolute URL.
const notAbsolute = "the consent endpoint is not an absolute URL: "

// NewState returns a fresh state value drawn from rand.
func NewState(rand io.Reader) (string, error) {
	return random(rand)
}

// NewVerifier returns a fresh PKCE code verifier drawn from rand.
func NewVerifier(rand io.Reader) (string, error) {
	return random(rand)
}

func random(rand io.Reader) (string, error) {
	var b [randomBytes]byte
	if _, err := io.ReadFull(rand, b[:]); err != nil {
		return "", &diag.Error{Summary: "cannot make a random value: " + err.Error()}
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// Challenge returns the S256 PKCE challenge for verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// ConsentURL returns the address that asks the user to let notify send mail.
func ConsentURL(endpoint, clientID, state, challenge string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || !u.IsAbs() {
		return "", &diag.Error{Summary: notAbsolute + endpoint}
	}
	q := u.Query()
	q.Set("client_id", clientID)
	q.Set("redirect_uri", RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", Scope)
	q.Set("access_type", "offline")
	q.Set("prompt", "consent")
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ParseRedirect returns the authorization code from the address the browser
// ended on, checking it belongs to the sign-in that made state.
func ParseRedirect(pasted, state string) (string, error) {
	noCode := &diag.Error{Summary: "the pasted address has no code"}
	u, err := url.Parse(strings.TrimSpace(pasted))
	if err != nil {
		return "", noCode
	}
	q := u.Query()
	if e := q.Get("error"); e != "" {
		return "", &diag.Error{Summary: "Google refused the sign-in", Detail: e, Quoted: true}
	}
	code := q.Get("code")
	if code == "" {
		return "", noCode
	}
	if !q.Has("state") || q.Get("state") != state {
		return "", &diag.Error{Summary: "the pasted address is not from this sign-in"}
	}
	return code, nil
}

// Refresh trades a refresh token for an access token.
func Refresh(ctx context.Context, c *http.Client, endpoint, clientID, clientSecret, refreshToken string) (string, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"refresh_token": {refreshToken},
	}
	return grant(ctx, c, endpoint, form, "access_token",
		"Google's answer has no access token", "Google refused the refresh token")
}

// Exchange trades an authorization code and its verifier for a refresh token.
func Exchange(ctx context.Context, c *http.Client, endpoint, clientID, clientSecret, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {RedirectURI},
		"code_verifier": {verifier},
	}
	return grant(ctx, c, endpoint, form, "refresh_token",
		"Google's answer has no refresh token", "Google refused the code")
}

// grant posts form to endpoint and returns the string member field of a 2xx
// answer.
func grant(ctx context.Context, c *http.Client, endpoint string, form url.Values, field, missing, refusal string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", unreachable(endpoint, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.Do(req)
	if err != nil {
		return "", unreachable(endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", refused(endpoint, refusal, resp)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return "", unreachable(endpoint, err)
	}
	if len(body) > MaxResponseBytes {
		return "", &diag.Error{Summary: missing}
	}
	var answer map[string]any
	if json.Unmarshal(body, &answer) != nil {
		return "", &diag.Error{Summary: missing}
	}
	token, ok := answer[field].(string)
	if !ok || token == "" {
		return "", &diag.Error{Summary: missing}
	}
	return token, nil
}

// refused reads the first diag.MaxQuoteBytes bytes of a non-2xx answer's body
// and returns them quoted under summary ": HTTP <status>", or, when that part
// cannot be read, the failure as unreachable gives it.
func refused(endpoint, summary string, resp *http.Response) error {
	var head diag.Head
	if _, err := io.Copy(&head, io.LimitReader(resp.Body, diag.MaxQuoteBytes)); err != nil {
		return unreachable(endpoint, err)
	}
	return &diag.Error{
		Summary: fmt.Sprintf("%s: HTTP %d", summary, resp.StatusCode),
		Detail:  head.String(),
		Quoted:  true,
	}
}

// unreachable returns the failure to reach endpoint, with err's text as
// detail, less the method and URL a *url.Error adds.
func unreachable(endpoint string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return &diag.Error{Summary: "cannot reach " + endpoint, Detail: err.Error()}
}
