package gmail_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"

	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/gmail"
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

// fakeTransport reads each request body to its end, then answers with status
// and body, without the network.
type fakeTransport struct {
	status int
	body   io.Reader
	err    error
}

func (f *fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		_, err := io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		if err != nil {
			return nil, err
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return &http.Response{StatusCode: f.status, Header: http.Header{}, Body: io.NopCloser(f.body), Request: r}, nil
}

func asDiag(t *testing.T, err error) *diag.Error {
	t.Helper()
	var de *diag.Error
	if !errors.As(err, &de) {
		t.Fatalf("error %v (%T) is not a *diag.Error", err, err)
	}
	return de
}

func send(c *http.Client, endpoint string, message io.Reader) error {
	return gmail.Send(context.Background(), c, endpoint, "access-token", message)
}

// R-VENA-EPE0: Send has the declared signature.
func TestSendSignature(t *testing.T) {
	f := typed[func(context.Context, *http.Client, string, string, io.Reader) error](gmail.Send)
	c := &http.Client{Transport: &fakeTransport{status: 200, body: strings.NewReader("{}")}}
	if err := f(context.Background(), c, "http://gmail.invalid/send", "t", strings.NewReader("m")); err != nil {
		t.Fatal(err)
	}
}

type seen struct {
	method, path, auth, contentType string
	body                            []byte
}

// R-VFV6-SH4P: Send makes one POST bearing the token, as JSON whose one
// member raw is the padded base64url of exactly the message's bytes.
func TestSendRequest(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, 100, 70000} {
		msg := make([]byte, n)
		if _, err := io.ReadFull(&countingReader{limit: int64(n)}, msg); err != nil && n > 0 {
			t.Fatal(err)
		}
		var mu sync.Mutex
		var got []seen
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			got = append(got, seen{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body})
			mu.Unlock()
			_, _ = io.WriteString(w, `{"id":"1"}`)
		}))
		err := gmail.Send(context.Background(), srv.Client(), srv.URL+"/gmail/v1/users/me/messages/send?x=1", "tok-a_b", iotest.HalfReader(bytes.NewReader(msg)))
		srv.Close()
		if err != nil {
			t.Fatalf("%d bytes: %v", n, err)
		}
		if len(got) != 1 {
			t.Fatalf("%d bytes: server got %d requests, want 1", n, len(got))
		}
		r := got[0]
		if r.method != http.MethodPost || r.path != "/gmail/v1/users/me/messages/send?x=1" ||
			r.auth != "Bearer tok-a_b" || r.contentType != "application/json" {
			t.Errorf("%d bytes: request %s %s auth=%q type=%q", n, r.method, r.path, r.auth, r.contentType)
		}
		var members map[string]json.RawMessage
		if err := json.Unmarshal(r.body, &members); err != nil {
			t.Fatalf("%d bytes: body is not a JSON object: %v", n, err)
		}
		if len(members) != 1 {
			t.Errorf("%d bytes: body has %d members, want 1", n, len(members))
		}
		var raw string
		if err := json.Unmarshal(members["raw"], &raw); err != nil {
			t.Fatalf("%d bytes: raw is not a string: %v", n, err)
		}
		if want := base64.URLEncoding.EncodeToString(msg); raw != want {
			t.Errorf("%d bytes: raw is not the padded base64url of the message", n)
		}
	}
}

