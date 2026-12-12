package cli

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// HTTPTimeout bounds the TLS handshake, the wait for response headers and
// every stall while reading a response.
const HTTPTimeout time.Duration = 60 * time.Second

// NewHTTPClient returns a client with no whole-exchange timeout, so a slow
// upload is never cut off, whose handshake, header wait and response-body
// stalls are each bounded by timeout.
func NewHTTPClient(timeout time.Duration) *http.Client {
	base := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
	}
	return &http.Client{Transport: &Transport{Base: base, Timeout: timeout}}
}

// Transport is a round tripper that fails a response body read once no body
// bytes have arrived for Timeout. It does not bound the request's upload.
type Transport struct {
	Base    http.RoundTripper
	Timeout time.Duration
}

// RoundTrip sends req through Base and wraps the response body with the
// stall bound. A nil Base is http.DefaultTransport; a Timeout of zero or less
// bounds nothing.
func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if t.Timeout <= 0 {
		return base.RoundTrip(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	resp, err := base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &stallBody{body: resp.Body, timeout: t.Timeout, cancel: cancel}
	return resp, nil
}

// stallError reports a response body that sent nothing for the timeout.
type stallError struct {
	timeout time.Duration
}

func (e *stallError) Error() string {
	return "no response data arrived for " + e.timeout.String()
}

// Timeout reports that the error is a timeout.
func (e *stallError) Timeout() bool { return true }

// Temporary reports that the error is not temporary.
func (e *stallError) Temporary() bool { return false }

// stallBody cancels the request, and fails, when a Read waits longer than
// timeout.
type stallBody struct {
	body    io.ReadCloser
	timeout time.Duration
	cancel  context.CancelFunc
	stalled atomic.Bool
}

func (b *stallBody) Read(p []byte) (int, error) {
	if b.stalled.Load() {
		return 0, &stallError{timeout: b.timeout}
	}
	timer := time.AfterFunc(b.timeout, func() {
		b.stalled.Store(true)
		b.cancel()
	})
	n, err := b.body.Read(p)
	if !timer.Stop() && b.stalled.Load() {
		return n, &stallError{timeout: b.timeout}
	}
	return n, err
}

func (b *stallBody) Close() error {
	err := b.body.Close()
	b.cancel()
	return err
}
