package cli_test

// Helpers for the send tests: a config written to a temporary directory,
// loopback servers standing in for the token and Gmail endpoints, a client
// that records every URL it is asked for, and the reference values the
// packages below cli produce.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mgreenly/notify/internal/cli"
	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/message"
)

// The credentials the fake commands print, and the access token the fake
// token endpoint answers with. Each is distinctive, so a leak is found.
const (
	sendClientID     = "client-id-7Qx2Lw"
	sendClientSecret = "client-secret-9Zr4Hd"
	sendRefreshToken = "refresh-token-4Kp8Vn"
	sendAccessToken  = "access-token-2Mv6Tb"
)

// The config keys that name the credential commands, and the commands.
var (
	sendCommandKeys = []string{"client_id_command", "client_secret_command", "refresh_token_command"}
	sendCommands    = [][]string{{"id-cmd", "--id"}, {"secret-cmd"}, {"refresh-cmd", "--token", "x"}}
)

// sendCredsOK is what the three credential commands print when they work.
func sendCredsOK() []outcome {
	return []outcome{
		{Stdout: sendClientID + "\n"},
		{Stdout: sendClientSecret + "\n"},
		{Stdout: sendRefreshToken + "\n"},
	}
}

// sendHeader is the header a send with subject writes, from the fixture.
func sendHeader(subject string) message.Header {
	return message.Header{
		From:     "agents@example.com",
		FromName: "Example Agents",
		To:       "owner@example.com",
		Subject:  subject,
		Date:     fixedNow,
	}
}

// sendMessage returns what message.Write writes for h and body.
func sendMessage(t *testing.T, h message.Header, body []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := message.Write(&b, h, bytes.NewReader(body)); err != nil {
		t.Fatalf("message.Write: %v", err)
	}
	return b.Bytes()
}

// sendRender returns err as diag.Write renders it.
func sendRender(err error) string {
	var b strings.Builder
	diag.Write(&b, err)
	return b.String()
}

// sendRequest is one request a sendServer received. ReadErr is set when its
// body did not arrive whole.
type sendRequest struct {
	Method  string
	Path    string
	Header  http.Header
	Body    []byte
	ReadErr error
}

// sendServer is a loopback endpoint that records every request and answers
// Status with Answer once it has read a request's whole body.
type sendServer struct {
	srv    *httptest.Server
	mu     sync.Mutex
	reqs   []sendRequest
	Status int
	Answer string
}

// newSendServer starts a server on 127.0.0.1:0 answering status and answer.
func newSendServer(t *testing.T, status int, answer string) *sendServer {
	s := &sendServer{Status: status, Answer: answer}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *sendServer) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	s.mu.Lock()
	s.reqs = append(s.reqs, sendRequest{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body, ReadErr: err})
	status, answer := s.Status, s.Answer
	s.mu.Unlock()
	if err != nil {
		return
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, answer)
}

// URL returns the server's address with path.
func (s *sendServer) URL(path string) string { return s.srv.URL + path }

// Requests closes the server, waiting for every request in progress, and
// returns what it received.
func (s *sendServer) Requests() []sendRequest {
	s.srv.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sendRequest(nil), s.reqs...)
}

// Complete returns how many requests arrived with their whole body.
func (s *sendServer) Complete() int {
	n := 0
	for _, r := range s.Requests() {
		if r.ReadErr == nil {
			n++
		}
	}
	return n
}

// sendRecorder is a round tripper that records the URL of every request
// before handing it to a real loopback transport.
type sendRecorder struct {
	base *http.Transport
	mu   sync.Mutex
	urls []string
}

func (r *sendRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.urls = append(r.urls, req.URL.String())
	r.mu.Unlock()
	return r.base.RoundTrip(req)
}

// URLs returns the URLs requested so far.
func (r *sendRecorder) URLs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.urls...)
}

// sendClient returns a client of its own for reference calls.
func sendClient(t *testing.T) *http.Client {
	tr := &http.Transport{}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr}
}

// sendTokenAnswer is a token endpoint's successful answer.
const sendTokenAnswer = `{"access_token":"` + sendAccessToken + `","expires_in":3599,"token_type":"Bearer"}`

// The endpoint paths the fixture's config names.
const (
	sendTokenPath = "/token"
	sendGmailPath = "/gmail/v1/users/me/messages/send"
)

// sendFixture is a send ready to succeed: a config naming loopback
// endpoints, credential commands that work, and a body on stdin. Change any
// part before calling run.
type sendFixture struct {
	te    *testEnv
	token *sendServer
	gmail *sendServer
	rec   *sendRecorder
	cfg   map[string]any
}

func newSendFixture(t *testing.T) *sendFixture {
	f := &sendFixture{
		te:    newTestEnv(t),
		token: newSendServer(t, http.StatusOK, sendTokenAnswer),
		gmail: newSendServer(t, http.StatusOK, `{"id":"18c0","labelIds":["SENT"]}`),
		rec:   &sendRecorder{base: &http.Transport{}},
	}
	t.Cleanup(f.rec.base.CloseIdleConnections)
	f.te.HTTP = &http.Client{Transport: f.rec}
	f.te.Runner = newFakeRunner(t, sendCredsOK()...)
	f.te.Stdin = newStdin("Build finished.\n")
	f.cfg = sendConfig(f.token.URL(sendTokenPath), f.gmail.URL(sendGmailPath))
	return f
}

// sendConfig is the fixture config naming the given endpoints.
func sendConfig(tokenURL, gmailURL string) map[string]any {
	return map[string]any{
		"from":             "agents@example.com",
		"from_name":        "Example Agents",
		"to":               "owner@example.com",
		sendCommandKeys[0]: sendCommands[0],
		sendCommandKeys[1]: sendCommands[1],
		sendCommandKeys[2]: sendCommands[2],
		"token_endpoint":   tokenURL,
		"gmail_endpoint":   gmailURL,
	}
}

// sendWriteConfig writes cfg as config.json under xdg and points
// XDG_CONFIG_HOME there.
func sendWriteConfig(t *testing.T, vars *mapEnv, xdg string, cfg map[string]any) {
	t.Helper()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(xdg, "notify")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	vars.vars["XDG_CONFIG_HOME"] = xdg
}

// writeConfig writes the fixture's config into a temporary directory.
func (f *sendFixture) writeConfig(t *testing.T) {
	sendWriteConfig(t, f.te.Vars, t.TempDir(), f.cfg)
}

// run writes the config and runs send with args.
func (f *sendFixture) run(t *testing.T, args ...string) int {
	f.writeConfig(t)
	return f.runOnly(args...)
}

// runOnly runs send with args, leaving the config as it is.
func (f *sendFixture) runOnly(args ...string) int {
	return cli.Run(context.Background(), append([]string{"send"}, args...), f.te.Env())
}

// sendRaw returns the message a Gmail request carries, decoded from its raw
// member.
func sendRaw(t *testing.T, body []byte) []byte {
	t.Helper()
	var req struct {
		Raw string `json:"raw"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("Gmail request body is not JSON: %v", err)
	}
	raw, err := base64.URLEncoding.DecodeString(req.Raw)
	if err != nil {
		t.Fatalf("raw is not base64url: %v", err)
	}
	return raw
}

// sendFailingReader yields data, then fails with err.
type sendFailingReader struct {
	data []byte
	err  error
}

func (r *sendFailingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

// sendFailingStdin is a recorded stdin that yields data, then fails with err.
func sendFailingStdin(data []byte, err error) *recordingReader {
	return &recordingReader{r: &sendFailingReader{data: data, err: err}}
}
