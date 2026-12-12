package cli_test

// Shared helpers for the cli tests. Every Env a test builds comes from
// newTestEnv, whose fakes record what the run touched.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/mgreenly/notify/internal/cli"
)

// typed returns v as a T; typed[F](f) compiles only when f has the type F.
func typed[T any](v T) T { return v }

// fixedNow is the clock every test Env reads.
var fixedNow = time.Date(2026, time.December, 11, 9, 30, 0, 0, time.UTC)

// fixedClock returns a clock that always reads tm.
func fixedClock(tm time.Time) func() time.Time {
	return func() time.Time { return tm }
}

// runCall is one command the fake runner was asked to run: its argv and every
// byte it was given on stdin.
type runCall struct {
	Argv  []string
	Stdin []byte
}

// outcome is what the fake runner answers for one call: what the command
// writes to its stdout and stderr, and the error Run returns (nil, a
// *proc.NotFoundError, a *proc.ExitError, ...).
type outcome struct {
	Stdout string
	Stderr string
	Err    error
}

// fakeRunner is a proc.Runner that records each call and answers the scripted
// outcomes in order. A call past the script fails the test.
type fakeRunner struct {
	t        *testing.T
	mu       sync.Mutex
	outcomes []outcome
	calls    []runCall
}

// newFakeRunner returns a runner that answers outcomes in order. With no
// outcomes, any call fails the test.
func newFakeRunner(t *testing.T, outcomes ...outcome) *fakeRunner {
	return &fakeRunner{t: t, outcomes: outcomes}
}

// Run implements proc.Runner.
func (r *fakeRunner) Run(_ context.Context, argv []string, stdin io.Reader, stdout, stderr io.Writer) error {
	var in []byte
	if stdin != nil {
		var err error
		if in, err = io.ReadAll(stdin); err != nil {
			r.t.Errorf("fake runner: reading stdin of %q: %v", argv, err)
		}
	}
	r.mu.Lock()
	r.calls = append(r.calls, runCall{Argv: append([]string(nil), argv...), Stdin: in})
	n := len(r.calls)
	r.mu.Unlock()
	if n > len(r.outcomes) {
		r.t.Errorf("fake runner: unexpected command %q", argv)
		return errors.New("fake runner: unexpected command")
	}
	o := r.outcomes[n-1]
	if _, err := io.WriteString(stdout, o.Stdout); err != nil {
		return err
	}
	if _, err := io.WriteString(stderr, o.Stderr); err != nil {
		return err
	}
	return o.Err
}

// Calls returns the calls made so far.
func (r *fakeRunner) Calls() []runCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]runCall(nil), r.calls...)
}

// mapEnv is a Getenv backed by a map that records every name asked for.
type mapEnv struct {
	mu    sync.Mutex
	vars  map[string]string
	asked []string
}

// Getenv returns the value of name, or "" when it is not set.
func (e *mapEnv) Getenv(name string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, name)
	return e.vars[name]
}

// Asked returns the names asked for so far.
func (e *mapEnv) Asked() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.asked...)
}

// recordingReader wraps a reader and notes whether it was read.
type recordingReader struct {
	r    io.Reader
	mu   sync.Mutex
	read bool
}

// newStdin returns a recording reader over s.
func newStdin(s string) *recordingReader {
	return &recordingReader{r: bytes.NewReader([]byte(s))}
}

func (r *recordingReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	r.read = true
	r.mu.Unlock()
	return r.r.Read(p)
}

// WasRead reports whether Read was ever called.
func (r *recordingReader) WasRead() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.read
}

// seqRand is a deterministic randomness source: it yields the bytes 0, 1, 2,
// ... wrapping at 256, and counts how many it has served.
type seqRand struct {
	mu     sync.Mutex
	next   byte
	served int
}

func (s *seqRand) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range p {
		p[i] = s.next
		s.next++
		s.served++
	}
	return len(p), nil
}

// Served returns how many bytes have been read.
func (s *seqRand) Served() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.served
}

// noHTTP is a round tripper that records every request and fails the test for
// each.
type noHTTP struct {
	t        *testing.T
	mu       sync.Mutex
	requests []string
}

func (n *noHTTP) RoundTrip(req *http.Request) (*http.Response, error) {
	n.mu.Lock()
	n.requests = append(n.requests, req.Method+" "+req.URL.String())
	n.mu.Unlock()
	n.t.Errorf("unexpected HTTP request %s %s", req.Method, req.URL)
	return nil, errors.New("no HTTP request is allowed")
}

// Requests returns the requests attempted so far, as "METHOD URL".
func (n *noHTTP) Requests() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.requests...)
}

// testEnv holds an Env of fakes and the fakes themselves. Change a field
// before calling Env (for example Runner, Vars, Stdin or HTTP) to script it.
type testEnv struct {
	Stdin   *recordingReader
	Stdout  *bytes.Buffer
	Stderr  *bytes.Buffer
	Vars    *mapEnv
	Runner  *fakeRunner
	NoHTTP  *noHTTP
	HTTP    *http.Client
	Rand    *seqRand
	NowFunc func() time.Time
}

// newTestEnv returns fakes that allow nothing: empty stdin, no environment
// variables, a runner with no script, an HTTP client that fails the test on
// any request, the fixed clock and the sequential randomness.
func newTestEnv(t *testing.T) *testEnv {
	nh := &noHTTP{t: t}
	return &testEnv{
		Stdin:   newStdin(""),
		Stdout:  &bytes.Buffer{},
		Stderr:  &bytes.Buffer{},
		Vars:    &mapEnv{vars: map[string]string{}},
		Runner:  newFakeRunner(t),
		NoHTTP:  nh,
		HTTP:    &http.Client{Transport: nh},
		Rand:    &seqRand{},
		NowFunc: fixedClock(fixedNow),
	}
}

// Env returns the cli.Env built from the fakes.
func (e *testEnv) Env() cli.Env {
	return cli.Env{
		Stdin:  e.Stdin,
		Stdout: e.Stdout,
		Stderr: e.Stderr,
		Getenv: e.Vars.Getenv,
		Runner: e.Runner,
		HTTP:   e.HTTP,
		Now:    e.NowFunc,
		Rand:   e.Rand,
	}
}

// assertUntouched fails the test if the run asked for an environment
// variable, read stdin, ran a command, made an HTTP request or drew
// randomness.
func (e *testEnv) assertUntouched(t *testing.T) {
	t.Helper()
	if asked := e.Vars.Asked(); len(asked) > 0 {
		t.Errorf("Getenv was called for %q", asked)
	}
	if e.Stdin.WasRead() {
		t.Error("Stdin was read")
	}
	if calls := e.Runner.Calls(); len(calls) > 0 {
		t.Errorf("Runner ran %v", calls)
	}
	if reqs := e.NoHTTP.Requests(); len(reqs) > 0 {
		t.Errorf("HTTP requests were made: %q", reqs)
	}
	if n := e.Rand.Served(); n > 0 {
		t.Errorf("Rand served %d bytes", n)
	}
}
