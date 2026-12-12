package cli_test

// Helpers for the login tests: a config on disk, a token endpoint on
// loopback, and the values a run derives from the sequential randomness.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mgreenly/notify/internal/cli"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/oauth"
)

// Distinctive values the login tests feed in, so a leak is easy to find.
const (
	loginClientID      = "id-7f3k.apps.example"
	loginClientPrivate = "secret-Q9xzW"
	loginCode          = "code-4Zt8pL"
	loginRefreshValue  = "refresh-R2d2C3p0"
	loginAccessValue   = "access-ya29Kq"
	loginConsent       = "https://accounts.example.test/o/oauth2/auth?hd=example.test"
)

// The three lines login writes before reading stdin, the URL left out.
const (
	loginLine1 = "Open this address in a browser and sign in as the sending account:\n"
	loginLine3 = "Paste the address the browser ended on:\n"
	loginDone  = "The new refresh token was stored.\n"
)

var (
	loginIDCommand     = []string{"id-cmd", "--client-id"}
	loginSecretCommand = []string{"secret-cmd", "--client-secret"}
	loginStoreCommand  = []string{"store-cmd", "--put", "refresh"}
)

// loginTokenRequest is one request the token endpoint received.
type loginTokenRequest struct {
	Method      string
	Path        string
	ContentType string
	Form        url.Values
}

// loginTokenServer is a token endpoint on loopback that answers every request
// with Status and Body and records what it received.
type loginTokenServer struct {
	*httptest.Server
	mu       sync.Mutex
	status   int
	body     string
	requests []loginTokenRequest
}

func newLoginTokenServer(t *testing.T, status int, body string) *loginTokenServer {
	s := &loginTokenServer{status: status, body: body}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("token endpoint: %v", err)
		}
		s.mu.Lock()
		s.requests = append(s.requests, loginTokenRequest{
			Method:      r.Method,
			Path:        r.URL.Path,
			ContentType: r.Header.Get("Content-Type"),
			Form:        r.PostForm,
		})
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.body)
	}))
	t.Cleanup(s.Close)
	return s
}

// Requests returns the requests received so far.
func (s *loginTokenServer) Requests() []loginTokenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]loginTokenRequest(nil), s.requests...)
}

// TokenURL is the token endpoint's address.
func (s *loginTokenServer) TokenURL() string { return s.URL + "/token" }

// loginTransport records every request the run makes and forwards it.
type loginTransport struct {
	base http.RoundTripper
	mu   sync.Mutex
	urls []string
}

func (l *loginTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	l.mu.Lock()
	l.urls = append(l.urls, req.Method+" "+req.URL.String())
	l.mu.Unlock()
	return l.base.RoundTrip(req)
}

// URLs returns the requests made so far, as "METHOD URL".
func (l *loginTransport) URLs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.urls...)
}

// loginRig is a test env with a login config on disk and a token endpoint.
type loginRig struct {
	te        *testEnv
	dir       string
	server    *loginTokenServer
	transport *loginTransport
}

// loginTokenOK is a successful token answer carrying a refresh token.
var loginTokenOK = `{"access_token":"` + loginAccessValue + `","refresh_token":"` + loginRefreshValue + `","expires_in":3599,"token_type":"Bearer"}`

// newLoginRig writes a complete login config into a temporary directory that
// XDG_CONFIG_HOME names, starts a token endpoint answering status and body,
// and scripts the runner with outcomes. Stdin is the paste the run's state
// expects, carrying loginCode.
func newLoginRig(t *testing.T, status int, body string, outcomes ...outcome) *loginRig {
	t.Helper()
	dir := t.TempDir()
	srv := newLoginTokenServer(t, status, body)
	loginWriteConfig(t, dir, map[string]any{
		"client_id_command":           loginIDCommand,
		"client_secret_command":       loginSecretCommand,
		"store_refresh_token_command": loginStoreCommand,
		"token_endpoint":              srv.TokenURL(),
		"consent_endpoint":            loginConsent,
	})
	te := newTestEnv(t)
	te.Vars.vars["XDG_CONFIG_HOME"] = dir
	te.Runner = newFakeRunner(t, outcomes...)
	tr := &loginTransport{base: srv.Client().Transport}
	te.HTTP = &http.Client{Transport: tr}
	state, _ := loginExpected(t)
	te.Stdin = newStdin(loginPaste(loginCode, state) + "\n")
	return &loginRig{te: te, dir: dir, server: srv, transport: tr}
}

