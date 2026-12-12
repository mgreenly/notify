package cli_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mgreenly/notify/internal/cli"
)

// stall is the bound the timeout tests use.
const stall = 50 * time.Millisecond

// giveUp is how long a timeout test waits before declaring the call hung.
const giveUp = 10 * time.Second

// stalledServer starts a loopback server running handler, which receives a
// channel that is closed when the test ends. The channel is closed before the
// server is shut down, so a handler blocked on it lets the shutdown finish.
func stalledServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, release <-chan struct{})) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler(w, r, release)
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	return srv
}

// R-R8NN-CX6L: HTTPTimeout is the constant 60s, NewHTTPClient has the
// declared signature, and Transport has the declared fields and is a
// round tripper.
func TestHTTPDeclarations(t *testing.T) {
	const timeout time.Duration = cli.HTTPTimeout
	if timeout != 60*time.Second {
		t.Errorf("HTTPTimeout = %v, want 60s", timeout)
	}
	newClient := typed[func(time.Duration) *http.Client](cli.NewHTTPClient)
	if newClient(time.Second) == nil {
		t.Error("NewHTTPClient returned nil")
	}
	var base http.RoundTripper = &http.Transport{}
	tr := cli.Transport{Base: base, Timeout: time.Second}
	var _ http.RoundTripper = tr
	var _ http.RoundTripper = &tr
	if tr.Base != base || tr.Timeout != time.Second {
		t.Error("Transport does not hold the values it was built with")
	}
}

// R-RPQ8-PPKB: NewHTTPClient(d) has no Timeout and a *Transport of d over an
// *http.Transport whose handshake and header timeouts are d.
func TestNewHTTPClient(t *testing.T) {
	const d = 1234 * time.Millisecond
	c := cli.NewHTTPClient(d)
	if c.Timeout != 0 {
		t.Errorf("Timeout = %v, want 0", c.Timeout)
	}
	tr, ok := c.Transport.(*cli.Transport)
	if !ok {
		t.Fatalf("Transport is %T, want *cli.Transport", c.Transport)
	}
	if tr.Timeout != d {
		t.Errorf("Transport.Timeout = %v, want %v", tr.Timeout, d)
	}
	base, ok := tr.Base.(*http.Transport)
	if !ok {
		t.Fatalf("Base is %T, want *http.Transport", tr.Base)
	}
	if base.TLSHandshakeTimeout != d {
		t.Errorf("TLSHandshakeTimeout = %v, want %v", base.TLSHandshakeTimeout, d)
	}
	if base.ResponseHeaderTimeout != d {
		t.Errorf("ResponseHeaderTimeout = %v, want %v", base.ResponseHeaderTimeout, d)
	}
}

// pausingBody yields first, then waits for resume, then yields rest.
type pausingBody struct {
	first, rest string
	resume      <-chan time.Time
	step        int
}

func (b *pausingBody) Read(p []byte) (int, error) {
	switch b.step {
	case 0:
		b.step++
		return copy(p, b.first), nil
	case 1:
		<-b.resume
		b.step++
		return copy(p, b.rest), nil
	default:
		return 0, io.EOF
	}
}

// R-RQY5-3HB0: an upload that pauses longer than the Transport's Timeout
// still succeeds once the server reads the rest and answers.
func TestTransportDoesNotBoundUpload(t *testing.T) {
	srv := stalledServer(t, func(w http.ResponseWriter, r *http.Request, _ <-chan struct{}) {
		got, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, "received "+string(got))
	})
	client := &http.Client{Transport: &cli.Transport{Base: &http.Transport{}, Timeout: stall}}
	body := &pausingBody{first: "first half, ", rest: "second half", resume: time.After(4 * stall)}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading response: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(got) != "received first half, second half" {
		t.Errorf("response = %d %q, want 200 %q", resp.StatusCode, got, "received first half, second half")
	}
}

// R-RS61-H91P: a response body that stops without closing fails with a read
// error once nothing has arrived for the Transport's Timeout.
func TestTransportBoundsBodyStall(t *testing.T) {
	srv := stalledServer(t, func(w http.ResponseWriter, r *http.Request, release <-chan struct{}) {
		_, _ = io.WriteString(w, "partial")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	client := &http.Client{Transport: &cli.Transport{Base: &http.Transport{}, Timeout: stall}}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	type result struct {
		data    []byte
		err     error
		elapsed time.Duration
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		data, err := io.ReadAll(resp.Body)
		done <- result{data, err, time.Since(start)}
	}()
	select {
	case r := <-done:
		if r.err == nil {
			t.Fatalf("read %q with no error, want a read error", r.data)
		}
		if string(r.data) != "partial" {
			t.Errorf("read %q before the error, want %q", r.data, "partial")
		}
		if r.elapsed < stall {
			t.Errorf("failed after %v, want at least %v", r.elapsed, stall)
		}
	case <-time.After(giveUp):
		t.Fatalf("reading a stalled body did not fail within %v", giveUp)
	}
}

// R-RULU-8SJ3: a server that reads the request and never answers makes the
// NewHTTPClient(d) request fail once headers have not arrived d after the
// request was written.
func TestClientBoundsHeaderWait(t *testing.T) {
	srv := stalledServer(t, func(_ http.ResponseWriter, r *http.Request, release <-chan struct{}) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	client := cli.NewHTTPClient(stall)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader("a request body"))
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		err     error
		elapsed time.Duration
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		done <- result{err, time.Since(start)}
	}()
	select {
	case r := <-done:
		if r.err == nil {
			t.Fatal("request succeeded, want a timeout")
		}
		var ne net.Error
		if !errors.As(r.err, &ne) || !ne.Timeout() {
			t.Errorf("error = %v, want a timeout", r.err)
		}
		if r.elapsed < stall {
			t.Errorf("failed after %v, want at least %v", r.elapsed, stall)
		}
	case <-time.After(giveUp):
		t.Fatalf("request did not fail within %v", giveUp)
	}
}