// R-VH33-68VE: a 2xx answer read without error is success, having read no
// more than oauth.MaxResponseBytes of its body.
func TestSendSuccess(t *testing.T) {
	for _, status := range []int{200, 202, 299} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"id":"18c","threadId":"18c","labelIds":["SENT"]}`)
		}))
		err := send(srv.Client(), srv.URL, strings.NewReader("Subject: hi\r\n\r\nbody\r\n"))
		srv.Close()
		if err != nil {
			t.Errorf("status %d: %v", status, err)
		}
	}
	r := &countingReader{limit: 64 << 20}
	c := &http.Client{Transport: &fakeTransport{status: 200, body: r}}
	if err := send(c, "http://gmail.invalid/send", strings.NewReader("m")); err != nil {
		t.Fatal(err)
	}
	if r.n > oauth.MaxResponseBytes {
		t.Errorf("read %d bytes of the answer, more than %d", r.n, oauth.MaxResponseBytes)
	}
}

// R-VIAZ-K0M3: a non-2xx answer is Gmail refusing the message, quoting the
// first diag.MaxQuoteBytes of the body and reading no more.
func TestSendRefused(t *testing.T) {
	body := "{\n  \"error\": {\n    \"code\": 403\n  }\n}\n"
	for _, status := range []int{400, 401, 403, 302, 500} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}))
		err := send(srv.Client(), srv.URL, strings.NewReader("m"))
		srv.Close()
		de := asDiag(t, err)
		if want := "Gmail refused the message: HTTP " + strconv.Itoa(status); de.Summary != want || de.Detail != body || !de.Quoted {
			t.Errorf("status %d: got %+v, want summary %q", status, *de, want)
		}
	}
	r := &countingReader{limit: 64 << 20}
	c := &http.Client{Transport: &fakeTransport{status: 199, body: r}}
	de := asDiag(t, send(c, "http://gmail.invalid/send", strings.NewReader("m")))
	var want bytes.Buffer
	_, _ = io.Copy(&want, io.LimitReader(&countingReader{limit: 64 << 20}, diag.MaxQuoteBytes))
	if de.Summary != "Gmail refused the message: HTTP 199" || de.Detail != want.String() || !de.Quoted {
		t.Errorf("long refusal: summary %q, %d detail bytes", de.Summary, len(de.Detail))
	}
	if r.n > diag.MaxQuoteBytes {
		t.Errorf("read %d bytes of a refusal, more than %d", r.n, diag.MaxQuoteBytes)
	}
}

// R-VJIV-XSCS: a failure reading the message is returned wrapped, and the
// server never receives a complete body.
func TestSendMessageReadFails(t *testing.T) {
	boom := errors.New("stdin went away")
	for _, before := range []int{0, 10, 100000} {
		var mu sync.Mutex
		var complete, handled int
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			mu.Lock()
			handled++
			if err == nil {
				complete++
			}
			mu.Unlock()
		}))
		msg := io.MultiReader(bytes.NewReader(make([]byte, before)), iotest.ErrReader(boom))
		err := send(srv.Client(), srv.URL, msg)
		srv.Close() // waits for every handler to finish
		if !errors.Is(err, boom) {
			t.Errorf("%d bytes before failing: error %v does not wrap the read error", before, err)
		}
		if complete != 0 {
			t.Errorf("%d bytes before failing: server got %d complete bodies of %d requests", before, complete, handled)
		}

		// Through a transport that reads the body to its end.
		c := &http.Client{Transport: &fakeTransport{status: 200, body: strings.NewReader("{}")}}
		msg = io.MultiReader(bytes.NewReader(make([]byte, before)), iotest.ErrReader(boom))
		if err := send(c, "http://gmail.invalid/send", msg); !errors.Is(err, boom) {
			t.Errorf("%d bytes before failing, fake transport: error %v does not wrap the read error", before, err)
		}
	}
}

// R-VKQS-BK3H: a request that cannot be made, or an answer that cannot be
// read, is "cannot reach <endpoint>" with the failure's text, without the
// method and URL a *url.Error adds, unquoted.
func TestSendUnreachable(t *testing.T) {
	bad := strings.Join([]string{"http://[::1", "send"}, "/")
	de := asDiag(t, send(http.DefaultClient, bad, strings.NewReader("m")))
	_, perr := url.Parse(bad)
	var ue *url.Error
	if !errors.As(perr, &ue) {
		t.Fatal("url.Parse did not fail as expected")
	}
	if de.Summary != "cannot reach "+bad || de.Detail != ue.Err.Error() || de.Quoted {
		t.Errorf("bad endpoint: %+v", *de)
	}

	boom := errors.New("dial tcp: connection refused")
	c := &http.Client{Transport: &fakeTransport{err: boom}}
	de = asDiag(t, send(c, "http://gmail.invalid/x", strings.NewReader("m")))
	if de.Summary != "cannot reach http://gmail.invalid/x" || de.Detail != boom.Error() || de.Quoted {
		t.Errorf("transport: %+v", *de)
	}

	srv := httptest.NewServer(http.NotFoundHandler())
	endpoint, client := srv.URL, srv.Client()
	srv.Close()
	de = asDiag(t, send(client, endpoint, strings.NewReader("m")))
	if de.Summary != "cannot reach "+endpoint || de.Detail == "" || de.Quoted ||
		strings.Contains(de.Detail, "Post") || strings.Contains(de.Detail, endpoint) {
		t.Errorf("closed server: %+v", *de)
	}

	rerr := errors.New("connection reset mid-body")
	for _, status := range []int{200, 400} {
		body := io.MultiReader(strings.NewReader(`{"x":`), iotest.ErrReader(rerr))
		c := &http.Client{Transport: &fakeTransport{status: status, body: body}}
		de = asDiag(t, send(c, "http://gmail.invalid/", strings.NewReader("m")))
		if de.Summary != "cannot reach http://gmail.invalid/" || de.Detail != rerr.Error() || de.Quoted {
			t.Errorf("body read fails at %d: %+v", status, *de)
		}
	}
}

// R-VLYO-PBU6: sending a 64 MiB message allocates less than 1 MiB in total.
func TestSendMemory(t *testing.T) {
	const size = 64 << 20
	c := &http.Client{Transport: &fakeTransport{status: 200, body: strings.NewReader(`{"id":"1"}`)}}
	msg := &countingReader{limit: size}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	err := send(c, "http://gmail.invalid/send", msg)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if msg.n != size {
		t.Fatalf("Send read %d bytes of the message, want %d", msg.n, size)
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc >= 1<<20 {
		t.Errorf("sending %d bytes allocated %d bytes, want under %d", size, alloc, 1<<20)
	}
}
