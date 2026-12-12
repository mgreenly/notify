package oauth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/oauth"
)

// typed returns v as a T; calling it with an explicit T checks at compile
// time that v has the declared type.
func typed[T any](v T) T { return v }

// pattern is what a countingReader repeats; its bytes \xfb\xff\xbf encode
// as base64url's - and _.
const pattern = "notify \xfb\xff\xbf\x00\x01 a repeating pattern of bytes, 0123456789 ABCDEFGHIJKLMNOPQRSTUVWXYZ\n"

// countingReader hands out bytes of a repeating pattern, up to limit, and
// counts them.
type countingReader struct {
	limit int64
	n     int64
}

func (r *countingReader) Read(p []byte) (int, error) {
	if r.n >= r.limit {
		return 0, io.EOF
	}
	if rem := r.limit - r.n; int64(len(p)) > rem {
		p = p[:rem]
	}
	for i := range p {
		p[i] = pattern[(r.n+int64(i))%int64(len(pattern))]
	}
	r.n += int64(len(p))
	return len(p), nil
}

func asDiag(t *testing.T, err error) *diag.Error {
	t.Helper()
	var de *diag.Error
	if !errors.As(err, &de) {
		t.Fatalf("error %v (%T) is not a *diag.Error", err, err)
	}
	return de
}

// R-UMLL-LZC1: Scope, RedirectURI and MaxResponseBytes are the declared
// constants.
func TestConstants(t *testing.T) {
	scope := typed[string](oauth.Scope)
	redirect := typed[string](oauth.RedirectURI)
	if scope != "https://www.googleapis.com/auth/gmail.send" {
		t.Errorf("Scope = %q", scope)
	}
	if redirect != "http://127.0.0.1" {
		t.Errorf("RedirectURI = %q", redirect)
	}
	if oauth.MaxResponseBytes != 1048576 {
		t.Errorf("MaxResponseBytes = %d", oauth.MaxResponseBytes)
	}
}

// R-UNTH-ZR2Q: NewState, NewVerifier and Challenge have the declared
// signatures.
func TestRandomAndChallengeSignatures(t *testing.T) {
	ns := typed[func(io.Reader) (string, error)](oauth.NewState)
	nv := typed[func(io.Reader) (string, error)](oauth.NewVerifier)
	ch := typed[func(string) string](oauth.Challenge)
	src := bytes.NewReader(make([]byte, 64))
	if _, err := ns(src); err != nil {
		t.Fatal(err)
	}
	if _, err := nv(src); err != nil {
		t.Fatal(err)
	}
	if ch("v") == "" {
		t.Fatal("Challenge returned nothing")
	}
}