// loginWriteConfig writes values as dir/notify/config.json.
func loginWriteConfig(t *testing.T, dir string, values map[string]any) {
	t.Helper()
	data, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "notify", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// loginCreds are the runner outcomes of the two credential commands.
func loginCreds() []outcome {
	return []outcome{{Stdout: loginClientID + "\n"}, {Stdout: loginClientPrivate + "\n"}}
}

// loginOutcomes are the credential outcomes followed by more.
func loginOutcomes(more ...outcome) []outcome {
	return append(loginCreds(), more...)
}

// loginSeq returns the 32 bytes the sequential randomness yields from from.
func loginSeq(from byte) []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = from
		from++
	}
	return b
}

// loginExpected returns the state oauth.NewState gives for the first 32 bytes
// of the sequential randomness and the verifier oauth.NewVerifier gives for
// the next 32.
func loginExpected(t *testing.T) (state, verifier string) {
	t.Helper()
	state, err := oauth.NewState(bytes.NewReader(loginSeq(0)))
	if err != nil {
		t.Fatal(err)
	}
	verifier, err = oauth.NewVerifier(bytes.NewReader(loginSeq(32)))
	if err != nil {
		t.Fatal(err)
	}
	return state, verifier
}

// loginConsentURL is the consent URL a run with the rig's config prints.
func loginConsentURL(t *testing.T) string {
	t.Helper()
	state, verifier := loginExpected(t)
	u, err := oauth.ConsentURL(loginConsent, loginClientID, state, oauth.Challenge(verifier))
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// loginPrompt is everything login writes before reading stdin.
func loginPrompt(t *testing.T) string {
	t.Helper()
	return loginLine1 + loginConsentURL(t) + "\n" + loginLine3
}

// loginPaste is an address the browser could end on.
func loginPaste(code, state string) string {
	q := url.Values{"state": {state}, "code": {code}, "scope": {oauth.Scope}}
	return oauth.RedirectURI + "/?" + q.Encode()
}

// loginRender is err as diag.Write renders it.
func loginRender(err error) string {
	var b bytes.Buffer
	diag.Write(&b, err)
	return b.String()
}

// loginRun runs `notify login` with args against the rig.
func (r *loginRig) run(args ...string) int {
	return cli.Run(context.Background(), append([]string{"login"}, args...), r.te.Env())
}

// loginErrReader yields data and then fails with err.
type loginErrReader struct {
	data *strings.Reader
	err  error
}

func (r *loginErrReader) Read(p []byte) (int, error) {
	if r.data.Len() > 0 {
		return r.data.Read(p)
	}
	return 0, r.err
}

// loginCountingReader yields data, then the byte fill without end when
// endless is set or end of input otherwise, and counts what it served.
type loginCountingReader struct {
	data    []byte
	fill    byte
	endless bool
	mu      sync.Mutex
	served  int
}

func (r *loginCountingReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(p) == 0 {
		return 0, nil
	}
	n := 0
	if r.served < len(r.data) {
		n = copy(p, r.data[r.served:])
	}
	if r.endless {
		for ; n < len(p); n++ {
			p[n] = r.fill
		}
	}
	r.served += n
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// Served returns how many bytes were read.
func (r *loginCountingReader) Served() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.served
}

// loginProbeStdin records what Stdout held when Stdin was first read.
type loginProbeStdin struct {
	r       io.Reader
	stdout  *bytes.Buffer
	mu      sync.Mutex
	seen    string
	wasRead bool
}

func (p *loginProbeStdin) Read(b []byte) (int, error) {
	p.mu.Lock()
	if !p.wasRead {
		p.wasRead = true
		p.seen = p.stdout.String()
	}
	p.mu.Unlock()
	return p.r.Read(b)
}

// loginFailingRand yields n bytes of zeros and then fails.
type loginFailingRand struct {
	n int
}

var errLoginRand = errors.New("entropy pool empty")

func (r *loginFailingRand) Read(p []byte) (int, error) {
	if r.n == 0 {
		return 0, errLoginRand
	}
	k := min(r.n, len(p))
	for i := range p[:k] {
		p[i] = 0
	}
	r.n -= k
	return k, nil
}

// loginProbeRunner records how much Stdout held at each command it runs.
type loginProbeRunner struct {
	*fakeRunner
	stdout *bytes.Buffer
	mu     sync.Mutex
	seen   []int
}

func (p *loginProbeRunner) Run(ctx context.Context, argv []string, stdin io.Reader, stdout, stderr io.Writer) error {
	p.mu.Lock()
	p.seen = append(p.seen, p.stdout.Len())
	p.mu.Unlock()
	return p.fakeRunner.Run(ctx, argv, stdin, stdout, stderr)
}