// R-UP1E-DITF: NewState and NewVerifier each read exactly 32 bytes and
// return them as 43 characters of unpadded base64url.
func TestRandomValues(t *testing.T) {
	for name, f := range map[string]func(io.Reader) (string, error){
		"NewState": oauth.NewState, "NewVerifier": oauth.NewVerifier,
	} {
		r := &countingReader{limit: 1 << 20}
		got, err := f(r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.n != 32 {
			t.Errorf("%s read %d bytes, want 32", name, r.n)
		}
		want := []byte(pattern[:32])
		if exp := base64.RawURLEncoding.EncodeToString(want); got != exp || len(got) != 43 {
			t.Errorf("%s = %q, want %q (43 chars)", name, got, exp)
		}

		// One byte at a time still yields the same 32 bytes.
		one := iotest.OneByteReader(bytes.NewReader(append(append([]byte{}, want...), 0xff)))
		if got2, err := f(one); err != nil || got2 != got {
			t.Errorf("%s one byte at a time = %q, %v; want %q", name, got2, err, got)
		}

		// Consecutive calls take consecutive bytes; different bytes, different values.
		src := make([]byte, 64)
		for i := range src {
			src[i] = byte(200 - i)
		}
		br := bytes.NewReader(src)
		a, errA := f(br)
		b, errB := f(br)
		if errA != nil || errB != nil {
			t.Fatalf("%s: %v %v", name, errA, errB)
		}
		if a != base64.RawURLEncoding.EncodeToString(src[:32]) || b != base64.RawURLEncoding.EncodeToString(src[32:]) {
			t.Errorf("%s consecutive = %q, %q; not the two halves", name, a, b)
		}
		if a == b {
			t.Errorf("%s gave %q for different bytes", name, a)
		}
	}
}

// R-UQ9A-RAK4: a failed read of the random bytes is a *diag.Error whose
// Summary is "cannot make a random value: " and the read error's text.
func TestRandomReadFails(t *testing.T) {
	boom := errors.New("entropy ran dry")
	for name, f := range map[string]func(io.Reader) (string, error){
		"NewState": oauth.NewState, "NewVerifier": oauth.NewVerifier,
	} {
		_, err := f(iotest.ErrReader(boom))
		de := asDiag(t, err)
		if de.Summary != "cannot make a random value: "+boom.Error() || de.Detail != "" {
			t.Errorf("%s: got %+v", name, *de)
		}
		// A short source fails with the read error io.ReadFull reports.
		_, err = f(bytes.NewReader(make([]byte, 10)))
		de = asDiag(t, err)
		if de.Summary != "cannot make a random value: "+io.ErrUnexpectedEOF.Error() || de.Detail != "" {
			t.Errorf("%s short: got %+v", name, *de)
		}
	}
}

// R-URH7-52AT: Challenge is the unpadded base64url SHA-256 of the verifier.
func TestChallenge(t *testing.T) {
	// RFC 7636 appendix B.
	if got := oauth.Challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Errorf("Challenge(RFC 7636 verifier) = %q", got)
	}
	for _, v := range []string{"", "abc", strings.Repeat("z", 128)} {
		sum := sha256.Sum256([]byte(v))
		if got, want := oauth.Challenge(v), base64.RawURLEncoding.EncodeToString(sum[:]); got != want {
			t.Errorf("Challenge(%q) = %q, want %q", v, got, want)
		}
	}
}

// R-USP3-IU1I: ConsentURL has the declared signature.
func TestConsentURLSignature(t *testing.T) {
	f := typed[func(string, string, string, string) (string, error)](oauth.ConsentURL)
	if _, err := f("https://accounts.example/auth", "id", "s", "c"); err != nil {
		t.Fatal(err)
	}
}

// R-UTWZ-WLS7: ConsentURL returns endpoint with the nine parameters, each
// once, replacing same-named ones, keeping the others, every value encoded.
func TestConsentURLQuery(t *testing.T) {
	const clientID = "123-abc.apps.googleusercontent.com"
	const state = "st&ate=x y"
	const challenge = "ch+al/le?nge#"
	endpoint := "https://accounts.example/o/oauth2/v2/auth?keep=1&state=old&scope=a&scope=b&other=two+words"
	got, err := oauth.ConsentURL(endpoint, clientID, state, challenge)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "accounts.example" || u.Path != "/o/oauth2/v2/auth" || u.Fragment != "" {
		t.Errorf("URL %q is not the endpoint", got)
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		t.Fatalf("query %q does not parse: %v", u.RawQuery, err)
	}
	want := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {oauth.RedirectURI},
		"response_type":         {"code"},
		"scope":                 {oauth.Scope},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"keep":                  {"1"},
		"other":                 {"two words"},
	}
	if len(q) != len(want) {
		t.Errorf("query has %d names, want %d: %v", len(q), len(want), q)
	}
	for k, v := range want {
		if len(q[k]) != 1 || q[k][0] != v[0] {
			t.Errorf("%s = %q, want %q", k, q[k], v)
		}
	}

	// With no query on the endpoint, exactly the nine.
	got, err = oauth.ConsentURL("http://127.0.0.1:9/auth", "c", "s", "x")
	if err != nil {
		t.Fatal(err)
	}
	u, _ = url.Parse(got)
	if q := u.Query(); len(q) != 9 || u.Host != "127.0.0.1:9" || u.Path != "/auth" {
		t.Errorf("ConsentURL = %q", got)
	}
}

// R-UV4W-ADIW: a non-absolute endpoint is an error.
func TestConsentURLNotAbsolute(t *testing.T) {
	for _, e := range []string{"", "/o/oauth2/auth", "accounts.example/auth", "://x", "http://[::1"} {
		if _, err := oauth.ConsentURL(e, "c", "s", "x"); err == nil {
			t.Errorf("ConsentURL(%q) gave no error", e)
		}
	}
}

// R-UWCS-O59L: ParseRedirect has the declared signature and returns the code.
func TestParseRedirectSignature(t *testing.T) {
	f := typed[func(string, string) (string, error)](oauth.ParseRedirect)
	code, err := f("http://127.0.0.1/?state=s&code=c", "s")
	if err != nil || code != "c" {
		t.Fatalf("got %q, %v", code, err)
	}
}

// R-UXKP-1X0A: whitespace around the pasted address is ignored and the query
// is read as net/url reads it.
func TestParseRedirectWhitespaceAndQuery(t *testing.T) {
	for _, p := range []string{
		" \t http://127.0.0.1/?state=s1&code=4%2F0Abc+d \r\n",
		"\nhttp://127.0.0.1?code=4%2F0Abc%20d&state=s1&scope=x\n",
		"http://127.0.0.1/?code=4%2F0Abc+d&code=second&state=s1",
	} {
		u, err := url.Parse(strings.TrimSpace(p))
		if err != nil {
			t.Fatal(err)
		}
		want := u.Query().Get("code")
		got, err := oauth.ParseRedirect(p, "s1")
		if err != nil || got != want || got != "4/0Abc d" {
			t.Errorf("ParseRedirect(%q) = %q, %v; want %q", p, got, err, want)
		}
	}
}

// R-UYSL-FOQZ: a non-empty error parameter is Google refusing the sign-in,
// quoted with the decoded value.
func TestParseRedirectError(t *testing.T) {
	for _, p := range []string{
		"http://127.0.0.1/?error=access_denied%20by+user&state=s",
		"http://127.0.0.1/?error=access_denied%20by+user&code=c&state=s",
		"http://127.0.0.1/?error=access_denied%20by+user&state=other",
	} {
		_, err := oauth.ParseRedirect(p, "s")
		de := asDiag(t, err)
		if de.Summary != "Google refused the sign-in" || de.Detail != "access_denied by user" || !de.Quoted {
			t.Errorf("%q: got %+v", p, *de)
		}
	}
}

// R-V00H-TGHO: no error parameter and no usable code is "the pasted address
// has no code".
func TestParseRedirectNoCode(t *testing.T) {
	for _, p := range []string{
		"", "   \n", "http://127.0.0.1/?state=s", "http://127.0.0.1/?code=&state=s",
		"http://127.0.0.1/?error=&state=s", "http://[::1/?code=c&state=s", "not a url at all",
	} {
		_, err := oauth.ParseRedirect(p, "s")
		de := asDiag(t, err)
		if de.Summary != "the pasted address has no code" || de.Detail != "" {
			t.Errorf("%q: got %+v", p, *de)
		}
	}
}

// R-V18E-788D: a code with an absent or different state is "not from this
// sign-in".
func TestParseRedirectWrongState(t *testing.T) {
	for _, c := range []struct{ pasted, state string }{
		{"http://127.0.0.1/?code=c", "s"},
		{"http://127.0.0.1/?code=c", ""},
		{"http://127.0.0.1/?code=c&state=t", "s"},
		{"http://127.0.0.1/?code=c&state=", "s"},
	} {
		_, err := oauth.ParseRedirect(c.pasted, c.state)
		de := asDiag(t, err)
		if de.Summary != "the pasted address is not from this sign-in" || de.Detail != "" {
			t.Errorf("%q / %q: got %+v", c.pasted, c.state, *de)
		}
	}
}

// R-V3O6-YRPR: otherwise ParseRedirect returns the decoded code and nil.
func TestParseRedirectCode(t *testing.T) {
	code, err := oauth.ParseRedirect("http://127.0.0.1/?state=a%2Fb&code=4%2F0AX%3D%3D&scope=x", "a/b")
	if err != nil || code != "4/0AX==" {
		t.Fatalf("got %q, %v", code, err)
	}
	code, err = oauth.ParseRedirect("http://127.0.0.1/?state=&code=k", "")
	if err != nil || code != "k" {
		t.Fatalf("empty state: got %q, %v", code, err)
	}
}

// R-V4W3-CJGG: Refresh and Exchange have the declared signatures and return
// the token Google gives.
func TestGrantSignatures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"access_token":"AT","refresh_token":"RT"}`)
	}))
	defer srv.Close()
	refresh := typed[func(context.Context, *http.Client, string, string, string, string) (string, error)](oauth.Refresh)
	exchange := typed[func(context.Context, *http.Client, string, string, string, string, string) (string, error)](oauth.Exchange)
	if at, err := refresh(context.Background(), srv.Client(), srv.URL, "id", "sec", "rt"); err != nil || at != "AT" {
		t.Errorf("Refresh = %q, %v", at, err)
	}
	if rt, err := exchange(context.Background(), srv.Client(), srv.URL, "id", "sec", "code", "ver"); err != nil || rt != "RT" {
		t.Errorf("Exchange = %q, %v", rt, err)
	}
}

type seen struct {
	method, path, contentType string
	form                      url.Values
}

// recorder is a token endpoint that records every request it gets.
func recorder(t *testing.T, answer string) (*httptest.Server, func() []seen) {
	t.Helper()
	var mu sync.Mutex
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil {
			t.Errorf("body %q is not a form: %v", body, err)
		}
		mu.Lock()
		got = append(got, seen{r.Method, r.URL.RequestURI(), r.Header.Get("Content-Type"), form})
		mu.Unlock()
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []seen {
		srv.Close()
		mu.Lock()
		defer mu.Unlock()
		return got
	}
}

func checkOne(t *testing.T, got []seen, path string, want url.Values) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("server got %d requests, want 1", len(got))
	}
	r := got[0]
	if r.method != http.MethodPost || r.path != path || r.contentType != "application/x-www-form-urlencoded" {
		t.Errorf("request = %s %s %q", r.method, r.path, r.contentType)
	}
	if len(r.form) != len(want) {
		t.Errorf("form has %d names, want %d: %v", len(r.form), len(want), r.form)
	}
	for k, v := range want {
		if len(r.form[k]) != 1 || r.form[k][0] != v[0] {
			t.Errorf("form %s = %q, want %q", k, r.form[k], v)
		}
	}
}

// R-V63Z-QB75: Refresh makes one form POST with exactly the four fields.
func TestRefreshRequest(t *testing.T) {
	srv, requests := recorder(t, `{"access_token":"x"}`)
	if _, err := oauth.Refresh(context.Background(), srv.Client(), srv.URL+"/token?a=b", "id &1", "sec=2", "1//rt+3"); err != nil {
		t.Fatal(err)
	}
	checkOne(t, requests(), "/token?a=b", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {"id &1"}, "client_secret": {"sec=2"}, "refresh_token": {"1//rt+3"},
	})
}

// R-V7BW-42XU: Exchange makes one form POST with exactly the six fields.
func TestExchangeRequest(t *testing.T) {
	srv, requests := recorder(t, `{"refresh_token":"x"}`)
	if _, err := oauth.Exchange(context.Background(), srv.Client(), srv.URL+"/token", "id &1", "sec=2", "4/0A+b", "ver~x"); err != nil {
		t.Fatal(err)
	}
	checkOne(t, requests(), "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {"4/0A+b"}, "client_id": {"id &1"},
		"client_secret": {"sec=2"}, "redirect_uri": {oauth.RedirectURI}, "code_verifier": {"ver~x"},
	})
}

// answering is a token endpoint that answers with status and body.
func answering(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

type grantCase struct {
	name, field, missing string
	call                 func(c *http.Client, endpoint string) (string, error)
}

var grants = []grantCase{
	{"Refresh", "access_token", "Google's answer has no access token", func(c *http.Client, e string) (string, error) {
		return oauth.Refresh(context.Background(), c, e, "id", "sec", "rt")
	}},
	{"Exchange", "refresh_token", "Google's answer has no refresh token", func(c *http.Client, e string) (string, error) {
		return oauth.Exchange(context.Background(), c, e, "id", "sec", "code", "ver")
	}},
}

func checkTokenAnswers(t *testing.T, g grantCase) {
	t.Helper()
	for _, status := range []int{200, 201, 299} {
		srv := answering(t, status, `{"other":1,"`+g.field+`":"tok/ené","expires_in":3599}`)
		if tok, err := g.call(srv.Client(), srv.URL); err != nil || tok != "tok/ené" {
			t.Errorf("%s status %d: got %q, %v", g.name, status, tok, err)
		}
	}
	for _, body := range []string{
		"", "not json", "[]", "null", `"` + g.field + `"`, `{}`, `{"` + g.field + `":""}`,
		`{"` + g.field + `":42}`, `{"` + g.field + `":null}`, `{"` + g.field + `":"x"`, `{"` + g.field + `":"x"} trailing`,
	} {
		srv := answering(t, http.StatusOK, body)
		tok, err := g.call(srv.Client(), srv.URL)
		if tok != "" {
			t.Errorf("%s body %q: token %q", g.name, body, tok)
		}
		de := asDiag(t, err)
		if de.Summary != g.missing || de.Detail != "" {
			t.Errorf("%s body %q: got %+v", g.name, body, *de)
		}
	}
}

// R-V8JS-HUOJ: Refresh returns a 2xx answer's non-empty access_token, and
// anything else 2xx is "Google's answer has no access token".
func TestRefreshAnswer(t *testing.T) {
	checkTokenAnswers(t, grants[0])
}

// R-V9RO-VMF8: Exchange returns a 2xx answer's non-empty refresh_token, and
// anything else 2xx is "Google's answer has no refresh token".
func TestExchangeAnswer(t *testing.T) {
	checkTokenAnswers(t, grants[1])
}

// fakeTransport answers every request with status and body, without the
// network.
type fakeTransport struct {
	status int
	body   io.Reader
	err    error
}

func (f *fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{
		StatusCode: f.status,
		Header:     http.Header{},
		Body:       io.NopCloser(f.body),
		Request:    r,
	}, nil
}

// R-VAZL-9E5X: no more than MaxResponseBytes+1 bytes of a 2xx answer are
// read, and an answer longer than MaxResponseBytes has no token.
func TestGrantBoundedAnswer(t *testing.T) {
	for _, g := range grants {
		// A valid answer padded to exactly MaxResponseBytes still counts.
		head := `{"` + g.field + `":"tok"}`
		exact := head + strings.Repeat(" ", oauth.MaxResponseBytes-len(head))
		c := &http.Client{Transport: &fakeTransport{status: 200, body: strings.NewReader(exact)}}
		if tok, err := g.call(c, "http://token.invalid/"); err != nil || tok != "tok" {
			t.Errorf("%s at the limit: %q, %v", g.name, tok, err)
		}

		// One byte more and it does not.
		over := exact + " "
		c = &http.Client{Transport: &fakeTransport{status: 200, body: strings.NewReader(over)}}
		_, err := g.call(c, "http://token.invalid/")
		if de := asDiag(t, err); de.Summary != g.missing {
			t.Errorf("%s over the limit: %+v", g.name, *de)
		}

		// A huge answer is read no further than the limit plus one.
		r := &countingReader{limit: 64 << 20}
		c = &http.Client{Transport: &fakeTransport{status: 200, body: r}}
		_, err = g.call(c, "http://token.invalid/")
		if de := asDiag(t, err); de.Summary != g.missing {
			t.Errorf("%s huge: %+v", g.name, *de)
		}
		if r.n > oauth.MaxResponseBytes+1 {
			t.Errorf("%s read %d bytes, more than %d", g.name, r.n, oauth.MaxResponseBytes+1)
		}
	}
}

// R-VC7H-N5WM: a non-2xx answer is Google refusing the grant, quoting the
// first diag.MaxQuoteBytes bytes of the body and reading no more.
func TestGrantRefused(t *testing.T) {
	refusals := map[string]string{"Refresh": "Google refused the refresh token", "Exchange": "Google refused the code"}
	for _, g := range grants {
		for _, status := range []int{400, 401, 302, 500, 199} {
			body := "{\n  \"error\": \"invalid_grant\"\n}\n"
			var c *http.Client
			endpoint := "http://token.invalid/"
			if status >= 200 {
				srv := answering(t, status, body)
				c, endpoint = srv.Client(), srv.URL
			} else {
				c = &http.Client{Transport: &fakeTransport{status: status, body: strings.NewReader(body)}}
			}
			_, err := g.call(c, endpoint)
			de := asDiag(t, err)
			want := refusals[g.name] + ": HTTP " + strconv.Itoa(status)
			if de.Summary != want || de.Detail != body || !de.Quoted {
				t.Errorf("%s %d: got %+v, want summary %q", g.name, status, *de, want)
			}
		}
		r := &countingReader{limit: 64 << 20}
		c := &http.Client{Transport: &fakeTransport{status: 403, body: r}}
		_, err := g.call(c, "http://token.invalid/")
		de := asDiag(t, err)
		var all bytes.Buffer
		_, _ = io.Copy(&all, io.LimitReader(&countingReader{limit: 64 << 20}, diag.MaxQuoteBytes))
		if de.Summary != refusals[g.name]+": HTTP 403" || de.Detail != all.String() || !de.Quoted {
			t.Errorf("%s long refusal: summary %q, %d detail bytes", g.name, de.Summary, len(de.Detail))
		}
		if r.n > diag.MaxQuoteBytes {
			t.Errorf("%s read %d bytes of a refusal, more than %d", g.name, r.n, diag.MaxQuoteBytes)
		}
	}
}

// R-VDFE-0XNB: a request that cannot be made, or an answer that cannot be
// read, is "cannot reach <endpoint>" with the failure's text, without the
// method and URL a *url.Error adds, unquoted.
func TestGrantUnreachable(t *testing.T) {
	for _, g := range grants {
		// The request cannot be made: a bad endpoint.
		bad := strings.Join([]string{"http://[::1", "token"}, "/")
		_, err := g.call(http.DefaultClient, bad)
		de := asDiag(t, err)
		_, perr := url.Parse(bad)
		var ue *url.Error
		if !errors.As(perr, &ue) {
			t.Fatal("url.Parse did not fail as expected")
		}
		if de.Summary != "cannot reach "+bad || de.Detail != ue.Err.Error() || de.Quoted {
			t.Errorf("%s bad endpoint: %+v", g.name, *de)
		}

		// The transport fails.
		boom := errors.New("dial tcp: connection refused")
		c := &http.Client{Transport: &fakeTransport{err: boom}}
		_, err = g.call(c, "http://token.invalid/x")
		de = asDiag(t, err)
		if de.Summary != "cannot reach http://token.invalid/x" || de.Detail != boom.Error() || de.Quoted {
			t.Errorf("%s transport: %+v", g.name, *de)
		}

		// A real closed server.
		srv := httptest.NewServer(http.NotFoundHandler())
		endpoint, client := srv.URL, srv.Client()
		srv.Close()
		_, err = g.call(client, endpoint)
		de = asDiag(t, err)
		if de.Summary != "cannot reach "+endpoint || de.Detail == "" || de.Quoted ||
			strings.Contains(de.Detail, "Post") || strings.Contains(de.Detail, endpoint) {
			t.Errorf("%s closed server: %+v", g.name, *de)
		}

		// The body cannot be read, whatever the status.
		rerr := errors.New("connection reset mid-body")
		for _, status := range []int{200, 400} {
			body := io.MultiReader(strings.NewReader(`{"x":`), iotest.ErrReader(rerr))
			c := &http.Client{Transport: &fakeTransport{status: status, body: body}}
			_, err = g.call(c, "http://token.invalid/")
			de = asDiag(t, err)
			if de.Summary != "cannot reach http://token.invalid/" || de.Detail != rerr.Error() || de.Quoted {
				t.Errorf("%s body read fails at %d: %+v", g.name, status, *de)
			}
		}
	}
}
